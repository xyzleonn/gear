package tui

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"gear/internal/keyboard"
	"gear/internal/mchose"
)

// ---- Auswahl

// keyGroup ist eine fertige Auswahl von Tasten.
type keyGroup struct{ name, labels string }

var keyGroups = []keyGroup{
	{"nur diese Taste", ""},
	{"WASD", "W A S D"},
	{"Bewegung", "W A S D Shift Ctrl Space"},
	{"Fähigkeiten", "Q W E R D F"},
	{"Zahlen", "1 2 3 4 5 6 7 8 9 0"},
	{"Buchstaben", "Q W E R T Y U I O P A S D F G H J K L Z X C V B N M"},
	{"Pfeile", "↑ ↓ ← →"},
	{"Alle", "*"},
}

func groupSlots(g keyGroup) map[int]bool {
	want := strings.Fields(g.labels)
	out := map[int]bool{}
	for _, row := range keyboard.Layout {
		for _, k := range row {
			if g.labels == "*" || slices.Contains(want, k.Label) {
				out[k.Slot()] = true
			}
		}
	}
	return out
}

func groupNames() []string {
	var out []string
	for _, g := range keyGroups {
		out = append(out, g.name)
	}
	return out
}

// groupIndex findet die fertige Auswahl, die genau markiert ist, sonst -1.
func (m Model) groupIndex() int {
	return slices.IndexFunc(keyGroups, func(g keyGroup) bool { return maps.Equal(groupSlots(g), m.picked) })
}

func (m Model) selection() string {
	n := len(m.picked)
	i := m.groupIndex()
	switch {
	case n == 0:
		return "Taste " + m.cursor().Label
	case i >= 0:
		return keyGroups[i].name
	case n == 1:
		return "1 Taste"
	}
	return fmt.Sprintf("%d Tasten", n)
}

func (m *Model) mark(slot int, on bool) {
	p := maps.Clone(m.picked)
	if on {
		p[slot] = true
	} else {
		delete(p, slot)
	}
	m.picked = p
}

func (m *Model) toggleMark() { m.mark(m.cursor().Slot(), !m.picked[m.cursor().Slot()]) }

// alike fasst Tasten mit gleichen Werten zusammen, nach Tiefe sortiert.
type alike struct {
	travel uint16
	rapid  keyboard.Rapid
	keys   []keyboard.Key
}

func (m Model) alikes() []alike {
	var out []alike
	for _, row := range keyboard.Layout {
		for _, k := range row {
			t, r := m.kb.Travel[k.Slot()], m.kb.Rapid[k.Slot()]
			if !r.On { // Wege zaehlen nur, wenn Rapid Trigger an ist
				r = keyboard.Rapid{}
			}
			i := slices.IndexFunc(out, func(a alike) bool { return a.travel == t && a.rapid == r })
			if i < 0 {
				out = append(out, alike{travel: t, rapid: r})
				i = len(out) - 1
			}
			out[i].keys = append(out[i].keys, k)
		}
	}
	slices.SortStableFunc(out, func(a, b alike) int { return int(a.travel) - int(b.travel) })
	return out
}

func (m *Model) pickGroup(n int) {
	if m.kb == nil {
		return
	}
	if g := m.alikes(); n < len(g) {
		p := map[int]bool{}
		for _, k := range g[n].keys {
			p[k.Slot()] = true
		}
		m.picked = p
		m.kr, m.kc = g[n].keys[0].Row, slices.Index(keyboard.Layout[g[n].keys[0].Row], g[n].keys[0])
	}
}

// ---- Tasten

// keyBoard bedient die gezeichnete Tastatur, solange sie den Fokus hat.
// Ganz unten fuehrt "runter" zu den Reglern.
func (m *Model) keyBoard(s string) bool {
	if m.onRows {
		return false
	}
	switch s {
	case "up":
		m.moveKey(-1, 0)
	case "down":
		if m.kr == len(keyboard.Layout)-1 {
			m.onRows, m.row = true, 0
		} else {
			m.moveKey(1, 0)
		}
	case "left":
		m.moveKey(0, -1)
	case "right":
		m.moveKey(0, 1)
	case "space":
		m.toggleMark()
	case "esc":
		m.picked = map[int]bool{}
	case "enter":
		m.onRows, m.row = true, 0
		if m.tab != tabLight {
			m.row = 1
		} else {
			m.row = 5
		}
	default:
		return false
	}
	return true
}

// moveRows bewegt zwischen Reglern; ueber dem ersten liegt die Tastatur.
func (m *Model) moveRows(s string, n int) bool {
	if s == "up" && m.row == 0 {
		m.onRows = false
		return true
	}
	return m.move(s, n)
}

// free sind die Ziele ohne gesperrte Tastenpaare.
func (m *Model) free() []keyboard.Key {
	keys := slices.DeleteFunc(slices.Clone(m.targets()), func(k keyboard.Key) bool {
		_, locked := m.kb.Pairs.Find(k.Slot())
		return locked
	})
	if len(keys) == 0 {
		m.fail(errors.New("gesperrt durch SOCD. s schaltet SOCD aus, dann geht es"))
	}
	return keys
}

func (m *Model) selectStep(d int) {
	i := m.groupIndex()
	if len(m.picked) == 0 {
		i = 0
	}
	n := len(keyGroups)
	m.selectGroup(((max(i, 0)+d)%n + n) % n)
}

func (m *Model) selectGroup(i int) {
	m.picked = map[int]bool{}
	if i > 0 {
		m.picked = groupSlots(keyGroups[i])
	}
}

// Zeilen: Auswahl, Auslösepunkt, Rapid Trigger, Drücken, Loslassen.
func (m *Model) keyTrigger(s string) {
	if m.keyBoard(s) || m.kb == nil || m.onRows && m.moveRows(s, 5) {
		return
	}
	row, d := -1, 0
	if m.onRows {
		row, d = m.row, dir(s)
	}
	lim := m.kb.limits
	switch s { // Kuerzel wirken von ueberall
	case "+":
		row, d = 1, 1
	case "-":
		row, d = 1, -1
	case "t":
		row, s = 1, "enter"
	case "r":
		row, d = 2, 1
	case "a":
		all := len(keyGroups) - 1
		if m.groupIndex() == all {
			all = 0
		}
		m.selectGroup(all)
		return
	case "w":
		m.selectGroup(1)
		return
	}
	if row == 0 {
		if s == "enter" {
			m.choose("Tasten auswählen", groupNames(), m.selection(), func(m *Model, v string) error {
				m.selectGroup(slices.Index(groupNames(), v))
				return nil
			})
		} else if d != 0 {
			m.selectStep(one(d))
		}
		return
	}
	if row < 0 || d == 0 && s != "enter" && s != "space" {
		return
	}
	keys := m.free()
	if len(keys) == 0 {
		return
	}
	first := keys[0].Slot()
	step := func(v uint16, lo, hi uint16) uint16 {
		return uint16(min(max(int(v)+clampStep(d, 50, 250), int(lo)), int(hi)))
	}
	askMM := func(title string, lo, hi uint16, set func(m *Model, slot int, v uint16)) {
		m.ask(fmt.Sprintf("%s in mm (%.2f–%.2f)", title, mm(lo), mm(hi)), "", func(m *Model, v string) error {
			n, err := parseMM(v)
			if err != nil {
				return err
			}
			if n < lo || n > hi {
				return fmt.Errorf("erlaubt sind %.2f–%.2f mm", mm(lo), mm(hi))
			}
			for _, k := range keys {
				set(m, k.Slot(), n)
			}
			return nil
		})
	}
	// Rapid Trigger reagiert unter 0,05 mm auf Zittern der Schalter.
	lo := max(lim.RapidMin, 50)
	switch row {
	case 1:
		if d == 0 {
			askMM("Auslösepunkt", lim.TravelMin, lim.TravelMax, func(m *Model, i int, v uint16) { m.kb.Travel[i] = v })
			return
		}
		for _, k := range keys {
			m.kb.Travel[k.Slot()] = step(m.kb.Travel[k.Slot()], lim.TravelMin, lim.TravelMax)
		}
	case 2:
		on := !m.kb.Rapid[first].On
		for _, k := range keys {
			r := &m.kb.Rapid[k.Slot()]
			r.On = on
			r.Press, r.Release = max(r.Press, lim.RapidMin), max(r.Release, lim.RapidMin)
		}
	case 3:
		if d == 0 {
			askMM("Rapid Trigger beim Drücken", lim.RapidMin, lim.RapidMax, func(m *Model, i int, v uint16) { m.kb.Rapid[i].Press, m.kb.Rapid[i].On = v, true })
			return
		}
		for _, k := range keys {
			r := &m.kb.Rapid[k.Slot()]
			r.Press, r.On = step(r.Press, lo, lim.RapidMax), true
		}
	case 4:
		if d == 0 {
			askMM("Rapid Trigger beim Loslassen", lim.RapidMin, lim.RapidMax, func(m *Model, i int, v uint16) { m.kb.Rapid[i].Release, m.kb.Rapid[i].On = v, true })
			return
		}
		for _, k := range keys {
			r := &m.kb.Rapid[k.Slot()]
			r.Release, r.On = step(r.Release, lo, lim.RapidMax), true
		}
	}
}

func (m *Model) paintKeys() {
	keys := m.targets()
	m.pick("Farbe für "+m.selection(), m.kb.Colors[keys[0].Slot()], false, func(m *Model, c keyboard.RGB) error {
		for _, k := range keys {
			for _, i := range k.LEDs() {
				m.kb.Colors[i] = c
			}
		}
		m.kb.Light = m.kb.Light.WithEffect(keyboard.EffectCustom)
		m.theme = -1
		return nil
	})
}

// ---- Belegung

// actionCats ordnet die Belegungen, damit man nicht 100 Namen durchblaettert.
var actionCats = func() []category {
	out := []category{{"Alle", keyboard.ActionNames()}, {"Zeichen", nil}, {"F-Tasten", nil}, {"Navigation", nil}, {"Umschalt", nil}, {"Medien", nil}, {"Licht", nil}, {"Aus", nil}}
	for _, n := range out[0].items {
		c := 3
		switch {
		case len([]rune(n)) == 1:
			c = 1
		case n[0] == 'f' && n[1] >= '0' && n[1] <= '9':
			c = 2
		case strings.HasSuffix(n, "ctrl"), strings.HasSuffix(n, "shift"), strings.HasSuffix(n, "alt"), strings.HasSuffix(n, "win"), n == "caps", n == "fn":
			c = 4
		case strings.HasPrefix(n, "licht"), strings.HasPrefix(n, "effekt"), strings.HasPrefix(n, "farbe"):
			c = 6
		case n == "none", n == "durchreichen":
			c = 7
		case slices.Contains([]string{"stumm", "lauter", "leiser", "play/pause", "nächster titel", "voriger titel", "stopp", "rechner", "mail"}, n), strings.HasPrefix(n, "browser"):
			c = 5
		}
		out[c].items = append(out[c].items, n)
	}
	return out
}()

// aceCats laesst weg, was die Ace 68 GT nicht kann.
var aceCats = func() []category {
	var out []category
	for _, c := range actionCats {
		var items []string
		for _, n := range c.items {
			if a, err := keyboard.ParseAction(n); err == nil && mchose.CanDo(a) {
				items = append(items, n)
			}
		}
		if len(items) > 0 {
			out = append(out, category{c.name, items})
		}
	}
	return out
}()

// factory ist die aufgedruckte Belegung der Hauptebene.
func factory(k keyboard.Key) keyboard.Action {
	name := strings.ToLower(k.Label)
	switch k.Label {
	case "Back":
		name = "backspace"
	case "Del":
		name = "delete"
	case "Ins":
		name = "insert"
	case "PgDn":
		name = "pgdn"
	case "↑", "↓", "←", "→":
		name = map[string]string{"↑": "up", "↓": "down", "←": "left", "→": "right"}[k.Label]
	case "Shift", "Ctrl", "Alt", "Win":
		side := "l"
		if k.Col > 5 {
			side = "r"
		}
		name = side + name
	}
	a, _ := keyboard.ParseAction(name)
	return a
}

// remapped meldet, ob die Taste auf der Ebene etwas Eigenes tut.
func (m Model) remapped(k keyboard.Key, layer int) bool {
	a := m.kb.Keymap[layer][k.Slot()]
	if layer == 0 {
		return a != factory(k)
	}
	return a != keyboard.Action{0, 1} && a != keyboard.Action{}
}

// Zeilen: Ebene, Belegung, zurücksetzen.
func (m *Model) keyMap(s string) {
	if m.kb == nil {
		return
	}
	if !m.onRows && (s == "enter" || s == "b") {
		m.chooseAction()
		return
	}
	if s == "e" || m.onRows && m.row == 0 && (dir(s) != 0 || s == "enter" || s == "space") {
		m.layer = 1 - m.layer
		return
	}
	if m.keyBoard(s) || m.onRows && m.moveRows(s, 3) {
		return
	}
	switch {
	case s == "b", m.onRows && m.row == 1 && (dir(s) != 0 || s == "enter" || s == "space"):
		m.chooseAction()
	case s == "delete", m.onRows && m.row == 2 && (s == "enter" || s == "space"):
		k := m.cursor()
		m.kb.Keymap[m.layer][k.Slot()] = keyboard.Action{0, 1}
		if m.layer == 0 {
			m.kb.Keymap[0][k.Slot()] = factory(k)
		}
	}
}

func (m *Model) chooseAction() {
	layer, slot := m.layer, m.cursor().Slot()
	title := "Was soll " + m.cursor().Label + " tun?"
	if layer == 1 {
		title = "Was soll Fn + " + m.cursor().Label + " tun?"
	}
	cats := actionCats
	if m.kb.ace {
		cats = aceCats
	}
	m.choose(title, cats[0].items, m.kb.Keymap[layer][slot].String(), func(m *Model, v string) error {
		a, err := keyboard.ParseAction(v)
		if err == nil {
			m.kb.Keymap[layer][slot] = a
		}
		return err
	})
	m.list.cats = cats
}
