package assess

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/had-nu/axora/internal/catalog"
	"github.com/had-nu/axora/internal/domain"
)

func base() domain.Workspace {
	return domain.Workspace{
		Config:   domain.WorkspaceConfig{EvidencePolicy: domain.EvidencePolicy{DefaultMaxAgeDays: 90}},
		SoA:      []domain.SoAEntry{{AnnexAID: "A.5.1", Applicability: domain.ApplicabilityApplicable}},
		Controls: []domain.ExistingControl{{ID: "C1", Name: "Policy review", Owner: "owner", LifecycleStatus: domain.LifecycleActive, Implemented: domain.ImplementedState{Exists: true, Effectiveness: domain.EffectivenessHigh}, Evidences: []domain.Evidence{{ID: "E1", Type: "record", Ref: "records/policy.txt", CollectedAt: "2026-12-01", VerificationStatus: domain.VerificationVerified, VerifiedBy: "reviewer", VerifiedAt: "2026-12-02"}}}},
		Mappings: []domain.ControlMapping{{MappingID: "M1", ControlID: "C1", AnnexAID: "A.5.1", Status: domain.MappingConfirmed, Source: domain.MappingSourceManual, ReviewedBy: "reviewer", ReviewedAt: "2026-12-02", Rationale: "review checked policy", Criteria: []domain.MappingCriterion{{ID: "CR1", Description: "Documented review approved", EvaluationState: domain.CriterionMet, EvidenceIDs: []string{"E1"}}}}},
	}
}
func TestDecisionMatrix(t *testing.T) {
	cat, err := catalog.LoadAnnexA()
	if err != nil {
		t.Fatal(err)
	}
	date, _ := time.Parse(domain.DateLayout, "2027-01-01")
	cases := []struct {
		name       string
		change     func(*domain.Workspace)
		status     domain.ImplementationStatus
		confidence domain.AssessmentConfidence
	}{
		{"verified criteria", func(w *domain.Workspace) {}, domain.StatusCovered, domain.ConfidenceVerified},
		{"suggested mapping", func(w *domain.Workspace) { w.Mappings[0].Status = domain.MappingSuggested }, domain.StatusUnassessed, domain.ConfidenceInsufficient},
		{"missing reviewer", func(w *domain.Workspace) { w.Mappings[0].ReviewedBy = "" }, domain.StatusUnassessed, domain.ConfidenceInsufficient},
		{"no criteria", func(w *domain.Workspace) { w.Mappings[0].Criteria = nil }, domain.StatusUnassessed, domain.ConfidenceInsufficient},
		{"unlinked evidence", func(w *domain.Workspace) { w.Mappings[0].Criteria[0].EvidenceIDs = nil }, domain.StatusUnassessed, domain.ConfidenceInsufficient},
		{"self declared", func(w *domain.Workspace) {
			w.Controls[0].Evidences[0].VerificationStatus = domain.VerificationSelfDeclared
		}, domain.StatusPartial, domain.ConfidenceSelfDeclared},
		{"stale evidence", func(w *domain.Workspace) { w.Controls[0].Evidences[0].CollectedAt = "2026-01-01" }, domain.StatusPartial, domain.ConfidenceInsufficient},
		{"future verification", func(w *domain.Workspace) { w.Controls[0].Evidences[0].VerifiedAt = "2027-02-01" }, domain.StatusUnassessed, domain.ConfidenceInsufficient},
		{"missing evidence", func(w *domain.Workspace) { w.Controls[0].Evidences = nil }, domain.StatusUnassessed, domain.ConfidenceInsufficient},
		{"verified failure", func(w *domain.Workspace) {
			w.Mappings[0].Criteria[0].EvaluationState = domain.CriterionUnmet
			w.Mappings[0].Criteria[0].FailureOutcome = domain.FailureOutcomeGap
		}, domain.StatusGap, domain.ConfidenceVerified},
		{"unassessed applicability", func(w *domain.Workspace) { w.SoA = nil }, domain.StatusUnassessed, domain.ConfidenceInsufficient},
		{"unjustified exclusion", func(w *domain.Workspace) { w.SoA[0].Applicability = domain.ApplicabilityExcluded }, domain.StatusUnassessed, domain.ConfidenceInsufficient},
		{"approved exclusion", func(w *domain.Workspace) {
			w.SoA[0].Applicability = domain.ApplicabilityExcluded
			w.SoA[0].Justification = "out of scope"
			w.SoA[0].ApprovedBy = "owner"
			w.SoA[0].ReviewedAt = "2026-12-02"
		}, domain.StatusNotApplicable, domain.ConfidenceNotApplicable},
		{"retired control", func(w *domain.Workspace) { w.Controls[0].LifecycleStatus = domain.LifecycleRetired }, domain.StatusUnassessed, domain.ConfidenceInsufficient},
		{"direct gap", func(w *domain.Workspace) {
			w.Mappings = nil
			w.DirectAssessments = []domain.DirectAssessment{{ID: "D", AnnexAID: "A.5.1", Conclusion: domain.DirectGap, Observation: "reviewer observed no process", AssessedBy: "reviewer", AssessedAt: "2026-12-15", LifecycleStatus: domain.LifecycleActive}}
		}, domain.StatusGap, domain.ConfidenceObservationOnly},
		{"conflicting assessments", func(w *domain.Workspace) {
			w.DirectAssessments = []domain.DirectAssessment{{ID: "D", AnnexAID: "A.5.1", Conclusion: domain.DirectGap, Observation: "no process", AssessedBy: "reviewer", AssessedAt: "2026-12-15", LifecycleStatus: domain.LifecycleActive}}
		}, domain.StatusUnassessed, domain.ConfidenceInsufficient},
		{"expired direct", func(w *domain.Workspace) {
			w.Mappings = nil
			w.DirectAssessments = []domain.DirectAssessment{{ID: "D", AnnexAID: "A.5.1", Conclusion: domain.DirectGap, Observation: "no process", AssessedBy: "reviewer", AssessedAt: "2026-01-01", LifecycleStatus: domain.LifecycleActive}}
		}, domain.StatusUnassessed, domain.ConfidenceInsufficient},
		{"no implicit aggregation", func(w *domain.Workspace) {
			w.Mappings[0].Criteria[0].EvidenceIDs = nil
			c := w.Controls[0]
			c.ID = "C2"
			c.Implemented.Exists = false
			w.Controls = append(w.Controls, c)
			m := w.Mappings[0]
			m.MappingID = "M2"
			m.ControlID = "C2"
			m.Criteria = []domain.MappingCriterion{{ID: "CR2", Description: "record", EvaluationState: domain.CriterionMet, EvidenceIDs: []string{"E1"}}}
			w.Mappings = append(w.Mappings, m)
		}, domain.StatusUnassessed, domain.ConfidenceInsufficient},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := base()
			tc.change(&w)
			f := Evaluate(w, cat, date)
			if len(f) != 93 {
				t.Fatalf("expected 93 findings got %d", len(f))
			}
			if f[0].Status != tc.status || f[0].Confidence != tc.confidence {
				t.Fatalf("got %+v", f[0])
			}
			if !reflect.DeepEqual(f, Evaluate(w, cat, date)) {
				t.Fatal("non-deterministic evaluation")
			}
		})
	}
}

func TestExplicitBundle(t *testing.T) {
	cat, _ := catalog.LoadAnnexA()
	date, _ := time.Parse(domain.DateLayout, "2027-01-01")
	w := base()
	c := w.Controls[0]
	c.ID = "C2"
	w.Controls = append(w.Controls, c)
	m := w.Mappings[0]
	m.MappingID = "M2"
	m.ControlID = "C2"
	w.Mappings = append(w.Mappings, m)
	w.Bundles = []domain.ControlImplementationBundle{{BundleID: "B", AnnexAID: "A.5.1", Owner: "owner", ConfirmedBy: "reviewer", ConfirmedAt: "2026-12-01", Rationale: "two complementary controls", LifecycleStatus: domain.LifecycleActive, FailureOutcome: domain.FailureOutcomeGap, RequiredRoles: []domain.BundleRole{domain.RolePolicy, domain.RolePractice}, Members: []domain.BundleMember{{ControlID: "C1", Role: domain.RolePolicy}, {ControlID: "C2", Role: domain.RolePractice}}, BundleCriteria: []domain.BundleCriterion{{CriterionID: "a", Description: "policy", TargetRole: domain.RolePolicy, EvaluationState: domain.CriterionMet, EvidenceRefs: []domain.BundleEvidenceRef{{ControlID: "C1", EvidenceID: "E1"}}}, {CriterionID: "b", Description: "practice", TargetRole: domain.RolePractice, EvaluationState: domain.CriterionMet, EvidenceRefs: []domain.BundleEvidenceRef{{ControlID: "C2", EvidenceID: "E1"}}}}}}
	if f := Evaluate(w, cat, date)[0]; f.Status != domain.StatusCovered || !strings.Contains(f.Reason, "bundle") {
		t.Fatalf("bundle not covered: %+v", f)
	}
	w.Bundles[0].BundleCriteria[1].EvaluationState = domain.CriterionUnmet
	if f := Evaluate(w, cat, date)[0]; f.Status != domain.StatusGap {
		t.Fatalf("verified criterion failure not surfaced: %+v", f)
	}
	w.Bundles[0].BundleCriteria[1].EvaluationState = domain.CriterionMet
	w.Controls[1].LifecycleStatus = domain.LifecycleRetired
	if f := Evaluate(w, cat, date)[0]; f.Status == domain.StatusCovered {
		t.Fatalf("bundle bypass: %+v", f)
	}
}
