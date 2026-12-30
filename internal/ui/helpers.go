package ui

import (
	"image/color"
	"math"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/mattn/go-runewidth"
)

// Under a Chinese, Japanese or Korean locale go-runewidth counts ambiguous
// characters such as "…" and "°" as two cells. Lipgloss and Bubble Tea do so
// only when RUNEWIDTH_EASTASIAN is set.
func init() {
	runewidth.DefaultCondition.EastAsianWidth = lipgloss.Width("…") == 2
}

// printable makes text that came from a server safe to draw. Lipgloss and the
// terminal act on the escape sequences they find in a string instead of
// showing them, so a name with ESC in it can retitle the window, write to the
// clipboard or redraw the screen. Control characters become "?", as ls -q
// does; a tab or a line break becomes a space so a message keeps its words.
//
// The bidirectional overrides and embeddings (U+202A to U+202E) and the
// isolates (U+2066 to U+2069) are not control characters, but they are
// invisible and reverse the order of everything drawn after them: a name of
// "report" + U+202E + "gpj.exe" reads as "reportexe.jpg", so a picture is
// displayed and an executable is run. They become "?" as well, which keeps
// every name at the width it was drawn at before.
//
// Zero-width characters (U+200B to U+200D, U+2060, U+FEFF) are left alone.
// They do not change the direction or the order of the text around them, and
// U+200C (ZWNJ) is ordinary punctuation in Persian, Hindi and other scripts,
// so replacing it would damage real names.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n':
			return ' '
		case unicode.IsControl(r), isBidiControl(r):
			return '?'
		}
		return r
	}, s)
}

// isBidiControl reports whether r is one of the Unicode bidirectional
// overrides and embeddings (U+202A to U+202E) or isolates (U+2066 to U+2069):
// invisible characters that change how the rest of the line is laid out.
func isBidiControl(r rune) bool {
	return (r >= '\u202A' && r <= '\u202E') || (r >= '\u2066' && r <= '\u2069')
}

// pill renders text as a solid-colored block, the segmented status-bar style
// (lualine, airline) instead of a single flat-colored line: each piece of
// information gets its own color instead of blending into the bar.
// onColor is the text color that reads best on bg: near black or near white,
// whichever has the greater contrast. A pill sits on any palette color, from
// the pale yellow of a dark theme's marks to the deep green of a light one's
// accent, so no single text color reads on all of them.
func onColor(bg color.Color) color.Color {
	dark, light := lipgloss.Color("#141414"), lipgloss.Color("#FAFAFA")
	if relativeLuminance(bg) > 0.179 {
		return dark
	}
	return light
}

// relativeLuminance is the WCAG measure: 0 for black, 1 for white.
func relativeLuminance(c color.Color) float64 {
	r, g, b, _ := c.RGBA()
	lin := func(v uint32) float64 {
		x := float64(v) / 0xffff
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

func pill(bg color.Color, text string) string {
	return lipgloss.NewStyle().
		Background(bg).
		Foreground(onColor(bg)).
		Bold(true).
		Padding(0, 1).
		Render(text)
}

// composeBar lays left flush against the start of a bar and right flush
// against its end, filling the gap between them with the bar's own
// background so the row reads as one continuous strip regardless of how
// short either side is.
func composeBar(barBg color.Color, width int, left, right string) string {
	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 0 {
		gap = 0
	}
	fill := lipgloss.NewStyle().Background(barBg).Render(strings.Repeat(" ", gap))
	return left + fill + right
}

// borderWithTitle draws a rounded box with the title set into the top border
// itself, tmux/lazygit-style, instead of on its own line above the content —
// that line and the blank line separating it from the content were the two
// rows this used to cost every panel before the content even started.
func borderWithTitle(content, title string, width, height int, borderColor color.Color) string {
	lines := strings.Split(content, "\n")
	maxLines := height - 2
	if maxLines > 0 && len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:] // takes the last maxLines lines
		content = strings.Join(lines, "\n")
	}

	border := lipgloss.RoundedBorder()
	borderStyle := lipgloss.NewStyle().Foreground(borderColor)
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(colorAccent)

	// Matches the box's own Width(boxWidth) below: Lipgloss renders every
	// line of a bordered, padded block at that total width, corners
	// included, so the hand-built top row has to target the same number to
	// close flush with the corners instead of overshooting them.
	boxWidth := width
	label := " " + title + " "
	fill := boxWidth - 3 - runewidth.StringWidth(label) // 2 corners + the leading dash
	if fill < 0 {
		fill = 0
	}
	top := borderStyle.Render(border.TopLeft+border.Top) +
		titleStyle.Render(label) +
		borderStyle.Render(strings.Repeat(border.Top, fill)+border.TopRight)

	// height-1, not height-2: Height(N) is the box's own total row count
	// (content plus whichever borders are enabled), the same way Width(N)
	// above is the total line width rather than the content width. With
	// BorderTop disabled, the box's only counted border is the bottom one,
	// so its total is content+1 -- and the top row drawn separately above
	// accounts for the other row of height.
	box := lipgloss.NewStyle().
		Border(border).
		BorderTop(false).
		BorderForeground(borderColor).
		Width(boxWidth).
		Height(height-1).
		Padding(0, 1).
		Render(content)

	return top + "\n" + box
}

// dialogBox is a box in the accent color, exactly as tall as its content needs:
// a dialog, not a panel truncating to fit whatever space is left.
func dialogBox(title, body string, width int) string {
	return borderWithTitle(body, title, width, lipgloss.Height(body)+2, colorAccent)
}

// modalBox sizes a dialogBox to its content, no wider than maxWidth.
func modalBox(title, body string, maxWidth int) string {
	return dialogBox(title, body, min(borderOuterWidth(lipgloss.Width(body)), maxWidth))
}

// modalContentWidth is the width a modal's content gets: the most it wants, or
// what fits in maxWidth once the border and padding are taken off, and never
// less than one cell.
func modalContentWidth(most, maxWidth int) int {
	return max(1, min(most, borderInteriorWidth(maxWidth)))
}

// borderInteriorWidth returns how many cells of a borderWithTitle box at the
// given outer width are actually usable for content, once its border and
// padding (1 cell each side, both) are subtracted.
func borderInteriorWidth(width int) int {
	return width - 4
}

// borderOuterWidth is borderInteriorWidth's inverse: the outer width a
// borderWithTitle box needs so that contentWidth cells of content fit
// without wrapping.
func borderOuterWidth(contentWidth int) int {
	return contentWidth + 4
}

// truncateHead keeps the trailing portion of s that fits within width cells,
// prefixing "…" when s had to be cut. Used for paths, where the leaf at the
// end matters more than the root.
func truncateHead(s string, width int) string {
	if runewidth.StringWidth(s) <= width {
		return s
	}

	const ellipsis = "…"
	budget := width - runewidth.StringWidth(ellipsis)

	runes := []rune(s)
	w, start := 0, len(runes)
	for i := len(runes) - 1; i >= 0 && w < budget; i-- {
		rw := runewidth.RuneWidth(runes[i])
		if w+rw > budget {
			break
		}
		w += rw
		start = i
	}

	return ellipsis + string(runes[start:])
}
