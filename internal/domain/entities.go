package domain

import "fmt"

// OrganisationContext holds descriptive metadata about the assessed organisation.
type OrganisationContext struct {
	Name           string `yaml:"name" json:"name"`
	Sector         string `yaml:"sector" json:"sector"`
	EmployeeCount  int    `yaml:"employee_count" json:"employee_count"`
	ScopeStatement string `yaml:"scope_statement" json:"scope_statement"`
}

// AssessmentProfile selects catalogue controls for an engagement-specific assessment.
type AssessmentProfile struct {
	ID         string   `yaml:"id" json:"id"`
	Name       string   `yaml:"name" json:"name"`
	Scope      string   `yaml:"scope" json:"scope"`
	ControlIDs []string `yaml:"control_ids" json:"control_ids"`
}

// WorkspaceConfig maps to axora.yaml.
type WorkspaceConfig struct {
	Organisation    OrganisationContext `yaml:"organisation" json:"organisation"`
	Framework       string              `yaml:"framework" json:"framework"`
	RiskMatrix      RiskMatrixPolicy    `yaml:"risk_matrix" json:"risk_matrix"`
	AuthorityPolicy AuthorityPolicy     `yaml:"authority_policy" json:"authority_policy"`
	EvidencePolicy  EvidencePolicy      `yaml:"evidence_policy" json:"evidence_policy"`
	Profiles        []AssessmentProfile `yaml:"assessment_profiles,omitempty" json:"assessment_profiles,omitempty"`
	EngagementID    string              `yaml:"engagement_id,omitempty" json:"engagement_id,omitempty"`
}

// Workspace aggregates all consultant-authored inputs in memory for validation
// and domain evaluation without coupling to filesystem layout.
type Workspace struct {
	Config            WorkspaceConfig               `yaml:"config" json:"config"`
	Assets            []Asset                       `yaml:"assets" json:"assets"`
	Controls          []ExistingControl             `yaml:"controls" json:"controls"`
	Mappings          []ControlMapping              `yaml:"mappings" json:"mappings"`
	Bundles           []ControlImplementationBundle `yaml:"bundles" json:"bundles"`
	DirectAssessments []DirectAssessment            `yaml:"assessments" json:"assessments"`
	SoA               []SoAEntry                    `yaml:"soa" json:"soa"`
	Risks             []Risk                        `yaml:"risks" json:"risks"`
	Treatments        []TreatmentDecision           `yaml:"treatments" json:"treatments"`
	Tombstones        []LifecycleTombstone          `yaml:"tombstones" json:"tombstones"`
}

// LifecycleTransition captures mandatory audit metadata for non-initial lifecycle changes.
type LifecycleTransition struct {
	Reason         string `yaml:"reason" json:"reason"`
	Actor          string `yaml:"actor" json:"actor"`
	TransitionedAt string `yaml:"transitioned_at" json:"transitioned_at"`
}

// LifecycleTombstone preserves entity retirement/closure records even if the entity
// is removed from its primary workspace YAML file.
type LifecycleTombstone struct {
	EntityType     LifecycleEntityType `yaml:"entity_type" json:"entity_type"`
	EntityID       string              `yaml:"entity_id" json:"entity_id"`
	FinalStatus    LifecycleStatus     `yaml:"final_status" json:"final_status"`
	Reason         string              `yaml:"reason" json:"reason"`
	Actor          string              `yaml:"actor" json:"actor"`
	TransitionedAt string              `yaml:"transitioned_at" json:"transitioned_at"`
}

// Asset represents an organisational asset or process in scope (assets.yaml).
type Asset struct {
	ID                 string               `yaml:"id" json:"id"`
	Name               string               `yaml:"name" json:"name"`
	Type               AssetType            `yaml:"type" json:"type"`
	Criticality        int                  `yaml:"criticality" json:"criticality"`
	DataClassification string               `yaml:"data_classification,omitempty" json:"data_classification,omitempty"`
	Owner              string               `yaml:"owner" json:"owner"`
	ApplicableControls []string             `yaml:"applicable_controls,omitempty" json:"applicable_controls,omitempty"`
	LifecycleStatus    LifecycleStatus      `yaml:"lifecycle_status" json:"lifecycle_status"`
	Transition         *LifecycleTransition `yaml:"transition,omitempty" json:"transition,omitempty"`
}

// DocumentedState describes formal policy/procedure existence for a control.
type DocumentedState struct {
	Exists       bool   `yaml:"exists" json:"exists"`
	Ref          string `yaml:"ref,omitempty" json:"ref,omitempty"`
	LastReviewed string `yaml:"last_reviewed,omitempty" json:"last_reviewed,omitempty"`
}

// ImplementedState describes operational practice maturity and effectiveness.
type ImplementedState struct {
	Exists        bool                 `yaml:"exists" json:"exists"`
	Maturity      int                  `yaml:"maturity,omitempty" json:"maturity,omitempty"`
	Effectiveness ControlEffectiveness `yaml:"effectiveness,omitempty" json:"effectiveness,omitempty"`
}

// ExistingControl represents an existing organisational control (controls.yaml).
type ExistingControl struct {
	ID              string               `yaml:"id" json:"id"`
	Name            string               `yaml:"name" json:"name"`
	Description     string               `yaml:"description,omitempty" json:"description,omitempty"`
	Owner           string               `yaml:"owner" json:"owner"`
	Documented      DocumentedState      `yaml:"documented" json:"documented"`
	Implemented     ImplementedState     `yaml:"implemented" json:"implemented"`
	Evidences       []Evidence           `yaml:"evidences,omitempty" json:"evidences,omitempty"`
	LifecycleStatus LifecycleStatus      `yaml:"lifecycle_status" json:"lifecycle_status"`
	Transition      *LifecycleTransition `yaml:"transition,omitempty" json:"transition,omitempty"`
}

// MappingCriterion is a consultant-defined test of one mapped control.
type MappingCriterion struct {
	ID              string                   `yaml:"id" json:"id"`
	Description     string                   `yaml:"description" json:"description"`
	EvaluationState CriterionEvaluationState `yaml:"evaluation_state" json:"evaluation_state"`
	EvidenceIDs     []string                 `yaml:"evidence_ids,omitempty" json:"evidence_ids,omitempty"`
	FailureOutcome  BundleFailureOutcome     `yaml:"failure_outcome,omitempty" json:"failure_outcome,omitempty"`
}

// ControlMapping links an ExistingControl to an Annex A control with human review state.
type ControlMapping struct {
	MappingID  string             `yaml:"mapping_id" json:"mapping_id"`
	ControlID  string             `yaml:"control_id" json:"control_id"`
	AnnexAID   string             `yaml:"annex_a_id" json:"annex_a_id"`
	Status     MappingStatus      `yaml:"status" json:"status"`
	Source     MappingSource      `yaml:"source" json:"source"`
	Provenance string             `yaml:"provenance,omitempty" json:"provenance,omitempty"`
	ReviewedBy string             `yaml:"reviewed_by,omitempty" json:"reviewed_by,omitempty"`
	ReviewedAt string             `yaml:"reviewed_at,omitempty" json:"reviewed_at,omitempty"`
	Rationale  string             `yaml:"rationale,omitempty" json:"rationale,omitempty"`
	Criteria   []MappingCriterion `yaml:"criteria,omitempty" json:"criteria,omitempty"`
}

// BundleMember binds an ExistingControl to a declared role in a ControlImplementationBundle.
type BundleMember struct {
	ControlID string     `yaml:"control_id" json:"control_id"`
	Role      BundleRole `yaml:"role" json:"role"`
}

// BundleEvidenceRef binds a criterion to evidence from a member of its target role.
type BundleEvidenceRef struct {
	ControlID  string `yaml:"control_id" json:"control_id"`
	EvidenceID string `yaml:"evidence_id" json:"evidence_id"`
}

// BundleCriterion records a consultant-defined sufficiency criterion for a bundle.
type BundleCriterion struct {
	CriterionID     string                   `yaml:"criterion_id" json:"criterion_id"`
	Description     string                   `yaml:"description" json:"description"`
	TargetRole      BundleRole               `yaml:"target_role" json:"target_role"`
	EvaluationState CriterionEvaluationState `yaml:"evaluation_state" json:"evaluation_state"`
	FailureOutcome  BundleFailureOutcome     `yaml:"failure_outcome,omitempty" json:"failure_outcome,omitempty"`
	EvidenceRefs    []BundleEvidenceRef      `yaml:"evidence_refs,omitempty" json:"evidence_refs,omitempty"`
}

// ControlImplementationBundle explicitly aggregates complementary ExistingControls
// when one Annex A control requires multiple coordinated controls.
type ControlImplementationBundle struct {
	BundleID        string               `yaml:"bundle_id" json:"bundle_id"`
	AnnexAID        string               `yaml:"annex_a_id" json:"annex_a_id"`
	RequiredRoles   []BundleRole         `yaml:"required_roles" json:"required_roles"`
	Members         []BundleMember       `yaml:"members" json:"members"`
	BundleCriteria  []BundleCriterion    `yaml:"bundle_criteria" json:"bundle_criteria"`
	FailureOutcome  BundleFailureOutcome `yaml:"failure_outcome" json:"failure_outcome"`
	Owner           string               `yaml:"owner" json:"owner"`
	ConfirmedBy     string               `yaml:"confirmed_by" json:"confirmed_by"`
	ConfirmedAt     string               `yaml:"confirmed_at" json:"confirmed_at"`
	Rationale       string               `yaml:"rationale" json:"rationale"`
	LifecycleStatus LifecycleStatus      `yaml:"lifecycle_status" json:"lifecycle_status"`
	Transition      *LifecycleTransition `yaml:"transition,omitempty" json:"transition,omitempty"`
}

// DirectAssessment allows confirming gap or partial directly against an Annex A
// control without fabricating an ExistingControl.
//
// Observation records the consultant's finding/conclusion; SupportingEvidenceRefs
// holds separate Evidence items whose VerificationStatus determines whether the
// claim is observation_only or verified.
type DirectAssessment struct {
	ID                     string                     `yaml:"id" json:"id"`
	AnnexAID               string                     `yaml:"annex_a_id" json:"annex_a_id"`
	Conclusion             DirectAssessmentConclusion `yaml:"conclusion" json:"conclusion"`
	Observation            string                     `yaml:"observation" json:"observation"`
	SupportingEvidenceRefs []Evidence                 `yaml:"supporting_evidence_refs,omitempty" json:"supporting_evidence_refs,omitempty"`
	AssessedBy             string                     `yaml:"assessed_by" json:"assessed_by"`
	AssessedAt             string                     `yaml:"assessed_at" json:"assessed_at"`
	ValidUntil             string                     `yaml:"valid_until,omitempty" json:"valid_until,omitempty"`
	LifecycleStatus        LifecycleStatus            `yaml:"lifecycle_status" json:"lifecycle_status"`
	SupersededBy           string                     `yaml:"superseded_by,omitempty" json:"superseded_by,omitempty"`
	Transition             *LifecycleTransition       `yaml:"transition,omitempty" json:"transition,omitempty"`
}

// HasVerifiedSupportingEvidence reports whether at least one supporting evidence
// reference has been explicitly verified. Mere presence of a reference is insufficient.
func (d DirectAssessment) HasVerifiedSupportingEvidence() bool {
	for _, ev := range d.SupportingEvidenceRefs {
		if ev.IsVerified() {
			return true
		}
	}
	return false
}

// SoAEntry records Statement of Applicability applicability for one Annex A control.
type SoAEntry struct {
	AnnexAID      string              `yaml:"annex_a_id" json:"annex_a_id"`
	Applicability ApplicabilityStatus `yaml:"applicability" json:"applicability"`
	Justification string              `yaml:"justification,omitempty" json:"justification,omitempty"`
	ApprovedBy    string              `yaml:"approved_by,omitempty" json:"approved_by,omitempty"`
	ReviewedAt    string              `yaml:"reviewed_at,omitempty" json:"reviewed_at,omitempty"`
	VerifiedBy    string              `yaml:"verified_by,omitempty" json:"verified_by,omitempty"`
	VerifiedAt    string              `yaml:"verified_at,omitempty" json:"verified_at,omitempty"`
}

// ImpactDimensions breaks down impact across five organisational dimensions (1..5 each).
type ImpactDimensions struct {
	Confidentiality int `yaml:"confidentiality,omitempty" json:"confidentiality,omitempty"`
	Integrity       int `yaml:"integrity,omitempty" json:"integrity,omitempty"`
	Availability    int `yaml:"availability,omitempty" json:"availability,omitempty"`
	Legal           int `yaml:"legal,omitempty" json:"legal,omitempty"`
	Operational     int `yaml:"operational,omitempty" json:"operational,omitempty"`
}

// Values returns all non-zero dimension scores.
func (d ImpactDimensions) Values() []int {
	candidates := []int{d.Confidentiality, d.Integrity, d.Availability, d.Legal, d.Operational}
	var out []int
	for _, v := range candidates {
		if v > 0 {
			out = append(out, v)
		}
	}
	return out
}

// Max returns the maximum non-zero dimension score (0 if none set).
func (d ImpactDimensions) Max() int {
	maxVal := 0
	for _, v := range d.Values() {
		if v > maxVal {
			maxVal = v
		}
	}
	return maxVal
}

// Risk represents an organisational risk in risks.yaml.
type Risk struct {
	ID                   string               `yaml:"id" json:"id"`
	Title                string               `yaml:"title" json:"title"`
	Description          string               `yaml:"description,omitempty" json:"description,omitempty"`
	Owner                string               `yaml:"owner" json:"owner"`
	AssetIDs             []string             `yaml:"asset_ids,omitempty" json:"asset_ids,omitempty"`
	AnnexAIDs            []string             `yaml:"annex_a_ids,omitempty" json:"annex_a_ids,omitempty"`
	MitigatingControlIDs []string             `yaml:"mitigating_control_ids,omitempty" json:"mitigating_control_ids,omitempty"`
	Threat               string               `yaml:"threat" json:"threat"`
	Vulnerability        string               `yaml:"vulnerability" json:"vulnerability"`
	Likelihood           int                  `yaml:"likelihood" json:"likelihood"`
	Impact               int                  `yaml:"impact" json:"impact"`
	ImpactDimensions     ImpactDimensions     `yaml:"impact_dimensions,omitempty" json:"impact_dimensions,omitempty"`
	Rationale            string               `yaml:"rationale" json:"rationale"`
	ApprovedBy           string               `yaml:"approved_by,omitempty" json:"approved_by,omitempty"`
	ReviewedAt           string               `yaml:"reviewed_at,omitempty" json:"reviewed_at,omitempty"`
	LifecycleStatus      LifecycleStatus      `yaml:"lifecycle_status" json:"lifecycle_status"`
	Transition           *LifecycleTransition `yaml:"transition,omitempty" json:"transition,omitempty"`
}

// DerivedImpact resolves the effective impact under policy without allowing
// conflicting explicit impact and dimension-derived impact.
func (r Risk) DerivedImpact(policy RiskMatrixPolicy) (int, error) {
	return resolveImpact(r.Impact, r.ImpactDimensions, policy)
}

// InherentScore derives likelihood x impact under policy.
func (r Risk) InherentScore(policy RiskMatrixPolicy) (int, error) {
	if r.Likelihood < 1 || r.Likelihood > policy.LikelihoodMax {
		return 0, fmt.Errorf("risk %s: likelihood %d out of range 1..%d", r.ID, r.Likelihood, policy.LikelihoodMax)
	}
	imp, err := r.DerivedImpact(policy)
	if err != nil {
		return 0, fmt.Errorf("risk %s: %w", r.ID, err)
	}
	return r.Likelihood * imp, nil
}

// EffectivenessAssessmentRecord preserves a historical effectiveness review entry.
type EffectivenessAssessmentRecord struct {
	Status     TreatmentEffectivenessStatus `yaml:"status" json:"status"`
	VerifiedBy string                       `yaml:"verified_by" json:"verified_by"`
	VerifiedAt string                       `yaml:"verified_at" json:"verified_at"`
	Notes      string                       `yaml:"notes,omitempty" json:"notes,omitempty"`
	Evidence   []Evidence                   `yaml:"evidence,omitempty" json:"evidence,omitempty"`
}

// TreatmentDecision represents a Stage 4 treatment decision in treatments.yaml.
type TreatmentDecision struct {
	ID                         string                          `yaml:"id" json:"id"`
	RiskID                     string                          `yaml:"risk_id" json:"risk_id"`
	FindingIDs                 []string                        `yaml:"finding_ids,omitempty" json:"finding_ids,omitempty"`
	Option                     TreatmentOption                 `yaml:"option" json:"option"`
	DecisionStatus             TreatmentDecisionStatus         `yaml:"decision_status" json:"decision_status"`
	ImplementationStatus       TreatmentImplementationStatus   `yaml:"implementation_status" json:"implementation_status"`
	EffectivenessStatus        TreatmentEffectivenessStatus    `yaml:"effectiveness_status" json:"effectiveness_status"`
	EffectivenessHistory       []EffectivenessAssessmentRecord `yaml:"effectiveness_history,omitempty" json:"effectiveness_history,omitempty"`
	EffectivenessVerifiedBy    string                          `yaml:"effectiveness_verified_by,omitempty" json:"effectiveness_verified_by,omitempty"`
	EffectivenessVerifiedAt    string                          `yaml:"effectiveness_verified_at,omitempty" json:"effectiveness_verified_at,omitempty"`
	EffectivenessNotes         string                          `yaml:"effectiveness_notes,omitempty" json:"effectiveness_notes,omitempty"`
	EffectivenessEvidence      []Evidence                      `yaml:"effectiveness_evidence,omitempty" json:"effectiveness_evidence,omitempty"`
	Action                     string                          `yaml:"action" json:"action"`
	Owner                      string                          `yaml:"owner" json:"owner"`
	ApprovalAuthority          string                          `yaml:"approval_authority,omitempty" json:"approval_authority,omitempty"`
	ApprovedBy                 string                          `yaml:"approved_by,omitempty" json:"approved_by,omitempty"`
	ApprovedAt                 string                          `yaml:"approved_at,omitempty" json:"approved_at,omitempty"`
	Justification              string                          `yaml:"justification,omitempty" json:"justification,omitempty"`
	Resources                  string                          `yaml:"resources,omitempty" json:"resources,omitempty"`
	TargetDate                 string                          `yaml:"target_date,omitempty" json:"target_date,omitempty"`
	Dependencies               []string                        `yaml:"dependencies,omitempty" json:"dependencies,omitempty"`
	ExpectedEvidence           string                          `yaml:"expected_evidence,omitempty" json:"expected_evidence,omitempty"`
	SuccessCriteria            string                          `yaml:"success_criteria,omitempty" json:"success_criteria,omitempty"`
	ResidualLikelihood         int                             `yaml:"residual_likelihood" json:"residual_likelihood"`
	ResidualImpact             int                             `yaml:"residual_impact" json:"residual_impact"`
	ResidualImpactDimensions   ImpactDimensions                `yaml:"residual_impact_dimensions,omitempty" json:"residual_impact_dimensions,omitempty"`
	ResidualRationale          string                          `yaml:"residual_rationale,omitempty" json:"residual_rationale,omitempty"`
	ReceivingParty             string                          `yaml:"receiving_party,omitempty" json:"receiving_party,omitempty"`
	TransferMechanismRef       string                          `yaml:"transfer_mechanism_ref,omitempty" json:"transfer_mechanism_ref,omitempty"`
	RetainedObligations        []string                        `yaml:"retained_obligations,omitempty" json:"retained_obligations,omitempty"`
	UnmetPreconditions         []string                        `yaml:"unmet_preconditions,omitempty" json:"unmet_preconditions,omitempty"`
	ReviewByDate               string                          `yaml:"review_by_date,omitempty" json:"review_by_date,omitempty"`
	ExceptionApprovedBy        string                          `yaml:"exception_approved_by,omitempty" json:"exception_approved_by,omitempty"`
	ExceptionRationale         string                          `yaml:"exception_rationale,omitempty" json:"exception_rationale,omitempty"`
	ConsultantPriorityOverride string                          `yaml:"consultant_priority_override,omitempty" json:"consultant_priority_override,omitempty"`
	OverrideRationale          string                          `yaml:"override_rationale,omitempty" json:"override_rationale,omitempty"`
}

// ResidualScore derives residual_likelihood x residual_impact under policy.
func (t TreatmentDecision) ResidualScore(policy RiskMatrixPolicy) (int, error) {
	if t.ResidualLikelihood < 1 || t.ResidualLikelihood > policy.LikelihoodMax {
		return 0, fmt.Errorf("treatment %s: residual_likelihood %d out of range 1..%d", t.ID, t.ResidualLikelihood, policy.LikelihoodMax)
	}
	imp, err := resolveImpact(t.ResidualImpact, t.ResidualImpactDimensions, policy)
	if err != nil {
		return 0, fmt.Errorf("treatment %s: %w", t.ID, err)
	}
	return t.ResidualLikelihood * imp, nil
}

// ReassessEffectiveness updates EffectivenessStatus while preserving the previous
// assessment in EffectivenessHistory.
func (t *TreatmentDecision) ReassessEffectiveness(next TreatmentEffectivenessStatus, verifiedBy, verifiedAt, notes string) error {
	if !CanReassessEffectiveness(t.EffectivenessStatus, next) {
		return fmt.Errorf("invalid effectiveness reassessment %q -> %q", t.EffectivenessStatus, next)
	}
	if verifiedBy == "" || verifiedAt == "" {
		return fmt.Errorf("effectiveness reassessment requires verified_by and verified_at")
	}
	if t.EffectivenessStatus != TreatEffUnassessed {
		t.EffectivenessHistory = append(t.EffectivenessHistory, EffectivenessAssessmentRecord{
			Status:     t.EffectivenessStatus,
			VerifiedBy: t.EffectivenessVerifiedBy,
			VerifiedAt: t.EffectivenessVerifiedAt,
			Notes:      t.EffectivenessNotes,
			Evidence:   append([]Evidence(nil), t.EffectivenessEvidence...),
		})
	}
	t.EffectivenessStatus = next
	t.EffectivenessVerifiedBy = verifiedBy
	t.EffectivenessVerifiedAt = verifiedAt
	t.EffectivenessNotes = notes
	t.EffectivenessEvidence = nil // old evidence cannot silently substantiate a new effectiveness assessment
	return nil
}

func resolveImpact(explicit int, dims ImpactDimensions, policy RiskMatrixPolicy) (int, error) {
	for _, v := range dims.Values() {
		if v < 1 || v > policy.ImpactMax {
			return 0, fmt.Errorf("impact dimension %d out of range 1..%d", v, policy.ImpactMax)
		}
	}
	maxDim := dims.Max()
	switch policy.ImpactAggregation {
	case ImpactAggMaxDimension:
		if maxDim > 0 {
			if explicit > 0 && explicit != maxDim {
				return 0, fmt.Errorf("explicit impact %d disagrees with max dimension %d under %s", explicit, maxDim, policy.ImpactAggregation)
			}
			return maxDim, nil
		}
		if explicit < 1 || explicit > policy.ImpactMax {
			return 0, fmt.Errorf("impact %d out of range 1..%d", explicit, policy.ImpactMax)
		}
		return explicit, nil
	case ImpactAggExplicit:
		if explicit < 1 || explicit > policy.ImpactMax {
			return 0, fmt.Errorf("impact %d out of range 1..%d", explicit, policy.ImpactMax)
		}
		return explicit, nil
	default:
		return 0, fmt.Errorf("unsupported impact_aggregation %q", policy.ImpactAggregation)
	}
}

// AssessmentRun represents a single historical execution snapshot metadata record.
type AssessmentRun struct {
	AssessmentID     string              `json:"assessment_id"`
	StartedAt        string              `json:"started_at"`
	CompletedAt      string              `json:"completed_at"`
	Actor            string              `json:"actor"`
	WorkspaceHash    string              `json:"workspace_hash"`
	RunHash          string              `json:"run_hash"`
	CatalogueVersion string              `json:"catalogue_version"`
	CatalogueSHA256  string              `json:"catalogue_sha256"`
	SchemaVersion    string              `json:"schema_version"`
	EngineVersion    string              `json:"engine_version"`
	RiskMatrixID     string              `json:"risk_matrix_id"`
	RiskMatrixVer    string              `json:"risk_matrix_version"`
	Status           AssessmentRunStatus `json:"status"`
}

// ComplianceFinding connects Annex A requirement, applicability, implementation,
// confidence, evidence, risks, and treatment decisions for a specific AssessmentRun.
type ComplianceFinding struct {
	ID                          string                  `json:"id"`
	AssessmentID                string                  `json:"assessment_id"`
	AnnexAID                    string                  `json:"annex_a_id"`
	ApplicabilityDecisionStatus ApplicabilityStatus     `json:"applicability_decision_status"`
	ApplicabilityConfidence     ApplicabilityConfidence `json:"applicability_confidence"`
	ImplementationStatus        ImplementationStatus    `json:"implementation_status"`
	AssessmentConfidence        AssessmentConfidence    `json:"assessment_confidence"`
	RiskDisposition             RiskDisposition         `json:"risk_disposition"`
	ControlIDs                  []string                `json:"control_ids,omitempty"`
	BundleIDs                   []string                `json:"bundle_ids,omitempty"`
	DirectAssessmentIDs         []string                `json:"direct_assessment_ids,omitempty"`
	EvidenceIDs                 []string                `json:"evidence_ids,omitempty"`
	RiskIDs                     []string                `json:"risk_ids,omitempty"`
	TreatmentIDs                []string                `json:"treatment_ids,omitempty"`
	Provenance                  string                  `json:"provenance"`
}
