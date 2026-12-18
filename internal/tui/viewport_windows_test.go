package tui

import (
	"bytes"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/sys/windows"
)

func TestConhostRestoreViewport(t *testing.T) {
	p := synthetic(t)
	for _, tc := range []struct {
		right, bottom, top int16
		pixelsX, pixelsY   int32
		cols, rows         int
	}{
		{79, 23, 0, 640, 384, 80, 24},
		{239, 66, 0, 1920, 1080, 240, 67},
		{76, 25, 4, 623, 367, 77, 22},
		{82, 25, 0, 647, 399, 80, 24},
		{76, 64, 43, 623, 367, 77, 22},
		{107, 30, 0, 0, 0, 108, 31},
	} {
		s := viewport(windows.SmallRect{Right: tc.right, Top: tc.top, Bottom: tc.bottom}, windows.Rect{Right: tc.pixelsX, Bottom: tc.pixelsY}, windows.Coord{X: 8, Y: 16})
		if s.Width != tc.cols || s.Height != tc.rows {
			t.Fatalf("%+v produced %+v", tc, s)
		}
		p.Update(s)
		v := ansi.Strip(p.View())
		lines := strings.Split(v, "\n")
		if len(lines) != s.Height || !strings.Contains(v, "Settings") || !strings.Contains(v, "alpha") || !strings.Contains(v, "? Commands") {
			t.Fatalf("missing content after %+v: %s", s, v)
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > s.Width {
				t.Fatal("overflow", line)
			}
		}
	}
}

func TestBackgroundReplyAndNativeContrast(t *testing.T) {
	p := synthetic(t)
	original := p.View()
	var out bytes.Buffer
	filter := (console{output: 1}).inputFilter(&out)
	size := tea.WindowSizeMsg{Width: 80, Height: 24}
	for range 2 {
		if filter(p, size) != size {
			t.Fatal("resize swallowed")
		}
	}
	if strings.Count(out.String(), ansi.RequestBackgroundColor) != 1 {
		t.Fatal("expected a single asynchronous request")
	}
	for _, key := range []tea.KeyMsg{{Type: tea.KeyEsc}, {Type: tea.KeyDown}, {Type: tea.KeyRunes, Runes: []rune{'q'}}} {
		if filter(p, key) == nil {
			t.Fatal("key swallowed while awaiting reply")
		}
	}
	for _, ch := range "\x1b]11;rgb:ffff/ffff/ffff\x1b\\" {
		msg := filter(p, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
		if _, ok := msg.(tea.KeyMsg); ok {
			t.Fatal("color data became input")
		}
	}
	if p.backdrop != light {
		t.Fatal("missing light reply")
	}
	v := p.View()
	if !strings.Contains(v, "23;23;23") || !strings.Contains(v, "80;80;80") || strings.Contains(v, "48;2;") || ansi.Strip(v) != ansi.Strip(original) {
		t.Fatal("light rendering changed layout or background")
	}
	p.backdrop = unknown
	if v = p.View(); strings.Contains(v, "38;2;") || strings.Contains(v, "48;2;") || ansi.Strip(v) != ansi.Strip(original) {
		t.Fatal("fallback must use terminal colors")
	}
	p.backdrop = dark
	if p.View() != original {
		t.Fatal("dark rendering changed")
	}
	for _, mode := range []string{"solid", "custom"} {
		if mode == "solid" {
			p.settings["background"] = "solid"
		} else {
			p.settings["background"] = "native"
			p.settings["theme"] = "Custom"
		}
		p.backdrop = dark
		before := p.View()
		p.backdrop = light
		if p.View() != before {
			t.Fatal("explicit palette changed", mode)
		}
	}
}

func TestOSCBackgroundParsing(t *testing.T) {
	for s, want := range map[string]backdrop{"0000/0000/0000": dark, "0c/0c/0c": dark, "fff/fff/fff": light, "f/f/f": light, "ff/ff": unknown, "zz/00/00": unknown, "8888/8888/8888": unknown} {
		if got := parseBackground("\x1b]11;rgb:" + s); got != want {
			t.Errorf("%s: %d", s, got)
		}
	}
	var bg backdrop
	r := backgroundReply{pending: true}
	for _, ch := range "\x1b]11;rgb:f/f/f\x07" {
		_, bg = r.consume(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
	}
	if bg != light || r.pending {
		t.Fatal("BEL terminator")
	}
	for _, start := range []time.Time{time.Now(), time.Now().Add(-time.Second)} {
		r = backgroundReply{pending: true, data: "\x1b]11;rgb:", started: start}
		if used, _ := r.consume(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}}); used {
			t.Fatal("truncated response swallowed quit")
		}
	}
}
