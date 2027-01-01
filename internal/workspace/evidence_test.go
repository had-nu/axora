package workspace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/had-nu/axora/internal/domain"
)

func TestLocalEvidenceIntegrity(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "record.txt")
	if err := os.WriteFile(p, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	expected := "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	ws := domain.Workspace{Controls: []domain.ExistingControl{{ID: "C", Evidences: []domain.Evidence{{ID: "E", Ref: "record.txt", LocalPath: "record.txt", ExpectedSHA256: expected}}}}}
	checked, records := CheckEvidence(dir, ws, nil)
	if records[0].IntegrityStatus != "matched" || checked.Controls[0].Evidences[0].ObservedSHA256 != "sha256:"+expected || ws.Controls[0].Evidences[0].ObservedSHA256 != "" {
		t.Fatal("incorrect hash or mutation of original")
	}
	if err := os.WriteFile(p, []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	_, records = CheckEvidence(dir, ws, nil)
	if records[0].IntegrityStatus != "mismatch" {
		t.Fatal(records)
	}
	ws.Controls[0].Evidences[0].ExpectedSHA256 = ""
	_, records = CheckEvidence(dir, ws, nil)
	if records[0].IntegrityStatus != "observed_unpinned" {
		t.Fatal(records)
	}
	ws.Controls[0].Evidences[0].LocalPath = "../outside"
	_, records = CheckEvidence(dir, ws, nil)
	if records[0].IntegrityStatus != "unavailable" {
		t.Fatal("traversal accepted")
	}
	if err := os.Symlink(p, filepath.Join(dir, "link")); err != nil {
		t.Skip(err)
	}
	ws.Controls[0].Evidences[0].LocalPath = "link"
	_, records = CheckEvidence(dir, ws, nil)
	if records[0].IntegrityStatus != "unavailable" {
		t.Fatal("symlink accepted")
	}
	_, records = CheckEvidence(dir, ws, &domain.AssessmentProfile{ControlIDs: []string{"A.5.1"}})
	if len(records) != 0 {
		t.Fatal("out-of-profile evidence opened")
	}
}
