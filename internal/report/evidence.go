package report

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"github.com/had-nu/axora/internal/domain"
	"github.com/had-nu/axora/internal/ui"
	"github.com/had-nu/axora/internal/validate"
	"github.com/had-nu/axora/internal/workspace"
	"io"
	"strings"
)

func RenderEvidence(w io.Writer, records []workspace.EvidenceRecord, format string) error {
	format = ui.Format(w, format, "markdown")
	if format == "text" {
		return renderEvidenceText(w, records)
	}
	switch format {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(records)
	case "csv":
		cw := csv.NewWriter(w)
		if err := cw.Write([]string{"owner_type", "owner_id", "evidence_id", "reference", "local_path", "expected_sha256", "observed_sha256", "size_bytes", "integrity_status", "limitation", "verification_status", "collected_at", "verified_by", "verified_at"}); err != nil {
			return err
		}
		for _, e := range records {
			row := []string{e.OwnerType, e.OwnerID, e.EvidenceID, e.Ref, e.LocalPath, e.ExpectedSHA256, e.ObservedSHA256, fmt.Sprint(e.Size), e.IntegrityStatus, e.Limitation, string(e.Verification), e.CollectedAt, e.VerifiedBy, e.VerifiedAt}
			for i := range row {
				row[i] = spreadsheet(row[i])
			}
			if err := cw.Write(row); err != nil {
				return err
			}
		}
		cw.Flush()
		return cw.Error()
	case "text", "markdown":
		var b strings.Builder
		fmt.Fprintln(&b, "# Evidence register\n\nHash matches establish byte identity, not adequacy or authenticity. Reference-only records are not opened.\n\n| Record | Reference | Integrity | SHA-256 observed | Declared verification | Limitation |\n|---|---|---|---|---|---|")
		for _, e := range records {
			fmt.Fprintf(&b, "| %s/%s/%s | %s | %s | %s | %s | %s |\n", md(e.OwnerType), md(e.OwnerID), md(e.EvidenceID), md(e.Ref), md(e.IntegrityStatus), md(e.ObservedSHA256), e.Verification, md(e.Limitation))
		}
		_, err := io.WriteString(w, b.String())
		return err
	default:
		return fmt.Errorf("unsupported format %q", format)
	}
}

func scopedValidation(ws domain.Workspace, p *domain.AssessmentProfile, vr validate.Report) validate.Report {
	if p == nil {
		return vr
	}
	relevant := map[string]bool{}
	add := func(kind, id string) { relevant[kind+"\x00"+id] = true }
	has := func(kind, id string) bool { return relevant[kind+"\x00"+id] }
	for _, id := range p.ControlIDs {
		add("soa", id)
	}
	for _, m := range ws.Mappings {
		if has("soa", m.AnnexAID) {
			add("mapping", m.MappingID)
			add("control", m.ControlID)
		}
	}
	for _, b := range ws.Bundles {
		if has("soa", b.AnnexAID) {
			add("bundle", b.BundleID)
			for _, m := range b.Members {
				add("control", m.ControlID)
			}
		}
	}
	for _, d := range ws.DirectAssessments {
		if has("soa", d.AnnexAID) {
			add("direct_assessment", d.ID)
		}
	}
	for _, r := range ws.Risks {
		for _, id := range r.AnnexAIDs {
			if has("soa", id) {
				add("risk", r.ID)
				for _, a := range r.AssetIDs {
					add("asset", a)
				}
			}
		}
	}
	for _, t := range ws.Treatments {
		if has("risk", t.RiskID) {
			add("treatment", t.ID)
		}
	}
	for _, a := range ws.Assets {
		for _, id := range a.ApplicableControls {
			if has("soa", id) || has("control", id) {
				add("asset", a.ID)
			}
		}
	}
	out := validate.Report{StructuralErrors: vr.StructuralErrors}
	for _, v := range vr.AccountabilityGaps {
		if has(v.Entity, v.ID) || v.Entity == "config" {
			out.AccountabilityGaps = append(out.AccountabilityGaps, v)
		}
	}
	return out
}
