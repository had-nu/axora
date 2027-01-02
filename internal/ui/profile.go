// Package ui renders human-facing Axora output. Structured reports bypass it.
// The capability and card conventions follow Wardex's terminal UI design.
package ui

import (
	"golang.org/x/term"
	"io"
	"os"
	"strconv"
	"strings"
)

type Profile struct {
	Interactive bool
	Unicode     bool
	Colour      bool
	TrueColour  bool
	Width       int
}

func truthy(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "0", "false", "no", "off":
		return false
	}
	return true
}
func Detect(w io.Writer) Profile {
	p := Profile{Width: 100, Unicode: true}
	f, ok := w.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) {
		return p
	}
	p.Interactive = true
	if width, _, err := term.GetSize(int(f.Fd())); err == nil && width > 0 {
		p.Width = width
	} else if width, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && width > 0 {
		p.Width = width
	}
	for _, key := range []string{"CI", "CONTINUOUS_INTEGRATION", "GITHUB_ACTIONS", "GITLAB_CI", "BUILDKITE", "CIRCLECI", "JENKINS_URL", "TF_BUILD", "DRONE", "WOODPECKER_CI"} {
		if truthy(os.Getenv(key)) {
			p.Interactive = false
			break
		}
	}
	for _, key := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := os.Getenv(key); v != "" {
			v = strings.ToUpper(v)
			p.Unicode = strings.Contains(v, "UTF-8") || strings.Contains(v, "UTF8")
			break
		}
	}
	dumb := strings.EqualFold(os.Getenv("TERM"), "dumb")
	if dumb {
		p.Unicode = false
	}
	_, noColour := os.LookupEnv("NO_COLOR")
	p.Colour = p.Interactive && !dumb && !noColour
	ct := strings.ToLower(os.Getenv("COLORTERM"))
	p.TrueColour = p.Colour && (ct == "truecolor" || ct == "24bit")
	return normalize(p)
}
func normalize(p Profile) Profile {
	if p.Width < 1 {
		p.Width = 100
	}
	if p.Width < 20 {
		p.Width = 20
	}
	if p.Width > 120 {
		p.Width = 120
	}
	if !p.Interactive {
		p.Colour = false
		p.TrueColour = false
	}
	return p
}

// Format selects a human terminal view only when the user has not explicitly
// chosen a format. Existing redirected outputs retain their structured form.
func Format(w io.Writer, requested, fallback string) string {
	if requested != "auto" {
		return requested
	}
	if Detect(w).Interactive {
		return "text"
	}
	return fallback
}
