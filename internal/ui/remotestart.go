package ui

import (
	"fmt"
	"strings"

	"github.com/MawCeron/lazyftp/internal/client"
)

// remoteStartDir is where the Remote panel opens: the directory the server
// puts a session in, or the root, with a note for the Log, when it cannot say.
func remoteStartDir(c client.Client) (dir, note string) {
	dir, err := c.Getwd()
	if err == nil && !strings.HasPrefix(dir, "/") {
		err = fmt.Errorf("the server sent %q", dir)
	}
	if err != nil {
		return "/", fmt.Sprintf("Could not read the server's working directory (%v); opening /", err)
	}
	return dir, ""
}
