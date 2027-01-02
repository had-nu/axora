package ui

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var ansiPattern = regexp.MustCompile("\\x1b\\[[0-9;]*m")

func sample(r *Renderer) {
	r.Header("ASSESSMENT COMPARISON", "0.3.0-mvp")
	r.Card("COMPARISON SESSION", "comparable", []Field{F("Before", "2027-01-01"), F("After", "2027-04-01"), F("Run SHA-256", "sha256:"+strings.Repeat("a", 64))})
	r.Table("CHANGED RECORDS", []string{"Control", "Before", "After", "Reason"}, [][]Cell{{Text("A.8.25"), State("gap"), State("covered"), Text("Verified review evidence")}})
}
func TestGolden(t *testing.T) {
	var b bytes.Buffer
	sample(New(&b, Profile{Interactive: true, Width: 76}))
	p := filepath.Join("testdata", "comparison-ascii.golden")
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, append(bytes.TrimRight(b.Bytes(), "\n"), '\n'), 0644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.TrimRight(b.Bytes(), "\n"), bytes.TrimRight(want, "\n")) {
		t.Fatalf("golden differs:\n%s", b.String())
	}
}
func TestProfileMatrix(t *testing.T) {
	for _, width := range []int{20, 29, 38, 64, 80, 112, 120} {
		for _, p := range []Profile{{Interactive: true, Unicode: true, Colour: true, TrueColour: true, Width: width}, {Interactive: true, Width: width}, {Interactive: false, Unicode: true, Colour: true, Width: width}} {
			var b bytes.Buffer
			r := New(&b, p)
			sample(r)
			if r.Err() != nil {
				t.Fatal(r.Err())
			}
			for _, line := range strings.Split(ansiPattern.ReplaceAllString(b.String(), ""), "\n") {
				if p.Interactive && Width(line) > width {
					t.Fatalf("width %d overflow %d: %s", width, Width(line), line)
				}
			}
			if (!p.Interactive || !p.Colour) && strings.Contains(b.String(), "\x1b") {
				t.Fatal("unexpected ANSI")
			}
			if p.Interactive && p.Colour && !strings.Contains(b.String(), "38;2;189;89;91") {
				t.Fatal("brand colour absent")
			}
		}
	}
}
func TestSanitizeAndReference(t *testing.T) {
	in := "left\x1b[31mred\x1b[0m\x1b]8;;http://evil\x07link\x1b]8;;\x1b\\\u202e\x00right"
	s := Sanitize(in)
	if strings.ContainsRune(s, '\x1b') || strings.ContainsRune(s, '\u202e') || strings.Contains(s, "http://evil") || !strings.Contains(s, "redlink") {
		t.Fatalf("unsafe display: %q", s)
	}
	if got := Reference("https://user:pass@example.com/evidence?api_key=SECRET&document=approved"); strings.Contains(got, "SECRET") || strings.Contains(got, "pass") || !strings.Contains(got, "document=approved") {
		t.Fatalf("credential not redacted: %q", got)
	}
	if Format(&bytes.Buffer{}, "auto", "markdown") != "markdown" || Format(&bytes.Buffer{}, "json", "markdown") != "json" {
		t.Fatal("format auto interferes with pipelines")
	}
}

type badWriter struct{}

func (badWriter) Write([]byte) (int, error) { return 0, errors.New("write failure") }
func TestWriteFailure(t *testing.T) {
	r := New(badWriter{}, Profile{Width: 80})
	sample(r)
	if r.Err() == nil {
		t.Fatal("write error lost")
	}
}
