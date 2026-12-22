package tui

import (
	"errors"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"gear/internal/mchose"
	"gear/internal/preset"
)

func withMchose(t *testing.T) Model {
	m := ready(t)
	var s mchose.State
	s.HasBoard, s.N = true, 2
	s.Board.Set[4], s.Board.Set[8], s.Board.Set[9] = 1, 3, 100
	copy(s.Board.Map[0][3*14:], []byte{16, 0, 4})
	copy(s.Board.Map[0][3*34:], []byte{16, 0, 7})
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
	m = press(t, m, "down", "down", "down", "down", "down", "down", "right") // DPI der A7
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

func TestPresetReachesAce(t *testing.T) {
	m := withMchose(t)
	m.kb = nil // nur die Ace angesteckt
	old := m.mc
	m = press(t, m, "6", "enter")
	if m.mc.Board.Point(34) != 60 || !m.mc.Board.RapidOn(34) || !m.dirtyMc || m.mc.Mice != old.Mice {
		t.Fatal("Preset kommt nicht an", m.mc.Board.Point(34))
	}
	if m.bad {
		t.Error("Fehler ohne Grund:", m.status)
	}
	if m = press(t, m, "u"); m.mc != old {
		t.Error("u nimmt nicht zurück")
	}
	if m = press(t, m, "down", "enter"); m.bad {
		t.Error("Fehler ohne Grund:", m.status)
	}
	m = withMchose(t)
	m = press(t, m, "6", "enter")
	if !m.dirtyKb || !m.dirtyMc {
		t.Error("nicht beide Tastaturen")
	}
	m = withMchose(t)
	n, _ := m.Update(mchoseMsg{err: errors.New("Ace 68 GT: keine Antwort")})
	if m = press(t, n.(Model), "6", "enter"); !m.bad || !strings.Contains(m.status, "Ace 68 GT") {
		t.Error("stumme Ace nicht gemeldet:", m.status)
	}
}

func TestPresetPageFitsWithAce(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {100, 30}, {118, 36}, {200, 60}} {
		m := size(withMchose(t), sz[0], sz[1])
		for i := range preset.All {
			m.tab, m.row = tabPresets, i
			sc := screen{Model: m, W: min(sz[0], maxW) - 4, H: min(sz[1], maxH) - 5}
			b, _ := sc.viewPresets()
			if h := lipgloss.Height(strings.TrimRight(b, "\n")); h > sc.H {
				t.Errorf("%v %s: %d von %d Zeilen", sz, preset.All[i].ID, h, sc.H)
			}
		}
	}
}

func TestReloadKeepsAceUndo(t *testing.T) {
	m := withMchose(t)
	old := m.mc
	m = press(t, m, "6", "enter")
	now := m.mc
	m.dirtyMc = false
	m.gotMchose(mchoseMsg{paths: "x", state: now}) // etwa nach einer Szene
	if m.undo[len(m.undo)-1].mc != old {
		t.Error("Neulesen verwirft den alten Stand")
	}
	now.Board.Profile++
	m.gotMchose(mchoseMsg{paths: "x", state: now})
	if m.undo[len(m.undo)-1].mc != now {
		t.Error("Stand eines anderen Speicherplatzes behalten")
	}
}

func TestSOCDSwitchCoversBothKeyboards(t *testing.T) {
	m := withMchose(t)
	m = press(t, m, "s")
	if !m.mc.Board.SOCD() || m.kb.SOCD(keyA, keyD) == 0 || !strings.Contains(header(size(m, 118, 36)), "SOCD AN") {
		t.Fatal("nicht überall an", m.status)
	}
	// nur an einer an: s schaltet ueberall aus
	m.mc.Board, _ = m.mc.Board.WithSOCD(false)
	m = press(t, m, "s")
	if m.socdOn() {
		t.Error("nicht überall aus")
	}
	m.kb = nil
	if m = press(t, m, "s"); !m.mc.Board.SOCD() || !m.dirtyMc {
		t.Error("nur mit der Ace geht s nicht")
	}
}
