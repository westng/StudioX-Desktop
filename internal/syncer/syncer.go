// Package syncer turns a complete Cloud material listing into the local
// authorization catalog used by the media reader.
package syncer

import (
	"context"
	"errors"
	"math"
	"strings"
	"sync"

	"github.com/westng/StudioX-Desktop/internal/catalog"
	"github.com/westng/StudioX-Desktop/internal/cloud"
	"github.com/westng/StudioX-Desktop/internal/domain"
)

var (
	ErrInvalidDependencies = errors.New("catalog sync dependencies are incomplete")
	ErrInvalidSession      = errors.New("cloud session has no account identity")
	ErrSessionChanged      = errors.New("cloud account changed during catalog sync")
	ErrInvalidCatalog      = errors.New("cloud listing cannot be published as an authorized catalog")
	ErrGenerationExhausted = errors.New("catalog generation is exhausted")
)

// Cloud is the authenticated subset required to build a complete catalog.
type Cloud interface {
	CurrentUser(context.Context) (cloud.Session, error)
	ListAllMaterials(context.Context, cloud.ListQuery) ([]cloud.Material, error)
}

// Synchronizer publishes a new authorization generation only after the
// current account and every page of its unfiltered material listing have been
// validated. Any failed refresh clears the prior catalog so stale files cannot
// continue to authorize reads.
type Synchronizer struct {
	mu    sync.Mutex
	cloud Cloud
	store *catalog.Store
}

func New(client Cloud, store *catalog.Store) (*Synchronizer, error) {
	if client == nil || store == nil {
		return nil, ErrInvalidDependencies
	}
	return &Synchronizer{cloud: client, store: store}, nil
}

// Sync replaces the current catalog using the complete, unfiltered Cloud
// listing. A failed refresh atomically publishes an empty catalog, revoking
// previously authorized files.
func (s *Synchronizer) Sync(ctx context.Context) (domain.CatalogSnapshot, error) {
	return s.SyncForMount(ctx, nil)
}

// SyncForMount may keep a generation used by an editor only when a fresh,
// complete listing proves every identity and binding is unchanged.
func (s *Synchronizer) SyncForMount(ctx context.Context, retain func(generation uint64) bool) (domain.CatalogSnapshot, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	firstSession, err := s.cloud.CurrentUser(ctx)
	if err != nil {
		s.invalidate()
		return domain.CatalogSnapshot{}, err
	}
	subjectID := strings.TrimSpace(firstSession.SubjectID)
	if subjectID == "" {
		s.invalidate()
		return domain.CatalogSnapshot{}, ErrInvalidSession
	}

	// Filters would make this a partial listing and therefore cannot be used as
	// the complete source of filesystem authorization.
	materials, err := s.cloud.ListAllMaterials(ctx, cloud.ListQuery{})
	if err != nil {
		s.invalidate()
		return domain.CatalogSnapshot{}, err
	}

	lastSession, err := s.cloud.CurrentUser(ctx)
	if err != nil {
		s.invalidate()
		return domain.CatalogSnapshot{}, err
	}
	if strings.TrimSpace(lastSession.SubjectID) != subjectID {
		s.invalidate()
		return domain.CatalogSnapshot{}, ErrSessionChanged
	}

	current := s.store.Current()
	if current.Generation == math.MaxUint64 {
		s.invalidate()
		return domain.CatalogSnapshot{}, ErrGenerationExhausted
	}
	generation := current.Generation + 1
	candidates := make([]catalog.Candidate, 0, len(materials))
	for _, material := range materials {
		binding, bindingErr := readBindingFor(material)
		if bindingErr != nil {
			binding = domain.OpaqueReadBinding{}
		}
		candidates = append(candidates, catalog.Candidate{
			SubjectID:          subjectID,
			MaterialID:         material.ID,
			VersionID:          material.VersionID,
			RelativePath:       material.RelativePath,
			SizeBytes:          material.SizeBytes,
			HasSizeBytes:       material.HasSizeBytes,
			ContentDigest:      material.ContentDigest,
			ReadBinding:        binding,
			ReadBindingPresent: material.HasReadBinding || material.ReadBinding != "",
		})
	}

	snapshot := catalog.Build(subjectID, generation, candidates)
	if !snapshot.IsReady() {
		s.invalidate()
		return domain.CatalogSnapshot{}, ErrInvalidCatalog
	}

	if retain != nil && sameFiles(current, snapshot) && retain(current.Generation) {
		return current, nil
	}
	var published bool
	if current.SubjectID == subjectID && current.Generation != 0 {
		published = s.store.Publish(snapshot)
	} else {
		published = s.store.ReplaceAccount(snapshot)
	}
	if !published {
		// Another owner may have updated the store while Cloud was listing. The
		// failed refresh still fails closed by revoking its current authorization.
		s.invalidate()
		return domain.CatalogSnapshot{}, ErrInvalidCatalog
	}
	return snapshot, nil
}

func sameFiles(current, next domain.CatalogSnapshot) bool {
	if current.SubjectID != next.SubjectID || len(current.Files) != len(next.Files) {
		return false
	}
	byID := make(map[string]domain.AuthorizedFile, len(current.Files))
	for _, file := range current.Files {
		byID[file.MaterialID] = file
	}
	for _, file := range next.Files {
		file.CatalogGeneration = current.Generation
		if byID[file.MaterialID] != file {
			return false
		}
	}
	return true
}

// Revoke atomically replaces the current authorization catalog with an empty
// generation. It is used on explicit sign-out and session teardown.
func (s *Synchronizer) Revoke() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.invalidate()
}

func readBindingFor(material cloud.Material) (domain.OpaqueReadBinding, error) {
	if material.HasReadBinding || material.ReadBinding != "" {
		return domain.ParseOpaqueReadBinding(material.ReadBinding)
	}
	if material.SizeBytes < 0 {
		return domain.OpaqueReadBinding{}, domain.ErrInvalidIdentity
	}
	return domain.NewAuthorizedListEntryReadBinding(
		material.ID,
		material.VersionID,
		material.SizeBytes,
		material.ContentDigest,
	)
}

func (s *Synchronizer) invalidate() {
	current := s.store.Current()
	if current.SubjectID == "" {
		return
	}
	generation := current.Generation
	if generation < math.MaxUint64 {
		generation++
	}
	// An empty, ready snapshot is a valid deny-all catalog. ReplaceAccount is
	// intentional here because revocation must also work if the current
	// generation is exhausted or a previous publisher raced this refresh.
	s.store.ReplaceAccount(domain.CatalogSnapshot{SubjectID: current.SubjectID, Generation: generation})
}
