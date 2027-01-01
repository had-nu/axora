package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/had-nu/axora/internal/catalog"
)

func TestWorkspaceRoundtrip(t *testing.T) {
	cat, err := catalog.LoadAnnexA()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "client")
	if err := Init(dir, "Organisation", "Scope", cat); err != nil {
		t.Fatal(err)
	}
	ws, h, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(ws.SoA) != 93 || !strings.HasPrefix(h, "sha256:") {
		t.Fatalf("bad initial workspace: %d %s", len(ws.SoA), h)
	}
	_, h2, err := Load(dir)
	if err != nil || h != h2 {
		t.Fatal("unstable input hash", err)
	}
	p := filepath.Join(dir, "controls.yaml")
	if err := os.WriteFile(p, []byte("[]\n# comment\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, h2, err = Load(dir)
	if err != nil || h == h2 {
		t.Fatal("raw byte hash not changed", err)
	}
	if err := os.WriteFile(p, []byte("[]\n---\n[]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err = Load(dir); err == nil {
		t.Fatal("multi-document YAML accepted")
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "assets.yaml"), p); err != nil {
		t.Fatal(err)
	}
	if _, _, err = Load(dir); err == nil {
		t.Fatal("symlink input accepted")
	}
}
