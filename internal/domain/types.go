package domain

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
	"time"
)

var (
	ErrInvalidIdentity      = errors.New("invalid media identity")
	ErrCatalogAuthorization = errors.New("file is not in the current authorized catalog generation")
	ErrLeaseMismatch        = errors.New("media lease does not match authorized file")
	ErrLeaseExpired         = errors.New("media lease has expired")
	ErrReadRevoked          = errors.New("media reads are revoked")
	ErrInvalidRange         = errors.New("invalid media range")
	ErrSourceUnavailable    = errors.New("media source unavailable")
	ErrSourceProtocol       = errors.New("media source protocol violation")
	ErrSourceLengthMismatch = errors.New("media source length mismatch")
	ErrVersionConflict      = errors.New("media source version conflict")
)

type AuthorizedFile struct {
	SubjectID         string
	CatalogGeneration uint64
	MaterialID        string
	VersionID         string
	RelativePath      string
	SizeBytes         int64
	ContentDigest     string
	ReadBinding       OpaqueReadBinding
}

func (f AuthorizedFile) Validate() error {
	if strings.TrimSpace(f.SubjectID) == "" || f.CatalogGeneration == 0 || strings.TrimSpace(f.MaterialID) == "" || strings.TrimSpace(f.VersionID) == "" || strings.TrimSpace(f.ContentDigest) == "" || f.SizeBytes < 0 || !f.ReadBinding.Valid() {
		return ErrInvalidIdentity
	}
	if err := ValidateRelativePath(f.RelativePath); err != nil {
		return err
	}
	return nil
}

func ValidateRelativePath(p string) error {
	if p == "" || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "\\") || path.IsAbs(p) || strings.ContainsRune(p, '\x00') {
		return fmt.Errorf("invalid relative path %q", p)
	}
	// A drive-qualified path is absolute on Windows even when this code runs on macOS.
	if len(p) >= 2 && p[1] == ':' {
		return fmt.Errorf("invalid drive-qualified path %q", p)
	}
	normalized := strings.ReplaceAll(p, "\\", "/")
	for _, segment := range strings.Split(normalized, "/") {
		if segment == "" || segment == "." || segment == ".." || strings.HasSuffix(segment, " ") || strings.HasSuffix(segment, ".") {
			return fmt.Errorf("invalid path segment %q", segment)
		}
	}
	clean := path.Clean(normalized)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return fmt.Errorf("path traversal is not allowed: %q", p)
	}
	return nil
}

type CatalogIssueCode string

const (
	IssueMissingMaterialID    CatalogIssueCode = "missing_material_id"
	IssueMissingVersionID     CatalogIssueCode = "missing_version_id"
	IssueInvalidSize          CatalogIssueCode = "invalid_size"
	IssueMissingContentDigest CatalogIssueCode = "missing_content_digest"
	IssueEmptyPath            CatalogIssueCode = "empty_path"
	IssueAbsolutePath         CatalogIssueCode = "absolute_path"
	IssuePathTraversal        CatalogIssueCode = "path_traversal"
	IssueInvalidPath          CatalogIssueCode = "invalid_path"
	IssueDuplicateMaterialID  CatalogIssueCode = "duplicate_material_id"
	IssueDuplicatePath        CatalogIssueCode = "duplicate_path"
	IssueCaseInsensitivePath  CatalogIssueCode = "case_insensitive_path_conflict"
	IssueMissingReadBinding   CatalogIssueCode = "missing_read_binding"
	IssueDuplicateReadBinding CatalogIssueCode = "duplicate_read_binding"
)

type CatalogIssue struct {
	MaterialID string
	Code       CatalogIssueCode
	Path       string
}

type CatalogSnapshot struct {
	SubjectID  string
	Generation uint64
	Files      []AuthorizedFile
	Issues     []CatalogIssue
}

type CatalogAuthorizer interface {
	Authorize(AuthorizedFile) error
}

func (s CatalogSnapshot) IsReady() bool { return s.SubjectID != "" && len(s.Issues) == 0 }

func (s CatalogSnapshot) ByPath(p string) (AuthorizedFile, bool) {
	for _, f := range s.Files {
		if f.RelativePath == p {
			return f, true
		}
	}
	return AuthorizedFile{}, false
}

// ReadLease is the short-lived data-plane authorization returned for one file.
type ReadLease struct {
	SubjectID         string
	CatalogGeneration uint64
	MaterialID        string
	VersionID         string
	SizeBytes         int64
	ContentDigest     string
	ReadBinding       OpaqueReadBinding
	ReadURL           *url.URL
	ExpiresAt         time.Time
}

func (l ReadLease) ValidateFor(f AuthorizedFile, now time.Time) error {
	if f.SubjectID != l.SubjectID || f.CatalogGeneration != l.CatalogGeneration || f.MaterialID != l.MaterialID || f.VersionID != l.VersionID || f.SizeBytes != l.SizeBytes || f.ContentDigest != l.ContentDigest || f.ReadBinding != l.ReadBinding {
		return ErrLeaseMismatch
	}
	if l.ReadURL == nil || l.ReadURL.Scheme != "https" || l.ReadURL.Host == "" {
		return ErrSourceProtocol
	}
	if !l.ExpiresAt.After(now) {
		return ErrLeaseExpired
	}
	return nil
}

type MediaSourceMetadata struct {
	SizeBytes       int64
	SupportsRanges  bool
	ETag            string
	LastModifiedUTC time.Time
}

func (m MediaSourceMetadata) ValidateFor(f AuthorizedFile) error {
	if m.SizeBytes != f.SizeBytes || !m.SupportsRanges {
		return ErrSourceProtocol
	}
	if m.ETag == "" && m.LastModifiedUTC.IsZero() {
		return ErrSourceProtocol
	}
	return nil
}
