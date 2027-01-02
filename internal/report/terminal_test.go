package report

import (
	"bytes"
	"strings"
	"testing"
)

func TestTerminalDiffHasReadableIDs(t *testing.T) {
	d := Comparison{Comparable: true, BeforeRun: "sha256:a", AfterRun: "sha256:b", BeforeControlCount: 4, AfterControlCount: 4, Changes: []Change{{Kind: "evidence", ID: "[\"control\",\"C-DEL\",\"EV-DELETE\"]", Classification: "observed_evidence_bytes_changed", Fields: []string{"observed_sha256"}}}}
	var b bytes.Buffer
	if err := RenderDiff(&b, d, "text"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "control / C-DEL / EV-DELETE") || strings.Contains(b.String(), "&#91;") || strings.Contains(b.String(), "\x1b") {
		t.Fatal(b.String())
	}
	var md, auto bytes.Buffer
	if err := RenderDiff(&md, d, "markdown"); err != nil {
		t.Fatal(err)
	}
	if err := RenderDiff(&auto, d, "auto"); err != nil || !bytes.Equal(auto.Bytes(), md.Bytes()) {
		t.Fatal("redirected auto not compatible with Markdown")
	}
}
