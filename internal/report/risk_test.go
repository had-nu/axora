package report

import (
	"testing"
	"time"

	"github.com/had-nu/axora/internal/catalog"
	"github.com/had-nu/axora/internal/domain"
	"github.com/had-nu/axora/internal/validate"
)

func riskFixture(t *testing.T, treatments []domain.TreatmentDecision) Run {
	t.Helper()
	cat, err := catalog.LoadAnnexA()
	if err != nil {
		t.Fatal(err)
	}
	ws := domain.Workspace{Config: domain.WorkspaceConfig{RiskMatrix: domain.DefaultRiskMatrixPolicy(), AuthorityPolicy: domain.AuthorityPolicy{StandardApprovalAuthority: "owner", ExceptionApprovalAuthority: "board"}, EvidencePolicy: domain.EvidencePolicy{DefaultMaxAgeDays: 90}}, Risks: []domain.Risk{{ID: "R", Title: "Test risk", Owner: "owner", AnnexAIDs: []string{"A.5.1"}, Likelihood: 4, Impact: 4, LifecycleStatus: domain.LifecycleOpen}}, Treatments: treatments}
	date, _ := time.Parse(domain.DateLayout, "2027-01-01")
	return New(ws, cat, "sha256:test", "assessor", date, validate.Report{}, false)
}
func treatmentFixture() domain.TreatmentDecision {
	return domain.TreatmentDecision{ID: "T", RiskID: "R", Option: domain.OptionMitigate, DecisionStatus: domain.DecisionApproved, ImplementationStatus: domain.TreatImplImplemented, EffectivenessStatus: domain.TreatEffEffective, Owner: "owner", ApprovalAuthority: "owner", ApprovedBy: "owner", ApprovedAt: "2026-12-01", Justification: "reviewed", ResidualLikelihood: 2, ResidualImpact: 3, ResidualRationale: "assessor rated", SuccessCriteria: "test passed", EffectivenessVerifiedBy: "reviewer", EffectivenessVerifiedAt: "2026-12-20", EffectivenessNotes: "criteria met", EffectivenessEvidence: []domain.Evidence{{ID: "E", Ref: "external reference", Type: "test", CollectedAt: "2026-12-20", VerificationStatus: domain.VerificationVerified, VerifiedBy: "reviewer", VerifiedAt: "2026-12-20"}}, ReviewByDate: "2027-06-01"}
}
func TestTreatmentDisposition(t *testing.T) {
	cases := []struct {
		name   string
		change func(*domain.TreatmentDecision)
		want   domain.RiskDisposition
	}{
		{"mitigated", func(x *domain.TreatmentDecision) {}, domain.DispositionMitigated},
		{"approval only", func(x *domain.TreatmentDecision) { x.ImplementationStatus = domain.TreatImplNotStarted }, domain.DispositionInProgress},
		{"no evidence", func(x *domain.TreatmentDecision) { x.EffectivenessEvidence = nil }, domain.DispositionInProgress},
		{"hash not recorded", func(x *domain.TreatmentDecision) { x.EffectivenessEvidence[0].LocalPath = "evidence/test" }, domain.DispositionInProgress},
		{"effectiveness regressed", func(x *domain.TreatmentDecision) { x.EffectivenessStatus = domain.TreatEffIneffective }, domain.DispositionInProgress},
		{"wrong authority", func(x *domain.TreatmentDecision) { x.ApprovalAuthority = "unknown" }, domain.DispositionOpen},
		{"acceptance", func(x *domain.TreatmentDecision) { x.Option = domain.OptionAccept; x.EffectivenessEvidence = nil }, domain.DispositionAccepted},
		{"expired acceptance", func(x *domain.TreatmentDecision) { x.Option = domain.OptionAccept; x.ReviewByDate = "2026-12-31" }, domain.DispositionOpen},
		{"above appetite", func(x *domain.TreatmentDecision) {
			x.Option = domain.OptionAccept
			x.ResidualLikelihood = 5
			x.ResidualImpact = 5
		}, domain.DispositionOpen},
		{"exception approval", func(x *domain.TreatmentDecision) {
			x.Option = domain.OptionAccept
			x.ResidualLikelihood = 5
			x.ResidualImpact = 5
			x.ApprovalAuthority = "board"
			x.ExceptionApprovedBy = "board"
			x.ExceptionRationale = "recorded exception"
		}, domain.DispositionAccepted},
		{"transfer incomplete", func(x *domain.TreatmentDecision) { x.Option = domain.OptionTransfer }, domain.DispositionInProgress},
		{"transfer effective", func(x *domain.TreatmentDecision) {
			x.Option = domain.OptionTransfer
			x.ReceivingParty = "supplier"
			x.TransferMechanismRef = "agreement"
			x.RetainedObligations = []string{"review annually"}
		}, domain.DispositionTransferred},
		{"avoidance", func(x *domain.TreatmentDecision) { x.Option = domain.OptionAvoid }, domain.DispositionAvoided},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			x := treatmentFixture()
			tc.change(&x)
			r := riskFixture(t, []domain.TreatmentDecision{x})
			p, err := BuildRisk(r)
			if err != nil || p.Rows[0].Disposition != tc.want {
				t.Fatalf("got %+v (%v)", p.Rows, err)
			}
		})
	}
}
func TestConservativeRiskAggregation(t *testing.T) {
	a := treatmentFixture()
	b := treatmentFixture()
	b.ID = "T2"
	b.DecisionStatus = domain.DecisionDraft
	r := riskFixture(t, []domain.TreatmentDecision{a, b})
	p, err := BuildRisk(r)
	if err != nil || p.Rows[0].Disposition != domain.DispositionOpen {
		t.Fatal("draft hidden by effective treatment")
	}
	a.Dependencies = []string{"T2"}
	r = riskFixture(t, []domain.TreatmentDecision{a, b})
	p, err = BuildRisk(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range p.Rows[0].Treatments {
		if v.Decision.ID == "T" && v.Disposition != domain.DispositionInProgress {
			t.Fatal("unresolved prerequisite hidden")
		}
	}
	if _, err := BuildRoadmap(r); err != nil {
		t.Fatal(err)
	}
}
