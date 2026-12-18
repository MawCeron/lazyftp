package ui

import (
	"fmt"
	"strings"
)

// queuedLine says what a batch holds: "Queued 12 files and 1 folder".
func queuedLine(files, folders int) string {
	var parts []string
	if files > 0 {
		parts = append(parts, plural(files, "file"))
	}
	if folders > 0 {
		parts = append(parts, plural(folders, "folder"))
	}
	return "Queued " + strings.Join(parts, " and ")
}

func plural(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
