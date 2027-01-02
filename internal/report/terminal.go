package report

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/had-nu/axora/internal/assess"
	"github.com/had-nu/axora/internal/domain"
	"github.com/had-nu/axora/internal/ui"
	"github.com/had-nu/axora/internal/validate"
	"github.com/had-nu/axora/internal/workspace"
)

func amount(n int) string { return fmt.Sprint(n) }
func prettyID(v string) string {
	var parts []string
	if json.Unmarshal([]byte(v), &parts) == nil && len(parts) > 1 {
		return strings.Join(parts, " / ")
	}
	return v
}
func profileLabel(p *domain.AssessmentProfile) string {
	if p == nil {
		return "All catalogue controls"
	}
	return p.ID + " — " + p.Name
}
func statusField(label, value string) ui.Field { return ui.S(label, value) }

func renderAssessmentText(w io.Writer, a Run) error {
	r := ui.Default(w)
	r.Header("CONTROL ASSESSMENT", EngineVersion)
	fields := []ui.Field{ui.F("Organisation", a.Organisation.Name), ui.F("Scope", a.Organisation.ScopeStatement), ui.F("Profile", profileLabel(a.Profile)), ui.F("Catalogue", a.CatalogueID+" / "+a.CatalogueVersion), ui.F("Assessment date", a.AsOf), ui.F("Declared assessor", a.Actor)}
	if a.Profile != nil {
		fields = append(fields, ui.F("Profile scope", a.Profile.Scope))
	}
	r.Card("ASSESSMENT SESSION", "recorded", fields)
	counts := map[domain.ImplementationStatus]int{}
	app := map[domain.ApplicabilityStatus]int{}
	conf := map[domain.AssessmentConfidence]int{}
	for _, f := range a.Findings {
		counts[f.Status]++
		app[f.Applicability]++
		conf[f.Confidence]++
	}
	total := a.CatalogueTotal
	if total == 0 {
		total = len(a.Findings)
	}
	status := "recorded"
	if a.StrictFailed {
		status = "strict failed"
	}
	r.Card("ASSESSMENT SUMMARY", status, []ui.Field{
		ui.F("Scope count", fmt.Sprintf("%d of %d catalogue controls assessed (%d outside this assessment)", len(a.Findings), total, max(0, total-len(a.Findings)))),
		ui.F("Applicability", fmt.Sprintf("%d applicable | %d excluded | %d unassessed", app[domain.ApplicabilityApplicable], app[domain.ApplicabilityExcluded], app[domain.ApplicabilityUnassessed])),
		{Label: "Covered", Value: amount(counts[domain.StatusCovered]), Tone: ui.Positive}, {Label: "Partial", Value: amount(counts[domain.StatusPartial]), Tone: ui.Caution}, {Label: "Gap", Value: amount(counts[domain.StatusGap]), Tone: ui.Negative}, {Label: "Unassessed", Value: amount(counts[domain.StatusUnassessed]), Tone: ui.Caution}, ui.F("Not applicable", amount(counts[domain.StatusNotApplicable])),
		ui.F("Confidence", fmt.Sprintf("%d verified | %d self-declared | %d observation-only | %d insufficient | %d not applicable", conf[domain.ConfidenceVerified], conf[domain.ConfidenceSelfDeclared], conf[domain.ConfidenceObservationOnly], conf[domain.ConfidenceInsufficient], conf[domain.ConfidenceNotApplicable])),
		{Label: "Accountability", Value: amount(len(a.Validation.AccountabilityGaps)), Tone: ui.Caution},
	})
	r.Note(a.ScopeLimit)
	if len(a.Validation.AccountabilityGaps) > 0 {
		validationTable(r, a.Validation)
	}
	rows := make([][]ui.Cell, 0, len(a.Findings))
	for _, f := range a.Findings {
		rows = append(rows, []ui.Cell{ui.Text(f.ID), ui.Text(f.Name), ui.State(string(f.Applicability)), ui.State(string(f.Status)), ui.State(string(f.Confidence))})
	}
	r.Table("CONTROL RESULTS", []string{"Control", "Name", "Applicability", "Implementation", "Confidence"}, rows)
	for _, f := range a.Findings {
		// Unassessed applicability in the compact table is self-explanatory; all
		// explicit candidates and control decisions remain visible below.
		if f.Applicability == domain.ApplicabilityUnassessed && len(f.Candidates) == 0 {
			continue
		}
		fs := []ui.Field{ui.F("Reason", f.Reason), statusField("Decision", string(f.ApplicabilityConfidence))}
		for _, c := range f.Candidates {
			fs = append(fs, ui.F("Source", c.Source), ui.S("Implementation", string(c.Status)), ui.S("Confidence", string(c.Confidence)), ui.F("Conclusion", c.Reason))
			if c.Reviewer != "" {
				fs = append(fs, ui.F("Review", c.Reviewer+" / "+c.ReviewedAt+" / "+c.ReviewRationale))
			}
			for _, e := range c.Evidence {
				fs = append(fs, ui.F("Evidence", e.ID+" | "+ui.Reference(e.Ref)), ui.S("Verification", string(e.Verification)), ui.F("Collected", e.CollectedAt), ui.F("Reviewer", e.VerifiedBy+" "+e.VerifiedAt))
				if e.IntegrityStatus != "" {
					fs = append(fs, ui.S("Integrity", e.IntegrityStatus))
				}
				if e.ObservedSHA256 != "" {
					fs = append(fs, ui.F("SHA-256", e.ObservedSHA256))
				}
				if e.Limitation != "" {
					fs = append(fs, ui.F("Limitation", e.Limitation))
				}
			}
		}
		r.Card(f.ID+" "+f.Name, string(f.Status), fs)
	}
	fs := []ui.Field{ui.F("Workspace SHA-256", a.WorkspaceHash), ui.F("Run SHA-256", a.RunHash), ui.F("Catalogue SHA-256", a.CatalogueSHA256)}
	if a.BaselineRunSHA256 != "" {
		fs = append(fs, ui.F("Baseline SHA-256", a.BaselineRunSHA256))
	}
	r.Card("TRACEABILITY", "recorded", fs)
	r.Note("Local hash verification is not external authentication. Evidence verification records represent the assessor's judgement.")
	return r.Err()
}
func validationTable(r *ui.Renderer, v validate.Report) {
	rows := [][]ui.Cell{}
	for _, x := range v.StructuralErrors {
		rows = append(rows, []ui.Cell{{Value: "structural", Tone: ui.Negative}, ui.Text(x.Code), ui.Text(x.Entity + " / " + x.ID), ui.Text(x.Message)})
	}
	for _, x := range v.AccountabilityGaps {
		rows = append(rows, []ui.Cell{{Value: "accountability", Tone: ui.Caution}, ui.Text(x.Code), ui.Text(x.Entity + " / " + x.ID), ui.Text(x.Message)})
	}
	r.Table("VALIDATION ISSUES", []string{"Class", "Code", "Record", "Description"}, rows)
}
func RenderValidationText(w io.Writer, v validate.Report) error {
	r := ui.Default(w)
	r.Header("WORKSPACE VALIDATION", EngineVersion)
	status := "valid"
	if v.HasStructuralErrors() {
		status = "invalid"
	} else if v.HasAccountabilityGaps() {
		status = "review required"
	}
	r.Card("VALIDATION SUMMARY", status, []ui.Field{ui.F("Structural errors", amount(len(v.StructuralErrors))), ui.F("Accountability gaps", amount(len(v.AccountabilityGaps)))})
	validationTable(r, v)
	return r.Err()
}
func renderSoAText(w io.Writer, s SoA) error {
	r := ui.Default(w)
	r.Header("STATEMENT OF APPLICABILITY", EngineVersion)
	r.Card("SoA SESSION", s.Status, []ui.Field{ui.F("Organisation", s.Organisation.Name), ui.F("Scope", s.Organisation.ScopeStatement), ui.F("Profile", profileLabel(s.Profile)), ui.F("Catalogue", s.CatalogueID+" / "+s.CatalogueVersion), ui.F("Assessment date", s.AsOf), ui.F("Declared assessor", s.Actor)})
	n := s.Summary
	total := s.CatalogueTotal
	if total == 0 {
		total = n.Total
	}
	r.Card("DRAFT SUMMARY", s.Status, []ui.Field{ui.F("Scope count", fmt.Sprintf("%d of %d catalogue controls", n.Total, total)), ui.F("Applicability", fmt.Sprintf("%d applicable | %d excluded | %d unassessed", n.Applicable, n.Excluded, n.Unassessed)), ui.F("Invalid decisions", amount(n.MissingOrInvalidDecision)), ui.F("Unknown implementation", amount(n.ImplementationUnknown)), ui.F("Unverified exclusions", amount(n.ExclusionsUnverified)), ui.F("Implementation", fmt.Sprintf("%d covered | %d partial | %d gap | %d not applicable", n.Covered, n.Partial, n.Gap, n.NotApplicable))})
	if s.Profile != nil {
		r.Note("Scoped SoA view only; not an organisation-wide statement of applicability.")
	}
	r.Note(s.ScopeLimit)
	r.Note("Draft requires organisational review. A documented gap does not itself make an applicability decision incomplete.")
	rows := [][]ui.Cell{}
	for _, x := range s.Rows {
		rows = append(rows, []ui.Cell{ui.Text(x.ControlID), ui.Text(x.ControlName), ui.State(string(x.DeclaredApplicability)), ui.State(string(x.EffectiveApplicability)), ui.State(string(x.ImplementationStatus)), ui.State(string(x.AssessmentConfidence))})
	}
	r.Table("APPLICABILITY AND IMPLEMENTATION", []string{"Control", "Name", "Declared", "Effective", "Implementation", "Confidence"}, rows)
	for _, x := range s.Rows {
		if x.DeclaredApplicability == domain.ApplicabilityUnassessed && x.Justification == "" {
			continue
		}
		fs := []ui.Field{ui.F("Justification", x.Justification), ui.F("Approval", x.ApprovedBy+" "+x.ReviewedAt), ui.F("Independent review", x.VerifiedBy+" "+x.VerifiedAt), ui.S("Decision confidence", string(x.ApplicabilityConfidence)), ui.F("Rationale", x.AssessmentRationale)}
		if len(x.OpenItems) > 0 {
			fs = append(fs, ui.F("Open items", strings.Join(x.OpenItems, "; ")))
		}
		for _, c := range x.Sources {
			fs = append(fs, ui.F("Source", c.Source+" / "+string(c.Status)+" / "+string(c.Confidence)))
			for _, e := range c.Evidence {
				fs = append(fs, ui.F("Evidence", e.ID+" / "+ui.Reference(e.Ref)))
			}
		}
		r.Card(x.ControlID+" "+x.ControlName, string(x.EffectiveApplicability), fs)
	}
	r.Card("TRACEABILITY", "draft", []ui.Field{ui.F("Source run SHA-256", s.SourceRunSHA256), ui.F("Workspace SHA-256", s.WorkspaceSHA256), ui.F("Catalogue SHA-256", s.CatalogueSHA256)})
	return r.Err()
}
func renderDiffText(w io.Writer, d Comparison) error {
	r := ui.Default(w)
	r.Header("ASSESSMENT COMPARISON", EngineVersion)
	status := "different basis"
	if d.Comparable {
		status = "comparable"
	}
	r.Card("COMPARISON SESSION", status, []ui.Field{ui.F("Before", d.BeforeDate), ui.F("After", d.AfterDate), ui.F("Before run", d.BeforeRun), ui.F("After run", d.AfterRun)})
	r.Card("CHANGE SUMMARY", status, []ui.Field{ui.F("Controls before", amount(d.BeforeControlCount)), ui.F("Controls after", amount(d.AfterControlCount)), ui.F("Changed records", amount(len(d.Changes))), ui.F("Directly comparable", fmt.Sprint(d.Comparable))})
	for _, l := range d.Limitations {
		r.Note(l)
	}
	rows := [][]ui.Cell{}
	for _, x := range d.Changes {
		rows = append(rows, []ui.Cell{ui.Text(strings.ReplaceAll(x.Kind, "_", " ")), ui.Text(prettyID(x.ID)), ui.State(x.Classification), ui.Text(strings.ReplaceAll(strings.Join(x.Fields, ", "), "_", " "))})
	}
	r.Table("CHANGED RECORDS", []string{"Type", "ID", "Classification", "Changed fields"}, rows)
	for _, x := range d.Changes {
		switch x.Kind {
		case "finding":
			var a, b assess.Finding
			if json.Unmarshal(x.Before, &a) != nil || json.Unmarshal(x.After, &b) != nil {
				continue
			}
			fs := []ui.Field{ui.F("Before", string(a.Status)+" / "+string(a.Confidence)), ui.F("After", string(b.Status)+" / "+string(b.Confidence)), ui.F("Before rationale", a.Reason), ui.F("After rationale", b.Reason)}
			seen := map[string]bool{}
			for _, c := range b.Candidates {
				for _, e := range c.Evidence {
					if e.Limitation != "" && !seen[e.ID+e.Limitation] {
						seen[e.ID+e.Limitation] = true
						fs = append(fs, ui.F("Evidence limitation", e.ID+": "+e.Limitation))
					}
				}
			}
			r.Card("FINDING "+x.ID, x.Classification, fs)
		case "evidence":
			var a, b workspace.EvidenceRecord
			if json.Unmarshal(x.Before, &a) != nil || json.Unmarshal(x.After, &b) != nil {
				continue
			}
			r.Card("EVIDENCE "+b.OwnerID+"/"+b.EvidenceID, b.IntegrityStatus, []ui.Field{ui.F("Before integrity", a.IntegrityStatus), ui.S("After integrity", b.IntegrityStatus), ui.F("Before SHA-256", a.ObservedSHA256), ui.F("After SHA-256", b.ObservedSHA256), ui.F("Limitation", b.Limitation)})
		case "risk_projection":
			var a, b RiskRow
			if json.Unmarshal(x.Before, &a) != nil || json.Unmarshal(x.After, &b) != nil {
				continue
			}
			r.Card("RISK "+x.ID, string(b.Disposition), []ui.Field{ui.F("Before disposition", string(a.Disposition)), ui.S("After disposition", string(b.Disposition)), ui.F("Inherent score", fmt.Sprintf("%d → %d", a.InherentScore, b.InherentScore))})
		}
	}
	r.Note("JSON or CSV preserves exact before/after record values.")
	return r.Err()
}
func renderEvidenceText(w io.Writer, records []workspace.EvidenceRecord) error {
	r := ui.Default(w)
	r.Header("EVIDENCE REGISTER", EngineVersion)
	counts := map[string]int{}
	for _, e := range records {
		counts[e.IntegrityStatus]++
	}
	r.Card("REGISTER SUMMARY", "recorded", []ui.Field{ui.F("Total records", amount(len(records))), {Label: "Matched", Value: amount(counts["matched"]), Tone: ui.Positive}, {Label: "Mismatch", Value: amount(counts["mismatch"]), Tone: ui.Negative}, {Label: "Unavailable", Value: amount(counts["unavailable"]), Tone: ui.Negative}, {Label: "Unpinned", Value: amount(counts["observed_unpinned"]), Tone: ui.Caution}, ui.F("Reference-only", amount(counts["reference_only"]))})
	rows := [][]ui.Cell{}
	for _, e := range records {
		rows = append(rows, []ui.Cell{ui.Text(e.OwnerType + " / " + e.OwnerID + " / " + e.EvidenceID), ui.Text(ui.Reference(e.Ref)), ui.State(e.IntegrityStatus), ui.State(string(e.Verification)), ui.Text(e.ObservedSHA256)})
	}
	r.Table("EVIDENCE RECORDS", []string{"Record", "Reference", "Integrity", "Review", "Observed SHA-256"}, rows)
	for _, e := range records {
		r.Card(e.OwnerID+" / "+e.EvidenceID, e.IntegrityStatus, []ui.Field{ui.F("Reference", ui.Reference(e.Ref)), ui.F("Local path", e.LocalPath), ui.F("Expected SHA-256", e.ExpectedSHA256), ui.F("Observed SHA-256", e.ObservedSHA256), ui.F("Size (bytes)", fmt.Sprint(e.Size)), ui.F("Collected", e.CollectedAt), ui.F("Verified by", e.VerifiedBy+" "+e.VerifiedAt), ui.F("Limitation", e.Limitation)})
	}
	r.Note("Matching hashes establish byte identity, not adequacy or authenticity. Reference-only records are not opened.")
	return r.Err()
}
func renderRiskText(w io.Writer, p RiskReport) error {
	r := ui.Default(w)
	r.Header("RISK ASSESSMENT", EngineVersion)
	r.Card("RISK SESSION", "recorded", []ui.Field{ui.F("Profile", profileLabel(p.Profile)), ui.F("Assessment date", p.AsOf), ui.F("Source run", p.SourceRun), ui.F("Matrix", p.RiskMatrix.MatrixID+" / "+p.RiskMatrix.MatrixVersion), ui.F("Risk appetite", amount(p.RiskMatrix.RiskAppetiteMax)), ui.F("Risk records", amount(len(p.Rows))), ui.F("Outside profile", amount(p.OutsideProfile))})
	r.Note(p.Scope)
	r.Note("Ordinal scores are not probabilities; effective disposition does not alter control coverage.")
	rows := [][]ui.Cell{}
	for _, x := range p.Rows {
		rows = append(rows, []ui.Cell{ui.Text(x.Risk.ID), ui.Text(x.Risk.Title), ui.Text(x.Risk.Owner), ui.State(x.InherentBand), ui.Text(amount(x.InherentScore)), ui.State(string(x.Disposition))})
	}
	r.Table("RISK REGISTER", []string{"Risk", "Title", "Owner", "Band", "Inherent", "Disposition"}, rows)
	for _, x := range p.Rows {
		for _, t := range x.Treatments {
			r.Card(x.Risk.ID+" / "+t.Decision.ID, string(t.Disposition), []ui.Field{ui.F("Option", string(t.Decision.Option)), ui.S("Approval", string(t.Decision.DecisionStatus)), ui.S("Implementation", string(t.Decision.ImplementationStatus)), ui.S("Effectiveness", string(t.Decision.EffectivenessStatus)), ui.F("Residual score", fmt.Sprintf("%d / %s", t.ResidualScore, t.ResidualBand)), ui.F("Residual basis", t.ResidualBasis), ui.F("Reason", t.Reason)})
		}
	}
	links := [][]ui.Cell{}
	for _, f := range p.Findings {
		if len(f.LinkedRiskIDs) == 0 && f.Limitation == "" {
			continue
		}
		links = append(links, []ui.Cell{ui.Text(f.ControlID), ui.State(string(f.ImplementationStatus)), ui.State(string(f.AssessmentConfidence)), ui.Text(strings.Join(f.LinkedRiskIDs, ", ")), ui.State(string(f.Disposition)), ui.Text(f.Limitation)})
	}
	r.Table("FINDING-TO-RISK LINKAGE", []string{"Control", "Implementation", "Confidence", "Risk IDs", "Disposition", "Limitation"}, links)
	return r.Err()
}
func renderRoadmapText(w io.Writer, p Roadmap) error {
	r := ui.Default(w)
	r.Header("TREATMENT ROADMAP", EngineVersion)
	open, overdue := 0, 0
	for _, x := range p.Items {
		if unresolved(x.Disposition) {
			open++
		}
		if x.Overdue {
			overdue++
		}
	}
	r.Card("ROADMAP SUMMARY", "draft", []ui.Field{ui.F("Assessment date", p.AsOf), ui.F("Source run", p.SourceRun), ui.F("Items", amount(len(p.Items))), ui.F("Unresolved", amount(open)), {Label: "Overdue", Value: amount(overdue), Tone: ui.Caution}})
	r.Note(p.Scope)
	for _, x := range p.Items {
		id := strings.TrimSpace(x.RiskID + " / " + x.TreatmentID)
		if x.TreatmentID == "" {
			id = x.RiskID
		}
		if id == "" {
			id = strings.Join(x.ControlIDs, ", ")
		}
		r.Card(id, string(x.Disposition), []ui.Field{ui.F("Controls", strings.Join(x.ControlIDs, ", ")), ui.F("Action", x.Action), ui.F("Owner", x.Owner), ui.F("Target date", x.TargetDate), ui.F("Review by", x.ReviewByDate), ui.F("Priority", x.Priority+" / "+x.PriorityRationale), ui.S("Approval", string(x.DecisionStatus)), ui.S("Implementation", string(x.ImplementationStatus)), ui.S("Effectiveness", string(x.EffectivenessStatus)), ui.F("Expected evidence", x.ExpectedEvidence), ui.F("Success criteria", x.SuccessCriteria), ui.F("Dependencies", strings.Join(x.Dependencies, ", ")), ui.F("Pending dependencies", strings.Join(x.PendingDependencies, ", ")), ui.F("Overdue", fmt.Sprint(x.Overdue)), ui.F("Open items", strings.Join(x.OpenItems, "; "))})
	}
	r.Note("Unlinked findings require an analyst's risk decision. No risk or treatment is invented.")
	return r.Err()
}
func RenderHistoryText(w io.Writer, h HistoryCheckpoint) error {
	r := ui.Default(w)
	r.Header("ASSESSMENT HISTORY", EngineVersion)
	r.Card("RUN REGISTER", "verified locally", []ui.Field{ui.F("Run count", amount(len(h.Entries))), ui.F("Checkpoint version", amount(h.Version))})
	rows := [][]ui.Cell{}
	for _, e := range h.Entries {
		rows = append(rows, []ui.Cell{ui.Text(e.AsOf), ui.Text(e.ProfileID), ui.Text(amount(e.ControlCount)), ui.Text(e.RunSHA256)})
	}
	r.Table("RECORDED RUNS", []string{"Assessment date", "Profile", "Controls", "Run SHA-256"}, rows)
	r.Note("Local verification alone does not detect deletion of history; retain an external checkpoint.")
	return r.Err()
}
