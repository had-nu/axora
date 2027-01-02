package report

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/had-nu/axora/internal/ui"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/had-nu/axora/internal/assess"
	"github.com/had-nu/axora/internal/catalog"
	"github.com/had-nu/axora/internal/domain"
	"github.com/had-nu/axora/internal/validate"
	"github.com/had-nu/axora/internal/workspace"
)

const EngineVersion = "0.3.0-mvp"
const ScopeLimit = "Annex A only; excludes ISO/IEC 27001:2022 clauses 4–10. This assessment does not establish overall ISMS conformity."

type Run struct {
	EngineVersion     string                     `json:"engine_version"`
	SchemaVersion     string                     `json:"schema_version"`
	CatalogueID       string                     `json:"catalogue_id"`
	CatalogueVersion  string                     `json:"catalogue_version"`
	CatalogueSHA256   string                     `json:"catalogue_sha256"`
	Organisation      domain.OrganisationContext `json:"organisation"`
	ScopeLimit        string                     `json:"scope_limit"`
	Actor             string                     `json:"actor"`
	AsOf              string                     `json:"as_of"`
	CreatedAt         string                     `json:"created_at"`
	WorkspaceHash     string                     `json:"workspace_sha256"`
	Validation        validate.Report            `json:"validation"`
	Inputs            domain.Workspace           `json:"input_snapshot"`
	Findings          []assess.Finding           `json:"findings"`
	StrictFailed      bool                       `json:"strict_failed"`
	RunHash           string                     `json:"run_sha256"`
	Profile           *domain.AssessmentProfile  `json:"assessment_profile,omitempty"`
	CatalogueTotal    int                        `json:"catalogue_total,omitempty"`
	EvidenceRegister  []workspace.EvidenceRecord `json:"evidence_register,omitempty"`
	BaselineRunSHA256 string                     `json:"baseline_run_sha256,omitempty"`
}

func New(ws domain.Workspace, cat *catalog.Catalogue, hash, actor string, asOf time.Time, vr validate.Report, strict bool) Run {
	return NewScoped(ws, cat, hash, actor, asOf, vr, strict, nil, nil)
}
func NewScoped(ws domain.Workspace, cat *catalog.Catalogue, hash, actor string, asOf time.Time, vr validate.Report, strict bool, profile *domain.AssessmentProfile, records []workspace.EvidenceRecord) Run {

	r := Run{EngineVersion: EngineVersion, SchemaVersion: "0.2-mvp", CatalogueID: cat.CatalogueID, CatalogueVersion: cat.CatalogueVersion, CatalogueSHA256: cat.SHA256, Organisation: ws.Config.Organisation, ScopeLimit: ScopeLimit, Actor: actor, AsOf: asOf.Format(domain.DateLayout), CreatedAt: time.Now().UTC().Format(time.RFC3339Nano), WorkspaceHash: hash, Validation: vr, Inputs: ws, Findings: assess.Evaluate(ws, cat, asOf)}
	r.Profile = profile
	r.CatalogueTotal = len(cat.Controls)
	r.EvidenceRegister = records
	r.Validation = scopedValidation(ws, profile, vr)
	if profile != nil {
		selected := map[string]bool{}
		for _, id := range profile.ControlIDs {
			selected[id] = true
		}
		findings := r.Findings[:0]
		for _, f := range r.Findings {
			if selected[f.ID] {
				findings = append(findings, f)
			}
		}
		r.Findings = findings
		r.ScopeLimit += fmt.Sprintf(" Profile %s (%s): %d of %d catalogue controls assessed; remaining controls are outside this assessment, not excluded from the organisation's SoA.", profile.ID, profile.Scope, len(findings), len(cat.Controls))
		// Preserve the organisation scope and declare the narrower assessment scope separately.
	}
	for _, ev := range records {
		if ev.IntegrityStatus == "mismatch" || ev.IntegrityStatus == "unavailable" || ev.IntegrityStatus == "observed_unpinned" {
			r.Validation.AccountabilityGaps = append(r.Validation.AccountabilityGaps, validate.ValidationIssue{Code: "evidence_integrity", Entity: ev.OwnerType, ID: ev.OwnerID, Message: ev.EvidenceID + ": " + ev.Limitation})
		}
	}
	if strict {
		r.StrictFailed = r.Validation.HasAccountabilityGaps()
		for _, f := range r.Findings {
			if f.Status == domain.StatusUnassessed || f.Applicability == domain.ApplicabilityUnassessed || f.Confidence == domain.ConfidenceInsufficient || f.Confidence == domain.ConfidenceSelfDeclared {
				r.StrictFailed = true
			}
		}
	}
	r.RunHash = r.digest()
	return r
}

// WithBaseline enforces historical accountability against a deliberately selected prior run.
func WithBaseline(r, prior Run, strict bool) (Run, error) {
	d, err := Compare(prior, r)
	if err != nil {
		return r, err
	}
	r.BaselineRunSHA256 = prior.RunHash
	for _, c := range d.Changes {
		switch c.Classification {
		case "closed_id_reused_detected":
			return r, fmt.Errorf("closed_id_reused_detected: %s %s", c.Kind, c.ID)
		case "silent_removal_detected", "tombstone_removed_detected", "tombstone_altered_detected", "unsubstantiated_lifecycle_transition":
			r.Validation.AccountabilityGaps = append(r.Validation.AccountabilityGaps, validate.ValidationIssue{Code: c.Classification, Entity: c.Kind, ID: c.ID, Message: "comparison with explicitly selected prior run"})
			if strict {
				r.StrictFailed = true
			}
		}
	}
	r.RunHash = r.digest()
	return r, nil
}
func (r Run) digest() string {
	r.RunHash = ""
	b, _ := json.Marshal(r)
	h := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(h[:])
}
func (r Run) Verify() bool { return r.RunHash == r.digest() }
func Save(root string, r Run) (string, error) {
	// Generated run records are write-once by the application, not tamper-proof.
	dir := root
	for _, part := range []string{".axora", "runs"} {
		dir = filepath.Join(dir, part)
		if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
			return "", err
		}
		info, err := os.Lstat(dir)
		if err != nil {
			return "", err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("unsafe output directory %s", dir)
		}
	}
	name := strings.TrimPrefix(r.RunHash, "sha256:") + ".json"
	path := filepath.Join(dir, name)
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", err
	}
	if len(data)+1 > 64<<20 {
		return "", fmt.Errorf("run record exceeds 64 MiB limit")
	}
	f, err := os.OpenFile(path, os.O_EXCL|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	_, err = f.Write(append(data, '\n'))
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}
func Read(path string) (Run, error) {
	var r Run
	infoBefore, err := os.Lstat(path)
	if err != nil {
		return r, err
	}
	if !infoBefore.Mode().IsRegular() || infoBefore.Size() > 64<<20 {
		return r, fmt.Errorf("expected a regular run file of at most 64 MiB")
	}
	f, err := os.Open(path)
	if err != nil {
		return r, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return r, err
	}
	if !info.Mode().IsRegular() || info.Size() > 64<<20 {
		return r, fmt.Errorf("expected a regular run file of at most 64 MiB")
	}
	dec := json.NewDecoder(io.LimitReader(f, 64<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return r, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return r, fmt.Errorf("expected one run record")
	}
	if !r.Verify() {
		return r, fmt.Errorf("run hash mismatch")
	}
	return r, nil
}
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, s)
}
func md(s string) string {
	s = clean(s)
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.NewReplacer("[", "&#91;", "]", "&#93;", "`", "&#96;").Replace(s)
	return s
}
func SpreadsheetSafe(s string) string { return spreadsheet(s) }
func spreadsheet(s string) string {
	// Prevent spreadsheet formula interpretation when CSV is opened in an office application.
	if strings.HasPrefix(s, "\t") || strings.HasPrefix(s, "\r") || strings.HasPrefix(s, "\n") {
		return "'" + s
	}
	t := strings.TrimSpace(s)
	if t != "" && strings.ContainsRune("=+-@", rune(t[0])) {
		return "'" + s
	}
	return s
}
func Render(w io.Writer, r Run, format string) error {
	format = ui.Format(w, format, "markdown")
	if format == "text" {
		return renderAssessmentText(w, r)
	}
	switch format {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(r)
	case "csv":
		cw := csv.NewWriter(w)
		header := []string{"scope_limit", "catalogue_id", "catalogue_version", "as_of", "control_id", "control_name", "applicability", "applicability_confidence", "implementation_status", "assessment_confidence", "reason", "candidate_evidence_json", "workspace_sha256", "run_sha256"}
		if err := cw.Write(header); err != nil {
			return err
		}
		for _, f := range r.Findings {
			candidates, _ := json.Marshal(f.Candidates)
			row := []string{r.ScopeLimit, r.CatalogueID, r.CatalogueVersion, r.AsOf, f.ID, f.Name, string(f.Applicability), string(f.ApplicabilityConfidence), string(f.Status), string(f.Confidence), f.Reason, string(candidates), r.WorkspaceHash, r.RunHash}
			for i := range row {
				row[i] = spreadsheet(row[i])
			}
			if err := cw.Write(row); err != nil {
				return err
			}
		}
		cw.Flush()
		return cw.Error()
	case "markdown", "text":
		var b strings.Builder
		counts := map[domain.ImplementationStatus]int{}
		applicability := map[domain.ApplicabilityStatus]int{}
		confidence := map[domain.AssessmentConfidence]int{}
		for _, f := range r.Findings {
			counts[f.Status]++
			applicability[f.Applicability]++
			confidence[f.Confidence]++
		}
		fmt.Fprintf(&b, "# Control assessment — %s\n\n%s\n\nCatalogue: %s (%s) | As of: %s | Actor: %s\n\n", md(r.Organisation.Name), md(r.ScopeLimit), r.CatalogueID, r.CatalogueVersion, r.AsOf, md(r.Actor))
		if r.Profile != nil {
			fmt.Fprintf(&b, "Assessment profile: %s — %s\n\n", md(r.Profile.Name), md(r.Profile.Scope))
		}
		fmt.Fprintf(&b, "Scope: %s\n\nTotal: %d | Covered: %d | Partial: %d | Gap: %d | Unassessed: %d | Not applicable: %d\n\n", md(r.Organisation.ScopeStatement), len(r.Findings), counts[domain.StatusCovered], counts[domain.StatusPartial], counts[domain.StatusGap], counts[domain.StatusUnassessed], counts[domain.StatusNotApplicable])
		fmt.Fprintf(&b, "Applicability: %d applicable | %d excluded | %d unassessed. Confidence: %d verified | %d self-declared | %d observation-only | %d insufficient | %d not applicable.\n\n", applicability[domain.ApplicabilityApplicable], applicability[domain.ApplicabilityExcluded], applicability[domain.ApplicabilityUnassessed], confidence[domain.ConfidenceVerified], confidence[domain.ConfidenceSelfDeclared], confidence[domain.ConfidenceObservationOnly], confidence[domain.ConfidenceInsufficient], confidence[domain.ConfidenceNotApplicable])
		fmt.Fprintf(&b, "Accountability gaps: %d | Strict failed: %t\n\n", len(r.Validation.AccountabilityGaps), r.StrictFailed)
		for _, v := range r.Validation.AccountabilityGaps {
			fmt.Fprintf(&b, "- %s %s: %s\n", md(v.Entity), md(v.ID), md(v.Message))
		}
		fmt.Fprintln(&b, "\n| Control | Applicability | Implementation | Confidence | Rationale |\n|---|---|---|---|---|")
		for _, f := range r.Findings {
			fmt.Fprintf(&b, "| %s %s | %s (%s) | %s | %s | %s |\n", md(f.ID), md(f.Name), f.Applicability, f.ApplicabilityConfidence, f.Status, f.Confidence, md(f.Reason))
		}
		fmt.Fprintln(&b, "\n## Supporting records")
		for _, f := range r.Findings {
			for _, c := range f.Candidates {
				fmt.Fprintf(&b, "- %s / %s: %s (%s). %s\n", md(f.ID), md(c.Source), c.Status, c.Confidence, md(c.Reason))
				if c.Reviewer != "" {
					fmt.Fprintf(&b, "  - Review: %s (%s). %s\n", md(c.Reviewer), md(c.ReviewedAt), md(c.ReviewRationale))
				}
				for _, e := range c.Evidence {
					fmt.Fprintf(&b, "  - %s: %s; %s; current=%t; collected=%s; reviewer=%s; verified=%s; %s\n", md(e.ID), md(e.Ref), e.Verification, e.Current, md(e.CollectedAt), md(e.VerifiedBy), md(e.VerifiedAt), md(e.Limitation))
					if e.IntegrityStatus != "" {
						fmt.Fprintf(&b, "    - Integrity: %s; observed SHA-256: %s\n", md(e.IntegrityStatus), md(e.ObservedSHA256))
					}
				}
			}
		}
		if r.BaselineRunSHA256 != "" {
			fmt.Fprintf(&b, "\nBaseline run: %s\n", r.BaselineRunSHA256)
		}
		fmt.Fprintf(&b, "\nWorkspace: %s\nRun: %s\n\nLocal hash verification detects accidental changes; it is not an external audit ledger. Evidence verification records represent the assessor's judgement. Axora hashes explicitly declared local artefacts only; reference-only records and assessor judgements are not independently authenticated.\n", r.WorkspaceHash, r.RunHash)
		_, err := io.WriteString(w, b.String())
		return err
	default:
		return fmt.Errorf("unsupported format %q", format)
	}
}
