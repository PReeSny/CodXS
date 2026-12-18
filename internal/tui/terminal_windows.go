package tui

import (
	"io"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/sys/windows"
)

// ConPTY enables all-motion reporting when Bubble Tea opens CONIN$.
// Restore button-only tracking after the reader starts and after tea.Exec.
// Bubble Tea resets these modes when releasing the terminal.
func launcherInput(out io.Writer) func(tea.Model, tea.Msg) tea.Msg {
	return outputConsole(out).inputFilter(out)
}

func (c console) inputFilter(out io.Writer) func(tea.Model, tea.Msg) tea.Msg {
	first := true
	var reply backgroundReply
	return func(model tea.Model, msg tea.Msg) tea.Msg {
		if p, ok := model.(*pane); ok {
			if first && p.settings["background"] == "native" && p.settings["theme"] == "Monochrome" {
				if c.hwnd != 0 {
					p.backdrop = consoleBackground(c.output)
				} else if c.output != 0 {
					reply.pending = true
					io.WriteString(out, ansi.RequestBackgroundColor)
				}
			}
			if k, ok := msg.(tea.KeyMsg); ok && reply.pending {
				if used, bg := reply.consume(k); used {
					if reply.pending {
						return nil
					}
					p.backdrop = bg
					return bg
				}
			}
		}
		if size, ok := msg.(tea.WindowSizeMsg); ok {
			msg = c.size(size)
			// When scroll bars cover the last cells, a smaller frame cannot
			// overwrite the old right and bottom margins of the alternate screen.
			if c.hwnd != 0 && msg != size {
				io.WriteString(out, ansi.EraseEntireScreen+ansi.CursorHomePosition)
			}
		}

		r, resumed := msg.(result)
		if first || resumed && (r.action == "launch" || r.action == "login") {
			first = false
			io.WriteString(out, ansi.ResetAnyEventMouseMode+ansi.SetButtonEventMouseMode+ansi.SetSgrExtMouseMode)
		}
		if m, ok := msg.(tea.MouseMsg); ok && (m.Action != tea.MouseActionPress || m.Button != tea.MouseButtonLeft && m.Button != tea.MouseButtonWheelDown && m.Button != tea.MouseButtonWheelUp) {
			return nil
		}
		if m, ok := msg.(tea.MouseMsg); ok && c.hwnd != 0 {
			var info windows.ConsoleScreenBufferInfo
			if windows.GetConsoleScreenBufferInfo(c.output, &info) == nil {
				m.X -= int(info.Window.Left)
				m.Y -= int(info.Window.Top)
				return m
			}
		}
		return msg
	}
}
