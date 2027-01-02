package report

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSafety(t *testing.T) {
	for _, s := range []string{"=2+2", " \t@formula", "+1", "-1", "\rformula"} {
		if spreadsheet(s)[0] != '\'' {
			t.Errorf("not escaped: %q", s)
		}
	}
	if clean("x\x1b[2J\u202e") != "x [2J " {
		t.Fatal("unsafe terminal characters retained")
	}
	dir := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, ".axora")); err != nil {
		t.Fatal(err)
	}
	if _, err := Save(dir, Run{}); err == nil {
		t.Fatal("unsafe output symlink accepted")
	}
}
