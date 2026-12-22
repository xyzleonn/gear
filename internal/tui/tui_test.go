package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"atk/internal/keyboard"
	"atk/internal/mouse"
)

func press(t *testing.T, m Model, keys ...string) Model {
	t.Helper()
	for _, k := range keys {
		var msg tea.KeyPressMsg
		switch k {
		case "up", "down", "left", "right", "enter", "tab", "esc", "space":
			code := map[string]rune{"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
				"enter": tea.KeyEnter, "tab": tea.KeyTab, "esc": tea.KeyEscape, "space": tea.KeySpace}[k]
			msg = tea.KeyPressMsg{Code: code}
		default:
			msg = tea.KeyPressMsg{Code: []rune(k)[0], Text: k}
		}
		n, _ := m.Update(msg)
		m = n.(Model)
	}
	return m
}

func ready(t *testing.T) Model {
	l, err := keyboard.LightFromBytes([]byte{2, 0, 75, 0x73, 0x53, 0x3d, 100, 0})
	if err != nil {
		t.Fatal(err)
	}
	kb := &kbState{light: l, limits: keyboard.Limits{TravelMax: 3300, TravelMin: 50, TravelStep: 10, RapidMax: 3300, RapidMin: 5, RapidStep: 5}}
	for i := range kb.travel {
		kb.travel[i] = 1100
	}
	ms := &msState{info: mouse.Info{CID: 2, MID: 44, Battery: 40}}
	copy(ms.set.System[:], []byte{1, 0x54, 4, 0x51, 3, 0x52, 0, 0x55, 0, 0x55})
	ms.set.LOD = [2]byte{4, 0x51}
	for i := range 4 {
		ms.set, _ = ms.set.WithDPI(i, 400*(i+1))
	}
	m := New()
	n, _ := m.Update(loadedMsg{kb: kb, ms: ms})
	return n.(Model)
}

func TestEveryTabFits80x24(t *testing.T) {
	m := ready(t)
	for i := range tabs {
		s := m.View().Content
		if w, h := lipgloss.Size(s); w > 90 || h > 26 {
			t.Errorf("%s: %dx%d", tabs[i], w, h)
		}
		m = press(t, m, "tab")
	}
}

func TestLightKeysChangeState(t *testing.T) {
	m := press(t, ready(t), "right")
	if m.kb.light.Effect() != 3 || m.pending["licht"] == nil {
		t.Fatal(m.kb.light)
	}
	m = press(t, m, "down", "enter", "f", "f", "0", "0", "4", "4")
	m.busy = true // nicht wirklich schreiben
	m = press(t, m, "enter")
	if m.kb.light.Color() != [3]byte{255, 0, 0x44} || m.input != nil {
		t.Fatal(m.kb.light)
	}
}

func TestQWhileTypingIsText(t *testing.T) {
	m := press(t, ready(t), "2", "b", "q")
	if m.input == nil || m.input.value != "q" || m.quitting {
		t.Fatal("q beendet während der Eingabe")
	}
}

func TestKeyNavigationReachesEveryKey(t *testing.T) {
	m := press(t, ready(t), "2")
	seen := map[int]bool{}
	for range 5 {
		for range 15 {
			seen[m.cursor().Slot()] = true
			m = press(t, m, "right")
		}
		for range 15 {
			m = press(t, m, "left")
		}
		m = press(t, m, "down")
	}
	if len(seen) != 68 {
		t.Fatal(len(seen))
	}
}

func TestTravelOnlyForPickedKeys(t *testing.T) {
	m := press(t, ready(t), "2", "space", "right", "space", "+")
	if m.kb.travel[0] != 1150 || m.kb.travel[1] != 1150 || m.kb.travel[2] != 1100 {
		t.Fatal(m.kb.travel[:3])
	}
}

func TestMouseStage(t *testing.T) {
	m := press(t, ready(t), "3", "down", "down", "down", "space")
	if m.ms.set.Active() != 0 {
		t.Fatal(m.ms.set.Active())
	}
}

func TestErrorReloadsAndMissingDevicesRender(t *testing.T) {
	m := ready(t)
	n, c := m.Update(doneMsg{err: errors.New("kaputt")})
	m = n.(Model)
	if c == nil || !m.busy || !strings.Contains(m.View().Content, "kaputt") {
		t.Fatal("Fehler wird nicht gezeigt")
	}
	n, _ = m.Update(loadedMsg{kerr: errors.New("weg"), merr: errors.New("weg")})
	m = n.(Model)
	for range tabs {
		m = press(t, m, "right", "enter", "f", "+", "r", "tab")
		_ = m.View()
		m.input = nil
	}
}

func TestQuitWaitsForWrite(t *testing.T) {
	m := press(t, ready(t), "right")
	m.busy = true
	n, c := m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if c != nil || !n.(Model).quitting {
		t.Fatal("beendet vor dem Schreiben")
	}
}
