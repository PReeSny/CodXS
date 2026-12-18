package tui

import (
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func (p *pane) spacing() int {
	switch p.settings["spacing"] {
	case "compact":
		return 1
	case "comfortable":
		return 2
	}
	return 3
}

func (p *pane) settingRow(action, label, value string) line {
	return selectorRow(action, label, value, p.w-p.split()-indent)
}

// All offsets are terminal cells, relative to the first cell after the marker.
func valueColumn(width int) int {
	return max(3, min(22, width/2))
}

func selectorRow(action, label, value string, width int) line {
	if value == "" {
		return line{action: action, text: strings.TrimRight(fit(label, width), " ")}
	}
	col := valueColumn(width)
	name := fit(label, col-2) + "  "
	return line{action: action, text: strings.TrimRight(name+fit(value, width-col), " ")}
}

func (p *pane) usageBar(left, w int) string {
	n := min(18, w-7)
	if n < 2 || p.settings["bars"] == "text" {
		return fmt.Sprintf("%d%%", left)
	}
	full := (left*n + 50) / 100
	var bar string
	switch {
	case os.Getenv("TERM") == "dumb" || lipgloss.Width("█▌░") != 3:
		bar = strings.Repeat("#", full) + strings.Repeat("-", n-full)
	case p.settings["bars"] == "classic":
		bar = strings.Repeat("━", full) + strings.Repeat("─", n-full)
	case p.settings["bars"] == "blocks":
		bar = strings.Repeat("■", full) + strings.Repeat("·", n-full)
	default:
		units := (left*n*8 + 50) / 100
		bar = strings.Repeat("█", units/8)
		if part := units % 8; part > 0 {
			bar += string([]rune(" ▏▎▍▌▋▊▉")[part])
		}
		bar += strings.Repeat("░", n-(units+7)/8)
	}
	return fmt.Sprintf("%s %3d%%", bar, left)
}
