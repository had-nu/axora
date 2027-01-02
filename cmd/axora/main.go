package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/had-nu/axora/internal/catalog"
	"github.com/had-nu/axora/internal/domain"
	"github.com/had-nu/axora/internal/report"
	"github.com/had-nu/axora/internal/ui"
	"github.com/had-nu/axora/internal/validate"
	"github.com/had-nu/axora/internal/workspace"
)

func usage(w io.Writer) {
	fmt.Fprintln(w, `axora — evidence-based control assessment

Usage:
  axora init --workspace DIR --organisation NAME --scope TEXT
  axora validate --workspace DIR [--format auto|text|json]
  axora assess --workspace DIR --actor NAME [--profile ID] [--baseline FILE] [--as-of YYYY-MM-DD] [--strict] [--format auto|text|json|markdown|csv]
  axora report --run FILE [--format auto|text|json|markdown|csv]
  axora soa --run FILE [--strict] [--format auto|text|json|markdown|csv]
  axora evidence --workspace DIR [--profile ID] [--format auto|text|json|markdown|csv]
  axora evidence --run FILE [--format auto|text|json|markdown|csv]
  axora diff --before FILE --after FILE [--format auto|text|json|markdown|csv]
  axora verify --run FILE [--expected SHA256]
  axora risk --run FILE [--format auto|text|json|markdown|csv]
  axora roadmap --run FILE [--format auto|text|json|markdown|csv]
  axora import --workspace DIR --kind assets|controls|evidence --file CSV [--apply]
  axora export --workspace DIR --kind assets|controls|evidence
  axora history --workspace DIR [--format auto|text|json]
  axora checkpoint --workspace DIR
  axora verify-history --workspace DIR --checkpoint FILE
  axora version

Exit codes: 0 success, 2 invalid inputs, 3 strict assessment or SoA incomplete, 4 run integrity error.`)
}
func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
func run(args []string, out, errOut io.Writer) int {
	fail := func(code int, err error) int { fmt.Fprintln(errOut, "axora:", ui.Sanitize(err.Error())); return code }
	if len(args) == 0 {
		usage(errOut)
		return 2
	}
	switch args[0] {
	case "help", "--help", "-h":
		usage(out)
		return 0
	case "version", "--version":
		fmt.Fprintln(out, report.EngineVersion)
		return 0
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	fs.SetOutput(errOut)
	cmd := args[0]
	if cmd == "history" || cmd == "checkpoint" || cmd == "verify-history" {
		dir := fs.String("workspace", ".", "workspace directory")
		var checkpoint, historyFormat *string
		if cmd == "history" {
			historyFormat = fs.String("format", "auto", "history format")
		}
		if cmd == "verify-history" {
			checkpoint = fs.String("checkpoint", "", "externally retained checkpoint JSON")
		}
		if err := fs.Parse(args[1:]); err != nil {
			if err == flag.ErrHelp {
				return 0
			}
			return 2
		}
		if fs.NArg() != 0 {
			return fail(2, fmt.Errorf("unexpected positional arguments"))
		}
		h, err := report.History(*dir)
		if err != nil {
			return fail(4, err)
		}
		if cmd == "verify-history" {
			if *checkpoint == "" {
				return fail(2, fmt.Errorf("--checkpoint required"))
			}
			expected, err := report.ReadCheckpoint(*checkpoint)
			if err != nil {
				return fail(4, err)
			}
			if err := report.VerifyHistory(h, expected); err != nil {
				return fail(4, err)
			}
			fmt.Fprintf(out, "Verified %d checkpoint runs; %d current runs.\n", len(expected.Entries), len(h.Entries))
			return 0
		}
		if cmd == "history" {
			f := ui.Format(out, *historyFormat, "json")
			if f == "text" {
				if err := report.RenderHistoryText(out, h); err != nil {
					return fail(2, err)
				}
				return 0
			}
			if f != "json" {
				return fail(2, fmt.Errorf("unsupported history format"))
			}
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(h); err != nil {
			return fail(2, err)
		}
		if cmd == "checkpoint" {
			fmt.Fprintln(errOut, "Retain this checkpoint outside the workspace; local history is not tamper-proof.")
		}
		return 0
	}
	if cmd == "import" || cmd == "export" {
		dir := fs.String("workspace", ".", "workspace directory")
		kind := fs.String("kind", "", "assets, controls or evidence")
		var path *string
		var apply *bool
		if cmd == "import" {
			path = fs.String("file", "", "input CSV")
			apply = fs.Bool("apply", false, "apply validated preview to workspace")
		}
		if err := fs.Parse(args[1:]); err != nil {
			if err == flag.ErrHelp {
				return 0
			}
			return 2
		}
		if fs.NArg() != 0 {
			return fail(2, fmt.Errorf("unexpected positional arguments"))
		}
		ws, hash, err := workspace.Load(*dir)
		if err != nil {
			return fail(2, err)
		}
		if cmd == "export" {
			header, rows, err := workspace.ExportRows(ws, *kind)
			if err != nil {
				return fail(2, err)
			}
			cw := csv.NewWriter(out)
			if err := cw.Write(header); err != nil {
				return fail(2, err)
			}
			for _, row := range rows {
				for i := range row {
					row[i] = report.SpreadsheetSafe(row[i])
				}
				if err := cw.Write(row); err != nil {
					return fail(2, err)
				}
			}
			cw.Flush()
			if err := cw.Error(); err != nil {
				return fail(2, err)
			}
			return 0
		}
		merged, plan, err := workspace.PrepareImport(ws, *kind, *path)
		if err != nil {
			return fail(2, err)
		}
		cat, err := catalog.LoadAnnexA()
		if err != nil {
			return fail(2, err)
		}
		vr := validate.ValidateWorkspace(merged, cat)
		if vr.HasStructuralErrors() {
			enc := json.NewEncoder(out)
			enc.SetIndent("", "  ")
			_ = enc.Encode(vr)
			return 2
		}
		if *apply {
			if err := workspace.ApplyImport(*dir, hash, plan); err != nil {
				return fail(2, err)
			}
			fmt.Fprintln(errOut, "Applied", plan.Target)
		} else {
			fmt.Fprintln(errOut, "Preview only; use --apply to add these records.")
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(struct {
			Plan       workspace.ImportPlan `json:"import"`
			Validation validate.Report      `json:"validation"`
		}{plan, vr}); err != nil {
			return fail(2, err)
		}
		return 0
	}
	if cmd == "diff" {
		before := fs.String("before", "", "earlier run")
		after := fs.String("after", "", "later run")
		format := fs.String("format", "auto", "report format")
		if err := fs.Parse(args[1:]); err != nil {
			if err == flag.ErrHelp {
				return 0
			}
			return 2
		}
		if *before == "" || *after == "" || fs.NArg() != 0 {
			return fail(2, fmt.Errorf("--before and --after required"))
		}
		a, err := report.Read(*before)
		if err != nil {
			return fail(4, err)
		}
		b, err := report.Read(*after)
		if err != nil {
			return fail(4, err)
		}
		d, err := report.Compare(a, b)
		if err != nil {
			return fail(2, err)
		}
		if err := report.RenderDiff(out, d, *format); err != nil {
			return fail(2, err)
		}
		return 0
	}
	if cmd == "verify" {
		path := fs.String("run", "", "run JSON")
		expected := fs.String("expected", "", "externally retained run SHA-256")
		if err := fs.Parse(args[1:]); err != nil {
			if err == flag.ErrHelp {
				return 0
			}
			return 2
		}
		if *path == "" || fs.NArg() != 0 {
			return fail(2, fmt.Errorf("--run FILE required"))
		}
		r, err := report.Read(*path)
		if err != nil {
			return fail(4, err)
		}
		if *expected != "" && !strings.EqualFold(strings.TrimPrefix(*expected, "sha256:"), strings.TrimPrefix(r.RunHash, "sha256:")) {
			return fail(4, fmt.Errorf("external digest mismatch"))
		}
		fmt.Fprintln(out, r.RunHash)
		if *expected == "" {
			fmt.Fprintln(errOut, "Local integrity check only; retain the digest outside the workspace for later verification.")
		}
		return 0
	}
	if cmd == "report" || cmd == "soa" || cmd == "risk" || cmd == "roadmap" {
		path := fs.String("run", "", "historical run JSON")
		format := fs.String("format", "auto", "report format")
		var soaStrict *bool
		if cmd == "soa" {
			soaStrict = fs.Bool("strict", false, "exit 3 if the draft has incomplete mandatory information")
		}
		if err := fs.Parse(args[1:]); err != nil {
			if err == flag.ErrHelp {
				return 0
			}
			return 2
		}
		if *path == "" || fs.NArg() != 0 {
			return fail(2, fmt.Errorf("--run FILE required"))
		}
		r, err := report.Read(*path)
		if err != nil {
			return fail(4, err)
		}
		if cmd == "risk" {
			rv, err := report.BuildRisk(r)
			if err != nil {
				return fail(2, err)
			}
			if err := report.RenderRisk(out, rv, *format); err != nil {
				return fail(2, err)
			}
			return 0
		}
		if cmd == "roadmap" {
			rv, err := report.BuildRoadmap(r)
			if err != nil {
				return fail(2, err)
			}
			if err := report.RenderRoadmap(out, rv, *format); err != nil {
				return fail(2, err)
			}
			return 0
		}
		if cmd == "soa" {
			soa, err := report.BuildSoA(r)
			if err != nil {
				return fail(4, err)
			}
			if err := report.RenderSoA(out, soa, *format); err != nil {
				return fail(2, err)
			}
			if *soaStrict && soa.Status == report.SoAStatusIncomplete {
				return 3
			}
			return 0
		}
		if err := report.Render(out, r, *format); err != nil {
			return fail(2, err)
		}
		return 0
	}
	if cmd != "init" && cmd != "validate" && cmd != "assess" && cmd != "evidence" {
		usage(errOut)
		return 2
	}
	dir := fs.String("workspace", ".", "workspace directory")
	var org, scope, actor, asOf, format, profileID, evidenceRun, baseline *string
	var strict *bool
	if cmd == "validate" {
		format = fs.String("format", "auto", "validation format")
	}
	if cmd == "init" {
		org = fs.String("organisation", "", "organisation name")
		scope = fs.String("scope", "", "scope statement")
	}
	if cmd == "assess" || cmd == "evidence" {
		profileID = fs.String("profile", "all", "assessment profile id")
	}
	if cmd == "evidence" {
		evidenceRun = fs.String("run", "", "historical run (instead of current workspace)")
		format = fs.String("format", "auto", "report format")
	}
	if cmd == "assess" {
		actor = fs.String("actor", "", "declared assessor")
		baseline = fs.String("baseline", "", "explicit prior assessment run")
		asOf = fs.String("as-of", time.Now().UTC().Format(domain.DateLayout), "assessment date")
		format = fs.String("format", "auto", "report format")
		strict = fs.Bool("strict", false, "fail on accountability gaps or unassessed controls")
	}
	if err := fs.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		return fail(2, fmt.Errorf("unexpected positional arguments"))
	}
	if cmd == "evidence" && *evidenceRun != "" {
		if *profileID != "all" || *dir != "." {
			return fail(2, fmt.Errorf("--run cannot be combined with --workspace or --profile"))
		}
		r, err := report.Read(*evidenceRun)
		if err != nil {
			return fail(4, err)
		}
		if r.CatalogueTotal == 0 && r.EvidenceRegister == nil {
			return fail(2, fmt.Errorf("source run predates the evidence register"))
		}
		if err := report.RenderEvidence(out, r.EvidenceRegister, *format); err != nil {
			return fail(2, err)
		}
		return 0
	}
	cat, err := catalog.LoadAnnexA()
	if err != nil {
		return fail(2, err)
	}
	if cmd == "init" {
		if err := workspace.Init(*dir, strings.TrimSpace(*org), strings.TrimSpace(*scope), cat); err != nil {
			return fail(2, err)
		}
		fmt.Fprintf(out, "Initialised %s with %d unassessed controls. Review scope and policy defaults before assessment.\n", ui.Sanitize(*dir), len(cat.Controls))
		return 0
	}
	ws, hash, err := workspace.Load(*dir)
	if err != nil {
		return fail(2, err)
	}
	vr := validate.ValidateWorkspace(ws, cat)
	if strings.TrimSpace(ws.Config.Organisation.Name) == "" || strings.TrimSpace(ws.Config.Organisation.ScopeStatement) == "" || ws.Config.Framework == "" {
		vr.StructuralErrors = append(vr.StructuralErrors, validate.ValidationIssue{Code: "missing_scope", Entity: "config", Message: "organisation name, scope and framework required"})
	}
	if ws.Config.EvidencePolicy.DefaultMaxAgeDays <= 0 {
		vr.StructuralErrors = append(vr.StructuralErrors, validate.ValidationIssue{Code: "invalid_evidence_policy", Entity: "config", Message: "positive default_max_age_days required"})
	}
	if cmd == "validate" || vr.HasStructuralErrors() {
		if cmd == "validate" {
			f := ui.Format(out, *format, "json")
			if f == "text" {
				if err := report.RenderValidationText(out, vr); err != nil {
					return fail(2, err)
				}
				if vr.HasStructuralErrors() {
					return 2
				}
				return 0
			}
			if f != "json" {
				return fail(2, fmt.Errorf("unsupported validation format"))
			}
		} else if cmd == "assess" && ui.Format(out, *format, "markdown") == "text" {
			if err := report.RenderValidationText(out, vr); err != nil {
				return fail(2, err)
			}
			return 2
		}

		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(vr); err != nil {
			return fail(2, err)
		}
		if vr.HasStructuralErrors() {
			return 2
		}
		return 0
	}
	profile, err := workspace.ResolveProfile(ws, *profileID)
	if err != nil {
		return fail(2, err)
	}
	ws, records := workspace.CheckEvidence(*dir, ws, profile)
	if cmd == "evidence" {
		if err := report.RenderEvidence(out, records, *format); err != nil {
			return fail(2, err)
		}
		return 0
	}
	if strings.TrimSpace(*actor) == "" {
		return fail(2, fmt.Errorf("--actor required"))
	}
	date, err := time.Parse(domain.DateLayout, *asOf)
	if err != nil {
		return fail(2, err)
	}
	switch *format {
	case "auto", "text", "markdown", "json", "csv":
	default:
		return fail(2, fmt.Errorf("unsupported report format"))
	}
	r := report.NewScoped(ws, cat, hash, *actor, date, vr, *strict, profile, records)
	if *baseline != "" {
		prior, err := report.Read(*baseline)
		if err != nil {
			return fail(4, err)
		}
		r, err = report.WithBaseline(r, prior, *strict)
		if err != nil {
			return fail(2, err)
		}
	}

	path, err := report.Save(*dir, r)
	if err != nil {
		return fail(2, err)
	}
	fmt.Fprintln(errOut, "Saved run:", ui.Sanitize(path))
	if err := report.Render(out, r, *format); err != nil {
		return fail(2, err)
	}
	if r.StrictFailed {
		return 3
	}
	return 0
}
