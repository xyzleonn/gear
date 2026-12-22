package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"gear/internal/aura"
	"gear/internal/drives"
	"gear/internal/keyboard"
	"gear/internal/mouse"
	"gear/internal/pods"
	"gear/internal/preset"
	"gear/internal/scene"
	"gear/internal/system"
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
			if k == "space" {
				msg.Text = " "
			}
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
	kb := &kbState{State: keyboard.State{Light: l, Extra: keyboard.Extra{Rate: 8000, DeadTop: 160, DeadBottom: 160}}, version: "2.01", limits: keyboard.Limits{TravelMax: 3300, TravelMin: 50, TravelStep: 10, RapidMax: 3300, RapidMin: 5, RapidStep: 5}}
	for i := range kb.Travel {
		kb.Travel[i] = 1100
	}
	ms := &msState{info: mouse.Info{CID: 2, MID: 44, Battery: 40}}
	copy(ms.set.System[:], []byte{1, 0x54, 4, 0x51, 3, 0x52, 0, 0x55, 0, 0x55})
	ms.set.LOD = [2]byte{4, 0x51}
	copy(ms.set.Keys[:], []byte{1, 1, 0, 0x53, 1, 2, 0, 0x52, 1, 4, 0, 0x50, 1, 8, 0, 0x4c, 1, 16, 0, 0x44, 2, 1, 0, 0x52})
	copy(ms.set.Adv[:], []byte{1, 0x54, 0, 0x55, 0x1e, 0x37, 0, 0x55, 0, 0x55})
	for i := range 4 {
		ms.set, _ = ms.set.WithDPI(i, 400*(i+1))
	}
	m := New()
	m.home = false
	light := aura.Default
	n, _ := m.Update(loadedMsg{kb: kb, ms: ms, board: &light})
	return n.(Model)
}

func size(m Model, w, h int) Model {
	n, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return n.(Model)
}

// Jeder Bereich und jedes Fenster muss genau in den Rahmen passen.
func TestEverythingFits(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {100, 30}, {118, 36}, {200, 60}} {
		m := size(ready(t), sz[0], sz[1])
		m.profiles = []string{"gaming", "arbeit"}
		check := func(name string, m Model) {
			s := m.View().Content
			for i, l := range strings.Split(s, "\n") {
				if w := lipgloss.Width(l); w > sz[0] {
					t.Errorf("%v %s Zeile %d: Breite %d", sz, name, i, w)
				}
			}
			if h := lipgloss.Height(s); h > sz[1] {
				t.Errorf("%v %s: Höhe %d", sz, name, h)
			}
			if zoneMark.MatchString(s) {
				t.Errorf("%s: Marken übrig", name)
			}
		}
		check("Startseite", press(t, m, "esc"))
		home := press(t, m, "esc")
		sc := screen{Model: home, W: min(sz[0], maxW) - 4, H: min(sz[1], maxH) - 5}
		if body, _ := sc.viewHome(); lipgloss.Height(body) > sc.H || strings.Contains(body, "…") {
			t.Errorf("%v Startseite: abgeschnitten", sz)
		}
		for i, tab := range tabs {
			m = press(t, m, string(rune('1'+i)))
			check(tab, m)
			body, _ := (screen{Model: m, W: min(sz[0], maxW) - 4, H: min(sz[1], maxH) - 5}).body()
			if h := lipgloss.Height(strings.TrimRight(body, "\n")); h > min(sz[1], maxH)-5 {
				t.Errorf("%v %s: Inhalt %d Zeilen, abgeschnitten", sz, tab, h)
			}
		}
		for i := range preset.All { // laengster Text darf nichts verdraengen
			m.tab, m.row = tabPresets, i
			sc := screen{Model: m, W: min(sz[0], maxW) - 4, H: min(sz[1], maxH) - 5}
			body, _ := sc.viewPresets()
			if h := lipgloss.Height(strings.TrimRight(body, "\n")); h > sc.H || strings.Contains(body, "…") {
				t.Errorf("%v Preset %s: %d Zeilen oder gekürzt", sz, preset.All[i].ID, h)
			}
		}
		check("Szenen", withScenes(t, m))
		check("Szene Farbe", press(t, withScenes(t, m), "l", "down", "down", "down", "enter"))
		check("Übersicht", withOverview(m))
		check("Kopfhörer", withPods(m))
		check("Kein Kopfhörer", press(t, press(t, m, "esc"), "7"))
		check("Laufwerke", withDrives(m))
		check("PC-Farbe", press(t, m, "8", "down", "enter"))
		check("Farbwähler", press(t, m, "1", "down", "enter"))
		check("Effektliste", press(t, m, "1", "enter"))
		check("Belegung", press(t, m, "3", "b"))
		check("Auswahl", press(t, m, "2", "w", "enter", "enter"))
		check("Hilfe", press(t, m, "?"))
		check("Löschen", press(t, m, "7", "down", "x"))
	}
	if !strings.Contains(size(ready(t), 60, 20).View().Content, "zu klein") {
		t.Error("kleines Fenster nicht gemeldet")
	}
}

func TestLightKeysChangeStateAndUndo(t *testing.T) {
	m := press(t, ready(t), "right")
	if m.kb.Light.Effect() != 3 || !m.dirtyKb || m.dirtyMs {
		t.Fatal(m.kb.Light)
	}
	m = press(t, m, "down", "enter", "f", "f", "0", "0", "4", "4", "enter")
	if m.kb.Light.Color() != [3]byte{255, 0, 0x44} || m.modal() {
		t.Fatal(m.kb.Light)
	}
	m = press(t, m, "u")
	if m.kb.Light.Color() != [3]byte{0x73, 0x53, 0x3d} || m.kb.Light.Effect() != 3 {
		t.Fatal("erster Schritt", m.kb.Light)
	}
	if m = press(t, m, "u", "u"); m.kb.Light.Effect() != 2 {
		t.Fatal("zweiter Schritt", m.kb.Light)
	}
}

func TestPresetAppliesOnlyChosenPartsAndUndoes(t *testing.T) {
	m := press(t, ready(t), "6")
	kb, ms := m.kb.State, m.ms.set
	m = press(t, m, "enter")
	if m.kb.Rapid[16+15].On != true || m.ms.set.Rate() != 2000 || m.ms.set.DPI != ms.DPI || m.kb.Extra != kb.Extra || !m.dirtyKb || !m.dirtyMs {
		t.Fatal("Preset falsch angewendet")
	}
	m = press(t, m, "u")
	if m.kb.State != kb || m.ms.set != ms {
		t.Fatal("nicht vollständig zurückgenommen")
	}
	m = press(t, m, "l", "t", "m", "d", "enter") // nur noch DPI
	if x, _ := m.ms.set.StageDPI(3); m.kb.State != kb || x != 800 || m.ms.set.Adv != ms.Adv {
		t.Fatal("abgewählte Teile geändert", x)
	}
}

func TestMissingMouseIsReportedOnPreset(t *testing.T) {
	m := ready(t)
	m.ms = nil
	m = press(t, m, "6", "enter")
	n, _ := m.Update(doneMsg{note: "Gespeichert."})
	if m = n.(Model); !m.bad || !strings.Contains(m.status, "Maus") {
		t.Fatal(m.status)
	}
}

func clickOn(t *testing.T, m Model, id string) Model {
	t.Helper()
	_ = m.View()
	for _, r := range m.zones.rects {
		if r.id == id {
			n, _ := m.Update(tea.MouseClickMsg{X: r.to - 1, Y: r.y, Button: tea.MouseLeft})
			return n.(Model)
		}
	}
	t.Fatalf("%s nicht anklickbar", id)
	return m
}

func TestClicks(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {150, 50}} {
		m := size(ready(t), sz[0], sz[1])
		m = clickOn(t, m, "bar:3")
		if m.kb.Light.Speed() != 255 {
			t.Fatal("Tempo", m.kb.Light.Speed())
		}
		m = clickOn(t, clickOn(t, m, "row:1"), "row:1")
		m = clickOn(t, clickOn(t, m, "swatch:0"), "ok")
		if m.kb.Light.Color() != [3]byte{255, 0, 0} {
			t.Fatal("Palette", m.kb.Light)
		}
		m = clickOn(t, clickOn(t, m, "tab:1"), "key:201")
		if m.cursor().Label != "A" {
			t.Fatal("Taste", m.cursor())
		}
		m = clickOn(t, clickOn(t, m, "tab:3"), "more:0")
		if m.ms.set.Rate() != 2000 {
			t.Fatal("Rate", m.ms.set.Rate())
		}
	}
}

func TestFnLayerAndMouseButton(t *testing.T) {
	m := press(t, ready(t), "3", "e", "b", "l", "a", "u", "t", "e", "r", "enter")
	if m.kb.Keymap[1][0].String() != "lauter" || m.kb.Keymap[0][0] != (keyboard.Action{}) {
		t.Fatal(m.kb.Keymap[1][0])
	}
	m = press(t, m, "4")
	for range stageRow + 4 {
		m = press(t, m, "down")
	}
	m = press(t, m, "enter", "a", "u", "s", "enter")
	if m.ms.set.Button(1) != "Aus" || m.ms.set.Button(0) != "Linksklick" {
		t.Fatal(m.ms.set.Button(1))
	}
}

func TestPairedKeyIsExplained(t *testing.T) {
	m := ready(t)
	m.kb.Pairs[0] = keyboard.NewPair(keyboard.SOCDLast, 0, 1, 1100, true)
	m = press(t, m, "2", "+")
	if !m.bad || m.kb.Travel[0] != 1100 || !strings.Contains(m.View().Content, "SOCD mit 1,") {
		t.Fatal(m.status)
	}
	m = press(t, m, "right", "right", "space", "left", "space", "+") // 2 und gesperrte 1
	if m.bad || m.kb.Travel[1] != 1100 || m.kb.Travel[2] != 1150 {
		t.Fatal(m.status, m.kb.Travel[:3])
	}
}

func TestSOCDRow(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := press(t, ready(t), "5", "enter", "l", "e", "t", "z", "enter")
	if m.kb.SOCD(keyA, keyD) != keyboard.SOCDLast || !m.dirtyKb {
		t.Fatal(m.kb.Pairs[0])
	}
	// Die Tastatur meldet nach dem Schreiben andere Wege fuer A und D.
	now := m.kb.State
	now.Travel[keyA] = 1510
	n, _ := m.Update(doneMsg{kb: &now, note: "ok"})
	m = n.(Model)
	if m.kb.Travel[keyA] != 1510 {
		t.Fatal("Anzeige nicht angeglichen")
	}
	if m = press(t, m, "left"); m.kb.SOCD(keyA, keyD) != keyboard.SOCDOff {
		t.Fatal(m.kb.Pairs[0])
	}
}

func TestProfileDeleteNeedsYes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := ready(t)
	m.profiles = []string{"gaming"}
	m = press(t, m, "7", "down", "x", "n")
	if m.modal() || m.status != "Abgebrochen." || len(m.profiles) != 1 {
		t.Fatal(m.status)
	}
}

func TestSleepingMouseIsRetried(t *testing.T) {
	m := ready(t)
	n, c := m.Update(loadedMsg{kb: m.kb, merr: mouse.ErrAsleep})
	m = n.(Model)
	if c == nil || m.ms != nil {
		t.Fatal("kein neuer Versuch")
	}
	n, _ = m.Update(mouseMsg{ms: &msState{}})
	if n.(Model).ms == nil {
		t.Fatal("aufgewachte Maus nicht übernommen")
	}
}

func TestQWhileTypingIsText(t *testing.T) {
	m := press(t, ready(t), "3", "b", "q")
	if m.list == nil || m.list.filter != "q" || m.quitting {
		t.Fatal("q beendet während der Eingabe")
	}
}

func TestHSVRoundTrip(t *testing.T) {
	for _, c := range append([]keyboard.RGB{{1, 2, 3}, {0x73, 0x53, 0x3d}, {}}, palette...) {
		h, s, v := toHSV(c)
		got := hsv(h, s, v)
		for i := range c {
			if d := int(got[i]) - int(c[i]); d > 1 || d < -1 {
				t.Errorf("%v -> %v", c, got)
			}
		}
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
	if m.kb.Travel[0] != 1150 || m.kb.Travel[1] != 1150 || m.kb.Travel[2] != 1100 {
		t.Fatal(m.kb.Travel[:3])
	}
}

func TestMouseStage(t *testing.T) {
	m := press(t, ready(t), "4", "down", "down", "down", "down", "down", "down", "down", "down", "space")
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
		m.closeModal()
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

func TestQuickSOCDToggle(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for tab := range tabs { // wirkt in jedem Bereich
		m := size(ready(t), 80, 24)
		m.kb.State, _ = m.kb.WithSOCD(keyA, keyD, keyboard.SOCDNeutral)
		on := m.kb.State
		m = press(t, m, string(rune('1'+tab)), "s")
		if m.kb.SOCD(keyA, keyD) != keyboard.SOCDOff || !strings.Contains(m.View().Content, "SOCD aus") {
			t.Fatal(tabs[tab], "nicht aus")
		}
		if m = clickOn(t, m, "socd"); m.kb.State != on {
			t.Fatal(tabs[tab], "nicht wie vorher")
		}
	}
}

func TestSelectionGroupsAndRows(t *testing.T) {
	m := press(t, ready(t), "2", "w", "enter", "right")
	if len(m.picked) != 4 || m.kb.Travel[keyA] != 1150 || m.kb.Travel[0] != 1100 {
		t.Fatal(m.picked, m.kb.Travel[keyA])
	}
	m = press(t, m, "down", "right", "down", "right") // RT an, Druecken hoeher
	if r := m.kb.Rapid[keyA]; !r.On || r.Press <= r.Release {
		t.Fatal(r)
	}
	if g := m.alikes(); len(g) != 2 || len(g[1].keys) != 4 {
		t.Fatal(g)
	}
	m = size(press(t, m, "esc", "up", "up", "up", "up", "esc"), 150, 50)
	if len(m.picked) != 0 {
		t.Fatal("Auswahl nicht geleert")
	}
	if m = clickOn(t, m, "group:1"); m.selection() != "WASD" {
		t.Fatal(m.selection())
	}
}

func TestDragMarksKeys(t *testing.T) {
	m := clickOn(t, press(t, size(ready(t), 80, 24), "2"), "key:201")
	for _, r := range m.zones.rects {
		if r.id == "key:202" {
			n, _ := m.Update(tea.MouseMotionMsg{X: r.x, Y: r.y})
			m = n.(Model)
			break
		}
	}
	if len(m.picked) != 2 {
		t.Fatal(m.picked)
	}
}

func TestFactoryKeysAreKnown(t *testing.T) {
	for _, row := range keyboard.Layout {
		for _, k := range row {
			if factory(k) == (keyboard.Action{}) {
				t.Error(k.Label)
			}
		}
	}
	m := press(t, ready(t), "3", "b", "right", "right", "enter")
	if m.kb.Keymap[0][0].String() != "f1" {
		t.Fatal(m.kb.Keymap[0][0])
	}
	m.onRows, m.row = true, 2
	if m = press(t, m, "enter"); m.kb.Keymap[0][0] != factory(m.cursor()) {
		t.Fatal("nicht zurückgesetzt")
	}
}

func TestHome(t *testing.T) {
	m := ready(t)
	m.home, m.at = true, 0
	if m = press(t, m, "down", "down", "enter"); m.home || m.tab != tabLight {
		t.Fatal("Enter", m.home, m.tab)
	}
	if m = press(t, m, "esc"); !m.home || m.at != 2 {
		t.Fatal("Esc", m.home, m.at)
	}
	if m = press(t, m, "up", "up", "up"); m.at != len(m.entries())-1 {
		t.Fatal("oben geht es unten weiter", m.at)
	}
	if m = clickOn(t, m, "home:3"); m.home || m.tab != tabTrigger {
		t.Fatal("Klick", m.home, m.tab)
	}
	// Eine Auswahl wird zuerst geleert.
	if m = press(t, m, "w", "esc"); m.home || len(m.picked) != 0 {
		t.Fatal("Auswahl", m.home, m.picked)
	}
	if m = clickOn(t, m, "start"); !m.home {
		t.Fatal("Klick auf den Namen")
	}
	// Tasten der Bereiche aendern von hier aus nichts, SOCD schon.
	before := m.kb.State
	if m = press(t, m, "f", "x", "left", "0"); !m.home || m.kb.State != before {
		t.Fatal("Startseite ändert etwas")
	}
	if m = press(t, m, "s"); m.kb.State == before {
		t.Fatal("SOCD schaltet nicht")
	}
	n, _ := New().Update(loadedMsg{kerr: errors.New("weg"), merr: errors.New("weg")})
	if c := size(n.(Model), 80, 24).View().Content; !strings.Contains(c, "nicht erreichbar") {
		t.Fatal("fehlende Geräte nicht gezeigt")
	}
}

func TestBoard(t *testing.T) {
	m := press(t, ready(t), "8", "right")
	if m.tab != tabBoard || m.board.Effect != 2 || !m.dirtyBd || m.dirtyKb || m.dirtyMs {
		t.Fatal(m.tab, m.board, m.dirtyBd, m.dirtyKb)
	}
	m = press(t, m, "down", "enter", "0", "0", "f", "f", "0", "0", "enter")
	if m.board.Color != [3]byte{0, 255, 0} {
		t.Fatal(m.board)
	}
	kb := m.kb.State
	if m = clickOn(t, m, "bar:2"); m.board.Brightness != 100 || m.kb.State != kb {
		t.Fatal("Balken", m.board)
	}
	if m = press(t, m, "u"); m.board.Color != aura.Default.Color || m.board.Effect != 2 {
		t.Fatal("zurück", m.board)
	}
	// Ohne Controller gibt es den Bereich nicht.
	n, _ := m.Update(loadedMsg{kb: m.kb, ms: m.ms})
	m = n.(Model)
	if m.tab == tabBoard || strings.Contains(m.View().Content, "BOARD") {
		t.Fatal("Bereich noch da")
	}
	if m = press(t, m, "8"); m.tab == tabBoard {
		t.Fatal("Taste 8 öffnet ihn")
	}
	if c := press(t, m, "esc").View().Content; strings.Contains(c, "PC-Licht") {
		t.Fatal("steht noch auf der Startseite")
	}
}

func withDrives(m Model) Model {
	m.open(tabDrives)
	n, _ := m.Update(drivesMsg{list: []drives.Drive{
		{Path: "/dev/sdb", Name: "Intenso Speed Line"},
		{Path: "/dev/sdc", Name: "SanDisk Ultra", Size: 64e9, Volumes: []drives.Volume{
			{Path: "/dev/sdc1", Label: "Urlaubsfotos aus Norwegen 2026", FS: "exfat", Size: 60e9, Used: 30e9, Mounts: []string{"/run/media/leon/" + strings.Repeat("lang", 40)}},
			{Path: "/dev/sdc2", FS: "ext4", Size: 4e9},
			{Path: "/dev/sdc3", FS: "crypto_LUKS", Size: 4e9, Encrypted: true}}},
	}})
	return n.(Model)
}

func TestDrives(t *testing.T) {
	m := withDrives(ready(t))
	if len(m.slots()) != 4 || !strings.Contains(m.View().Content, "auswerfen") {
		t.Fatal(len(m.slots()))
	}
	n, c := press(t, m, "down").Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if c == nil || !n.(Model).busy || !strings.Contains(n.(Model).status, "noch nicht abziehen") {
		t.Fatal("Auswerfen startet nicht")
	}
	// Waehrend etwas laeuft, beginnt nichts Zweites.
	if _, c := n.(Model).Update(tea.KeyPressMsg{Code: tea.KeyEnter}); c != nil {
		t.Fatal("zweiter Vorgang gestartet")
	}
	n, _ = n.(Model).Update(doneMsg{note: "fertig"})
	if n.(Model).busy {
		t.Fatal("noch beschäftigt")
	}
	// Abgezogen: die Auswahl zeigt nicht ins Leere.
	m = press(t, m, "down", "down", "down")
	n, _ = m.Update(drivesMsg{})
	m = press(t, n.(Model), "enter", "a")
	if m.row != 0 || m.busy || !strings.Contains(m.View().Content, "Nichts eingesteckt") {
		t.Fatal(m.row, m.busy)
	}
	if m = press(t, m, "tab"); !m.home {
		t.Fatal("Tab führt nicht zur Startseite")
	}
}

func withPods(m Model) Model {
	m.open(tabPods)
	m.pods = []pods.Device{{Path: "/a", Name: "Leons AirPods Max mit langem Namen", Battery: -1}, {Path: "/b", Name: "AirPods Pro", Connected: true, Battery: 60}}
	m.link = link{path: "/b", state: pods.State{Mode: pods.Cancelling, Parts: []pods.Part{{Name: "Links", Level: 80}, {Name: "Rechts", Level: 15}, {Name: "Case", Away: true}}}}
	return m
}

func TestPods(t *testing.T) {
	m := withPods(ready(t))
	if c := m.View().Content; !strings.Contains(c, "Geräusche unterdrücken") || !strings.Contains(c, "nicht erreichbar") {
		t.Fatal(c)
	}
	if c := press(t, m, "esc").View().Content; !strings.Contains(c, "Akku 15 %") {
		t.Fatal("Startseite zeigt nicht den leereren Stöpsel")
	}
	// Ohne offene Verbindung wird nichts gesendet.
	if m = press(t, m, "down", "down", "right"); m.status != "Erst verbinden." {
		t.Fatal(m.status)
	}
	// Abgelehnte Verbindung: nicht bei jedem Blick neu versuchen.
	m.link = link{}
	if c := m.gotPods(podsMsg{list: m.pods}); c == nil || !m.link.dialing {
		t.Fatal("verbindet nicht")
	}
	if c := m.gotPods(podsMsg{list: m.pods}); c != nil {
		t.Fatal("wählt doppelt")
	}
	m.dialed(dialMsg{path: "/b", err: errors.New("abgelehnt")})
	if c := m.gotPods(podsMsg{list: m.pods}); c != nil || !strings.Contains(m.View().Content, "abgelehnt") {
		t.Fatal("versucht es sofort wieder")
	}
	m.gotPods(podsMsg{})
	if m = press(t, m, "enter", "right"); m.busy || !strings.Contains(m.View().Content, "gekoppelt") {
		t.Fatal("leere Liste")
	}
}

func withScenes(t *testing.T, m Model) Model {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m.scenes, m.scerr = scene.Load()
	m.open(tabScenes)
	return m
}

func withOverview(m Model) Model {
	m = withPods(withDrives(m))
	m.open(tabOverview)
	m.sys = systemMsg{temps: []system.Temp{{Name: "SSD", C: 29}, {Name: "Prozessor", C: 71}, {Name: "Grafikkarte", C: 90}}, audio: system.Audio{Name: "Sharkoon Gaming DAC Pro S", Volume: 40}}
	return m
}

func TestScenes(t *testing.T) {
	m := withScenes(t, ready(t))
	m = press(t, m, "p", "down", "enter")
	if m.scenes.Scenes[0].Preset != preset.All[1].ID {
		t.Fatal(m.scenes.Scenes[0])
	}
	m = press(t, m, "l", "down", "down", "down", "enter")
	if m.picker == nil {
		t.Fatal("kein Farbwähler", m.list)
	}
	if m = press(t, m, "0", "0", "f", "f", "0", "0", "enter"); m.scenes.Scenes[0].Board != "#00ff00" || m.modal() {
		t.Fatal(m.scenes.Scenes[0])
	}
	m = press(t, m, "k", "enter", "+", "N", "a", "h", "enter")
	if n := len(m.scenes.Scenes); n != 5 || m.scenes.Scenes[4].Name != "Nah" || m.row != 4 {
		t.Fatal(m.scenes, m.row)
	}
	if m = press(t, m, "x", "j"); len(m.scenes.Scenes) != 4 {
		t.Fatal("nicht gelöscht")
	}
	if f, err := scene.Load(); err != nil || f.Scenes[0].Board != "#00ff00" || len(f.Scenes) != 4 {
		t.Fatal("nicht gespeichert", f, err)
	}
	m = press(t, m, "up", "up", "up", "up")
	n, c := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if c == nil || !n.(Model).busy {
		t.Fatal("Szene startet nicht")
	}
	m.dirtyKb = true
	if m = press(t, m, "enter"); m.busy {
		t.Fatal("startet trotz offener Änderung")
	}
}

func TestOverview(t *testing.T) {
	c := withOverview(size(ready(t), 100, 30)).View().Content
	for _, want := range []string{"DAC Pro S", "71 °C", "Akku 15 %", "30 GB frei", "RS6 Plus"} {
		if !strings.Contains(c, want) {
			t.Errorf("%q fehlt", want)
		}
	}
}
