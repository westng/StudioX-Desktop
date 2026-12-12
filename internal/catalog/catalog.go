package catalog

import (
	"strings"
	"sync"

	"github.com/westng/StudioX-Desktop/internal/domain"
)

// Candidate is the trusted, identity-rich projection returned by the Cloud list API.
type Candidate struct {
	SubjectID          string
	MaterialID         string
	VersionID          string
	RelativePath       string
	SizeBytes          int64
	ContentDigest      string
	HasSizeBytes       bool
	ReadBinding        domain.OpaqueReadBinding
	ReadBindingPresent bool
}

// Build validates a complete Cloud listing before it can be published. A snapshot with issues
// is intentionally not publishable, which prevents a partial page from becoming an authorization source.
func Build(subjectID string, generation uint64, candidates []Candidate) domain.CatalogSnapshot {
	snapshot := domain.CatalogSnapshot{SubjectID: subjectID, Generation: generation}
	if strings.TrimSpace(subjectID) == "" {
		snapshot.Issues = append(snapshot.Issues, domain.CatalogIssue{Code: domain.IssueMissingMaterialID})
		return snapshot
	}
	byMaterial := make(map[string]struct{}, len(candidates))
	byPath := make(map[string]struct{}, len(candidates))
	byFoldedPath := make(map[string]string, len(candidates))
	byBinding := make(map[domain.OpaqueReadBinding]struct{}, len(candidates))
	for _, candidate := range candidates {
		if !candidate.ReadBindingPresent && !candidate.ReadBinding.Valid() && candidate.HasSizeBytes && candidate.SizeBytes >= 0 && strings.TrimSpace(candidate.MaterialID) != "" && strings.TrimSpace(candidate.VersionID) != "" && strings.TrimSpace(candidate.ContentDigest) != "" {
			if fallback, err := domain.NewAuthorizedListEntryReadBinding(candidate.MaterialID, candidate.VersionID, candidate.SizeBytes, candidate.ContentDigest); err == nil {
				candidate.ReadBinding = fallback
			}
		}
		file := domain.AuthorizedFile{
			SubjectID: candidate.SubjectID, CatalogGeneration: generation,
			MaterialID: candidate.MaterialID, VersionID: candidate.VersionID,
			RelativePath: candidate.RelativePath, SizeBytes: candidate.SizeBytes, ContentDigest: candidate.ContentDigest,
			ReadBinding: candidate.ReadBinding,
		}
		issueCount := len(snapshot.Issues)
		if candidate.SubjectID != subjectID || strings.TrimSpace(candidate.MaterialID) == "" {
			snapshot.Issues = append(snapshot.Issues, domain.CatalogIssue{MaterialID: candidate.MaterialID, Code: domain.IssueMissingMaterialID, Path: candidate.RelativePath})
		}
		if strings.TrimSpace(candidate.VersionID) == "" {
			snapshot.Issues = append(snapshot.Issues, domain.CatalogIssue{MaterialID: candidate.MaterialID, Code: domain.IssueMissingVersionID, Path: candidate.RelativePath})
		}
		if !candidate.HasSizeBytes || candidate.SizeBytes < 0 {
			snapshot.Issues = append(snapshot.Issues, domain.CatalogIssue{MaterialID: candidate.MaterialID, Code: domain.IssueInvalidSize, Path: candidate.RelativePath})
		}
		if strings.TrimSpace(candidate.ContentDigest) == "" {
			snapshot.Issues = append(snapshot.Issues, domain.CatalogIssue{MaterialID: candidate.MaterialID, Code: domain.IssueMissingContentDigest, Path: candidate.RelativePath})
		}
		if !candidate.ReadBinding.Valid() {
			snapshot.Issues = append(snapshot.Issues, domain.CatalogIssue{MaterialID: candidate.MaterialID, Code: domain.IssueMissingReadBinding, Path: candidate.RelativePath})
		}
		if err := domain.ValidateRelativePath(candidate.RelativePath); err != nil {
			code := domain.IssueInvalidPath
			if candidate.RelativePath == "" {
				code = domain.IssueEmptyPath
			} else if strings.HasPrefix(candidate.RelativePath, "/") || strings.HasPrefix(candidate.RelativePath, "\\") {
				code = domain.IssueAbsolutePath
			} else if strings.Contains(candidate.RelativePath, "..") {
				code = domain.IssuePathTraversal
			}
			snapshot.Issues = append(snapshot.Issues, domain.CatalogIssue{MaterialID: candidate.MaterialID, Code: code, Path: candidate.RelativePath})
		}
		if _, exists := byMaterial[candidate.MaterialID]; exists && candidate.MaterialID != "" {
			snapshot.Issues = append(snapshot.Issues, domain.CatalogIssue{MaterialID: candidate.MaterialID, Code: domain.IssueDuplicateMaterialID, Path: candidate.RelativePath})
		}
		if candidate.ReadBinding.Valid() {
			if _, exists := byBinding[candidate.ReadBinding]; exists {
				snapshot.Issues = append(snapshot.Issues, domain.CatalogIssue{MaterialID: candidate.MaterialID, Code: domain.IssueDuplicateReadBinding, Path: candidate.RelativePath})
			} else {
				byBinding[candidate.ReadBinding] = struct{}{}
			}
		}
		if _, exists := byPath[candidate.RelativePath]; exists && candidate.RelativePath != "" {
			snapshot.Issues = append(snapshot.Issues, domain.CatalogIssue{MaterialID: candidate.MaterialID, Code: domain.IssueDuplicatePath, Path: candidate.RelativePath})
		}
		folded := strings.ToLower(strings.ReplaceAll(candidate.RelativePath, "\\", "/"))
		if previous, exists := byFoldedPath[folded]; exists && previous != candidate.RelativePath && candidate.RelativePath != "" {
			snapshot.Issues = append(snapshot.Issues, domain.CatalogIssue{MaterialID: candidate.MaterialID, Code: domain.IssueCaseInsensitivePath, Path: candidate.RelativePath})
		}
		if len(snapshot.Issues) == issueCount {
			snapshot.Files = append(snapshot.Files, file)
		}
		if candidate.MaterialID != "" {
			byMaterial[candidate.MaterialID] = struct{}{}
		}
		if candidate.RelativePath != "" {
			byPath[candidate.RelativePath] = struct{}{}
			if _, exists := byFoldedPath[folded]; !exists {
				byFoldedPath[folded] = candidate.RelativePath
			}
		}
	}
	if len(snapshot.Issues) > 0 {
		// A caller must not accidentally use a partially valid listing as authorization.
		snapshot.Files = nil
	}
	return snapshot
}

// Store atomically publishes a complete, validated snapshot. Readers always see either the old
// generation or the new generation, never an in-progress page merge.
type Store struct {
	mu      sync.RWMutex
	current domain.CatalogSnapshot
}

func NewStore() *Store { return &Store{} }

func (s *Store) Current() domain.CatalogSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return clone(s.current)
}

// Authorize verifies that the exact file identity remains present in the currently published
// generation. Cached bytes are never an authorization source.
func (s *Store) Authorize(file domain.AuthorizedFile) error {
	if err := file.Validate(); err != nil {
		return domain.ErrCatalogAuthorization
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current.SubjectID != file.SubjectID || s.current.Generation != file.CatalogGeneration || !s.current.IsReady() {
		return domain.ErrCatalogAuthorization
	}
	for _, current := range s.current.Files {
		if sameIdentity(current, file) {
			return nil
		}
	}
	return domain.ErrCatalogAuthorization
}

func sameIdentity(current, requested domain.AuthorizedFile) bool {
	return current.SubjectID == requested.SubjectID &&
		current.CatalogGeneration == requested.CatalogGeneration &&
		current.MaterialID == requested.MaterialID &&
		current.VersionID == requested.VersionID &&
		current.RelativePath == requested.RelativePath &&
		current.SizeBytes == requested.SizeBytes &&
		current.ContentDigest == requested.ContentDigest &&
		current.ReadBinding == requested.ReadBinding
}

func (s *Store) Publish(snapshot domain.CatalogSnapshot) bool {
	if !validSnapshot(snapshot) {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if snapshot.SubjectID != s.current.SubjectID && s.current.Generation != 0 {
		return false
	}
	if snapshot.Generation <= s.current.Generation {
		return false
	}
	s.current = clone(snapshot)
	return true
}

func (s *Store) ReplaceAccount(snapshot domain.CatalogSnapshot) bool {
	if !validSnapshot(snapshot) {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current = clone(snapshot)
	return true
}

func validSnapshot(snapshot domain.CatalogSnapshot) bool {
	if !snapshot.IsReady() || snapshot.Generation == 0 {
		return false
	}
	seenMaterials := make(map[string]struct{}, len(snapshot.Files))
	seenPaths := make(map[string]struct{}, len(snapshot.Files))
	seenFoldedPaths := make(map[string]string, len(snapshot.Files))
	seenBindings := make(map[domain.OpaqueReadBinding]struct{}, len(snapshot.Files))
	for _, file := range snapshot.Files {
		if file.SubjectID != snapshot.SubjectID || file.CatalogGeneration != snapshot.Generation || file.Validate() != nil {
			return false
		}
		folded := strings.ToLower(strings.ReplaceAll(file.RelativePath, "\\", "/"))
		if _, ok := seenMaterials[file.MaterialID]; ok {
			return false
		}
		if _, ok := seenPaths[file.RelativePath]; ok {
			return false
		}
		if previous, ok := seenFoldedPaths[folded]; ok && previous != file.RelativePath {
			return false
		}
		if _, ok := seenBindings[file.ReadBinding]; ok {
			return false
		}
		seenMaterials[file.MaterialID] = struct{}{}
		seenPaths[file.RelativePath] = struct{}{}
		seenFoldedPaths[folded] = file.RelativePath
		seenBindings[file.ReadBinding] = struct{}{}
	}
	return true
}

func clone(snapshot domain.CatalogSnapshot) domain.CatalogSnapshot {
	snapshot.Files = append([]domain.AuthorizedFile(nil), snapshot.Files...)
	snapshot.Issues = append([]domain.CatalogIssue(nil), snapshot.Issues...)
	return snapshot
}
