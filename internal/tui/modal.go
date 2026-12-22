package tui

import (
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"gear/internal/keyboard"
)

// input ist eine Texteingabe.
type input struct {
	prompt, value string
	accept        func(*Model, string) error
}

// picker ist der Farbwaehler: Farbton, Saettigung, Helligkeit, Palette.
type picker struct {
	title   string
	c       keyboard.RGB
	h, s, v float64
	hex     string // begonnene Eingabe
	row     int
	live    bool // Vorschau faerbt die ganze Tastatur
	accept  func(*Model, keyboard.RGB) error
}

// list ist eine Auswahl mit Filter durch Tippen.
type list struct {
	title, filter string
	items         []string
	cats          []category // leer: keine Gruppen
	cat           int
	at            int
	accept        func(*Model, string) error
}

type category struct {
	name  string
	items []string
}

// confirm ist eine Ja/Nein-Frage.
type confirm struct {
	text   string
	accept func(*Model) error
}

func (m Model) modal() bool {
	return m.input != nil || m.picker != nil || m.list != nil || m.confirm != nil
}

func (m *Model) closeModal() { m.input, m.picker, m.list, m.confirm = nil, nil, nil, nil }

func (m *Model) ask(prompt, value string, fn func(*Model, string) error) {
	m.input = &input{prompt, value, fn}
}

func (m *Model) pick(title string, c keyboard.RGB, live bool, fn func(*Model, keyboard.RGB) error) {
	p := &picker{title: title, live: live, accept: fn}
	p.set(c)
	m.picker = p
}

func (m *Model) choose(title string, items []string, current string, fn func(*Model, string) error) {
	m.list = &list{title: title, items: items, at: max(slices.Index(items, current), 0), accept: fn}
}

func (p *picker) set(c keyboard.RGB) { p.c = c; p.h, p.s, p.v = toHSV(c) }

func (p *picker) slide(row int, d float64) {
	v := []*float64{&p.h, &p.s, &p.v}[row]
	if row == 0 {
		*v = frac(*v + d)
	} else {
		*v = min(max(*v+d, 0), 1)
	}
	p.c, p.hex = hsv(p.h, p.s, p.v), ""
}

func (l *list) shown() []string {
	if l.filter == "" {
		if len(l.cats) > 0 {
			return l.cats[l.cat].items
		}
		return l.items
	}
	var out []string
	for _, i := range l.items { // Anfangstreffer zuerst
		if strings.HasPrefix(strings.ToLower(i), strings.ToLower(l.filter)) {
			out = append(out, i)
		}
	}
	for _, i := range l.items {
		if strings.Contains(strings.ToLower(i), strings.ToLower(l.filter)) && !slices.Contains(out, i) {
			out = append(out, i)
		}
	}
	return out
}

// modalKey bedient das offene Fenster. Bei einem Fehler bleibt es offen.
func (m *Model) modalKey(msg tea.KeyPressMsg) {
	s := msg.String()
	if s == "esc" {
		m.closeModal()
		m.say("Abgebrochen.")
		return
	}
	switch {
	case m.confirm != nil:
		c := m.confirm
		m.confirm = nil
		if s != "j" && s != "y" {
			m.say("Abgebrochen.")
		} else if err := c.accept(m); err != nil {
			m.fail(err)
		}
	case m.input != nil:
		in := m.input
		switch s {
		case "backspace":
			if r := []rune(in.value); len(r) > 0 {
				in.value = string(r[:len(r)-1])
			}
		case "enter":
			m.input = nil
			if err := in.accept(m, in.value); err != nil {
				m.fail(err)
				m.input = in
			}
		default:
			in.value += msg.Text
		}
	case m.list != nil:
		l := m.list
		items := l.shown()
		switch s {
		case "up":
			l.at = max(l.at-1, 0)
		case "down":
			l.at = max(min(l.at+1, len(items)-1), 0)
		case "left", "right":
			if n := len(l.cats); n > 0 {
				l.cat, l.at, l.filter = (l.cat+dir(s)+n)%n, 0, ""
			}
		case "pgup":
			l.at = max(l.at-8, 0)
		case "pgdown":
			l.at = max(min(l.at+8, len(items)-1), 0)
		case "backspace":
			if r := []rune(l.filter); len(r) > 0 {
				l.filter, l.at = string(r[:len(r)-1]), 0
			}
		case "enter":
			if l.at >= len(items) {
				m.fail(errors.New("nichts passt zur Suche"))
				return
			}
			m.list = nil
			if err := l.accept(m, items[l.at]); err != nil {
				m.fail(err)
				m.list = l
			}
		default:
			if msg.Text != "" {
				l.filter, l.at = l.filter+msg.Text, 0
			}
		}
	case m.picker != nil:
		m.pickerKey(s, msg.Text)
	}
}

func (m *Model) pickerKey(s, text string) {
	p := m.picker
	d := float64(dir(s))
	switch {
	case s == "up":
		p.row = max(p.row-1, 0)
	case s == "down":
		p.row = min(p.row+1, 3)
	case d != 0 && p.row < 3:
		p.slide(p.row, d/100)
	case d != 0:
		i := slices.Index(palette, p.c)
		n := len(palette)
		if i < 0 && d < 0 {
			i = 0
		}
		p.set(palette[((i+min(max(int(d), -1), 1))%n+n)%n])
		p.hex = ""
	case s == "backspace":
		if p.hex != "" {
			p.hex = p.hex[:len(p.hex)-1]
		}
	case s == "enter":
		if p.hex != "" && len(p.hex) < 6 {
			m.fail(errors.New("Hex-Farbe braucht sechs Zeichen, z. B. ff0044"))
			return
		}
		m.picker = nil
		if err := p.accept(m, p.c); err != nil {
			m.fail(err)
			m.picker = p
		}
	default:
		p.typeHex(text)
	}
}

func (p *picker) typeHex(text string) {
	for _, r := range strings.ToLower(strings.TrimPrefix(strings.TrimSpace(text), "#")) {
		if !strings.ContainsRune("0123456789abcdef", r) {
			continue
		}
		if len(p.hex) == 6 {
			p.hex = ""
		}
		p.hex += string(r)
		if c, err := keyboard.ParseColor(p.hex); err == nil {
			p.set(c)
		}
	}
}

func (m *Model) paste(s string) {
	s = strings.TrimSpace(s)
	switch {
	case m.input != nil:
		m.input.value += s
	case m.picker != nil:
		m.picker.typeHex(s)
	case m.list != nil:
		m.list.filter, m.list.at = m.list.filter+s, 0
	}
}
