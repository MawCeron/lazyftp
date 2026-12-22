package ui

import (
	"math"
	"strings"
	"testing"
	"unicode"

	"charm.land/lipgloss/v2"
)

// The bug this guards against: Height(N) on the box is N's own total row
// count including the border, not the content area underneath it -- get
// that wrong and every panel renders one row short of what it was given.
func TestBorderWithTitleRendersExactlyTheRequestedHeight(t *testing.T) {
	for _, height := range []int{6, 8, 15, 24} {
		out := borderWithTitle("a\nb\nc", "Title", 30, height, colorAccent)
		if got := len(strings.Split(out, "\n")); got != height {
			t.Errorf("borderWithTitle(height=%d) rendered %d lines, want %d", height, got, height)
		}
	}
}

func TestTruncateHead(t *testing.T) {
	cases := []struct {
		name  string
		s     string
		width int
		want  string
	}{
		{name: "fits", s: "/var/www", width: 20, want: "/var/www"},
		{name: "ascii cut", s: "/var/www/html/public", width: 10, want: "…ml/public"},
		{name: "accented not split", s: "/home/José/año-2026", width: 10, want: "…/año-2026"},
		{name: "cjk counts double width", s: "/home/文档/相册", width: 8, want: "…档/相册"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := truncateHead(c.s, c.width)
			if got != c.want {
				t.Errorf("truncateHead(%q, %d) = %q, want %q", c.s, c.width, got, c.want)
			}
		})
	}
}

// What a server sends is text to show, never instructions to the terminal.
func TestPrintableLeavesNoControlSequenceStanding(t *testing.T) {
	hostile := map[string]string{
		"ESC":        "a\x1bb",
		"BEL":        "a\x07b",
		"CSI":        "a\x1b[2Jb",
		"OSC 52":     "a\x1b]52;c;ZXZpbA==\x07b",
		"8-bit CSI":  "a\u009b2Jb",
		"DEL":        "a\x7fb",
		"CR":         "a\rb",
		"NUL":        "a\x00b",
		"line break": "a\nb",
	}
	for what, in := range hostile {
		out := printable(in)
		for _, r := range out {
			if unicode.IsControl(r) {
				t.Errorf("%s: %q survived as %q", what, in, out)
				break
			}
		}
		if !strings.HasPrefix(out, "a") || !strings.HasSuffix(out, "b") {
			t.Errorf("%s: the text around the control character was lost: %q", what, out)
		}
	}
}

func TestPrintableKeepsOrdinaryText(t *testing.T) {
	for _, s := range []string{"report.pdf", "my file (1).txt", "résumé.pdf", "日本語", "emoji 🎉", ""} {
		if got := printable(s); got != s {
			t.Errorf("printable(%q) = %q, want it unchanged", s, got)
		}
	}
}

// The name from issue #114: U+202E makes "gpj.exe" draw to the left of
// "report", so the name reads as reportexe.jpg -- a picture on screen, an
// executable on disk. Every override, embedding and isolate must be gone,
// and the placeholder keeps the drawn width what it was.
func TestPrintableReplacesBidirectionalControls(t *testing.T) {
	for _, r := range []rune{
		'\u202A', '\u202B', '\u202C', '\u202D', '\u202E', // overrides, embeddings, pop
		'\u2066', '\u2067', '\u2068', '\u2069', // isolates
	} {
		in := "report" + string(r) + "gpj.exe"
		out := printable(in)
		if out != "report?gpj.exe" {
			t.Errorf("printable(%q) = %q, want %q", in, out, "report?gpj.exe")
		}
	}
}

func TestPrintableKeepsRightToLeftNames(t *testing.T) {
	// Ordinary Hebrew and Arabic names need no explicit bidirectional
	// control to display correctly, so they must come through untouched.
	for _, s := range []string{"דוח.pdf", "تقرير.jpg", "עברית וערבית.txt"} {
		if got := printable(s); got != s {
			t.Errorf("printable(%q) = %q, want it unchanged", s, got)
		}
	}
}

// Zero-width characters are kept, and this test records that decision: they
// do not change the direction or the order of the text around them, and
// U+200C (ZWNJ) is ordinary punctuation in Persian, Hindi and other scripts,
// so replacing it would damage real names.
func TestPrintableKeepsZeroWidthCharacters(t *testing.T) {
	for _, s := range []string{
		"re\u200Cport.pdf", // ZWNJ inside a real-looking name
		"a\u200Bb",         // zero-width space
		"a\u200Cb",         // ZWNJ
		"a\u200Db",         // zero-width joiner
		"a\u2060b",         // word joiner
		"\uFEFFreport.pdf", // BOM prefix
	} {
		if got := printable(s); got != s {
			t.Errorf("printable(%q) = %q, want it unchanged", s, got)
		}
	}
}

// hostileBytes are what a server-supplied name must never put on screen: the
// introducers of an OSC and a CSI sequence, BEL, an 8-bit CSI, NUL and CR.
// Lipgloss emits CSI sequences of its own for color, but never these.
var hostileBytes = []string{"\x1b]", "\x07", "\u009b", "\x1b[2J", "\x00", "\r"}

func requireNoHostileBytes(t *testing.T, what, out string) {
	t.Helper()
	for _, bad := range hostileBytes {
		if strings.Contains(out, bad) {
			t.Errorf("%s carries %q", what, bad)
		}
	}
}

func TestPillTextReadsOnEveryPaletteColor(t *testing.T) {
	for _, hex := range []string{"#EFB050", "#5DCAA5", "#97C459", "#8A8F9B", "#854F0B", "#0F6E56", "#57554C", "#3B6D11"} {
		bg := lipgloss.Color(hex)
		a, b := relativeLuminance(bg), relativeLuminance(onColor(bg))
		hi, lo := math.Max(a, b), math.Min(a, b)
		if ratio := (hi + 0.05) / (lo + 0.05); ratio < 4.5 {
			t.Errorf("pill text on %s is %.2f:1", hex, ratio)
		}
	}
}
