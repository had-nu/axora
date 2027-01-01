package domain

import (
	"testing"
	"time"
)

func TestAuthorityPolicy_ExplicitDelegation(t *testing.T) {
	ap := AuthorityPolicy{
		StandardApprovalAuthority:  "risk_owner",
		ExceptionApprovalAuthority: "executive_board",
		AllowedAuthorities:         []string{"risk_owner", "ciso", "executive_board"},
	}
	if err := ap.Validate(); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
	// Without explicit delegation, exception authority must NOT automatically satisfy standard authority.
	if ap.Authorises("executive_board", "risk_owner") {
		t.Errorf("exception authority must not implicitly authorise standard approval without delegation")
	}
	if !ap.Authorises("risk_owner", "risk_owner") {
		t.Errorf("exact match should authorise")
	}

	// With explicit delegation configured, delegation succeeds.
	ap.Delegations = []AuthorityDelegation{
		{Authority: "ciso", CanApproveFor: []string{"risk_owner"}},
	}
	if !ap.Authorises("ciso", "risk_owner") {
		t.Errorf("explicitly delegated authority should authorise")
	}
}

func TestRiskMatrixPolicy_DerivedScoresAndAppetiteConsistency(t *testing.T) {
	policy := DefaultRiskMatrixPolicy()
	if err := policy.Validate(); err != nil {
		t.Fatalf("default policy invalid: %v", err)
	}

	r := Risk{
		ID:         "RSK-1",
		Likelihood: 4,
		Impact:     0,
		ImpactDimensions: ImpactDimensions{
			Confidentiality: 5,
			Operational:     3,
		},
	}
	score, err := r.InherentScore(policy)
	if err != nil {
		t.Fatalf("InherentScore failed: %v", err)
	}
	if score != 20 {
		t.Errorf("expected inherent score 20 (4 * max(5,3)), got %d", score)
	}
	band, err := policy.ClassifyScore(score)
	if err != nil || band != "critical" {
		t.Errorf("expected critical band, got %q (err=%v)", band, err)
	}

	// Conflicting explicit impact and max dimension must fail under ImpactAggMaxDimension.
	r.Impact = 2
	if _, err := r.InherentScore(policy); err == nil {
		t.Errorf("expected error when explicit impact disagrees with max dimension")
	}
}

func TestTreatmentReassessment_PreservesHistory(t *testing.T) {
	td := TreatmentDecision{
		ID:                   "TRT-1",
		RiskID:               "RSK-1",
		Option:               OptionMitigate,
		DecisionStatus:       DecisionApproved,
		ImplementationStatus: TreatImplImplemented,
		EffectivenessStatus:  TreatEffEffective,
	}
	if err := td.ReassessEffectiveness(TreatEffIneffective, "auditor@example.com", "2026-11-27", "MFA bypass discovered"); err != nil {
		t.Fatalf("ReassessEffectiveness failed: %v", err)
	}
	if td.EffectivenessStatus != TreatEffIneffective {
		t.Errorf("expected ineffective, got %s", td.EffectivenessStatus)
	}
	if len(td.EffectivenessHistory) != 1 || td.EffectivenessHistory[0].Status != TreatEffEffective {
		t.Errorf("expected prior effective status preserved in history, got %+v", td.EffectivenessHistory)
	}
	if !CanTransitionTreatmentImplementation(TreatImplImplemented, TreatImplInProgress) {
		t.Errorf("expected regression implemented -> in_progress to be allowed")
	}
}

func TestEvidence_FreshnessAndDirectAssessmentVerification(t *testing.T) {
	policy := EvidencePolicy{
		DefaultMaxAgeDays: 365,
		ByControlMaxAge:   map[string]int{"A.5.18": 90},
	}
	asOf := time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)

	ev := Evidence{
		ID:                 "EV-1",
		Type:               "access_review_log",
		Ref:                "iam/q1-review.csv",
		CollectedAt:        "2026-01-01",
		VerificationStatus: VerificationSelfDeclared,
	}
	// Freshness against A.5.18 (90-day override) must report stale.
	fresh, _ := ev.CheckFreshness(asOf, "A.5.18", policy)
	if fresh {
		t.Errorf("expected evidence older than 90 days to be stale for A.5.18")
	}

	// Mere presence of SupportingEvidenceRefs on DirectAssessment never grants verified status.
	da := DirectAssessment{
		ID:                     "DA-1",
		AnnexAID:               "A.5.18",
		Conclusion:             DirectGap,
		Observation:            "No periodic access review process exists.",
		SupportingEvidenceRefs: []Evidence{ev},
	}
	if da.HasVerifiedSupportingEvidence() {
		t.Errorf("self_declared supporting evidence ref must not make DirectAssessment verified")
	}

	ev.VerificationStatus = VerificationVerified
	ev.VerifiedBy = "consultant@example.com"
	ev.VerifiedAt = "2026-11-27"
	da.SupportingEvidenceRefs = []Evidence{ev}
	if !da.HasVerifiedSupportingEvidence() {
		t.Errorf("verified supporting evidence ref should satisfy HasVerifiedSupportingEvidence")
	}
}

func TestLifecycleValidation_RejectsRiskAcceptedLifecycle(t *testing.T) {
	// Risk acceptance lives on TreatmentDecision, never Risk.lifecycle_status.
	if err := ValidateEntityLifecycle(EntityRisk, LifecycleStatus("accepted"), nil); err == nil {
		t.Errorf("expected error for invalid Risk lifecycle_status 'accepted'")
	}
	if err := ValidateEntityLifecycle(EntityAsset, LifecycleRetired, nil); err == nil {
		t.Errorf("expected error when retiring Asset without transition metadata")
	}
	err := ValidateEntityLifecycle(EntityAsset, LifecycleRetired, &LifecycleTransition{
		Reason:         "Decommissioned legacy host",
		Actor:          "ops@example.com",
		TransitionedAt: "2026-11-27",
	})
	if err != nil {
		t.Errorf("valid retirement failed: %v", err)
	}
}
