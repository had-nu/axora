package main

import (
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
	"github.com/had-nu/axora/internal/validate"
	"github.com/had-nu/axora/internal/workspace"
)

func usage(w io.Writer) {
	fmt.Fprintln(w, `axora — evidence-based control assessment

Usage:
  axora init --workspace DIR --organisation NAME --scope TEXT
  axora validate --workspace DIR
  axora assess --workspace DIR --actor NAME [--as-of YYYY-MM-DD] [--strict] [--format text|json|markdown|csv]
  axora report --run FILE [--format text|json|markdown|csv]
  axora version

Exit codes: 0 success, 2 invalid inputs, 3 strict assessment failed, 4 run integrity error.`)
}
func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
func run(args []string, out, errOut io.Writer) int {
	fail := func(code int, err error) int { fmt.Fprintln(errOut, "axora:", err); return code }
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
	if cmd == "report" {
		path := fs.String("run", "", "historical run JSON")
		format := fs.String("format", "markdown", "report format")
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
		if err := report.Render(out, r, *format); err != nil {
			return fail(2, err)
		}
		return 0
	}
	if cmd != "init" && cmd != "validate" && cmd != "assess" {
		usage(errOut)
		return 2
	}
	dir := fs.String("workspace", ".", "workspace directory")
	var org, scope, actor, asOf, format *string
	var strict *bool
	if cmd == "init" {
		org = fs.String("organisation", "", "organisation name")
		scope = fs.String("scope", "", "scope statement")
	}
	if cmd == "assess" {
		actor = fs.String("actor", "", "declared assessor")
		asOf = fs.String("as-of", time.Now().UTC().Format(domain.DateLayout), "assessment date")
		format = fs.String("format", "text", "report format")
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
	cat, err := catalog.LoadAnnexA()
	if err != nil {
		return fail(2, err)
	}
	if cmd == "init" {
		if err := workspace.Init(*dir, strings.TrimSpace(*org), strings.TrimSpace(*scope), cat); err != nil {
			return fail(2, err)
		}
		fmt.Fprintf(out, "Initialised %s with %d unassessed controls. Review scope and policy defaults before assessment.\n", *dir, len(cat.Controls))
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
	if strings.TrimSpace(*actor) == "" {
		return fail(2, fmt.Errorf("--actor required"))
	}
	date, err := time.Parse(domain.DateLayout, *asOf)
	if err != nil {
		return fail(2, err)
	}
	switch *format {
	case "text", "markdown", "json", "csv":
	default:
		return fail(2, fmt.Errorf("unsupported report format"))
	}
	r := report.New(ws, cat, hash, *actor, date, vr, *strict)
	path, err := report.Save(*dir, r)
	if err != nil {
		return fail(2, err)
	}
	fmt.Fprintln(errOut, "Saved run:", path)
	if err := report.Render(out, r, *format); err != nil {
		return fail(2, err)
	}
	if r.StrictFailed {
		return 3
	}
	return 0
}
