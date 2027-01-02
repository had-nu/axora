package report

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"github.com/had-nu/axora/internal/ui"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/had-nu/axora/internal/domain"
)

type TreatmentView struct {
	Decision      domain.TreatmentDecision `json:"decision"`
	ResidualScore int                      `json:"declared_residual_score"`
	ResidualBand  string                   `json:"declared_residual_band"`
	ResidualBasis string                   `json:"residual_basis"`
	Disposition   domain.RiskDisposition   `json:"disposition"`
	Reason        string                   `json:"reason"`
}
type RiskRow struct {
	Risk          domain.Risk            `json:"risk"`
	InherentScore int                    `json:"inherent_score"`
	InherentBand  string                 `json:"inherent_band"`
	Disposition   domain.RiskDisposition `json:"disposition"`
	Treatments    []TreatmentView        `json:"treatments"`
}
type FindingRisk struct {
	ControlID            string                      `json:"control_id"`
	ImplementationStatus domain.ImplementationStatus `json:"implementation_status"`
	AssessmentConfidence domain.AssessmentConfidence `json:"assessment_confidence"`
	LinkedRiskIDs        []string                    `json:"linked_risk_ids"`
	Disposition          domain.RiskDisposition      `json:"risk_disposition"`
	Limitation           string                      `json:"limitation,omitempty"`
}
type RiskReport struct {
	Scope          string                    `json:"scope"`
	Profile        *domain.AssessmentProfile `json:"assessment_profile,omitempty"`
	SourceRun      string                    `json:"source_run_sha256"`
	AsOf           string                    `json:"as_of"`
	RiskMatrix     domain.RiskMatrixPolicy   `json:"risk_matrix"`
	Rows           []RiskRow                 `json:"risks"`
	Findings       []FindingRisk             `json:"finding_risk_links"`
	OutsideProfile int                       `json:"risks_outside_or_unlinked_to_profile"`
}

func aggregate(states []domain.RiskDisposition) domain.RiskDisposition {
	if len(states) == 0 {
		return domain.DispositionNone
	}
	for _, s := range states {
		if s == domain.DispositionOpen || s == domain.DispositionNone {
			return domain.DispositionOpen
		}
	}
	for _, s := range states {
		if s == domain.DispositionInProgress {
			return domain.DispositionInProgress
		}
	}
	for _, s := range states {
		if s != states[0] {
			return domain.DispositionMixedResolved
		}
	}
	return states[0]
}
func currentEffectiveness(t domain.TreatmentDecision, r Run) bool {
	if strings.TrimSpace(t.EffectivenessVerifiedBy) == "" || !decisionDate(t.EffectivenessVerifiedAt, r.AsOf) || t.EffectivenessVerifiedAt < t.ApprovedAt || strings.TrimSpace(t.EffectivenessNotes) == "" || strings.TrimSpace(t.SuccessCriteria) == "" {
		return false
	}
	asOf, err := time.Parse(domain.DateLayout, r.AsOf)
	if err != nil {
		return false
	}
	for _, e := range t.EffectivenessEvidence {
		fresh, _ := e.CheckFreshness(asOf, "", r.Inputs.Config.EvidencePolicy)
		if !fresh || !e.IsVerified() || !decisionDate(e.VerifiedAt, r.AsOf) || e.VerifiedAt < e.CollectedAt || e.VerifiedAt > t.EffectivenessVerifiedAt {
			continue
		}
		if e.LocalPath == "" {
			return true
		}
		for _, record := range r.EvidenceRegister {
			if record.OwnerType == "treatment" && record.OwnerID == t.ID && record.EvidenceID == e.ID && record.IntegrityStatus == "matched" {
				return true
			}
		}
	}
	return false
}
func treatmentView(t domain.TreatmentDecision, r Run) (TreatmentView, error) {
	policy := r.Inputs.Config.RiskMatrix
	score, err := t.ResidualScore(policy)
	if err != nil {
		return TreatmentView{}, err
	}
	band, err := policy.ClassifyScore(score)
	if err != nil {
		return TreatmentView{}, err
	}
	v := TreatmentView{Decision: t, ResidualScore: score, ResidualBand: band, ResidualBasis: "declared/planned; not automatically effective", Disposition: domain.DispositionOpen}
	if t.DecisionStatus != domain.DecisionApproved {
		v.Reason = "active decision not approved"
		return v, nil
	}
	if strings.TrimSpace(t.ApprovedBy) == "" || !decisionDate(t.ApprovedAt, r.AsOf) || strings.TrimSpace(t.Owner) == "" {
		v.Reason = "approval or accountable owner missing"
		return v, nil
	}
	required := r.Inputs.Config.AuthorityPolicy.StandardApprovalAuthority
	if t.Option == domain.OptionAccept && score > policy.RiskAppetiteMax {
		required = r.Inputs.Config.AuthorityPolicy.ExceptionApprovalAuthority
		if strings.TrimSpace(t.ExceptionApprovedBy) == "" || strings.TrimSpace(t.ExceptionRationale) == "" {
			v.Reason = "acceptance above appetite lacks documented exception"
			return v, nil
		}
	}
	if !r.Inputs.Config.AuthorityPolicy.Authorises(t.ApprovalAuthority, required) {
		v.Reason = "approval authority does not meet configured requirement"
		return v, nil
	}
	if strings.TrimSpace(t.ResidualRationale) == "" {
		v.Reason = "residual risk lacks rationale"
		return v, nil
	}
	if t.Option == domain.OptionAccept {
		if strings.TrimSpace(t.Justification) == "" || !validReviewDeadline(t.ReviewByDate, r.AsOf) {
			v.Reason = "acceptance lacks justification or has expired review window"
			return v, nil
		}
		v.Disposition = domain.DispositionAccepted
		v.ResidualBasis = "formally accepted declared residual risk"
		v.Reason = "authorised, justified and within review window"
		return v, nil
	}
	v.Disposition = domain.DispositionInProgress
	if t.ImplementationStatus != domain.TreatImplImplemented {
		v.Reason = "approved treatment not fully implemented"
		return v, nil
	}
	if len(t.UnmetPreconditions) > 0 {
		v.Reason = "unmet preconditions remain"
		return v, nil
	}
	if !currentEffectiveness(t, r) {
		v.Reason = "post-implementation outcome lacks current verified supporting evidence"
		return v, nil
	}
	if t.EffectivenessStatus != domain.TreatEffEffective {
		v.Reason = "latest effectiveness evaluation not effective"
		return v, nil
	}
	switch t.Option {
	case domain.OptionMitigate:
		v.Disposition = domain.DispositionMitigated
		v.Reason = "implementation and effectiveness recorded and supported"
	case domain.OptionTransfer:
		if t.ReceivingParty == "" || t.TransferMechanismRef == "" || len(t.RetainedObligations) == 0 {
			v.Reason = "transfer mechanism, receiving party or retained obligations missing"
			return v, nil
		}
		v.Disposition = domain.DispositionTransferred
		v.Reason = "implemented transfer and retained obligations recorded"
	case domain.OptionAvoid:
		v.Disposition = domain.DispositionAvoided
		v.Reason = "removal of risk-bearing activity recorded and supported"
	default:
		return v, fmt.Errorf("unknown treatment option %q", t.Option)
	}
	v.ResidualBasis = "assessor-validated declared residual risk; not calculated from control coverage"
	return v, nil
}
func validReviewDeadline(date, asOf string) bool {
	_, err := time.Parse(domain.DateLayout, date)
	return err == nil && date >= asOf
}

func BuildRisk(r Run) (RiskReport, error) {
	if !r.Verify() || r.Validation.HasStructuralErrors() {
		return RiskReport{}, fmt.Errorf("source run digest mismatch or structural errors")
	}
	if err := r.Inputs.Config.RiskMatrix.Validate(); err != nil {
		return RiskReport{}, err
	}
	p := RiskReport{Scope: r.ScopeLimit, Profile: r.Profile, SourceRun: r.RunHash, AsOf: r.AsOf, RiskMatrix: r.Inputs.Config.RiskMatrix}
	ids := map[string]bool{}
	for _, f := range r.Findings {
		ids[f.ID] = true
	}
	linked := map[string][]RiskRow{}
	for _, risk := range r.Inputs.Risks {
		included := r.Profile == nil
		for _, id := range risk.AnnexAIDs {
			if ids[id] {
				included = true
			}
		}
		if !included {
			p.OutsideProfile++
			continue
		}
		score, err := risk.InherentScore(p.RiskMatrix)
		if err != nil {
			return p, err
		}
		band, err := p.RiskMatrix.ClassifyScore(score)
		if err != nil {
			return p, err
		}
		row := RiskRow{Risk: risk, InherentScore: score, InherentBand: band}
		var states []domain.RiskDisposition
		for _, t := range r.Inputs.Treatments {
			if t.RiskID != risk.ID || t.DecisionStatus == domain.DecisionSuperseded || t.DecisionStatus == domain.DecisionRevoked {
				continue
			}
			v, err := treatmentView(t, r)
			if err != nil {
				return p, err
			}
			row.Treatments = append(row.Treatments, v)
			states = append(states, v.Disposition)
		}
		row.Disposition = aggregate(states)
		if row.Disposition == domain.DispositionNone {
			row.Disposition = domain.DispositionOpen
		}
		sort.Slice(row.Treatments, func(i, j int) bool { return row.Treatments[i].Decision.ID < row.Treatments[j].Decision.ID })
		p.Rows = append(p.Rows, row)
	}
	controlReady := map[string]bool{}
	for _, c := range r.Inputs.Controls {
		controlReady[c.ID] = c.LifecycleStatus == domain.LifecycleActive && c.Implemented.Exists
	}
	// Propagate unresolved prerequisites to treatments until stable, never upgrade a state.
	for {
		states := map[string]domain.RiskDisposition{}
		for _, row := range p.Rows {
			for _, v := range row.Treatments {
				states[v.Decision.ID] = v.Disposition
			}
		}
		changed := false
		for i := range p.Rows {
			for j := range p.Rows[i].Treatments {
				v := &p.Rows[i].Treatments[j]
				if unresolved(v.Disposition) {
					continue
				}
				for _, dep := range v.Decision.Dependencies {
					state, ok := states[dep]
					if (ok && unresolved(state)) || (!ok && !controlReady[dep]) {
						v.Disposition = domain.DispositionInProgress
						v.Reason = "unresolved treatment prerequisite: " + dep
						v.ResidualBasis = "declared/planned; prerequisite incomplete"
						changed = true
						break
					}
				}
			}
		}
		if !changed {
			break
		}
	}
	for i := range p.Rows {
		row := &p.Rows[i]
		var states []domain.RiskDisposition
		for _, v := range row.Treatments {
			states = append(states, v.Disposition)
		}
		row.Disposition = aggregate(states)
		if row.Disposition == domain.DispositionNone {
			row.Disposition = domain.DispositionOpen
		}
		for _, id := range row.Risk.AnnexAIDs {
			linked[id] = append(linked[id], *row)
		}
	}
	sort.Slice(p.Rows, func(i, j int) bool {
		if p.Rows[i].InherentScore != p.Rows[j].InherentScore {
			return p.Rows[i].InherentScore > p.Rows[j].InherentScore
		}
		return p.Rows[i].Risk.ID < p.Rows[j].Risk.ID
	})
	for _, f := range r.Findings {
		v := FindingRisk{ControlID: f.ID, ImplementationStatus: f.Status, AssessmentConfidence: f.Confidence}
		var states []domain.RiskDisposition
		for _, row := range linked[f.ID] {
			v.LinkedRiskIDs = append(v.LinkedRiskIDs, row.Risk.ID)
			states = append(states, row.Disposition)
		}
		sort.Strings(v.LinkedRiskIDs)
		v.Disposition = aggregate(states)
		if len(states) == 0 && f.Applicability == domain.ApplicabilityApplicable && f.Status == domain.StatusUnassessed {
			v.Limitation = "implementation not assessed; determine evidence and risk linkage before treatment"
		}
		if len(states) == 0 && (f.Status == domain.StatusGap || f.Status == domain.StatusPartial) {
			v.Limitation = "no explicitly linked risk; analyst review required"
		}
		p.Findings = append(p.Findings, v)
	}
	return p, nil
}

type RoadmapItem struct {
	RiskID               string                               `json:"risk_id,omitempty"`
	TreatmentID          string                               `json:"treatment_id,omitempty"`
	ControlIDs           []string                             `json:"control_ids,omitempty"`
	Action               string                               `json:"action"`
	Owner                string                               `json:"owner,omitempty"`
	TargetDate           string                               `json:"target_date,omitempty"`
	ReviewByDate         string                               `json:"review_by_date,omitempty"`
	InherentScore        int                                  `json:"inherent_score,omitempty"`
	Priority             string                               `json:"priority"`
	PriorityRationale    string                               `json:"priority_rationale"`
	Disposition          domain.RiskDisposition               `json:"disposition"`
	DecisionStatus       domain.TreatmentDecisionStatus       `json:"decision_status,omitempty"`
	ImplementationStatus domain.TreatmentImplementationStatus `json:"implementation_status,omitempty"`
	EffectivenessStatus  domain.TreatmentEffectivenessStatus  `json:"effectiveness_status,omitempty"`
	ExpectedEvidence     string                               `json:"expected_evidence,omitempty"`
	SuccessCriteria      string                               `json:"success_criteria,omitempty"`
	Dependencies         []string                             `json:"dependencies,omitempty"`
	PendingDependencies  []string                             `json:"pending_dependencies,omitempty"`
	Overdue              bool                                 `json:"overdue"`
	OpenItems            []string                             `json:"open_items,omitempty"`
}
type Roadmap struct {
	Scope     string        `json:"scope"`
	SourceRun string        `json:"source_run_sha256"`
	AsOf      string        `json:"as_of"`
	Items     []RoadmapItem `json:"items"`
}

func unresolved(s domain.RiskDisposition) bool {
	return s == domain.DispositionOpen || s == domain.DispositionInProgress || s == domain.DispositionNone
}
func BuildRoadmap(r Run) (Roadmap, error) {
	risks, err := BuildRisk(r)
	if err != nil {
		return Roadmap{}, err
	}
	out := Roadmap{Scope: r.ScopeLimit, SourceRun: r.RunHash, AsOf: r.AsOf}
	dispositions := map[string]domain.RiskDisposition{}
	controls := map[string]bool{}
	priorityRanks := map[string]int{}
	for _, band := range risks.RiskMatrix.Bands {
		priorityRanks[band.Name] = band.Max
	}
	for _, c := range r.Inputs.Controls {
		controls[c.ID] = c.LifecycleStatus == domain.LifecycleActive && c.Implemented.Exists
	}
	for _, row := range risks.Rows {
		for _, v := range row.Treatments {
			dispositions[v.Decision.ID] = v.Disposition
		}
	}
	for _, row := range risks.Rows {
		if len(row.Treatments) == 0 {
			out.Items = append(out.Items, RoadmapItem{RiskID: row.Risk.ID, ControlIDs: row.Risk.AnnexAIDs, Action: "Analyst to define a treatment decision", Owner: row.Risk.Owner, InherentScore: row.InherentScore, Priority: row.InherentBand, PriorityRationale: "inherent ordinal risk band", Disposition: domain.DispositionOpen, OpenItems: []string{"No active treatment decision"}})
		}
		for _, v := range row.Treatments {
			t := v.Decision
			i := RoadmapItem{RiskID: row.Risk.ID, TreatmentID: t.ID, ControlIDs: row.Risk.AnnexAIDs, Action: t.Action, Owner: t.Owner, TargetDate: t.TargetDate, ReviewByDate: t.ReviewByDate, InherentScore: row.InherentScore, Priority: row.InherentBand, PriorityRationale: "inherent ordinal risk band", Disposition: v.Disposition, DecisionStatus: t.DecisionStatus, ImplementationStatus: t.ImplementationStatus, EffectivenessStatus: t.EffectivenessStatus, ExpectedEvidence: t.ExpectedEvidence, SuccessCriteria: t.SuccessCriteria, Dependencies: t.Dependencies}
			if t.ConsultantPriorityOverride != "" && priorityRanks[t.ConsultantPriorityOverride] > 0 && strings.TrimSpace(t.OverrideRationale) != "" {
				i.Priority = t.ConsultantPriorityOverride
				i.PriorityRationale = "consultant override: " + t.OverrideRationale
			} else if t.ConsultantPriorityOverride != "" {
				i.OpenItems = append(i.OpenItems, "invalid or unjustified priority override")
			}
			if unresolved(i.Disposition) {
				i.OpenItems = append(i.OpenItems, v.Reason)
				if i.Action == "" {
					i.OpenItems = append(i.OpenItems, "action required")
				}
				if i.Owner == "" {
					i.OpenItems = append(i.OpenItems, "owner required")
				}
				if t.Option != domain.OptionAccept {
					if strings.TrimSpace(t.ExpectedEvidence) == "" {
						i.OpenItems = append(i.OpenItems, "expected evidence required")
					}
					if strings.TrimSpace(t.SuccessCriteria) == "" {
						i.OpenItems = append(i.OpenItems, "success criteria required")
					}
				}
				if i.TargetDate == "" {
					i.OpenItems = append(i.OpenItems, "target date required")
				} else {
					i.Overdue = i.TargetDate < r.AsOf
				}
			}
			for _, dep := range i.Dependencies {
				state, ok := dispositions[dep]
				if (ok && unresolved(state)) || (!ok && !controls[dep]) {
					i.PendingDependencies = append(i.PendingDependencies, dep)
				}
			}
			if len(i.PendingDependencies) > 0 {
				i.OpenItems = append(i.OpenItems, "pending dependencies require review")
			}
			out.Items = append(out.Items, i)
		}
	}
	for _, f := range risks.Findings {
		if f.Limitation != "" {
			out.Items = append(out.Items, RoadmapItem{ControlIDs: []string{f.ControlID}, Action: "Analyst to determine whether a risk and treatment record are needed", Priority: "unprioritised", PriorityRationale: "no linked risk; no automatic score inferred", Disposition: domain.DispositionNone, OpenItems: []string{f.Limitation}})
		}
	}
	sort.SliceStable(out.Items, func(i, j int) bool {
		a, b := out.Items[i], out.Items[j]
		if unresolved(a.Disposition) != unresolved(b.Disposition) {
			return unresolved(a.Disposition)
		}
		if priorityRanks[a.Priority] != priorityRanks[b.Priority] {
			return priorityRanks[a.Priority] > priorityRanks[b.Priority]
		}
		if a.Overdue != b.Overdue {
			return a.Overdue
		}
		if a.TargetDate != b.TargetDate {
			if a.TargetDate == "" {
				return false
			}
			if b.TargetDate == "" {
				return true
			}
			return a.TargetDate < b.TargetDate
		}
		return a.RiskID+"|"+a.TreatmentID+strings.Join(a.ControlIDs, ",") < b.RiskID+"|"+b.TreatmentID+strings.Join(b.ControlIDs, ",")
	})
	return out, nil
}

func RenderRisk(w io.Writer, r RiskReport, format string) error {
	format = ui.Format(w, format, "markdown")
	if format == "text" {
		return renderRiskText(w, r)
	}
	if format == "json" {
		e := json.NewEncoder(w)
		e.SetIndent("", "  ")
		return e.Encode(r)
	}
	if format == "csv" {
		c := csv.NewWriter(w)
		if err := c.Write([]string{"source_run_sha256", "scope", "risk_id", "risk_title", "owner", "inherent_score", "inherent_band", "disposition", "linked_controls", "treatments_json"}); err != nil {
			return err
		}
		for _, x := range r.Rows {
			p, _ := json.Marshal(x.Treatments)
			row := []string{r.SourceRun, r.Scope, x.Risk.ID, x.Risk.Title, x.Risk.Owner, fmt.Sprint(x.InherentScore), x.InherentBand, string(x.Disposition), strings.Join(x.Risk.AnnexAIDs, "; "), string(p)}
			for i := range row {
				row[i] = spreadsheet(row[i])
			}
			if err := c.Write(row); err != nil {
				return err
			}
		}
		c.Flush()
		return c.Error()
	}
	if format != "markdown" && format != "text" {
		return fmt.Errorf("unsupported format %q", format)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Risk assessment\n\n%s\n\nSource: %s | Date: %s | Matrix: %s/%s | Appetite threshold: %d\n\n%d risk records outside or unlinked to a selected profile; ordinal scores are not probabilities.\n\n", md(r.Scope), r.SourceRun, r.AsOf, r.RiskMatrix.MatrixID, r.RiskMatrix.MatrixVersion, r.RiskMatrix.RiskAppetiteMax, r.OutsideProfile)
	fmt.Fprintln(&b, "| Risk | Owner | Inherent score | Band | Effective disposition |\n|---|---|---|---|---|")
	for _, row := range r.Rows {
		fmt.Fprintf(&b, "| %s %s | %s | %d | %s | %s |\n", md(row.Risk.ID), md(row.Risk.Title), md(row.Risk.Owner), row.InherentScore, md(row.InherentBand), row.Disposition)
	}
	fmt.Fprintln(&b, "\n## Treatment decisions")
	for _, row := range r.Rows {
		for _, t := range row.Treatments {
			fmt.Fprintf(&b, "- %s / %s: %s, residual %d (%s; %s). %s\n", md(row.Risk.ID), md(t.Decision.ID), t.Disposition, t.ResidualScore, md(t.ResidualBand), md(t.ResidualBasis), md(t.Reason))
		}
	}
	fmt.Fprintln(&b, "\n## Control-to-risk linkage\n\n| Control | Implementation | Confidence | Risk IDs | Disposition | Limitation |\n|---|---|---|---|---|---|")
	for _, f := range r.Findings {
		if len(f.LinkedRiskIDs) == 0 && f.Limitation == "" {
			continue
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n", md(f.ControlID), f.ImplementationStatus, f.AssessmentConfidence, md(strings.Join(f.LinkedRiskIDs, ", ")), f.Disposition, md(f.Limitation))
	}
	fmt.Fprintln(&b, "\nRisk disposition never alters control implementation status.")
	_, err := io.WriteString(w, b.String())
	return err
}
func RenderRoadmap(w io.Writer, r Roadmap, format string) error {
	format = ui.Format(w, format, "markdown")
	if format == "text" {
		return renderRoadmapText(w, r)
	}
	if format == "json" {
		e := json.NewEncoder(w)
		e.SetIndent("", "  ")
		return e.Encode(r)
	}
	if format == "csv" {
		c := csv.NewWriter(w)
		if err := c.Write([]string{"source_run_sha256", "scope", "risk_id", "treatment_id", "controls", "action", "owner", "target_date", "review_by_date", "priority", "priority_rationale", "disposition", "decision_status", "implementation_status", "effectiveness_status", "expected_evidence", "success_criteria", "dependencies", "pending_dependencies", "overdue", "open_items"}); err != nil {
			return err
		}
		for _, x := range r.Items {
			row := []string{r.SourceRun, r.Scope, x.RiskID, x.TreatmentID, strings.Join(x.ControlIDs, "; "), x.Action, x.Owner, x.TargetDate, x.ReviewByDate, x.Priority, x.PriorityRationale, string(x.Disposition), string(x.DecisionStatus), string(x.ImplementationStatus), string(x.EffectivenessStatus), x.ExpectedEvidence, x.SuccessCriteria, strings.Join(x.Dependencies, "; "), strings.Join(x.PendingDependencies, "; "), fmt.Sprint(x.Overdue), strings.Join(x.OpenItems, "; ")}
			for i := range row {
				row[i] = spreadsheet(row[i])
			}
			if err := c.Write(row); err != nil {
				return err
			}
		}
		c.Flush()
		return c.Error()
	}
	if format != "markdown" && format != "text" {
		return fmt.Errorf("unsupported format %q", format)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Treatment roadmap — draft\n\n%s\n\nSource: %s | Date: %s\n\n", md(r.Scope), r.SourceRun, r.AsOf)
	fmt.Fprintln(&b, "| Risk / treatment | Controls | Action | Owner | Target | Priority | Disposition | Open items |\n|---|---|---|---|---|---|---|---|")
	for _, x := range r.Items {
		fmt.Fprintf(&b, "| %s / %s | %s | %s | %s | %s | %s | %s | %s |\n", md(x.RiskID), md(x.TreatmentID), md(strings.Join(x.ControlIDs, ", ")), md(x.Action), md(x.Owner), md(x.TargetDate), md(x.Priority), x.Disposition, md(strings.Join(x.OpenItems, "; ")))
	}
	fmt.Fprintln(&b, "\n## Treatment verification")
	for _, x := range r.Items {
		if x.TreatmentID != "" {
			fmt.Fprintf(&b, "- %s: priority rationale %s; approval %s; execution %s; effectiveness %s; expected evidence %s; criteria %s; pending dependencies %s; review by %s; overdue=%t.\n", md(x.TreatmentID), md(x.PriorityRationale), x.DecisionStatus, x.ImplementationStatus, x.EffectivenessStatus, md(x.ExpectedEvidence), md(x.SuccessCriteria), md(strings.Join(x.PendingDependencies, ", ")), md(x.ReviewByDate), x.Overdue)
		}
	}
	fmt.Fprintln(&b, "\nUnlinked findings require an analyst's risk decision. No risk or treatment is invented automatically.")
	_, err := io.WriteString(w, b.String())
	return err
}
