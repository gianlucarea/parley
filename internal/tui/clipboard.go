package tui

import (
	"fmt"
	"os"

	"github.com/atotto/clipboard"
	"github.com/aymanbagabas/go-osc52/v2"
)

// copyToClipboard uses the system clipboard and falls back to an OSC 52
// escape sequence, which works over SSH where pbcopy/xclip are unavailable.
// OSC 52 is fire-and-forget: the terminal may silently ignore it.
func copyToClipboard(s string) error {
	if err := clipboard.WriteAll(s); err == nil {
		return nil
	}
	if _, err := fmt.Fprint(os.Stderr, osc52.New(s)); err != nil {
		return fmt.Errorf("clipboard unavailable: %w", err)
	}
	return nil
}
