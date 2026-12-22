package keyboard

import (
	"fmt"
	"strings"
)

// Key ist eine sichtbare Taste. Width in Viertel-Einheiten.
type Key struct {
	Row, Col, Width int
	Label           string
}

func (k Key) Slot() int { return k.Row*Cols + k.Col }

// LEDs sind die Farbplaetze unter der Taste. Unter der Leertaste liegen
// moeglicherweise mehrere; ihre Plaetze werden gemeinsam gefaerbt.
func (k Key) LEDs() []int {
	if k.Row == 4 && k.Col == 5 {
		return []int{4*Cols + 3, 4*Cols + 4, 4*Cols + 5, 4*Cols + 6, 4*Cols + 7}
	}
	return []int{k.Slot()}
}

// Layout ist die Tastatur zeilenweise, jede Zeile 64 Viertel breit.
var Layout = buildLayout()

func buildLayout() [][]Key {
	// Beschriftung[:Breite][@Spalte]
	rows := [][]Key{
		parse(0, "Esc 1 2 3 4 5 6 7 8 9 0 - = Back:8 Del"),
		parse(1, "Tab:6 Q W E R T Y U I O P [ ] \\:6 Ins"),
		parse(2, "Caps:7 A S D F G H J K L ; '@12 Enter:9 PgUp"),
		parse(3, "Shift:9 Z X C V B N M , . / Shift:7 ↑@13 PgDn"),
		parse(4, "Ctrl:5 Win:5 Alt:5 Space:25@5 Alt@9 Fn Ctrl ← ↓ →"),
	}
	return rows
}

func parse(row int, s string) []Key {
	var out []Key
	col := 0
	for f := range strings.FieldsSeq(s) {
		k := Key{Row: row, Width: 4, Label: f}
		if i := strings.LastIndex(k.Label, "@"); i > 0 {
			fmt.Sscan(k.Label[i+1:], &col)
			k.Label = k.Label[:i]
		}
		if i := strings.LastIndex(k.Label, ":"); i > 0 {
			fmt.Sscan(k.Label[i+1:], &k.Width)
			k.Label = k.Label[:i]
		}
		k.Col = col
		col++
		out = append(out, k)
	}
	return out
}

var hidNames = func() map[byte]string {
	m := map[byte]string{
		0x28: "enter", 0x29: "esc", 0x2a: "backspace", 0x2b: "tab", 0x2c: "space",
		0x2d: "-", 0x2e: "=", 0x2f: "[", 0x30: "]", 0x31: "\\", 0x33: ";", 0x34: "'",
		0x35: "`", 0x36: ",", 0x37: ".", 0x38: "/", 0x39: "caps", 0x46: "print",
		0x47: "scroll", 0x48: "pause", 0x49: "insert", 0x4a: "home", 0x4b: "pgup",
		0x4c: "delete", 0x4d: "end", 0x4e: "pgdn", 0x4f: "right", 0x50: "left",
		0x51: "down", 0x52: "up", 0x64: "iso", 0x65: "menu",
		0xe0: "lctrl", 0xe1: "lshift", 0xe2: "lalt", 0xe3: "lwin",
		0xe4: "rctrl", 0xe5: "rshift", 0xe6: "ralt", 0xe7: "rwin",
	}
	for i := range 26 {
		m[byte(4+i)] = string(rune('a' + i))
	}
	for i := range 9 {
		m[byte(0x1e+i)] = string(rune('1' + i))
	}
	m[0x27] = "0"
	for i := range 12 {
		m[byte(0x3a+i)] = fmt.Sprintf("f%d", i+1)
		m[byte(0x68+i)] = fmt.Sprintf("f%d", i+13)
	}
	return m
}()

// special: Medien- und Systemtasten sowie die Lichttasten der Fn-Ebene.
var special = []struct {
	A    Action
	Name string
}{
	{Action{0, 0xa8}, "stumm"}, {Action{0, 0xa9}, "lauter"}, {Action{0, 0xaa}, "leiser"},
	{Action{0, 0xae}, "play/pause"}, {Action{0, 0xab}, "nächster titel"}, {Action{0, 0xac}, "voriger titel"},
	{Action{0, 0xad}, "stopp"}, {Action{0, 0xb2}, "rechner"}, {Action{0, 0xb1}, "mail"},
	{Action{0, 0xb5}, "browser start"}, {Action{0, 0xb6}, "browser zurück"}, {Action{0, 0xb7}, "browser vor"},
	{Action{0x78, 0x20}, "licht an/aus"}, {Action{0x78, 0x21}, "effekt vor"}, {Action{0x78, 0x22}, "effekt zurück"},
	{Action{0x78, 0x23}, "farbe vor"}, {Action{0x78, 0x24}, "farbe zurück"},
	{Action{0x78, 0x27}, "licht heller"}, {Action{0x78, 0x28}, "licht dunkler"},
	{Action{0x78, 0x29}, "licht schneller"}, {Action{0x78, 0x2a}, "licht langsamer"},
	{Action{0x52, 0x21}, "fn"},
	{Action{0, 1}, "durchreichen"}, {Action{}, "none"},
}

// ActionNames nennt alle waehlbaren Belegungen, Tasten zuerst.
func ActionNames() []string {
	var out []string
	for id := range 256 {
		if n := hidNames[byte(id)]; n != "" {
			out = append(out, n)
		}
	}
	for _, s := range special {
		out = append(out, s.Name)
	}
	return out
}

func (a Action) String() string {
	for _, s := range special {
		if s.A == a {
			return s.Name
		}
	}
	if a[0] == 0 && hidNames[a[1]] != "" {
		return hidNames[a[1]]
	}
	return fmt.Sprintf("spezial:%02x%02x", a[0], a[1])
}

// ParseAction versteht die Namen aus ActionNames.
func ParseAction(s string) (Action, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, x := range special {
		if x.Name == s {
			return x.A, nil
		}
	}
	for id, n := range hidNames {
		if n == s {
			return Action{0, id}, nil
		}
	}
	return Action{}, fmt.Errorf("unbekannte Taste %q (Beispiele: a, f5, esc, lctrl, lauter, none)", s)
}

// ParseColor versteht "ff0044" und "#ff0044".
func ParseColor(s string) (RGB, error) {
	var c RGB
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(h) == 6 {
		if _, err := fmt.Sscanf(h, "%02x%02x%02x", &c[0], &c[1], &c[2]); err == nil {
			return c, nil
		}
	}
	return RGB{}, fmt.Errorf("Farbe %q: erwartet sechs Hex-Zeichen wie ff0044", s)
}
