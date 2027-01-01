package validate

import (
	"testing"

	"github.com/had-nu/axora/internal/catalog"
	"github.com/had-nu/axora/internal/domain"
)

func validBaseWorkspace() domain.Workspace {
	return domain.Workspace{
		Config: domain.WorkspaceConfig{
			Framework:  "iso27001-annex-a",
			RiskMatrix: domain.DefaultRiskMatrixPolicy(),
			AuthorityPolicy: domain.AuthorityPolicy{
				StandardApprovalAuthority:  "risk_owner",
				ExceptionApprovalAuthority: "executive_board",
			},
			EvidencePolicy: domain.EvidencePolicy{DefaultMaxAgeDays: 365},
		},
		Assets: []domain.Asset{
			{
				ID:              "AST-1",
				Name:            "Production API",
				Type:            domain.AssetApplication,
				Criticality:     5,
				Owner:           "eng@example.com",
				LifecycleStatus: domain.LifecycleActive,
			},
		},
		Controls: []domain.ExistingControl{
			{
				ID:              "CTRL-1",
				Name:            "Access Control Policy",
				Owner:           "sec@example.com",
				Documented:      domain.DocumentedState{Exists: true, Ref: "pol.md"},
				Implemented:     domain.ImplementedState{Exists: true, Maturity: 3, Effectiveness: domain.EffectivenessMedium},
				LifecycleStatus: domain.LifecycleActive,
				Evidences: []domain.Evidence{
					{
						ID:                 "EV-1",
						Type:               "policy",
						Ref:                "pol.md",
						CollectedAt:        "2026-11-01",
						VerificationStatus: domain.VerificationVerified,
						VerifiedBy:         "consultant@example.com",
						VerifiedAt:         "2026-11-15",
					},
				},
			},
			{
				ID:              "CTRL-2",
				Name:            "Quarterly Access Review",
				Owner:           "iam@example.com",
				Implemented:     domain.ImplementedState{Exists: true, Maturity: 3, Effectiveness: domain.EffectivenessHigh},
				LifecycleStatus: domain.LifecycleActive,
				Evidences: []domain.Evidence{
					{
						ID:                 "EV-2",
						Type:               "log",
						Ref:                "review.csv",
						CollectedAt:        "2026-11-10",
						VerificationStatus: domain.VerificationVerified,
						VerifiedBy:         "consultant@example.com",
						VerifiedAt:         "2026-11-15",
					},
				},
			},
		},
		Mappings: []domain.ControlMapping{
			{
				MappingID:  "MAP-1",
				ControlID:  "CTRL-1",
				AnnexAID:   "A.5.15",
				Status:     domain.MappingConfirmed,
				Source:     domain.MappingSourceManual,
				ReviewedBy: "consultant@example.com",
				ReviewedAt: "2026-11-15",
				Rationale:  "Policy defines RBAC",
			},
			{
				MappingID:  "MAP-2",
				ControlID:  "CTRL-2",
				AnnexAID:   "A.5.18",
				Status:     domain.MappingConfirmed,
				Source:     domain.MappingSourceManual,
				ReviewedBy: "consultant@example.com",
				ReviewedAt: "2026-11-15",
				Rationale:  "Quarterly access review",
			},
		},
		Risks: []domain.Risk{
			{
				ID:              "RSK-1",
				Title:           "Privilege creep",
				Owner:           "iam@example.com",
				AssetIDs:        []string{"AST-1"},
				AnnexAIDs:       []string{"A.5.18"},
				Threat:          "Excessive privileges",
				Vulnerability:   "Irregular reviews",
				Likelihood:      4,
				Impact:          4,
				Rationale:       "High impact on customer data",
				LifecycleStatus: domain.LifecycleOpen,
			},
		},
	}
}

func TestValidateWorkspace_CleanAndClosedIDReuse(t *testing.T) {
	cat, err := catalog.LoadAnnexA()
	if err != nil {
		t.Fatal(err)
	}
	ws := validBaseWorkspace()
	rep := ValidateWorkspace(ws, cat)
	if rep.HasStructuralErrors() || rep.HasAccountabilityGaps() {
		t.Fatalf("expected clean validation report, got struct=%+v acc=%+v", rep.StructuralErrors, rep.AccountabilityGaps)
	}

	// Reusing a tombstoned asset ID as active must trigger structural error (exit 2).
	ws.Tombstones = []domain.LifecycleTombstone{
		{
			EntityType:     domain.EntityAsset,
			EntityID:       "AST-1",
			FinalStatus:    domain.LifecycleRetired,
			Reason:         "Retired host",
			Actor:          "ops@example.com",
			TransitionedAt: "2026-10-01",
		},
	}
	rep2 := ValidateWorkspace(ws, cat)
	if !rep2.HasStructuralErrors() || rep2.StructuralErrors[0].Code != "closed_id_reused_detected" {
		t.Errorf("expected closed_id_reused_detected structural error, got %+v", rep2.StructuralErrors)
	}
}

func TestValidateWorkspace_BundleRequiresCriteriaAndConfirmedMembers(t *testing.T) {
	cat, _ := catalog.LoadAnnexA()
	ws := validBaseWorkspace()

	// Bundle missing bundle_criteria must fail structurally.
	ws.Bundles = []domain.ControlImplementationBundle{
		{
			BundleID:        "BND-1",
			AnnexAID:        "A.5.18",
			RequiredRoles:   []domain.BundleRole{domain.RolePolicy, domain.RolePractice},
			Members:         []domain.BundleMember{{ControlID: "CTRL-1", Role: domain.RolePolicy}, {ControlID: "CTRL-2", Role: domain.RolePractice}},
			FailureOutcome:  domain.FailureOutcomePartial,
			Owner:           "iam@example.com",
			ConfirmedBy:     "consultant@example.com",
			ConfirmedAt:     "2026-11-15",
			Rationale:       "Needs both policy and review",
			LifecycleStatus: domain.LifecycleActive,
		},
	}
	rep := ValidateWorkspace(ws, cat)
	if !rep.HasStructuralErrors() {
		t.Errorf("expected structural errors for bundle missing criteria and unconfirmed member mapping")
	}
}

func TestValidateWorkspace_AcceptAboveAppetiteAndTransferObligations(t *testing.T) {
	cat, _ := catalog.LoadAnnexA()
	ws := validBaseWorkspace()

	// Acceptance above risk_appetite_max (9) without exception approval & wrong authority -> accountability gap.
	ws.Treatments = []domain.TreatmentDecision{
		{
			ID:                   "TRT-ACC",
			RiskID:               "RSK-1",
			Option:               domain.OptionAccept,
			DecisionStatus:       domain.DecisionApproved,
			ImplementationStatus: domain.TreatImplNotApplicable,
			EffectivenessStatus:  domain.TreatEffUnassessed,
			Owner:                "iam@example.com",
			ApprovalAuthority:    "risk_owner", // insufficient for > risk_appetite_max without exception
			ApprovedBy:           "cto@example.com",
			ApprovedAt:           "2026-11-20",
			Justification:        "Temporary legacy constraint",
			ResidualLikelihood:   3,
			ResidualImpact:       4, // 12 > 9
			ResidualRationale:    "Still high",
			ReviewByDate:         "2027-02-01",
		},
		{
			ID:                   "TRT-TRF",
			RiskID:               "RSK-1",
			Option:               domain.OptionTransfer,
			DecisionStatus:       domain.DecisionApproved,
			ImplementationStatus: domain.TreatImplImplemented,
			EffectivenessStatus:  domain.TreatEffEffective,
			Owner:                "legal@example.com",
			ApprovalAuthority:    "risk_owner",
			ApprovedBy:           "cfo@example.com",
			ApprovedAt:           "2026-11-20",
			ResidualLikelihood:   2,
			ResidualImpact:       4,
			ResidualRationale:    "Deductible and reputational loss retained",
			ReceivingParty:       "Cyber Insurer Ltd",
			TransferMechanismRef: "POL-2026-889",
			RetainedObligations:  []string{"Maintain MFA", "Notify within 72h"},
		},
	}

	rep := ValidateWorkspace(ws, cat)
	if rep.HasStructuralErrors() {
		t.Fatalf("unexpected structural errors: %+v", rep.StructuralErrors)
	}
	if !rep.HasAccountabilityGaps() {
		t.Fatalf("expected accountability gaps for acceptance above appetite without exception")
	}
	// Ensure transfer with retained_obligations produced zero accountability gaps of its own.
	for _, g := range rep.AccountabilityGaps {
		if g.ID == "TRT-TRF" {
			t.Errorf("valid transfer with retained_obligations should not fail accountability: %+v", g)
		}
	}
}
