// Package domain defines the core data model, orthogonal governance/assessment
// axes, lifecycle state machines, evidence semantics, and versioned risk/authority
// policies for Axora.
package domain

import "fmt"

// AssetType classifies an organisational asset or process in scope.
type AssetType string

const (
	AssetApplication    AssetType = "application"
	AssetDatabase       AssetType = "database"
	AssetInfrastructure AssetType = "infrastructure"
	AssetProcess        AssetType = "process"
	AssetSupplier       AssetType = "supplier"
	AssetEndpoint       AssetType = "endpoint"
	AssetFacility       AssetType = "facility"
)

func (t AssetType) IsValid() bool {
	switch t {
	case AssetApplication, AssetDatabase, AssetInfrastructure, AssetProcess,
		AssetSupplier, AssetEndpoint, AssetFacility:
		return true
	default:
		return false
	}
}

// ControlEffectiveness describes the consultant-assessed effectiveness band of an existing control.
type ControlEffectiveness string

const (
	EffectivenessLow    ControlEffectiveness = "low"
	EffectivenessMedium ControlEffectiveness = "medium"
	EffectivenessHigh   ControlEffectiveness = "high"
)

func (e ControlEffectiveness) IsValid() bool {
	switch e {
	case EffectivenessLow, EffectivenessMedium, EffectivenessHigh:
		return true
	default:
		return false
	}
}

// VerificationStatus captures the epistemic provenance of an Evidence item.
type VerificationStatus string

const (
	VerificationSelfDeclared VerificationStatus = "self_declared"
	VerificationVerified     VerificationStatus = "verified"
)

func (v VerificationStatus) IsValid() bool {
	return v == VerificationSelfDeclared || v == VerificationVerified
}

// MappingStatus tracks human review of a control-to-Annex-A mapping.
type MappingStatus string

const (
	MappingSuggested MappingStatus = "suggested"
	MappingConfirmed MappingStatus = "confirmed"
	MappingRejected  MappingStatus = "rejected"
)

func (m MappingStatus) IsValid() bool {
	return m == MappingSuggested || m == MappingConfirmed || m == MappingRejected
}

// MappingSource identifies whether a mapping was auto-suggested or manually declared.
type MappingSource string

const (
	MappingSourceAuto   MappingSource = "auto"
	MappingSourceManual MappingSource = "manual"
)

func (s MappingSource) IsValid() bool {
	return s == MappingSourceAuto || s == MappingSourceManual
}

// ApplicabilityStatus represents the SoA applicability decision for an Annex A control.
type ApplicabilityStatus string

const (
	ApplicabilityUnassessed ApplicabilityStatus = "unassessed"
	ApplicabilityApplicable ApplicabilityStatus = "applicable"
	ApplicabilityExcluded   ApplicabilityStatus = "excluded"
)

func (a ApplicabilityStatus) IsValid() bool {
	return a == ApplicabilityUnassessed || a == ApplicabilityApplicable || a == ApplicabilityExcluded
}

// ApplicabilityConfidence tracks whether an applicability exclusion rationale was independently verified.
type ApplicabilityConfidence string

const (
	ApplicabilityConfUnassessed        ApplicabilityConfidence = "unassessed"
	ApplicabilityConfApprovedUnverif   ApplicabilityConfidence = "decision_approved_unverified"
	ApplicabilityConfDecisionVerified  ApplicabilityConfidence = "decision_verified"
)

func (c ApplicabilityConfidence) IsValid() bool {
	return c == ApplicabilityConfUnassessed ||
		c == ApplicabilityConfApprovedUnverif ||
		c == ApplicabilityConfDecisionVerified
}

// ImplementationStatus represents the factual control implementation outcome.
type ImplementationStatus string

const (
	StatusCovered       ImplementationStatus = "covered"
	StatusPartial       ImplementationStatus = "partial"
	StatusGap           ImplementationStatus = "gap"
	StatusUnassessed    ImplementationStatus = "unassessed"
	StatusNotApplicable ImplementationStatus = "not_applicable"
)

func (s ImplementationStatus) IsValid() bool {
	switch s {
	case StatusCovered, StatusPartial, StatusGap, StatusUnassessed, StatusNotApplicable:
		return true
	default:
		return false
	}
}

// AssessmentConfidence captures the evidential confidence behind ImplementationStatus.
type AssessmentConfidence string

const (
	ConfidenceVerified        AssessmentConfidence = "verified"
	ConfidenceSelfDeclared    AssessmentConfidence = "self_declared"
	ConfidenceObservationOnly AssessmentConfidence = "observation_only"
	ConfidenceInsufficient    AssessmentConfidence = "insufficient"
	ConfidenceNotApplicable   AssessmentConfidence = "not_applicable"
)

func (c AssessmentConfidence) IsValid() bool {
	switch c {
	case ConfidenceVerified, ConfidenceSelfDeclared, ConfidenceObservationOnly,
		ConfidenceInsufficient, ConfidenceNotApplicable:
		return true
	default:
		return false
	}
}

// RiskDisposition represents the effective derived risk state for a ComplianceFinding.
type RiskDisposition string

const (
	DispositionOpen          RiskDisposition = "open"
	DispositionInProgress    RiskDisposition = "in_progress"
	DispositionMitigated     RiskDisposition = "mitigated"
	DispositionTransferred   RiskDisposition = "transferred"
	DispositionAvoided       RiskDisposition = "avoided"
	DispositionAccepted      RiskDisposition = "accepted"
	DispositionMixedResolved RiskDisposition = "mixed_resolved"
	DispositionNone          RiskDisposition = "none"
)

func (d RiskDisposition) IsValid() bool {
	switch d {
	case DispositionOpen, DispositionInProgress, DispositionMitigated, DispositionTransferred,
		DispositionAvoided, DispositionAccepted, DispositionMixedResolved, DispositionNone:
		return true
	default:
		return false
	}
}

// TreatmentOption defines the four ISO 27001 risk treatment choices.
type TreatmentOption string

const (
	OptionMitigate TreatmentOption = "mitigate"
	OptionTransfer TreatmentOption = "transfer"
	OptionAvoid    TreatmentOption = "avoid"
	OptionAccept   TreatmentOption = "accept"
)

func (o TreatmentOption) IsValid() bool {
	switch o {
	case OptionMitigate, OptionTransfer, OptionAvoid, OptionAccept:
		return true
	default:
		return false
	}
}

// TreatmentDecisionStatus tracks administrative approval of a TreatmentDecision.
type TreatmentDecisionStatus string

const (
	DecisionDraft           TreatmentDecisionStatus = "draft"
	DecisionPendingApproval TreatmentDecisionStatus = "pending_approval"
	DecisionApproved        TreatmentDecisionStatus = "approved"
	DecisionSuperseded      TreatmentDecisionStatus = "superseded"
	DecisionRevoked         TreatmentDecisionStatus = "revoked"
)

func (s TreatmentDecisionStatus) IsValid() bool {
	switch s {
	case DecisionDraft, DecisionPendingApproval, DecisionApproved, DecisionSuperseded, DecisionRevoked:
		return true
	default:
		return false
	}
}

// CanTransitionDecisionStatus reports whether transitioning from -> to is valid.
func CanTransitionDecisionStatus(from, to TreatmentDecisionStatus) bool {
	if from == to {
		return true
	}
	switch from {
	case DecisionDraft:
		return to == DecisionPendingApproval || to == DecisionRevoked
	case DecisionPendingApproval:
		return to == DecisionApproved || to == DecisionDraft || to == DecisionRevoked
	case DecisionApproved:
		return to == DecisionSuperseded || to == DecisionRevoked
	case DecisionSuperseded, DecisionRevoked:
		return false
	default:
		return false
	}
}

// TreatmentImplementationStatus tracks operational execution of a treatment plan.
type TreatmentImplementationStatus string

const (
	TreatImplNotStarted    TreatmentImplementationStatus = "not_started"
	TreatImplInProgress    TreatmentImplementationStatus = "in_progress"
	TreatImplImplemented   TreatmentImplementationStatus = "implemented"
	TreatImplNotApplicable TreatmentImplementationStatus = "not_applicable"
)

func (s TreatmentImplementationStatus) IsValid() bool {
	switch s {
	case TreatImplNotStarted, TreatImplInProgress, TreatImplImplemented, TreatImplNotApplicable:
		return true
	default:
		return false
	}
}

// CanTransitionTreatmentImplementation reports whether execution can transition from -> to.
// Supports regression from implemented -> in_progress when rework is needed.
func CanTransitionTreatmentImplementation(from, to TreatmentImplementationStatus) bool {
	if from == to {
		return true
	}
	switch from {
	case TreatImplNotStarted:
		return to == TreatImplInProgress || to == TreatImplNotApplicable
	case TreatImplInProgress:
		return to == TreatImplImplemented || to == TreatImplNotStarted
	case TreatImplImplemented:
		return to == TreatImplInProgress
	case TreatImplNotApplicable:
		return false
	default:
		return false
	}
}

// TreatmentEffectivenessStatus tracks post-implementation effectiveness validation.
type TreatmentEffectivenessStatus string

const (
	TreatEffUnassessed          TreatmentEffectivenessStatus = "unassessed"
	TreatEffEffective           TreatmentEffectivenessStatus = "effective"
	TreatEffPartiallyEffective  TreatmentEffectivenessStatus = "partially_effective"
	TreatEffIneffective         TreatmentEffectivenessStatus = "ineffective"
)

func (s TreatmentEffectivenessStatus) IsValid() bool {
	switch s {
	case TreatEffUnassessed, TreatEffEffective, TreatEffPartiallyEffective, TreatEffIneffective:
		return true
	default:
		return false
	}
}

// CanReassessEffectiveness reports whether effectiveness can transition from -> to.
// Allows periodic reassessment in any direction among assessed/unassessed states.
func CanReassessEffectiveness(from, to TreatmentEffectivenessStatus) bool {
	return from.IsValid() && to.IsValid()
}

// BundleRole identifies the functional role of an ExistingControl inside a ControlImplementationBundle.
type BundleRole string

const (
	RolePolicy   BundleRole = "policy"
	RolePractice BundleRole = "practice"
	RoleEvidence BundleRole = "evidence"
)

func (r BundleRole) IsValid() bool {
	return r == RolePolicy || r == RolePractice || r == RoleEvidence
}

// CriterionEvaluationState represents the consultant-evaluated state of a BundleCriterion.
type CriterionEvaluationState string

const (
	CriterionMet          CriterionEvaluationState = "met"
	CriterionUnmet        CriterionEvaluationState = "unmet"
	CriterionInsufficient CriterionEvaluationState = "insufficient"
)

func (s CriterionEvaluationState) IsValid() bool {
	return s == CriterionMet || s == CriterionUnmet || s == CriterionInsufficient
}

// BundleFailureOutcome defines whether a verified unmet bundle criterion yields gap or partial.
type BundleFailureOutcome string

const (
	FailureOutcomeGap     BundleFailureOutcome = "gap"
	FailureOutcomePartial BundleFailureOutcome = "partial"
)

func (o BundleFailureOutcome) IsValid() bool {
	return o == FailureOutcomeGap || o == FailureOutcomePartial
}

// DirectAssessmentConclusion restricts DirectAssessment conclusions (cannot claim covered).
type DirectAssessmentConclusion string

const (
	DirectGap     DirectAssessmentConclusion = "gap"
	DirectPartial DirectAssessmentConclusion = "partial"
)

func (c DirectAssessmentConclusion) IsValid() bool {
	return c == DirectGap || c == DirectPartial
}

// LifecycleEntityType enumerates entity kinds tracked by tombstones and snapshot diffs.
type LifecycleEntityType string

const (
	EntityAsset            LifecycleEntityType = "asset"
	EntityControl          LifecycleEntityType = "control"
	EntityBundle           LifecycleEntityType = "bundle"
	EntityRisk             LifecycleEntityType = "risk"
	EntityDirectAssessment LifecycleEntityType = "direct_assessment"
)

func (t LifecycleEntityType) IsValid() bool {
	switch t {
	case EntityAsset, EntityControl, EntityBundle, EntityRisk, EntityDirectAssessment:
		return true
	default:
		return false
	}
}

// LifecycleStatus represents the lifecycle state of mutable entities.
type LifecycleStatus string

const (
	LifecycleActive     LifecycleStatus = "active"
	LifecycleRetired    LifecycleStatus = "retired"
	LifecycleSuperseded LifecycleStatus = "superseded"
	LifecycleOutOfScope LifecycleStatus = "out_of_scope"
	LifecycleOpen       LifecycleStatus = "open"
	LifecycleClosed     LifecycleStatus = "closed"
	LifecycleRevoked    LifecycleStatus = "revoked"
)

// ValidateEntityLifecycle checks whether status and transition metadata are valid for entityType.
func ValidateEntityLifecycle(entityType LifecycleEntityType, status LifecycleStatus, tr *LifecycleTransition) error {
	switch entityType {
	case EntityAsset:
		switch status {
		case LifecycleActive:
			return nil
		case LifecycleRetired, LifecycleSuperseded, LifecycleOutOfScope:
			return requireTransition(entityType, status, tr)
		default:
			return fmt.Errorf("invalid lifecycle_status %q for %s", status, entityType)
		}
	case EntityControl, EntityBundle:
		switch status {
		case LifecycleActive:
			return nil
		case LifecycleRetired, LifecycleSuperseded:
			return requireTransition(entityType, status, tr)
		default:
			return fmt.Errorf("invalid lifecycle_status %q for %s", status, entityType)
		}
	case EntityRisk:
		switch status {
		case LifecycleOpen:
			return nil
		case LifecycleClosed:
			return requireTransition(entityType, status, tr)
		default:
			return fmt.Errorf("invalid lifecycle_status %q for %s (note: risk acceptance lives on TreatmentDecision)", status, entityType)
		}
	case EntityDirectAssessment:
		switch status {
		case LifecycleActive:
			return nil
		case LifecycleSuperseded, LifecycleRevoked:
			return requireTransition(entityType, status, tr)
		default:
			return fmt.Errorf("invalid lifecycle_status %q for %s", status, entityType)
		}
	default:
		return fmt.Errorf("unknown lifecycle entity type %q", entityType)
	}
}

func requireTransition(entityType LifecycleEntityType, status LifecycleStatus, tr *LifecycleTransition) error {
	if tr == nil {
		return fmt.Errorf("%s in status %q requires transition metadata (reason, actor, transitioned_at)", entityType, status)
	}
	if tr.Reason == "" || tr.Actor == "" || tr.TransitionedAt == "" {
		return fmt.Errorf("%s in status %q requires non-empty transition reason, actor, and transitioned_at", entityType, status)
	}
	return nil
}

// AssessmentRunStatus records the execution status of an AssessmentRun.
type AssessmentRunStatus string

const (
	RunCompleted             AssessmentRunStatus = "completed"
	RunCompletedStrictFailed AssessmentRunStatus = "completed_strict_failed"
)

func (s AssessmentRunStatus) IsValid() bool {
	return s == RunCompleted || s == RunCompletedStrictFailed
}
