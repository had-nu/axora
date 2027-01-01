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
