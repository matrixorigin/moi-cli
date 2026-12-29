// Package terminal identifies interactive CLI output streams.
package terminal

import "os"

// HintsEnabled reports whether stderr can display optional output for a human.
func HintsEnabled() bool {
	return IsTerminal(os.Stderr.Fd()) && os.Getenv("TERM") != "dumb" && os.Getenv("MOI_AGENT_CALL") != "1" && os.Getenv("CI") == ""
}
