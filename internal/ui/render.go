package ui

import (
	"fmt"
	"io"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Tone int

const (
	Neutral Tone = iota
	Brand
	Structural
	Muted
	Positive
	Caution
	Negative
)

func Status(s string) Tone {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "covered", "verified", "matched", "mitigated", "valid", "completed", "verified_assessment_improved", "decision_verified":
		return Positive
	case "gap", "mismatch", "unavailable", "error", "failed", "strict failed", "invalid", "closed_id_reused_detected", "silent_removal_detected", "tombstone_removed_detected", "tombstone_altered_detected", "verified_assessment_regressed":
		return Negative
	case "partial", "unassessed", "insufficient", "observation_only", "self_declared", "incomplete", "ready_for_review", "review required", "different basis", "open", "in_progress", "observed_unpinned", "decision_approved_unverified", "changed_under_different_basis", "accepted":
		return Caution
	default:
		return Neutral
	}
}

type Cell struct {
	Value string
	Tone  Tone
}
type Field struct {
	Label string
	Value string
	Tone  Tone
}

func Text(s string) Cell          { return Cell{Value: s} }
func State(s string) Cell         { return Cell{Value: strings.ReplaceAll(s, "_", " "), Tone: Status(s)} }
func F(label, value string) Field { return Field{Label: label, Value: value} }
func S(label, value string) Field { return Field{Label: label, Value: value, Tone: Status(value)} }

// Sanitize removes terminal control sequences, format controls and invalid bytes
// from display values. It never mutates structured source records.
func Sanitize(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && n == 1 {
			b.WriteByte('?')
			i++
			continue
		}
		if r == 0x1b {
			if i+1 >= len(s) {
				break
			}
			next := s[i+1]
			i += 2
			switch next {
			case '[':
				i = skipCSI(s, i)
			case ']', 'P', 'X', '^', '_':
				i = skipString(s, i, next == ']')
			default:
				if next >= 0x20 && next <= 0x2f {
					for i < len(s) && s[i] >= 0x20 && s[i] <= 0x2f {
						i++
					}
					if i < len(s) && s[i] >= 0x30 && s[i] <= 0x7e {
						i++
					}
				}
			}
			continue
		}
		switch r {
		case 0x9b:
			i = skipCSI(s, i+n)
			continue
		case 0x9d, 0x90, 0x98, 0x9e, 0x9f:
			i = skipString(s, i+n, r == 0x9d)
			continue
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			b.WriteByte(' ')
		} else {
			b.WriteRune(r)
		}
		i += n
	}
	return b.String()
}
func skipCSI(s string, i int) int {
	for i < len(s) {
		c := s[i]
		i++
		if c >= 0x40 && c <= 0x7e {
			break
		}
	}
	return i
}
func skipString(s string, i int, bell bool) int {
	for i < len(s) {
		if bell && s[i] == '\a' {
			return i + 1
		}
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
			return i + 2
		}
		if s[i] == 0xc2 && i+1 < len(s) && s[i+1] == 0x9c {
			return i + 2
		}
		if s[i] == 0x9c {
			return i + 1
		}
		i++
	}
	return i
}

// Reference redacts common credential-bearing URL components in human output.
func Reference(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return s
	}
	changed := false
	if u.User != nil {
		u.User = url.User("redacted")
		changed = true
	}
	if u.Fragment != "" {
		u.Fragment = "redacted"
		changed = true
	}
	q := u.Query()
	for k := range q {
		v := strings.ToLower(strings.ReplaceAll(k, "-", "_"))
		if strings.Contains(v, "token") || strings.Contains(v, "secret") || strings.Contains(v, "password") || strings.Contains(v, "api_key") || strings.Contains(v, "apikey") || v == "key" || strings.Contains(v, "signature") || strings.Contains(v, "credential") {
			q.Set(k, "redacted")
			changed = true
		}
	}
	if changed {
		u.RawQuery = q.Encode()
		return u.String()
	}
	return s
}
func display(s string, p Profile) string {
	s = Sanitize(s)
	if p.Unicode {
		return s
	}
	return strings.Map(func(r rune) rune {
		if r <= 127 {
			return r
		}
		switch r {
		case '—', '–', '−':
			return '-'
		case '’', '‘':
			return '\''
		case '“', '”':
			return '"'
		default:
			return '?'
		}
	}, strings.NewReplacer("→", "->", "…", "...", "·", "|").Replace(s))
}
func runeWidth(r rune) int {
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) {
		return 0
	}
	if (r >= 0x1100 && r <= 0x115f) || (r >= 0x2e80 && r <= 0xa4cf) || (r >= 0xac00 && r <= 0xd7a3) || (r >= 0xf900 && r <= 0xfaff) || (r >= 0xff00 && r <= 0xff60) || (r >= 0x1f300 && r <= 0x1faff) || (r >= 0x20000 && r <= 0x3fffd) {
		return 2
	}
	return 1
}
func Width(s string) int {
	n := 0
	for _, r := range s {
		n += runeWidth(r)
	}
	return n
}
func pad(s string, n int) string {
	if Width(s) >= n {
		return s
	}
	return s + strings.Repeat(" ", n-Width(s))
}
func cut(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if Width(s) <= n {
		return s
	}
	if n <= 3 {
		return strings.Repeat(".", n)
	}
	var b strings.Builder
	used := 0
	for _, r := range s {
		if used+runeWidth(r) > n-3 {
			break
		}
		b.WriteRune(r)
		used += runeWidth(r)
	}
	return b.String() + "..."
}

// wrap preserves all printable data, splitting long unbroken hashes if needed.
func wrap(s string, width int) []string {
	if width < 2 {
		width = 2
	}
	words := strings.Fields(s)
	lines := []string{}
	line := ""
	for _, word := range words {
		if line != "" && Width(line)+1+Width(word) <= width {
			line += " " + word
			continue
		}
		if line != "" {
			lines = append(lines, line)
			line = ""
		}
		if Width(word) <= width {
			line = word
			continue
		}
		var chunk strings.Builder
		used := 0
		for _, r := range word {
			rw := runeWidth(r)
			if used+rw > width && used > 0 {
				lines = append(lines, chunk.String())
				chunk.Reset()
				used = 0
			}
			chunk.WriteRune(r)
			used += rw
		}
		line = chunk.String()
	}
	if line != "" || len(lines) == 0 {
		lines = append(lines, line)
	}
	return lines
}

type Renderer struct {
	w   io.Writer
	p   Profile
	err error
}

func New(w io.Writer, p Profile) *Renderer { return &Renderer{w: w, p: normalize(p)} }
func Default(w io.Writer) *Renderer        { return New(w, Detect(w)) }
func (r *Renderer) Err() error             { return r.err }
func (r *Renderer) line(s string) {
	if r.err == nil {
		_, r.err = fmt.Fprintln(r.w, s)
	}
}
func (r *Renderer) text(s string) string { return display(s, r.p) }
func (r *Renderer) paint(s string, t Tone) string {
	if !r.p.Colour || s == "" {
		return s
	}
	ansi := map[Tone]string{Brand: "31;1", Structural: "36", Muted: "90", Positive: "32", Caution: "33", Negative: "31"}[t]
	if r.p.TrueColour && t == Brand {
		ansi = "38;2;189;89;91;1"
	}
	if ansi == "" {
		return s
	}
	return "\x1b[" + ansi + "m" + s + "\x1b[0m"
}
func (r *Renderer) chars() (string, string, string, string, string, string) {
	if r.p.Unicode {
		return "┌", "┐", "└", "┘", "─", "│"
	}
	return "+", "+", "+", "+", "-", "|"
}
func (r *Renderer) Header(title, version string) {
	_, _, _, _, h, _ := r.chars()
	if !r.p.Interactive {
		r.line("AXORA — " + r.text(title))
		return
	}
	marker := "◆"
	if !r.p.Unicode {
		marker = "[*]"
	}
	right := r.text("v" + version)
	left := cut(marker+" AXORA  "+r.text(title), max(1, r.p.Width-Width(right)-1))
	if Width(left) < 7 {
		left = "AXORA"
	}
	right = cut(right, max(1, r.p.Width-Width(left)-1))
	r.line(r.paint(left, Brand) + strings.Repeat(" ", max(1, r.p.Width-Width(left)-Width(right))) + r.paint(right, Muted))
	r.line(r.paint(strings.Repeat(h, r.p.Width), Structural))
}
func (r *Renderer) Card(title, status string, fields []Field) {
	title = r.text(title)
	statusTone := Status(status)
	status = r.text(strings.ReplaceAll(status, "_", " "))
	if !r.p.Interactive {
		r.line("")
		heading := title
		if status != "" {
			heading += " [" + status + "]"
		}
		r.line(heading)
		for _, f := range fields {
			r.line("  " + r.text(f.Label) + ": " + r.text(f.Value))
		}
		return
	}
	tl, tr, bl, br, h, v := r.chars()
	inner := r.p.Width - 4
	right := cut(status, max(0, inner/2))
	left := cut(title, max(1, inner-Width(right)-1))
	gap := max(0, r.p.Width-Width(left)-Width(right)-5)
	r.line(r.paint(tl+h+" ", Structural) + r.paint(left, Structural) + r.paint(strings.Repeat(h, gap), Structural) + r.paint(right, statusTone) + r.paint(" "+tr, Structural))
	labelWidth := 0
	for _, f := range fields {
		labelWidth = max(labelWidth, min(24, Width(r.text(f.Label))))
	}
	for _, f := range fields {
		label, value := r.text(f.Label), r.text(f.Value)
		if inner < 42 || Width(label) > labelWidth {
			for _, l := range wrap(label+":", inner) {
				r.cardLine(v, pad(l, inner), Muted)
			}
			for _, l := range wrap(value, inner-2) {
				r.cardLine(v, pad("  "+l, inner), f.Tone)
			}
			continue
		}
		lines := wrap(value, inner-labelWidth-2)
		for i, s := range lines {
			lbl := ""
			if i == 0 {
				lbl = label
			}
			left := pad(lbl, labelWidth) + "  "
			right := pad(s, inner-Width(left))
			r.line(r.paint(v+" ", Structural) + r.paint(left, Muted) + r.paint(right, f.Tone) + r.paint(" "+v, Structural))
		}
	}
	r.line(r.paint(bl+strings.Repeat(h, r.p.Width-2)+br, Structural))
	r.line("")
}
func (r *Renderer) cardLine(v, content string, t Tone) {
	r.line(r.paint(v+" ", Structural) + r.paint(content, t) + r.paint(" "+v, Structural))
}
func (r *Renderer) Table(title string, headers []string, rows [][]Cell) {
	if len(headers) == 0 {
		return
	}
	r.line(r.paint(r.text(title), Structural))
	if len(rows) == 0 {
		r.line("  (none)")
		r.line("")
		return
	}
	n := len(headers)
	widths := make([]int, n)
	wanted := make([]int, n)
	available := r.p.Width - 2*(n-1)
	for i, h := range headers {
		widths[i] = min(20, max(6, Width(r.text(h))))
		wanted[i] = max(widths[i], min(52, Width(r.text(h))))
	}
	for _, row := range rows {
		for i, c := range row {
			if i < n {
				wanted[i] = max(wanted[i], min(52, Width(r.text(c.Value))))
			}
		}
	}
	total := 0
	for _, w := range widths {
		total += w
	}
	// A narrow terminal benefits from an unambiguous stacked layout.
	if !r.p.Interactive || total > available || r.p.Width < 58 {
		for _, row := range rows {
			for i, c := range row {
				if i >= n {
					break
				}
				label := r.text(headers[i])
				value := r.text(c.Value)
				if i == 0 {
					for _, line := range wrap(value, r.p.Width-2) {
						r.line(r.paint("  "+line, c.Tone))
					}
					continue
				}
				prefix := "    " + label + ": "
				if Width(prefix)+4 >= r.p.Width {
					r.line(r.paint("    "+cut(label, r.p.Width-4), Muted))
					for _, s := range wrap(value, r.p.Width-6) {
						r.line(r.paint("      "+s, c.Tone))
					}
				} else {
					for k, s := range wrap(value, r.p.Width-Width(prefix)) {
						p := prefix
						if k > 0 {
							p = strings.Repeat(" ", Width(prefix))
						}
						r.line(r.paint(p, Muted) + r.paint(s, c.Tone))
					}
				}
			}
			r.line("")
		}
		return
	}
	for total < available {
		best := -1
		score := 0
		for i := range widths {
			if v := wanted[i] - widths[i]; v > score {
				score = v
				best = i
			}
		}
		if best < 0 {
			break
		}
		widths[best]++
		total++
	}
	writeRow := func(row []Cell) {
		lines := make([][]string, n)
		height := 1
		for i := range headers {
			v := ""
			if i < len(row) {
				v = r.text(row[i].Value)
			}
			lines[i] = wrap(v, widths[i])
			height = max(height, len(lines[i]))
		}
		for j := 0; j < height; j++ {
			var parts []string
			for i := range headers {
				s := ""
				if j < len(lines[i]) {
					s = lines[i][j]
				}
				tone := Neutral
				if i < len(row) {
					tone = row[i].Tone
				}
				if i == n-1 {
					parts = append(parts, r.paint(s, tone))
				} else {
					parts = append(parts, r.paint(pad(s, widths[i]), tone))
				}
			}
			r.line(strings.Join(parts, "  "))
		}
	}
	hs := make([]Cell, n)
	for i, h := range headers {
		hs[i] = Cell{h, Structural}
	}
	writeRow(hs)
	_, _, _, _, h, _ := r.chars()
	rules := make([]string, n)
	for i, w := range widths {
		rules[i] = r.paint(strings.Repeat(h, w), Muted)
	}
	r.line(strings.Join(rules, "  "))
	for _, row := range rows {
		writeRow(row)
	}
	r.line("")
}
func (r *Renderer) Note(s string) {
	for _, l := range wrap(r.text(s), r.p.Width) {
		r.line(r.paint(l, Muted))
	}
}
