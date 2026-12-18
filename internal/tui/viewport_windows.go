package tui

import (
	"context"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
	"unsafe"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/sys/windows"
)

var (
	consoleDLL    = windows.NewLazySystemDLL("kernel32.dll")
	consoleWindow = consoleDLL.NewProc("GetConsoleWindow")
	consoleInfoEx = consoleDLL.NewProc("GetConsoleScreenBufferInfoEx")
	consoleFont   = consoleDLL.NewProc("GetCurrentConsoleFont")
	userDLL       = windows.NewLazySystemDLL("user32.dll")
	windowVisible = userDLL.NewProc("IsWindowVisible")
	clientRect    = userDLL.NewProc("GetClientRect")
)

type console struct {
	output windows.Handle
	hwnd   uintptr
}

func outputConsole(out io.Writer) console {
	f, ok := out.(interface{ Fd() uintptr })
	if !ok {
		return console{}
	}
	h := windows.Handle(f.Fd())
	var mode uint32
	if windows.GetConsoleMode(h, &mode) != nil {
		return console{}
	}
	hwnd, _, _ := consoleWindow.Call()
	// ConPTY has a hidden window and a virtual palette.
	if visible, _, _ := windowVisible.Call(hwnd); visible == 0 {
		hwnd = 0
	}
	return console{h, hwnd}
}

func (c console) client() windows.Rect {
	var r windows.Rect
	clientRect.Call(c.hwnd, uintptr(unsafe.Pointer(&r)))
	return r
}

// Window coordinates include both endpoints. After restoring a maximized
// console even srWindow can include cells obscured by scroll bars.
func viewport(r windows.SmallRect, client windows.Rect, cell windows.Coord) tea.WindowSizeMsg {
	w, h := int(r.Right)-int(r.Left)+1, int(r.Bottom)-int(r.Top)+1
	if cell.X > 0 && client.Right >= int32(cell.X) {
		w = min(w, int(client.Right)/int(cell.X))
	}
	if cell.Y > 0 && client.Bottom >= int32(cell.Y) {
		h = min(h, int(client.Bottom)/int(cell.Y))
	}
	return tea.WindowSizeMsg{Width: w, Height: h}
}

func (c console) size(fallback tea.WindowSizeMsg) tea.WindowSizeMsg {
	var info windows.ConsoleScreenBufferInfo
	if c.hwnd == 0 || windows.GetConsoleScreenBufferInfo(c.output, &info) != nil {
		return fallback
	}
	var font struct {
		index uint32
		cell  windows.Coord
	}
	consoleFont.Call(uintptr(c.output), 0, uintptr(unsafe.Pointer(&font)))
	s := viewport(info.Window, c.client(), font.cell)
	if s.Width <= 0 || s.Height <= 0 {
		return fallback
	}
	return s
}

// A viewport-only resize generates no WINDOW_BUFFER_SIZE_EVENT. Check
// only the native client rectangle on idle ticks, without requesting renders.
func (c console) watch(ctx context.Context, program *tea.Program) {
	last := c.client()
	timer := time.NewTicker(125 * time.Millisecond)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if next := c.client(); next != last {
				last = next
				var info windows.ConsoleScreenBufferInfo
				if windows.GetConsoleScreenBufferInfo(c.output, &info) == nil {
					program.Send(tea.WindowSizeMsg{Width: int(info.Size.X), Height: int(info.Size.Y)})
				}
			}
		}
	}
}

type backdrop uint8

const (
	dark backdrop = iota
	unknown
	light
)

func classify(r, g, b uint8) backdrop {
	linear := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	l := 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
	if l >= 0.45 {
		return light
	}
	if l > 0.15 {
		return unknown
	}
	return dark
}

func consoleBackground(h windows.Handle) backdrop {
	// CONSOLE_SCREEN_BUFFER_INFOEX extends the basic struct with the palette.
	var info struct {
		Size uint32
		windows.ConsoleScreenBufferInfo
		Popup      uint16
		Fullscreen int32
		Palette    [16]uint32
	}
	info.Size = uint32(unsafe.Sizeof(info))
	ok, _, _ := consoleInfoEx.Call(uintptr(h), uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return unknown
	}
	rgb := info.Palette[info.Attributes>>4&15]
	return classify(uint8(rgb), uint8(rgb>>8), uint8(rgb>>16))
}

func parseBackground(s string) backdrop {
	values, ok := strings.CutPrefix(s, "\x1b]11;rgb:")
	parts := strings.Split(values, "/")
	if !ok || len(parts) != 3 {
		return unknown
	}
	var rgb [3]uint8
	for i, part := range parts {
		if len(part) < 1 || len(part) > 4 {
			return unknown
		}
		v, err := strconv.ParseUint(part, 16, 16)
		if err != nil {
			return unknown
		}
		rgb[i] = uint8(v * 255 / ((1 << (4 * len(part))) - 1))
	}
	return classify(rgb[0], rgb[1], rgb[2])
}

// ConPTY delivers the OSC reply as individual rune records. Physical Esc
// arrives as KeyEsc. Never read stdin separately or wait for a reply.
type backgroundReply struct {
	pending bool
	data    string
	started time.Time
}

func (r *backgroundReply) consume(k tea.KeyMsg) (bool, backdrop) {
	if !r.pending || k.Type != tea.KeyRunes || k.Alt || k.Paste || len(k.Runes) != 1 {
		return false, unknown
	}
	ch := k.Runes[0]
	if r.data == "" {
		if ch != 27 {
			return false, unknown
		}
		r.started = time.Now()
	} else if time.Since(r.started) > 250*time.Millisecond {
		r.pending = false
		return false, unknown
	}
	if ch == 7 || ch == '\\' && strings.HasSuffix(r.data, "\x1b") {
		r.pending = false
		return true, parseBackground(strings.TrimSuffix(r.data, "\x1b"))
	}
	r.data += string(ch)
	const prefix = "\x1b]11;rgb:"
	if len(r.data) > len(prefix)+15 || (len(r.data) <= len(prefix) && !strings.HasPrefix(prefix, r.data)) || (len(r.data) > len(prefix) && !strings.ContainsRune("0123456789ABCDEFabcdef/\x1b", ch)) {
		r.pending = false
		return false, unknown
	}
	return true, unknown
}
