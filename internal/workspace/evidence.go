package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/had-nu/axora/internal/domain"
)

const maxEvidenceBytes int64 = 256 << 20

type EvidenceRecord struct {
	OwnerType       string                    `json:"owner_type"`
	OwnerID         string                    `json:"owner_id"`
	EvidenceID      string                    `json:"evidence_id"`
	Ref             string                    `json:"reference"`
	LocalPath       string                    `json:"local_path,omitempty"`
	ExpectedSHA256  string                    `json:"expected_sha256,omitempty"`
	ObservedSHA256  string                    `json:"observed_sha256,omitempty"`
	Size            int64                     `json:"size_bytes,omitempty"`
	IntegrityStatus string                    `json:"integrity_status"`
	Limitation      string                    `json:"limitation,omitempty"`
	Verification    domain.VerificationStatus `json:"verification_status"`
	CollectedAt     string                    `json:"collected_at,omitempty"`
	VerifiedBy      string                    `json:"verified_by,omitempty"`
	VerifiedAt      string                    `json:"verified_at,omitempty"`
}

func ResolveProfile(ws domain.Workspace, id string) (*domain.AssessmentProfile, error) {
	if id == "" || id == "all" {
		return nil, nil
	}
	for _, p := range ws.Config.Profiles {
		if p.ID == id {
			copy := p
			copy.ControlIDs = append([]string(nil), p.ControlIDs...)
			sort.Strings(copy.ControlIDs)
			return &copy, nil
		}
	}
	return nil, fmt.Errorf("unknown assessment profile %q", id)
}

// CheckEvidence hashes only deliberately declared local files. References without
// local_path are never opened; the assessor's verification claims remain separate.
func CheckEvidence(root string, ws domain.Workspace, profile *domain.AssessmentProfile) (domain.Workspace, []EvidenceRecord) {
	selected := map[string]bool{}
	if profile != nil {
		for _, id := range profile.ControlIDs {
			selected[id] = true
		}
	}
	owners := map[string]bool{}
	if profile != nil {
		for _, m := range ws.Mappings {
			if selected[m.AnnexAID] && m.Status == domain.MappingConfirmed {
				owners[m.ControlID] = true
			}
		}
		for _, b := range ws.Bundles {
			if selected[b.AnnexAID] && b.LifecycleStatus == domain.LifecycleActive {
				for _, m := range b.Members {
					owners[m.ControlID] = true
				}
			}
		}
	}
	var records []EvidenceRecord
	check := func(kind, id string, ev *domain.Evidence) {
		r := EvidenceRecord{OwnerType: kind, OwnerID: id, EvidenceID: ev.ID, Ref: ev.Ref, LocalPath: ev.LocalPath, ExpectedSHA256: ev.ExpectedSHA256, Verification: ev.VerificationStatus, CollectedAt: ev.CollectedAt, VerifiedBy: ev.VerifiedBy, VerifiedAt: ev.VerifiedAt, IntegrityStatus: "reference_only", Limitation: "referenced artefact not opened or hashed"}
		if ev.LocalPath != "" {
			digest, size, err := hashLocal(root, ev.LocalPath)
			r.ObservedSHA256 = digest
			r.Size = size
			if err != nil {
				r.IntegrityStatus = "unavailable"
				r.Limitation = err.Error()
			} else if ev.ExpectedSHA256 == "" {
				r.IntegrityStatus = "observed_unpinned"
				r.Limitation = "observed digest is not pinned to the reviewed evidence"
			} else if strings.EqualFold(strings.TrimPrefix(ev.ExpectedSHA256, "sha256:"), strings.TrimPrefix(digest, "sha256:")) {
				r.IntegrityStatus = "matched"
				r.Limitation = ""
			} else {
				r.IntegrityStatus = "mismatch"
				r.Limitation = "current bytes differ from declared SHA-256"
			}
		}
		ev.IntegrityStatus = r.IntegrityStatus
		ev.ObservedSHA256 = r.ObservedSHA256
		ev.IntegrityReason = r.Limitation
		records = append(records, r)
	}
	ws.Controls = append([]domain.ExistingControl(nil), ws.Controls...)
	for i := range ws.Controls {
		c := &ws.Controls[i]
		if profile != nil && !owners[c.ID] {
			continue
		}
		c.Evidences = append([]domain.Evidence(nil), c.Evidences...)
		for j := range c.Evidences {
			check("control", c.ID, &c.Evidences[j])
		}
	}
	ws.DirectAssessments = append([]domain.DirectAssessment(nil), ws.DirectAssessments...)
	for i := range ws.DirectAssessments {
		d := &ws.DirectAssessments[i]
		if profile != nil && !selected[d.AnnexAID] {
			continue
		}
		d.SupportingEvidenceRefs = append([]domain.Evidence(nil), d.SupportingEvidenceRefs...)
		for j := range d.SupportingEvidenceRefs {
			check("direct_assessment", d.ID, &d.SupportingEvidenceRefs[j])
		}
	}
	riskIDs := map[string]bool{}
	for _, r := range ws.Risks {
		if profile == nil {
			riskIDs[r.ID] = true
		} else {
			for _, id := range r.AnnexAIDs {
				if selected[id] {
					riskIDs[r.ID] = true
				}
			}
		}
	}
	ws.Treatments = append([]domain.TreatmentDecision(nil), ws.Treatments...)
	for i := range ws.Treatments {
		t := &ws.Treatments[i]
		if !riskIDs[t.RiskID] {
			continue
		}
		t.EffectivenessEvidence = append([]domain.Evidence(nil), t.EffectivenessEvidence...)
		for j := range t.EffectivenessEvidence {
			check("treatment", t.ID, &t.EffectivenessEvidence[j])
		}
	}
	sort.Slice(records, func(i, j int) bool {
		a, b := records[i], records[j]
		if a.OwnerType != b.OwnerType {
			return a.OwnerType < b.OwnerType
		}
		if a.OwnerID != b.OwnerID {
			return a.OwnerID < b.OwnerID
		}
		return a.EvidenceID < b.EvidenceID
	})
	return ws, records
}

func hashLocal(root, relative string) (string, int64, error) {
	if !filepath.IsLocal(relative) || filepath.Clean(relative) == "." {
		return "", 0, fmt.Errorf("local_path must be a relative file inside the workspace")
	}
	path := root
	for _, part := range strings.Split(filepath.Clean(relative), string(filepath.Separator)) {
		if part == ".git" || part == ".axora" {
			return "", 0, fmt.Errorf("internal metadata paths are not evidence")
		}
		path = filepath.Join(path, part)
		info, err := os.Lstat(path)
		if err != nil {
			return "", 0, fmt.Errorf("evidence unavailable: %w", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", 0, fmt.Errorf("symlink evidence paths are not permitted")
		}
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxEvidenceBytes {
		return "", 0, fmt.Errorf("expected a regular evidence file of at most 256 MiB")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	before, err := f.Stat()
	if err != nil || !before.Mode().IsRegular() || before.Size() > maxEvidenceBytes {
		return "", 0, fmt.Errorf("expected a regular evidence file of at most 256 MiB")
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, maxEvidenceBytes+1))
	if err != nil {
		return "", 0, err
	}
	after, err := f.Stat()
	if err != nil || n != before.Size() || n > maxEvidenceBytes || after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		return "", 0, fmt.Errorf("evidence changed while being read")
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), n, nil
}
