package catalog

import (
	"testing"

	"github.com/westng/StudioX-Desktop/internal/domain"
)

func validCandidate() Candidate {
	binding, _ := domain.NewAuthorizedListEntryReadBinding("m-1", "v-1", 10, "sha256:abc")
	return Candidate{SubjectID: "user-1", MaterialID: "m-1", VersionID: "v-1", RelativePath: "folder/clip.mp4", SizeBytes: 10, HasSizeBytes: true, ContentDigest: "sha256:abc", ReadBinding: binding}
}

func TestBuildRejectsIncompleteListingAtomically(t *testing.T) {
	bad := validCandidate()
	bad.RelativePath = "../escape.mp4"
	snapshot := Build("user-1", 1, []Candidate{validCandidate(), bad})
	if snapshot.IsReady() || len(snapshot.Files) != 0 || len(snapshot.Issues) == 0 {
		t.Fatalf("snapshot = %#v, expected no publishable files and an issue", snapshot)
	}
}

func TestStorePublishesOnlyNewGeneration(t *testing.T) {
	store := NewStore()
	first := Build("user-1", 1, []Candidate{validCandidate()})
	if !store.Publish(first) {
		t.Fatal("first generation was not published")
	}
	if store.Publish(first) {
		t.Fatal("same generation was published twice")
	}
	secondCandidate := validCandidate()
	secondCandidate.VersionID = "v-2"
	second := Build("user-1", 2, []Candidate{secondCandidate})
	if !store.Publish(second) || store.Current().Files[0].VersionID != "v-2" {
		t.Fatal("new generation was not atomically published")
	}
	otherAccount := Build("user-2", 3, []Candidate{validCandidate()})
	if store.Publish(otherAccount) {
		t.Fatal("account switch must use ReplaceAccount")
	}
}

func TestBuildDetectsCaseInsensitiveConflict(t *testing.T) {
	first := validCandidate()
	second := validCandidate()
	second.MaterialID = "m-2"
	second.RelativePath = "FOLDER/CLIP.MP4"
	second.ReadBinding, _ = domain.NewAuthorizedListEntryReadBinding("m-2", "v-1", 10, "sha256:abc")
	snapshot := Build("user-1", 1, []Candidate{first, second})
	found := false
	for _, issue := range snapshot.Issues {
		if issue.Code == domain.IssueCaseInsensitivePath {
			found = true
		}
	}
	if !found {
		t.Fatalf("issues = %#v", snapshot.Issues)
	}
}

func TestBuildRejectsDuplicateReadBindings(t *testing.T) {
	first := validCandidate()
	second := validCandidate()
	second.MaterialID = "m-2"
	second.RelativePath = "folder/second.mp4"
	second.ReadBindingPresent = true
	snapshot := Build("user-1", 1, []Candidate{first, second})
	found := false
	for _, issue := range snapshot.Issues {
		if issue.Code == domain.IssueDuplicateReadBinding {
			found = true
			break
		}
	}
	if !found || len(snapshot.Files) != 0 {
		t.Fatalf("duplicate binding was not rejected: %#v", snapshot)
	}
}

func TestStoreAuthorizeRequiresBindingIdentity(t *testing.T) {
	store := NewStore()
	snapshot := Build("user-1", 1, []Candidate{validCandidate()})
	if !store.Publish(snapshot) {
		t.Fatal("snapshot was not published")
	}
	file := snapshot.Files[0]
	file.ReadBinding, _ = domain.ParseOpaqueReadBinding("different-binding")
	if err := store.Authorize(file); err != domain.ErrCatalogAuthorization {
		t.Fatalf("binding mismatch authorization error = %v", err)
	}
}

func TestBuildDoesNotFallbackWhenBindingWasPresentButInvalid(t *testing.T) {
	candidate := validCandidate()
	invalidBinding, err := domain.ParseOpaqueReadBinding("bad\nvalue")
	if err == nil {
		t.Fatal("test binding unexpectedly validated")
	}
	candidate.ReadBinding = invalidBinding
	candidate.ReadBindingPresent = true
	snapshot := Build("user-1", 1, []Candidate{candidate})
	if snapshot.IsReady() || len(snapshot.Files) != 0 {
		t.Fatalf("invalid explicit binding was replaced by fallback: %#v", snapshot)
	}
}

func TestBuildRejectsMissingSizeInsteadOfHashingDefaultZero(t *testing.T) {
	candidate := validCandidate()
	candidate.SizeBytes = 0
	candidate.HasSizeBytes = false
	candidate.ReadBinding = domain.OpaqueReadBinding{}
	snapshot := Build("user-1", 1, []Candidate{candidate})
	if snapshot.IsReady() || len(snapshot.Files) != 0 {
		t.Fatalf("missing size was treated as an authorized zero-byte file: %#v", snapshot)
	}
}
