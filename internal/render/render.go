// Package render prints a blame report as a human-readable per-layer table.
package render

import (
	"fmt"
	"io"
	"strings"

	"github.com/mk668a/layer-blame/internal/blame"
)

const (
	ansiReset = "\x1b[0m"
	ansiRed   = "\x1b[31m"
	ansiBold  = "\x1b[1m"

	// maxInstrLen bounds the displayed Dockerfile instruction; build RUN
	// scripts can be thousands of characters and would wreck the layout.
	maxInstrLen = 80
)

// cleanInstruction collapses whitespace runs to single spaces and truncates,
// so a multi-line RUN script renders as one readable line.
func cleanInstruction(s string) string {
	if s == "" {
		return "(no instruction recorded)"
	}
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxInstrLen {
		return string(r[:maxInstrLen-1]) + "…"
	}
	return s
}

// HumanBytes formats a byte count as a compact human-readable string.
func HumanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// Render writes rep to w. When color is true, the per-layer header is bold and
// each layer's single largest contributor is highlighted red.
func Render(w io.Writer, rep *blame.Report, color bool) {
	fmt.Fprintf(w, "Image total: %s across %d layers", HumanBytes(rep.TotalSize), len(rep.Layers))
	if rep.HasPackageDB {
		fmt.Fprintf(w, "  ·  package attribution: %.0f%%\n\n", rep.Coverage()*100)
	} else {
		fmt.Fprint(w, "  ·  no apk/dpkg database found — file-level attribution only\n\n")
	}

	for _, l := range rep.Layers {
		header := fmt.Sprintf("Layer %d  %s  %s", l.Index, HumanBytes(l.TotalSize), cleanInstruction(l.CreatedBy))
		if color {
			fmt.Fprintf(w, "%s%s%s\n", ansiBold, header, ansiReset)
		} else {
			fmt.Fprintln(w, header)
		}

		if len(l.Top) == 0 {
			fmt.Fprint(w, "  (no added file bytes)\n\n")
			continue
		}
		for i, c := range l.Top {
			kind := "pkg"
			if !c.Pkg {
				kind = "file"
			}
			line := fmt.Sprintf("  %10s  %-30s  %s", HumanBytes(c.Size), c.Name, kind)
			if color && i == 0 {
				line = ansiRed + line + ansiReset
			}
			fmt.Fprintln(w, line)
		}
		fmt.Fprintln(w)
	}
}
