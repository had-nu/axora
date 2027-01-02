// Package validate implements structural, referential, lifecycle, and
// accountability validation over an Axora domain workspace.
package validate

import (
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/had-nu/axora/internal/catalog"
	"github.com/had-nu/axora/internal/domain"
)

// ValidationIssue represents one structural error or accountability finding.
type ValidationIssue struct {
	Code    string `json:"code"`
	Entity  string `json:"entity"`
	ID      string `json:"id,omitempty"`
	Message string `json:"message"`
}

// Report separates blocking structural/referential errors (exit 2) from
// accountability gaps (reported in normal mode; exit 3 in --strict mode).
type Report struct {
	StructuralErrors   []ValidationIssue `json:"structural_errors"`
	AccountabilityGaps []ValidationIssue `json:"accountability_gaps"`
}

// HasStructuralErrors reports whether any blocking schema/referential/integrity error exists.
func (r Report) HasStructuralErrors() bool {
	return len(r.StructuralErrors) > 0
}

// HasAccountabilityGaps reports whether any accountability gap was detected.
func (r Report) HasAccountabilityGaps() bool {
	return len(r.AccountabilityGaps) > 0
}

// ValidateWorkspace runs all structural, referential, lifecycle, matrix, and
// accountability checks on ws against cat.
func ValidateWorkspace(ws domain.Workspace, cat *catalog.Catalogue) Report {
	var rep Report
	addErr := func(code, entity, id, msg string) {
		rep.StructuralErrors = append(rep.StructuralErrors, ValidationIssue{
			Code: code, Entity: entity, ID: id, Message: msg,
		})
	}
	addAcc := func(code, entity, id, msg string) {
		rep.AccountabilityGaps = append(rep.AccountabilityGaps, ValidationIssue{
			Code: code, Entity: entity, ID: id, Message: msg,
		})
	}

	if cat == nil {
		addErr("catalogue_missing", "catalogue", "", "catalogue must not be nil")
		return rep
	}

	if ws.Config.Framework != "" && ws.Config.Framework != cat.CatalogueID {
		addErr("unsupported_framework", "config", ws.Config.Framework,
			fmt.Sprintf("unsupported framework %q (expected %q)", ws.Config.Framework, cat.CatalogueID))
	}
	if err := ws.Config.RiskMatrix.Validate(); err != nil {
		addErr("invalid_risk_matrix", "config", ws.Config.RiskMatrix.MatrixID, err.Error())
	}
	if err := ws.Config.AuthorityPolicy.Validate(); err != nil {
		addErr("invalid_authority_policy", "config", "", err.Error())
	}

	profiles := map[string]bool{}
	for _, p := range ws.Config.Profiles {
		if strings.TrimSpace(p.ID) == "" || p.ID == "all" || profiles[p.ID] || strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Scope) == "" || len(p.ControlIDs) == 0 {
			addErr("invalid_profile", "profile", p.ID, "profile requires a unique non-reserved id, name, scope and non-empty control_ids")
		}
		profiles[p.ID] = true
		ids := map[string]bool{}
		for _, id := range p.ControlIDs {
			if !cat.Has(id) || ids[id] {
				addErr("invalid_profile_control", "profile", p.ID, fmt.Sprintf("unknown or duplicate control %q", id))
			}
			ids[id] = true
		}
	}

	// Index tombstones and detect duplicates.
	closedIDs := make(map[string]domain.LifecycleTombstone)
	for _, tb := range ws.Tombstones {
		if !tb.EntityType.IsValid() {
			addErr("invalid_tombstone_type", "tombstone", tb.EntityID, fmt.Sprintf("invalid entity_type %q", tb.EntityType))
			continue
		}
		if tb.EntityID == "" || tb.Reason == "" || tb.Actor == "" || tb.TransitionedAt == "" {
			addErr("incomplete_tombstone", "tombstone", tb.EntityID, "tombstone requires entity_id, reason, actor, and transitioned_at")
			continue
		}
		if !isValidDate(tb.TransitionedAt) {
			addErr("invalid_date", "tombstone", tb.EntityID, fmt.Sprintf("invalid transitioned_at date %q", tb.TransitionedAt))
		}
		tr := domain.LifecycleTransition{Reason: tb.Reason, Actor: tb.Actor, TransitionedAt: tb.TransitionedAt}
		if tb.FinalStatus == domain.LifecycleActive || tb.FinalStatus == domain.LifecycleOpen || domain.ValidateEntityLifecycle(tb.EntityType, tb.FinalStatus, &tr) != nil {
			addErr("invalid_tombstone_status", "tombstone", tb.EntityID, "tombstone must record a valid terminal lifecycle state")
		}
		key := fmt.Sprintf("%s:%s", tb.EntityType, tb.EntityID)
		if _, dup := closedIDs[key]; dup {
			addErr("duplicate_tombstone", "tombstone", tb.EntityID, fmt.Sprintf("duplicate tombstone for %s", key))
		}
		closedIDs[key] = tb
	}

	// Validate controls first so assets, mappings, bundles, and risks can reference them.
	controlIDs := make(map[string]domain.ExistingControl)
	for _, c := range ws.Controls {
		if c.ID == "" || c.Name == "" {
			addErr("missing_required_field", "control", c.ID, "control requires id and name")
			continue
		}
		if _, dup := controlIDs[c.ID]; dup {
			addErr("duplicate_id", "control", c.ID, "duplicate control id")
		}
		if _, closed := closedIDs[fmt.Sprintf("%s:%s", domain.EntityControl, c.ID)]; closed && c.LifecycleStatus == domain.LifecycleActive {
			addErr("closed_id_reused_detected", "control", c.ID, "active control reuses previously tombstoned id")
		}
		if err := domain.ValidateEntityLifecycle(domain.EntityControl, c.LifecycleStatus, c.Transition); err != nil {
			addErr("invalid_lifecycle", "control", c.ID, err.Error())
		}
		if c.Transition != nil && !isValidDate(c.Transition.TransitionedAt) {
			addErr("invalid_date", "control", c.ID, fmt.Sprintf("invalid transition date %q", c.Transition.TransitionedAt))
		}
		if c.Implemented.Maturity != 0 && (c.Implemented.Maturity < 1 || c.Implemented.Maturity > 5) {
			addErr("out_of_range", "control", c.ID, fmt.Sprintf("maturity %d out of range 1..5", c.Implemented.Maturity))
		}
		if c.Implemented.Effectiveness != "" && !c.Implemented.Effectiveness.IsValid() {
			addErr("invalid_enum", "control", c.ID, fmt.Sprintf("invalid effectiveness %q", c.Implemented.Effectiveness))
		}
		if c.Owner == "" {
			addAcc("accountability_gap", "control", c.ID, "control missing owner")
		}
		validateEvidences("control", c.ID, c.Evidences, addErr)
		controlIDs[c.ID] = c
	}

	// Validate assets.
	assetIDs := make(map[string]domain.Asset)
	for _, a := range ws.Assets {
		if a.ID == "" || a.Name == "" {
			addErr("missing_required_field", "asset", a.ID, "asset requires id and name")
			continue
		}
		if _, dup := assetIDs[a.ID]; dup {
			addErr("duplicate_id", "asset", a.ID, "duplicate asset id")
		}
		if _, closed := closedIDs[fmt.Sprintf("%s:%s", domain.EntityAsset, a.ID)]; closed && a.LifecycleStatus == domain.LifecycleActive {
			addErr("closed_id_reused_detected", "asset", a.ID, "active asset reuses previously tombstoned id")
		}
		if !a.Type.IsValid() {
			addErr("invalid_enum", "asset", a.ID, fmt.Sprintf("invalid asset type %q", a.Type))
		}
		if a.Criticality < 1 || a.Criticality > 5 {
			addErr("out_of_range", "asset", a.ID, fmt.Sprintf("criticality %d out of range 1..5", a.Criticality))
		}
		if err := domain.ValidateEntityLifecycle(domain.EntityAsset, a.LifecycleStatus, a.Transition); err != nil {
			addErr("invalid_lifecycle", "asset", a.ID, err.Error())
		}
		for _, cid := range a.ApplicableControls {
			if _, ok := controlIDs[cid]; !ok && !cat.Has(cid) {
				addErr("broken_reference", "asset", a.ID, fmt.Sprintf("applicable_control %q not found in controls or Annex A", cid))
			}
		}
		if a.Owner == "" {
			addAcc("accountability_gap", "asset", a.ID, "asset missing owner")
		}
		assetIDs[a.ID] = a
	}

	// Validate mappings.
	mappingIDs := make(map[string]bool)
	confirmedPairs := make(map[string]bool)
	pairStatuses := map[string]domain.MappingStatus{}
	for _, m := range ws.Mappings {
		if m.MappingID == "" || m.ControlID == "" || m.AnnexAID == "" {
			addErr("missing_required_field", "mapping", m.MappingID, "mapping requires mapping_id, control_id, and annex_a_id")
			continue
		}
		if mappingIDs[m.MappingID] {
			addErr("duplicate_id", "mapping", m.MappingID, "duplicate mapping_id")
		}
		mappingIDs[m.MappingID] = true

		if _, ok := controlIDs[m.ControlID]; !ok {
			addErr("broken_reference", "mapping", m.MappingID, fmt.Sprintf("control_id %q not found", m.ControlID))
		}
		if !cat.Has(m.AnnexAID) {
			addErr("broken_reference", "mapping", m.MappingID, fmt.Sprintf("annex_a_id %q not found in catalogue", m.AnnexAID))
		}
		if !m.Status.IsValid() {
			addErr("invalid_enum", "mapping", m.MappingID, fmt.Sprintf("invalid mapping status %q", m.Status))
		}
		if !m.Source.IsValid() {
			addErr("invalid_enum", "mapping", m.MappingID, fmt.Sprintf("invalid mapping source %q", m.Source))
		}
		if (m.Status == domain.MappingConfirmed || m.Status == domain.MappingRejected) &&
			(m.ReviewedBy == "" || m.ReviewedAt == "" || m.Rationale == "") {
			addAcc("accountability_gap", "mapping", m.MappingID, "confirmed or rejected mapping missing reviewed_by, reviewed_at, or rationale")
		}
		if m.ReviewedAt != "" && !isValidDate(m.ReviewedAt) {
			addErr("invalid_date", "mapping", m.MappingID, fmt.Sprintf("invalid reviewed_at date %q", m.ReviewedAt))
		}
		seenCriteria := map[string]bool{}
		refs := map[string]bool{}
		for _, ev := range controlIDs[m.ControlID].Evidences {
			refs[ev.ID] = true
		}
		for _, cr := range m.Criteria {
			if cr.ID == "" || cr.Description == "" || seenCriteria[cr.ID] {
				addErr("invalid_criterion", "mapping", m.MappingID, "each criterion requires a unique id and description")
			}
			seenCriteria[cr.ID] = true
			if !cr.EvaluationState.IsValid() {
				addErr("invalid_criterion", "mapping", m.MappingID, "invalid evaluation_state")
			}
			if cr.EvaluationState == domain.CriterionUnmet && !cr.FailureOutcome.IsValid() {
				addErr("invalid_criterion", "mapping", m.MappingID, "unmet criterion requires gap or partial failure_outcome")
			}
			for _, id := range cr.EvidenceIDs {
				if !refs[id] {
					addErr("broken_reference", "mapping", m.MappingID, fmt.Sprintf("criterion evidence %q not found in mapped control", id))
				}
			}
		}
		key := m.ControlID + "|" + m.AnnexAID
		if prior, ok := pairStatuses[key]; ok {
			addErr("duplicate_mapping_pair", "mapping", m.MappingID, fmt.Sprintf("pair already declared with status %q", prior))
		}
		pairStatuses[key] = m.Status
		if m.Status == domain.MappingConfirmed {
			confirmedPairs[m.ControlID+"|"+m.AnnexAID] = true
		}
	}

	// Validate ControlImplementationBundles.
	bundleIDs := make(map[string]bool)
	for _, b := range ws.Bundles {
		if b.BundleID == "" || b.AnnexAID == "" {
			addErr("missing_required_field", "bundle", b.BundleID, "bundle requires bundle_id and annex_a_id")
			continue
		}
		if bundleIDs[b.BundleID] {
			addErr("duplicate_id", "bundle", b.BundleID, "duplicate bundle_id")
		}
		bundleIDs[b.BundleID] = true
		if _, closed := closedIDs[fmt.Sprintf("%s:%s", domain.EntityBundle, b.BundleID)]; closed && b.LifecycleStatus == domain.LifecycleActive {
			addErr("closed_id_reused_detected", "bundle", b.BundleID, "active bundle reuses previously tombstoned id")
		}
		if !cat.Has(b.AnnexAID) {
			addErr("broken_reference", "bundle", b.BundleID, fmt.Sprintf("annex_a_id %q not found", b.AnnexAID))
		}
		if err := domain.ValidateEntityLifecycle(domain.EntityBundle, b.LifecycleStatus, b.Transition); err != nil {
			addErr("invalid_lifecycle", "bundle", b.BundleID, err.Error())
		}
		if !b.FailureOutcome.IsValid() {
			addErr("invalid_enum", "bundle", b.BundleID, fmt.Sprintf("invalid failure_outcome %q (must be gap or partial)", b.FailureOutcome))
		}
		if len(b.RequiredRoles) == 0 || len(b.Members) < 2 || len(b.BundleCriteria) == 0 {
			addErr("incomplete_bundle_definition", "bundle", b.BundleID, "bundle requires required_roles, at least 2 members, and explicit bundle_criteria")
		}
		reqRoles := make(map[domain.BundleRole]bool)
		for _, r := range b.RequiredRoles {
			if !r.IsValid() {
				addErr("invalid_enum", "bundle", b.BundleID, fmt.Sprintf("invalid required_role %q", r))
			}
			reqRoles[r] = true
		}
		seenMembers := map[string]bool{}
		for _, mem := range b.Members {
			if seenMembers[mem.ControlID] {
				addErr("duplicate_bundle_member", "bundle", b.BundleID, "member control must be distinct")
			}
			seenMembers[mem.ControlID] = true
			if !reqRoles[mem.Role] {
				addErr("invalid_bundle_role", "bundle", b.BundleID, "member role not declared as required")
			}
			if !mem.Role.IsValid() {
				addErr("invalid_enum", "bundle", b.BundleID, fmt.Sprintf("invalid member role %q", mem.Role))
			}
			if _, ok := controlIDs[mem.ControlID]; !ok {
				addErr("broken_reference", "bundle", b.BundleID, fmt.Sprintf("member control_id %q not found", mem.ControlID))
			} else if !confirmedPairs[mem.ControlID+"|"+b.AnnexAID] {
				addErr("unconfirmed_bundle_member", "bundle", b.BundleID, fmt.Sprintf("member control %q lacks confirmed mapping to %s", mem.ControlID, b.AnnexAID))
			}
		}
		seenBundleCriteria := map[string]bool{}
		for _, cr := range b.BundleCriteria {
			if seenBundleCriteria[cr.CriterionID] {
				addErr("duplicate_criterion", "bundle", b.BundleID, "duplicate bundle criterion id")
			}
			seenBundleCriteria[cr.CriterionID] = true
			if cr.CriterionID == "" || cr.Description == "" {
				addErr("missing_required_field", "bundle", b.BundleID, "bundle criterion requires criterion_id and description")
			}
			if !reqRoles[cr.TargetRole] {
				addErr("broken_reference", "bundle", b.BundleID, fmt.Sprintf("criterion %q targets role %q not in required_roles", cr.CriterionID, cr.TargetRole))
			}
			if !cr.EvaluationState.IsValid() {
				addErr("invalid_enum", "bundle", b.BundleID, fmt.Sprintf("criterion %q has invalid evaluation_state %q", cr.CriterionID, cr.EvaluationState))
			}
			for _, ref := range cr.EvidenceRefs {
				eligible := false
				for _, mem := range b.Members {
					if mem.ControlID == ref.ControlID && mem.Role == cr.TargetRole {
						for _, ev := range controlIDs[mem.ControlID].Evidences {
							if ev.ID == ref.EvidenceID {
								eligible = true
							}
						}
					}
				}
				if !eligible {
					addErr("broken_reference", "bundle", b.BundleID, fmt.Sprintf("criterion %q evidence %s/%s is not from its target role", cr.CriterionID, ref.ControlID, ref.EvidenceID))
				}
			}
			if cr.FailureOutcome != "" && !cr.FailureOutcome.IsValid() {
				addErr("invalid_enum", "bundle", b.BundleID, fmt.Sprintf("criterion %q has invalid failure_outcome %q", cr.CriterionID, cr.FailureOutcome))
			}
		}
		if b.Owner == "" || b.ConfirmedBy == "" || b.ConfirmedAt == "" || b.Rationale == "" {
			addAcc("accountability_gap", "bundle", b.BundleID, "bundle missing owner, confirmed_by, confirmed_at, or rationale")
		}
	}

	// Validate DirectAssessments.
	directIDs := make(map[string]bool)
	for _, da := range ws.DirectAssessments {
		if da.ID == "" || da.AnnexAID == "" {
			addErr("missing_required_field", "direct_assessment", da.ID, "direct assessment requires id and annex_a_id")
			continue
		}
		if directIDs[da.ID] {
			addErr("duplicate_id", "direct_assessment", da.ID, "duplicate direct assessment id")
		}
		directIDs[da.ID] = true
		if _, closed := closedIDs[fmt.Sprintf("%s:%s", domain.EntityDirectAssessment, da.ID)]; closed && da.LifecycleStatus == domain.LifecycleActive {
			addErr("closed_id_reused_detected", "direct_assessment", da.ID, "active direct assessment reuses previously tombstoned id")
		}
		if !cat.Has(da.AnnexAID) {
			addErr("broken_reference", "direct_assessment", da.ID, fmt.Sprintf("annex_a_id %q not found", da.AnnexAID))
		}
		if !da.Conclusion.IsValid() {
			addErr("invalid_enum", "direct_assessment", da.ID, fmt.Sprintf("invalid conclusion %q", da.Conclusion))
		}
		if da.Observation == "" {
			addErr("missing_required_field", "direct_assessment", da.ID, "direct assessment requires non-empty observation")
		}
		if err := domain.ValidateEntityLifecycle(domain.EntityDirectAssessment, da.LifecycleStatus, da.Transition); err != nil {
			addErr("invalid_lifecycle", "direct_assessment", da.ID, err.Error())
		}
		if !isValidDate(da.AssessedAt) {
			addErr("invalid_date", "direct_assessment", da.ID, fmt.Sprintf("invalid assessed_at date %q", da.AssessedAt))
		}
		if da.ValidUntil != "" && !isValidDate(da.ValidUntil) {
			addErr("invalid_date", "direct_assessment", da.ID, fmt.Sprintf("invalid valid_until date %q", da.ValidUntil))
		}
		if da.AssessedBy == "" {
			addAcc("accountability_gap", "direct_assessment", da.ID, "direct assessment missing assessed_by")
		}
		validateEvidences("direct_assessment", da.ID, da.SupportingEvidenceRefs, addErr)
	}
	for _, da := range ws.DirectAssessments {
		if da.SupersededBy != "" && !directIDs[da.SupersededBy] {
			addErr("broken_reference", "direct_assessment", da.ID, fmt.Sprintf("superseded_by %q not found", da.SupersededBy))
		}
	}

	// Validate SoA entries.
	soaSeen := make(map[string]bool)
	for _, s := range ws.SoA {
		if !cat.Has(s.AnnexAID) {
			addErr("broken_reference", "soa", s.AnnexAID, fmt.Sprintf("annex_a_id %q not found in catalogue", s.AnnexAID))
		}
		if soaSeen[s.AnnexAID] {
			addErr("duplicate_id", "soa", s.AnnexAID, "duplicate SoA entry")
		}
		soaSeen[s.AnnexAID] = true
		if !s.Applicability.IsValid() {
			addErr("invalid_enum", "soa", s.AnnexAID, fmt.Sprintf("invalid applicability %q", s.Applicability))
		}
		if s.Applicability == domain.ApplicabilityExcluded && (s.Justification == "" || s.ApprovedBy == "" || s.ReviewedAt == "") {
			addAcc("unjustified_exclusion", "soa", s.AnnexAID, "excluded SoA entry missing justification, approved_by, or reviewed_at")
		}
		if s.ReviewedAt != "" && !isValidDate(s.ReviewedAt) {
			addErr("invalid_date", "soa", s.AnnexAID, fmt.Sprintf("invalid reviewed_at date %q", s.ReviewedAt))
		}
		if s.VerifiedAt != "" && !isValidDate(s.VerifiedAt) {
			addErr("invalid_date", "soa", s.AnnexAID, fmt.Sprintf("invalid verified_at date %q", s.VerifiedAt))
		}
	}

	// Validate Risks.
	riskIDs := make(map[string]domain.Risk)
	for _, r := range ws.Risks {
		if r.ID == "" || r.Title == "" {
			addErr("missing_required_field", "risk", r.ID, "risk requires id and title")
			continue
		}
		if _, dup := riskIDs[r.ID]; dup {
			addErr("duplicate_id", "risk", r.ID, "duplicate risk id")
		}
		if _, closed := closedIDs[fmt.Sprintf("%s:%s", domain.EntityRisk, r.ID)]; closed && r.LifecycleStatus == domain.LifecycleOpen {
			addErr("closed_id_reused_detected", "risk", r.ID, "open risk reuses previously tombstoned id")
		}
		if err := domain.ValidateEntityLifecycle(domain.EntityRisk, r.LifecycleStatus, r.Transition); err != nil {
			addErr("invalid_lifecycle", "risk", r.ID, err.Error())
		}
		if _, err := r.InherentScore(ws.Config.RiskMatrix); err != nil {
			addErr("invalid_risk_score", "risk", r.ID, err.Error())
		}
		for _, aid := range r.AssetIDs {
			if _, ok := assetIDs[aid]; !ok {
				addErr("broken_reference", "risk", r.ID, fmt.Sprintf("asset_id %q not found", aid))
			}
		}
		for _, cid := range r.AnnexAIDs {
			if !cat.Has(cid) {
				addErr("broken_reference", "risk", r.ID, fmt.Sprintf("annex_a_id %q not found", cid))
			}
		}
		for _, mid := range r.MitigatingControlIDs {
			if _, ok := controlIDs[mid]; !ok {
				addErr("broken_reference", "risk", r.ID, fmt.Sprintf("mitigating_control_id %q not found", mid))
			}
		}
		if r.Owner == "" {
			addAcc("accountability_gap", "risk", r.ID, "risk missing owner")
		}
		riskIDs[r.ID] = r
	}

	// Validate TreatmentDecisions.
	treatmentIDs := make(map[string]bool)
	for _, t := range ws.Treatments {
		if t.ID == "" || t.RiskID == "" {
			addErr("missing_required_field", "treatment", t.ID, "treatment requires id and risk_id")
			continue
		}
		if treatmentIDs[t.ID] {
			addErr("duplicate_id", "treatment", t.ID, "duplicate treatment id")
		}
		treatmentIDs[t.ID] = true
		for _, id := range t.FindingIDs {
			linked := false
			for _, cid := range riskIDs[t.RiskID].AnnexAIDs {
				if cid == id {
					linked = true
				}
			}
			if !cat.Has(id) || !linked {
				addErr("broken_reference", "treatment", t.ID, fmt.Sprintf("finding control %q is not explicitly linked to its risk", id))
			}
		}
		if _, ok := riskIDs[t.RiskID]; !ok {
			addErr("broken_reference", "treatment", t.ID, fmt.Sprintf("risk_id %q not found", t.RiskID))
		}
		if !t.Option.IsValid() || !t.DecisionStatus.IsValid() || !t.ImplementationStatus.IsValid() || !t.EffectivenessStatus.IsValid() {
			addErr("invalid_enum", "treatment", t.ID, "treatment has invalid option, decision_status, implementation_status, or effectiveness_status")
		}
		resScore, err := t.ResidualScore(ws.Config.RiskMatrix)
		if err != nil {
			addErr("invalid_risk_score", "treatment", t.ID, err.Error())
		}
		validateEvidences("treatment", t.ID, t.EffectivenessEvidence, addErr)
		for _, dateField := range []struct{ label, value string }{{"target_date", t.TargetDate}, {"review_by_date", t.ReviewByDate}, {"effectiveness_verified_at", t.EffectivenessVerifiedAt}} {
			if dateField.value != "" && !isValidDate(dateField.value) {
				addErr("invalid_date", "treatment", t.ID, fmt.Sprintf("invalid %s", dateField.label))
			}
		}
		if t.ConsultantPriorityOverride != "" {
			valid := false
			for _, band := range ws.Config.RiskMatrix.Bands {
				if band.Name == t.ConsultantPriorityOverride {
					valid = true
				}
			}
			if !valid || strings.TrimSpace(t.OverrideRationale) == "" {
				addAcc("invalid_priority_override", "treatment", t.ID, "priority override requires an existing band and rationale")
			}
		}
		if t.Owner == "" {
			addAcc("accountability_gap", "treatment", t.ID, "treatment missing owner")
		}
		if t.DecisionStatus == domain.DecisionApproved {
			requiredAuth := ws.Config.AuthorityPolicy.StandardApprovalAuthority
			if err == nil && resScore > ws.Config.RiskMatrix.RiskAppetiteMax && t.Option == domain.OptionAccept {
				requiredAuth = ws.Config.AuthorityPolicy.ExceptionApprovalAuthority
				if t.ExceptionApprovedBy == "" || t.ExceptionRationale == "" {
					addAcc("accountability_gap", "treatment", t.ID, "risk acceptance above risk_appetite_max requires exception_approved_by and exception_rationale")
				}
			}
			if !ws.Config.AuthorityPolicy.Authorises(t.ApprovalAuthority, requiredAuth) {
				addAcc("accountability_gap", "treatment", t.ID,
					fmt.Sprintf("approval_authority %q does not satisfy required authority %q", t.ApprovalAuthority, requiredAuth))
			}
			if t.ApprovedBy == "" || !isValidDate(t.ApprovedAt) {
				addAcc("accountability_gap", "treatment", t.ID, "approved treatment missing approved_by or valid approved_at")
			}
			if t.Option == domain.OptionAccept && (t.Justification == "" || !isValidDate(t.ReviewByDate) || t.ResidualRationale == "") {
				addAcc("accountability_gap", "treatment", t.ID, "accepted risk requires justification, review_by_date, and residual_rationale")
			}
			if t.Option == domain.OptionTransfer && (t.ReceivingParty == "" || t.TransferMechanismRef == "" || len(t.RetainedObligations) == 0 || t.ResidualRationale == "") {
				addAcc("accountability_gap", "treatment", t.ID, "transferred risk requires receiving_party, transfer_mechanism_ref, retained_obligations, and residual_rationale")
			}
		}
	}
	for _, t := range ws.Treatments {
		for _, dep := range t.Dependencies {
			if !treatmentIDs[dep] {
				if _, ok := controlIDs[dep]; !ok {
					addErr("broken_reference", "treatment", t.ID, fmt.Sprintf("dependency %q not found in treatments or controls", dep))
				}
			}
		}
	}

	graph := map[string][]string{}
	for _, t := range ws.Treatments {
		for _, dep := range t.Dependencies {
			if treatmentIDs[dep] {
				graph[t.ID] = append(graph[t.ID], dep)
			}
		}
	}
	visiting, visited := map[string]bool{}, map[string]bool{}
	var cycle func(string) bool
	cycle = func(id string) bool {
		if visiting[id] {
			return true
		}
		if visited[id] {
			return false
		}
		visiting[id] = true
		for _, dep := range graph[id] {
			if cycle(dep) {
				return true
			}
		}
		delete(visiting, id)
		visited[id] = true
		return false
	}
	for _, t := range ws.Treatments {
		if cycle(t.ID) {
			addErr("dependency_cycle", "treatment", t.ID, "treatment dependency cycle detected")
			break
		}
	}

	return rep
}

func validateEvidences(entity, ownerID string, evs []domain.Evidence, addErr func(string, string, string, string)) {
	seen := make(map[string]bool)
	for _, ev := range evs {
		if ev.ID == "" || ev.Type == "" || ev.Ref == "" {
			addErr("missing_required_field", entity, ownerID, "evidence requires id, type, and ref")
			continue
		}
		if seen[ev.ID] {
			addErr("duplicate_id", entity, ownerID, fmt.Sprintf("duplicate evidence id %q", ev.ID))
		}
		seen[ev.ID] = true
		if !ev.VerificationStatus.IsValid() {
			addErr("invalid_enum", entity, ownerID, fmt.Sprintf("evidence %q has invalid verification_status %q", ev.ID, ev.VerificationStatus))
		}
		if ev.CollectedAt != "" && !isValidDate(ev.CollectedAt) {
			addErr("invalid_date", entity, ownerID, fmt.Sprintf("evidence %q has invalid collected_at %q", ev.ID, ev.CollectedAt))
		}
		if ev.ExpectedSHA256 != "" {
			digest := strings.TrimPrefix(ev.ExpectedSHA256, "sha256:")
			if b, err := hex.DecodeString(digest); err != nil || len(b) != 32 || ev.LocalPath == "" {
				addErr("invalid_evidence_digest", entity, ownerID, "sha256 requires a 64-digit hexadecimal digest and local_path")
			}
		}
		if ev.MaxAgeDays < 0 {
			addErr("invalid_evidence_age", entity, ownerID, "max_age_days cannot be negative")
		}
		if ev.VerificationStatus == domain.VerificationVerified {
			if ev.VerifiedBy == "" || !isValidDate(ev.VerifiedAt) {
				addErr("invalid_verification", entity, ownerID, fmt.Sprintf("verified evidence %q requires verified_by and valid verified_at", ev.ID))
			}
		}
	}
}

func isValidDate(s string) bool {
	if s == "" {
		return false
	}
	_, err := time.Parse(domain.DateLayout, s)
	return err == nil
}
