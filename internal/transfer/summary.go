package transfer

import (
	"fmt"
	"time"

	"github.com/MawCeron/lazyftp/internal/shared"
)

func (d Direction) past() string {
	if d == Download {
		return "Downloaded"
	}
	return "Uploaded"
}

// doneLine is what the Log says when a file finishes.
func doneLine(d Direction, name string, moved int64, elapsed time.Duration) string {
	return fmt.Sprintf("%s %s: %s in %s", d.past(), name, shared.FormatSize(moved), shared.FormatDuration(elapsed))
}
