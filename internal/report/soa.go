package report

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"github.com/had-nu/axora/internal/ui"
	"io"
	"strings"
	"time"

	"github.com/had-nu/axora/internal/assess"
	"github.com/had-nu/axora/internal/domain"
)

const SoAStatusIncomplete = "incomplete"
const SoAStatusReady = "ready_for_review"

// SoARow keeps the consultant's decision and the engine's effective view separate.
type SoARow struct {
	ControlID               string                         `json:"control_id"`
	ControlName             string                         `json:"control_name"`
	DeclaredApplicability   domain.ApplicabilityStatus     `json:"declared_applicability"`
	EffectiveApplicability  domain.ApplicabilityStatus     `json:"effective_applicability"`
	ApplicabilityConfidence domain.ApplicabilityConfidence `json:"applicability_confidence"`
	Justification           string                         `json:"justification,omitempty"`
	ApprovedBy              string                         `json:"approved_by,omitempty"`
	ReviewedAt              string                         `json:"reviewed_at,omitempty"`
	VerifiedBy              string                         `json:"verified_by,omitempty"`
	VerifiedAt              string                         `json:"verified_at,omitempty"`
	ImplementationStatus    domain.ImplementationStatus    `json:"implementation_status"`
	AssessmentConfidence    domain.AssessmentConfidence    `json:"assessment_confidence"`
	AssessmentRationale     string                         `json:"assessment_rationale"`
	Sources                 []assess.Candidate             `json:"supporting_assessments,omitempty"`
	OpenItems               []string                       `json:"open_items,omitempty"`
}

type SoASummary struct {
	Total                    int `json:"total_controls"`
	Applicable               int `json:"applicable"`
	Excluded                 int `json:"excluded"`
	Unassessed               int `json:"applicability_unassessed"`
	MissingOrInvalidDecision int `json:"missing_or_invalid_decision"`
	ImplementationUnknown    int `json:"applicable_implementation_unknown"`
	ExclusionsUnverified     int `json:"approved_exclusions_not_independently_verified"`
	Covered                  int `json:"covered"`
	Partial                  int `json:"partial"`
	Gap                      int `json:"gap"`
	NotApplicable            int `json:"not_applicable"`
}

type SoA struct {
	Status           string                     `json:"status"`
	Draft            bool                       `json:"draft"`
	Organisation     domain.OrganisationContext `json:"organisation"`
	CatalogueID      string                     `json:"catalogue_id"`
	CatalogueVersion string                     `json:"catalogue_version"`
	CatalogueSHA256  string                     `json:"catalogue_sha256"`
	ScopeLimit       string                     `json:"scope_limit"`
	AsOf             string                     `json:"as_of"`
	Actor            string                     `json:"actor"`
	SourceRunSHA256  string                     `json:"source_run_sha256"`
	WorkspaceSHA256  string                     `json:"workspace_sha256"`
	Summary          SoASummary                 `json:"summary"`
	Rows             []SoARow                   `json:"controls"`
	Profile          *domain.AssessmentProfile  `json:"assessment_profile,omitempty"`
	CatalogueTotal   int                        `json:"catalogue_total,omitempty"`
}

func decisionDate(s, asOf string) bool {
	_, err := time.Parse(domain.DateLayout, s)
	return err == nil && s <= asOf
}

// BuildSoA is a pure projection of a verified historical run, not a second assessment.
func BuildSoA(r Run) (SoA, error) {
	if !r.Verify() {
		return SoA{}, fmt.Errorf("source run hash mismatch")
	}
	if r.CatalogueID == "" || r.CatalogueVersion == "" || r.CatalogueSHA256 == "" || r.ScopeLimit == "" || len(r.Findings) == 0 || r.Validation.HasStructuralErrors() {
		return SoA{}, fmt.Errorf("source run lacks a valid assessment or catalogue")
	}
	if _, err := time.Parse(domain.DateLayout, r.AsOf); err != nil {
		return SoA{}, fmt.Errorf("invalid source assessment date")
	}
	// All entries in the embedded Annex A scope must remain represented, including exclusions.
	if r.Profile == nil && r.CatalogueID == "iso27001-annex-a" && len(r.Findings) != 93 {
		return SoA{}, fmt.Errorf("source Annex A run requires 93 finding rows")
	}
	out := SoA{Status: SoAStatusReady, Draft: true, Organisation: r.Organisation, CatalogueID: r.CatalogueID, CatalogueVersion: r.CatalogueVersion, CatalogueSHA256: r.CatalogueSHA256, ScopeLimit: r.ScopeLimit, AsOf: r.AsOf, Actor: r.Actor, SourceRunSHA256: r.RunHash, WorkspaceSHA256: r.WorkspaceHash}
	out.Profile = r.Profile
	out.CatalogueTotal = r.CatalogueTotal
	selected := map[string]bool{}
	if r.Profile != nil {
		for _, id := range r.Profile.ControlIDs {
			selected[id] = true
		}
		if len(selected) != len(r.Findings) {
			return SoA{}, fmt.Errorf("profile control count differs from findings")
		}
	}
	declared := map[string]domain.SoAEntry{}
	for _, d := range r.Inputs.SoA {
		if r.Profile != nil && !selected[d.AnnexAID] {
			continue
		}
		if _, ok := declared[d.AnnexAID]; ok {
			return SoA{}, fmt.Errorf("duplicate source applicability decision %q", d.AnnexAID)
		}
		declared[d.AnnexAID] = d
	}
	seen := map[string]bool{}
	for _, f := range r.Findings {
		if f.ID == "" || seen[f.ID] || !f.Applicability.IsValid() || !f.ApplicabilityConfidence.IsValid() || !f.Status.IsValid() || !f.Confidence.IsValid() {
			return SoA{}, fmt.Errorf("invalid or duplicate source finding %q", f.ID)
		}
		if r.Profile != nil && !selected[f.ID] {
			return SoA{}, fmt.Errorf("finding outside scope: %s", f.ID)
		}
		seen[f.ID] = true
		d, present := declared[f.ID]
		if !present {
			d.Applicability = domain.ApplicabilityUnassessed
		}
		if !d.Applicability.IsValid() {
			return SoA{}, fmt.Errorf("invalid source applicability decision %q", f.ID)
		}
		row := SoARow{ControlID: f.ID, ControlName: f.Name, DeclaredApplicability: d.Applicability, EffectiveApplicability: f.Applicability, ApplicabilityConfidence: f.ApplicabilityConfidence, Justification: d.Justification, ApprovedBy: d.ApprovedBy, ReviewedAt: d.ReviewedAt, VerifiedBy: d.VerifiedBy, VerifiedAt: d.VerifiedAt, ImplementationStatus: f.Status, AssessmentConfidence: f.Confidence, AssessmentRationale: f.Reason, Sources: f.Candidates}
		decisionIncomplete := false
		if !present || d.Applicability == domain.ApplicabilityUnassessed {
			row.OpenItems = append(row.OpenItems, "Applicability decision required")
			decisionIncomplete = true
		} else {
			if strings.TrimSpace(d.Justification) == "" {
				row.OpenItems = append(row.OpenItems, "Applicability justification required")
				decisionIncomplete = true
			}
			if strings.TrimSpace(d.ApprovedBy) == "" || !decisionDate(d.ReviewedAt, r.AsOf) {
				row.OpenItems = append(row.OpenItems, "Applicability review and valid date required")
				decisionIncomplete = true
			}
		}
		if d.Applicability == domain.ApplicabilityExcluded && f.Applicability != domain.ApplicabilityExcluded {
			row.OpenItems = append(row.OpenItems, "Declared exclusion not accepted by assessment engine")
			decisionIncomplete = true
		}
		if f.Applicability != d.Applicability && !(d.Applicability == domain.ApplicabilityExcluded && f.Applicability == domain.ApplicabilityApplicable) {
			return SoA{}, fmt.Errorf("source finding %q has an inconsistent applicability decision", f.ID)
		}
		if f.Applicability == domain.ApplicabilityExcluded && (d.Applicability != domain.ApplicabilityExcluded || decisionIncomplete) {
			return SoA{}, fmt.Errorf("source finding %q excludes a control without required decision metadata", f.ID)
		}
		if (f.Applicability == domain.ApplicabilityExcluded) != (f.Status == domain.StatusNotApplicable) {
			return SoA{}, fmt.Errorf("source finding %q has inconsistent exclusion and implementation statuses", f.ID)
		}
		if decisionIncomplete {
			out.Summary.MissingOrInvalidDecision++
		}
		switch f.Applicability {
		case domain.ApplicabilityApplicable:
			out.Summary.Applicable++
		case domain.ApplicabilityExcluded:
			out.Summary.Excluded++
			if f.ApplicabilityConfidence != domain.ApplicabilityConfDecisionVerified {
				out.Summary.ExclusionsUnverified++
				// Approval is not independent verification; a review note, not a retroactive reversal.
				row.OpenItems = append(row.OpenItems, "Approved exclusion not independently verified")
			}
		case domain.ApplicabilityUnassessed:
			out.Summary.Unassessed++
		}
		switch f.Status {
		case domain.StatusCovered:
			out.Summary.Covered++
		case domain.StatusPartial:
			out.Summary.Partial++
		case domain.StatusGap:
			out.Summary.Gap++
		case domain.StatusNotApplicable:
			out.Summary.NotApplicable++
		case domain.StatusUnassessed:
			if f.Applicability == domain.ApplicabilityApplicable {
				out.Summary.ImplementationUnknown++
				row.OpenItems = append(row.OpenItems, "Implementation assessment required")
			}
		}
		out.Rows = append(out.Rows, row)
	}
	for id := range declared {
		if !seen[id] {
			return SoA{}, fmt.Errorf("source decision %q absent from assessment rows", id)
		}
	}
	out.Summary.Total = len(out.Rows)
	if out.Summary.MissingOrInvalidDecision > 0 || out.Summary.Unassessed > 0 || out.Summary.ImplementationUnknown > 0 {
		out.Status = SoAStatusIncomplete
	}
	return out, nil
}

func RenderSoA(w io.Writer, s SoA, format string) error {
	format = ui.Format(w, format, "markdown")
	if format == "text" {
		return renderSoAText(w, s)
	}
	switch format {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(s)
	case "csv":
		cw := csv.NewWriter(w)
		header := []string{"soa_status", "scope_limit", "organisation", "assessment_date", "catalogue_id", "catalogue_version", "catalogue_sha256", "control_id", "control_name", "declared_applicability", "effective_applicability", "applicability_confidence", "justification", "approved_by", "reviewed_at", "verified_by", "verified_at", "implementation_status", "assessment_confidence", "assessment_rationale", "open_items", "supporting_assessments_json", "source_run_sha256", "workspace_sha256"}
		if err := cw.Write(header); err != nil {
			return err
		}
		for _, row := range s.Rows {
			sources, err := json.Marshal(row.Sources)
			if err != nil {
				return err
			}
			vals := []string{s.Status, s.ScopeLimit, s.Organisation.Name, s.AsOf, s.CatalogueID, s.CatalogueVersion, s.CatalogueSHA256, row.ControlID, row.ControlName, string(row.DeclaredApplicability), string(row.EffectiveApplicability), string(row.ApplicabilityConfidence), row.Justification, row.ApprovedBy, row.ReviewedAt, row.VerifiedBy, row.VerifiedAt, string(row.ImplementationStatus), string(row.AssessmentConfidence), row.AssessmentRationale, strings.Join(row.OpenItems, "; "), string(sources), s.SourceRunSHA256, s.WorkspaceSHA256}
			for i := range vals {
				vals[i] = spreadsheet(vals[i])
			}
			if err := cw.Write(vals); err != nil {
				return err
			}
		}
		cw.Flush()
		return cw.Error()
	case "text", "markdown":
		var b strings.Builder
		fmt.Fprintf(&b, "# Statement of Applicability — %s\n\n**Draft: %s**. Requires organisational review; not a certification or compliance decision.\n\n%s\n\nScope: %s\n\nCatalogue: %s (%s) | Assessment date: %s | Declared assessor: %s\n\n", md(s.Organisation.Name), s.Status, md(s.ScopeLimit), md(s.Organisation.ScopeStatement), s.CatalogueID, s.CatalogueVersion, s.AsOf, md(s.Actor))
		if s.Profile != nil {
			fmt.Fprintf(&b, "Scoped SoA view only — %s (%s). This is not the organisation-wide statement.\n\n", md(s.Profile.Name), md(s.Profile.Scope))
		}
		n := s.Summary
		fmt.Fprintf(&b, "Controls: %d | Applicable: %d | Excluded: %d | Applicability unassessed: %d\n\n", n.Total, n.Applicable, n.Excluded, n.Unassessed)
		fmt.Fprintf(&b, "Missing or invalid decisions: %d | Applicable implementation unknown: %d | Approved exclusions not independently verified: %d\n\n", n.MissingOrInvalidDecision, n.ImplementationUnknown, n.ExclusionsUnverified)
		fmt.Fprintf(&b, "Implementation: %d covered, %d partial, %d gap, %d not applicable. A documented gap does not itself make an applicability decision incomplete.\n\n", n.Covered, n.Partial, n.Gap, n.NotApplicable)
		fmt.Fprintln(&b, "| Control | Declared → effective applicability | Decision confidence | Justification and review | Implementation | Assessment confidence | Open items |\n|---|---|---|---|---|---|---|")
		for _, row := range s.Rows {
			review := row.Justification
			if row.ApprovedBy != "" {
				review += "; approved by " + row.ApprovedBy + " (" + row.ReviewedAt + ")"
			}
			if row.VerifiedBy != "" {
				review += "; verification recorded by " + row.VerifiedBy + " (" + row.VerifiedAt + ")"
			}
			fmt.Fprintf(&b, "| %s %s | %s → %s | %s | %s | %s | %s | %s |\n", md(row.ControlID), md(row.ControlName), row.DeclaredApplicability, row.EffectiveApplicability, row.ApplicabilityConfidence, md(review), row.ImplementationStatus, row.AssessmentConfidence, md(strings.Join(row.OpenItems, "; ")))
		}
		fmt.Fprintln(&b, "\n## Assessment references")
		for _, row := range s.Rows {
			if len(row.Sources) == 0 {
				continue
			}
			fmt.Fprintf(&b, "- %s: %s\n", md(row.ControlID), md(row.AssessmentRationale))
			for _, c := range row.Sources {
				fmt.Fprintf(&b, "  - %s; %s; %s\n", md(c.Source), c.Status, c.Confidence)
				for _, e := range c.Evidence {
					fmt.Fprintf(&b, "    - %s: %s\n", md(e.ID), md(e.Ref))
				}
			}
		}
		fmt.Fprintf(&b, "\nSource run: %s\nWorkspace: %s\nCatalogue: %s\n\nThis draft preserves the source assessment and does not amend workspace decisions.\n", s.SourceRunSHA256, s.WorkspaceSHA256, s.CatalogueSHA256)
		_, err := io.WriteString(w, b.String())
		return err
	default:
		return fmt.Errorf("unsupported format %q", format)
	}
}
