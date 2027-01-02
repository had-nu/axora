package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/had-nu/axora/internal/report"
)

func invoke(t *testing.T, want int, args ...string) string {
	t.Helper()
	var out, err bytes.Buffer
	if code := run(args, &out, &err); code != want {
		t.Fatalf("%v: exit %d, want %d\n%s\n%s", args, code, want, out.String(), err.String())
	}
	return out.String()
}
func TestCLIWorkflow(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "client")
	invoke(t, 0, "init", "--workspace", dir, "--organisation", "Example Ltd", "--scope", "Synthetic SaaS")
	invoke(t, 2, "init", "--workspace", dir, "--organisation", "Example Ltd", "--scope", "Synthetic SaaS")
	invoke(t, 0, "validate", "--workspace", dir)
	data := invoke(t, 3, "assess", "--workspace", dir, "--actor", "Reviewer", "--as-of", "2027-01-01", "--strict", "--format", "json")
	var r report.Run
	if err := json.Unmarshal([]byte(data), &r); err != nil {
		t.Fatal(err)
	}
	if !r.StrictFailed || !r.Verify() || len(r.Findings) != 93 {
		t.Fatalf("invalid run: %s", data)
	}
	runs, _ := filepath.Glob(filepath.Join(dir, ".axora", "runs", "*.json"))
	if len(runs) != 1 {
		t.Fatal(runs)
	}
	soaJSON := invoke(t, 3, "soa", "--run", runs[0], "--format", "json", "--strict")
	var soa report.SoA
	if err := json.Unmarshal([]byte(soaJSON), &soa); err != nil || soa.Summary.Total != 93 || soa.Summary.Unassessed != 93 || soa.SourceRunSHA256 != r.RunHash {
		t.Fatal("incorrect SoA projection", err)
	}
	invoke(t, 0, "soa", "--run", runs[0], "--format", "csv")
	if len(invoke(t, 0, "soa", "--run", runs[0], "--format", "markdown")) == 0 {
		t.Fatal("empty SoA")
	}
	if md := invoke(t, 0, "report", "--run", runs[0], "--format", "markdown"); !strings.Contains(md, "Unassessed: 93") {
		t.Fatal(md)
	}
	if csv := invoke(t, 0, "report", "--run", runs[0], "--format", "csv"); !strings.Contains(csv, "Annex A only") {
		t.Fatal("scope missing")
	}
	// Unknown YAML fields abort without saving another run.
	path := filepath.Join(dir, "axora.yaml")
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	_, _ = f.WriteString("\nunknown_field: true\n")
	_ = f.Close()
	invoke(t, 2, "assess", "--workspace", dir, "--actor", "Reviewer")
	after, _ := filepath.Glob(filepath.Join(dir, ".axora", "runs", "*.json"))
	if len(after) != 1 {
		t.Fatal("invalid input saved a run")
	}
	b, _ := os.ReadFile(runs[0])
	b = bytes.Replace(b, []byte("Example Ltd"), []byte("Tampered Ltd"), 1)
	_ = os.WriteFile(runs[0], b, 0600)
	invoke(t, 4, "report", "--run", runs[0])
	invoke(t, 4, "soa", "--run", runs[0])
}

func TestFictionalBenchmark(t *testing.T) {
	src := filepath.Join("..", "..", "examples", "saas")
	target := t.TempDir()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(src, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(target, entry.Name()), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	data := invoke(t, 0, "assess", "--workspace", target, "--actor", "Reviewer", "--as-of", "2027-01-01", "--format", "json")
	var r report.Run
	if err := json.Unmarshal([]byte(data), &r); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, f := range r.Findings {
		counts[string(f.Status)]++
	}
	if counts["covered"] != 1 || counts["partial"] != 6 || counts["gap"] != 1 || counts["unassessed"] != 85 {
		t.Fatal(counts)
	}
	if len(r.Validation.AccountabilityGaps) != 1 {
		t.Fatal(r.Validation)
	}
	invoke(t, 3, "assess", "--workspace", target, "--actor", "Reviewer", "--as-of", "2027-01-01", "--strict", "--format", "json")
}

// copyExample copies only the fictional fixture, not generated run history.
func copyExample(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".axora" {
			return filepath.SkipDir
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0700)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0600)
	})
	if err != nil {
		t.Fatal(err)
	}
}
func runPath(dir string, r report.Run) string {
	return filepath.Join(dir, ".axora", "runs", strings.TrimPrefix(r.RunHash, "sha256:")+".json")
}
func testRun(t *testing.T, output string) report.Run {
	t.Helper()
	var r report.Run
	if err := json.Unmarshal([]byte(output), &r); err != nil || !r.Verify() {
		t.Fatalf("invalid run: %v", err)
	}
	return r
}

func TestIterativeMVP(t *testing.T) {
	src := filepath.Join("..", "..", "examples", "iterative-ai")
	dir := t.TempDir()
	copyExample(t, filepath.Join(src, "before"), dir)
	a := testRun(t, invoke(t, 0, "assess", "--workspace", dir, "--profile", "secure-ai", "--actor", "Reviewer", "--as-of", "2027-01-01", "--format", "json"))
	if a.Profile == nil || a.Profile.ID != "secure-ai" || a.CatalogueTotal != 93 || len(a.Findings) != 4 {
		t.Fatalf("bad profile scope: %+v", a.Profile)
	}
	ap := runPath(dir, a)
	check := invoke(t, 0, "checkpoint", "--workspace", dir)
	checkpoint := filepath.Join(t.TempDir(), "checkpoint.json")
	if err := os.WriteFile(checkpoint, []byte(check), 0600); err != nil {
		t.Fatal(err)
	}
	copyExample(t, filepath.Join(src, "after"), dir)
	originalAssets, _ := os.ReadFile(filepath.Join(dir, "assets.yaml"))
	invoke(t, 0, "import", "--workspace", dir, "--kind", "assets", "--file", filepath.Join(src, "assets-import.csv"))
	unchanged, _ := os.ReadFile(filepath.Join(dir, "assets.yaml"))
	if !bytes.Equal(originalAssets, unchanged) {
		t.Fatal("preview modified workspace")
	}
	invoke(t, 0, "import", "--workspace", dir, "--kind", "assets", "--file", filepath.Join(src, "assets-import.csv"), "--apply")
	invoke(t, 2, "import", "--workspace", dir, "--kind", "assets", "--file", filepath.Join(src, "assets-import.csv"), "--apply")
	if csv := invoke(t, 0, "export", "--workspace", dir, "--kind", "assets"); !strings.Contains(csv, "AST-AI") {
		t.Fatal("CSV export missing imported asset")
	}
	b := testRun(t, invoke(t, 3, "assess", "--workspace", dir, "--profile", "secure-ai", "--actor", "Reviewer", "--as-of", "2027-04-01", "--baseline", ap, "--strict", "--format", "json"))
	bp := runPath(dir, b)
	if b.BaselineRunSHA256 != a.RunHash || !b.StrictFailed {
		t.Fatal("baseline or strict record missing")
	}
	outcomes := map[string]string{}
	for _, f := range b.Findings {
		outcomes[f.ID] = string(f.Status)
	}
	if outcomes["A.8.25"] != "covered" || outcomes["A.8.10"] != "unassessed" || outcomes["A.8.28"] != "partial" || outcomes["A.5.34"] != "gap" {
		t.Fatal(outcomes)
	}
	var soa report.SoA
	if err := json.Unmarshal([]byte(invoke(t, 3, "soa", "--run", bp, "--strict", "--format", "json")), &soa); err != nil {
		t.Fatal(err)
	}
	if soa.Summary.Total != 4 || soa.CatalogueTotal != 93 || soa.Summary.Excluded != 0 || soa.Summary.ImplementationUnknown != 1 {
		t.Fatalf("scope counted as exclusions: %+v", soa)
	}
	var diff report.Comparison
	if err := json.Unmarshal([]byte(invoke(t, 0, "diff", "--before", ap, "--after", bp, "--format", "json")), &diff); err != nil {
		t.Fatal(err)
	}
	if !diff.Comparable {
		t.Fatal(diff.Limitations)
	}
	improved, changed, riskChanged := false, false, false
	for _, c := range diff.Changes {
		if c.ID == "A.8.25" && c.Classification == "verified_assessment_improved" {
			improved = true
		}
		if c.Kind == "evidence" && c.Classification == "observed_evidence_bytes_changed" {
			changed = true
		}
		if c.Kind == "risk_projection" && c.ID == "R-SDLC" {
			riskChanged = true
		}
	}
	if !improved || !changed || !riskChanged {
		t.Fatalf("missing comparison signal: %t %t %t", improved, changed, riskChanged)
	}
	if md := invoke(t, 0, "diff", "--before", ap, "--after", bp, "--format", "markdown"); !strings.Contains(md, "gap (verified) → covered (verified)") {
		t.Fatal("human-readable transition missing")
	}
	var rr report.RiskReport
	if err := json.Unmarshal([]byte(invoke(t, 0, "risk", "--run", bp, "--format", "json")), &rr); err != nil {
		t.Fatal(err)
	}
	disposition := map[string]string{}
	for _, row := range rr.Rows {
		disposition[row.Risk.ID] = string(row.Disposition)
	}
	if disposition["R-SDLC"] != "mitigated" || disposition["R-PRIVACY"] != "accepted" || disposition["R-DELETE"] != "open" {
		t.Fatal(disposition)
	}
	for _, f := range rr.Findings {
		if f.ControlID == "A.5.34" && (f.ImplementationStatus != "gap" || f.Disposition != "accepted") {
			t.Fatal("risk acceptance changed control gap")
		}
	}
	invoke(t, 0, "roadmap", "--run", bp, "--format", "csv")
	if ev := invoke(t, 0, "evidence", "--run", bp, "--format", "csv"); !strings.Contains(ev, "mismatch") {
		t.Fatal("historical register missing hash mismatch")
	}
	invoke(t, 0, "verify", "--run", bp, "--expected", b.RunHash)
	invoke(t, 4, "verify", "--run", bp, "--expected", a.RunHash)
	invoke(t, 0, "verify-history", "--workspace", dir, "--checkpoint", checkpoint)
	// A profile change must not masquerade as an improvement or as exclusions.
	cfg := filepath.Join(dir, "axora.yaml")
	data, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(data), "  - A.8.28\n", "", 1)
	if s == string(data) {
		t.Fatal("test fixture changed")
	}
	if err := os.WriteFile(cfg, []byte(s), 0600); err != nil {
		t.Fatal(err)
	}
	c := testRun(t, invoke(t, 0, "assess", "--workspace", dir, "--profile", "secure-ai", "--actor", "Reviewer", "--as-of", "2027-04-02", "--format", "json"))
	cp := runPath(dir, c)
	if err := json.Unmarshal([]byte(invoke(t, 0, "diff", "--before", bp, "--after", cp, "--format", "json")), &diff); err != nil {
		t.Fatal(err)
	}
	if diff.Comparable || len(c.Findings) != 3 {
		t.Fatal("scope change not detected")
	}
	if err := os.Remove(ap); err != nil {
		t.Fatal(err)
	}
	invoke(t, 4, "verify-history", "--workspace", dir, "--checkpoint", checkpoint)
}
