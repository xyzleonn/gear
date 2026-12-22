package tui

import (
	"errors"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"gear/internal/mchose"
)

func withMchose(t *testing.T) Model {
	m := ready(t)
	var s mchose.State
	s.HasBoard, s.N = true, 2
	s.Board.Set[4], s.Board.Set[8], s.Board.Set[9] = 1, 3, 100
	s.Board, _ = s.Board.WithPoint(mchose.Keys, 150)
	s.Board, _ = s.Board.WithPoint(mchose.WASD, 100)
	for i, n := range []string{"A7 V2 Ultra", "L7 Pro"} {
		s.Mice[i] = mchose.Mouse{Name: n, Battery: 90, Charging: true, Wired: true, MaxDPI: 26000}
		s.Mice[i].Set[1], s.Mice[i].Set[16] = 0x31, 6
		s.Mice[i], _ = s.Mice[i].WithDPI(1, 1200)
	}
	n, _ := m.Update(mchoseMsg{paths: "x", state: s})
	return n.(Model)
}

func TestMchosePage(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {100, 30}, {118, 36}, {200, 60}} {
		m := size(withMchose(t), sz[0], sz[1])
		sc := func(m Model) screen { return screen{Model: m, W: min(sz[0], maxW) - 4, H: min(sz[1], maxH) - 5} }
		home := m
		home.home = true
		if b, _ := sc(home).viewHome(); lipgloss.Height(b) > sc(home).H || !strings.Contains(b, "Ace 68, A7, L7") {
			t.Errorf("%v Startseite: %d Zeilen\n%s", sz, lipgloss.Height(b), b)
		}
		m.open(tabMchose)
		b, _ := sc(m).viewMchose()
		if h := lipgloss.Height(b); h > sc(m).H {
			t.Errorf("%v: %d Zeilen", sz, h)
		}
		if w := lipgloss.Width(m.View().Content); w > sz[0] {
			t.Errorf("%v: Breite %d", sz, w)
		}
	}
}

func TestMchoseKeys(t *testing.T) {
	m := withMchose(t)
	m.open(tabMchose)
	old := m.mc
	m = press(t, m, "down", "down", "left") // Helligkeit
	if m.mc.Board.Brightness() != 95 || !m.dirtyMc || m.dirtyKb {
		t.Error("Helligkeit", m.mc.Board.Brightness())
	}
	m = press(t, m, "u")
	if m.mc != old {
		t.Error("u nimmt nicht zurück")
	}
	m = press(t, m, "down", "down", "right", "down", "right") // nur WASD, tiefer
	if m.mc.Board.Point(22) != 105 || m.mc.Board.Point(0) != 150 {
		t.Error("WASD", m.mc.Board.Point(22), m.mc.Board.Point(0))
	}
	m = press(t, m, "down", "down", "down", "down", "down", "right") // DPI der A7
	if m.mc.Mice[0].Set.DPI(1) != 1250 || m.mc.Mice[1].Set.DPI(1) != 1200 {
		t.Error("DPI", m.mc.Mice[0].Set.DPI(1))
	}
	b := m.mc.Board
	b, _ = b.WithRapid(mchose.Keys, 30)
	b, _ = b.WithRapid([]int{0}, 235)
	if usual(mchose.Keys, b.Rapid) != 30 {
		t.Error("Esc bestimmt den Wert für alle")
	}
	// Abziehen, waehrend die letzte Zeile gewaehlt ist
	m.dirtyMc, m.row = false, 14
	n, _ := m.Update(mchoseMsg{})
	m = n.(Model)
	_ = press(t, m, "right", "enter", "up", "down").View()
	n, _ = m.Update(mchoseMsg{err: errors.New("Ace 68 GT: kein Zugriff")})
	if !strings.Contains(n.(Model).View().Content, "kein Zugriff") {
		t.Error("Fehler fehlt")
	}
}
