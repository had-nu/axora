package report

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/had-nu/axora/internal/catalog"
	"github.com/had-nu/axora/internal/domain"
	"github.com/had-nu/axora/internal/validate"
)

func soaRun(t *testing.T, ws domain.Workspace) Run {
	t.Helper()
	cat, err := catalog.LoadAnnexA()
	if err != nil {
		t.Fatal(err)
	}
	asOf, _ := time.Parse(domain.DateLayout, "2027-01-01")
	return New(ws, cat, "sha256:example", "assessor", asOf, validate.Report{}, false)
}

func TestSoAProjection(t *testing.T) {
	ws := domain.Workspace{SoA: []domain.SoAEntry{
		{AnnexAID: "A.5.1", Applicability: domain.ApplicabilityExcluded, Justification: "not necessary in fictional scope", ApprovedBy: "owner", ReviewedAt: "2026-12-01"},
		{AnnexAID: "A.5.2", Applicability: domain.ApplicabilityExcluded, Justification: "not necessary in fictional scope", ApprovedBy: "owner", ReviewedAt: "2026-12-01", VerifiedBy: "reviewer", VerifiedAt: "2026-12-02"},
		{AnnexAID: "A.5.3", Applicability: domain.ApplicabilityExcluded, Justification: "", ApprovedBy: "owner", ReviewedAt: "2026-12-01"},
		{AnnexAID: "A.5.4", Applicability: domain.ApplicabilityExcluded, Justification: "not necessary in fictional scope", ApprovedBy: "owner", ReviewedAt: "2026-12-01", VerifiedBy: " Owner ", VerifiedAt: "2026-12-02"},
		{AnnexAID: "A.5.5", Applicability: domain.ApplicabilityApplicable, Justification: "within scope", ApprovedBy: "owner", ReviewedAt: "2026-12-01"},
	}}
	ws.Config.EvidencePolicy.DefaultMaxAgeDays = 90
	ws.DirectAssessments = []domain.DirectAssessment{{ID: "D", AnnexAID: "A.5.5", Conclusion: domain.DirectGap, Observation: "reviewer observed no process", AssessedBy: "reviewer", AssessedAt: "2026-12-02", LifecycleStatus: domain.LifecycleActive}}
	r := soaRun(t, ws)
	oldHash := r.RunHash
	s, err := BuildSoA(r)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != SoAStatusIncomplete || !s.Draft || s.Summary.Total != 93 || s.Summary.Excluded != 3 || s.Summary.ExclusionsUnverified != 2 || s.Summary.Applicable != 2 || s.Summary.Unassessed != 88 || s.Summary.ImplementationUnknown != 1 || s.Summary.Gap != 1 {
		t.Fatalf("incorrect summary %+v", s.Summary)
	}
	if s.Rows[0].ApplicabilityConfidence != domain.ApplicabilityConfApprovedUnverif || s.Rows[1].ApplicabilityConfidence != domain.ApplicabilityConfDecisionVerified {
		t.Fatal("approval and verification conflated")
	}
	if s.Rows[2].DeclaredApplicability != domain.ApplicabilityExcluded || s.Rows[2].EffectiveApplicability != domain.ApplicabilityApplicable || len(s.Rows[2].OpenItems) == 0 {
		t.Fatal("invalid exclusion silently accepted")
	}
	if s.Rows[4].ImplementationStatus != domain.StatusGap || s.Rows[4].EffectiveApplicability != domain.ApplicabilityApplicable {
		t.Fatal("gap changed applicability")
	}
	again, err := BuildSoA(r)
	if err != nil || !reflect.DeepEqual(s, again) || r.RunHash != oldHash || !r.Verify() {
		t.Fatal("projection not deterministic or source altered")
	}
	for _, format := range []string{"markdown", "json", "csv"} {
		var b bytes.Buffer
		if err := RenderSoA(&b, s, format); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), r.RunHash) || !strings.Contains(b.String(), r.ScopeLimit) {
			t.Fatal("missing source identity or scope")
		}
		if format == "csv" {
			rows, err := csv.NewReader(strings.NewReader(b.String())).ReadAll()
			if err != nil || len(rows) != 94 {
				t.Fatalf("CSV rows: %d %v", len(rows), err)
			}
		}
		if format == "json" {
			var decoded SoA
			if err := json.Unmarshal(b.Bytes(), &decoded); err != nil || decoded.Summary.Total != 93 {
				t.Fatal("JSON round trip")
			}
		}
	}
	r.Findings[0].Reason = "altered"
	if _, err := BuildSoA(r); err == nil {
		t.Fatal("tampered source accepted")
	}
}

func TestSoADocumentationCompletenessIsNotCoverage(t *testing.T) {
	cat, err := catalog.LoadAnnexA()
	if err != nil {
		t.Fatal(err)
	}
	ws := domain.Workspace{}
	for _, c := range cat.Controls {
		ws.SoA = append(ws.SoA, domain.SoAEntry{AnnexAID: c.ID, Applicability: domain.ApplicabilityExcluded, Justification: "synthetic test exclusion", ApprovedBy: "owner", ReviewedAt: "2026-12-01"})
	}
	ws.SoA[0].Applicability = domain.ApplicabilityApplicable
	ws.DirectAssessments = []domain.DirectAssessment{{ID: "D", AnnexAID: cat.Controls[0].ID, Conclusion: domain.DirectGap, Observation: "synthetic gap", AssessedBy: "reviewer", AssessedAt: "2026-12-02", LifecycleStatus: domain.LifecycleActive}}
	s, err := BuildSoA(soaRun(t, ws))
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != SoAStatusReady || s.Summary.Gap != 1 || s.Summary.Covered != 0 || s.Summary.ExclusionsUnverified != 92 || !s.Draft {
		t.Fatalf("incorrect completeness: %+v", s.Summary)
	}
	ws.SoA[0].Justification = ""
	s, err = BuildSoA(soaRun(t, ws))
	if err != nil || s.Status != SoAStatusIncomplete {
		t.Fatal("missing justification not detected")
	}
	ws.SoA[0].Justification = "included"
	ws.DirectAssessments = nil
	s, err = BuildSoA(soaRun(t, ws))
	if err != nil || s.Status != SoAStatusIncomplete || s.Summary.ImplementationUnknown != 1 {
		t.Fatal("unknown implementation not detected")
	}
}
