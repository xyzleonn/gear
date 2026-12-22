package mouse

import (
	"fmt"
	"slices"
	"strings"
)

// Buttons: links, rechts, Mitte, zurück, vor, DPI-Taste.
const Buttons = 6

var ButtonNames = [Buttons]string{"Links", "Rechts", "Mausrad", "Seite hinten", "Seite vorn", "DPI-Taste"}

// Functions sind die waehlbaren Belegungen einer Maustaste.
var Functions = []struct {
	Name string
	code [3]byte
}{
	{"Linksklick", [3]byte{1, 1}}, {"Rechtsklick", [3]byte{1, 2}}, {"Mittelklick", [3]byte{1, 4}},
	{"Zurück", [3]byte{1, 8}}, {"Vor", [3]byte{1, 16}},
	{"DPI durchschalten", [3]byte{2, 1}}, {"DPI höher", [3]byte{2, 2}}, {"DPI niedriger", [3]byte{2, 3}},
	{"Rad hoch", [3]byte{11, 1}}, {"Rad runter", [3]byte{11, 2}},
	{"Rad links", [3]byte{3, 1}}, {"Rad rechts", [3]byte{3, 2}},
	{"Aus", [3]byte{}},
}

var DebounceSteps = []int{0, 1, 2, 4, 8, 15, 20}
var SleepSteps = []int{30, 60, 120, 180, 300, 600, 900, 1800}

func (s Settings) Button(i int) string {
	c := [3]byte(s.Keys[4*i : 4*i+3])
	for _, f := range Functions {
		if f.code == c {
			return f.Name
		}
	}
	return fmt.Sprintf("spezial:%02x%02x%02x", c[0], c[1], c[2])
}

func (s Settings) WithButton(i int, name string) (Settings, error) {
	if i < 1 || i >= Buttons {
		return s, fmt.Errorf("nur Maustaste 2 bis %d ist belegbar, die linke bleibt Linksklick", Buttons)
	}
	for _, f := range Functions {
		if strings.EqualFold(f.Name, strings.TrimSpace(name)) {
			r := s.Keys[4*i : 4*i+4]
			copy(r, f.code[:])
			r[3] = checksum(r[:3])
			return s, nil
		}
	}
	return s, fmt.Errorf("Mausfunktion %q unbekannt", name)
}

func (s Settings) Debounce() int    { return int(s.Adv[0]) }
func (s Settings) MotionSync() bool { return s.Adv[2] != 0 }
func (s Settings) Sleep() int       { return int(s.Adv[4]) * 10 }
func (s Settings) LineFix() bool    { return s.Adv[6] != 0 }
func (s Settings) Ripple() bool     { return s.Adv[8] != 0 }

func (s Settings) WithDebounce(ms int) (Settings, error) {
	if !slices.Contains(DebounceSteps, ms) {
		return s, fmt.Errorf("Entprellzeit %d ms gibt es nicht (%v)", ms, DebounceSteps)
	}
	pair(s.Adv[0:], byte(ms))
	return s, nil
}

func (s Settings) WithSleep(sec int) (Settings, error) {
	if !slices.Contains(SleepSteps, sec) {
		return s, fmt.Errorf("Schlafzeit %d s gibt es nicht (%v)", sec, SleepSteps)
	}
	pair(s.Adv[4:], byte(sec/10))
	return s, nil
}

func bit(on bool) byte {
	if on {
		return 1
	}
	return 0
}

func (s Settings) WithMotionSync(on bool) Settings { pair(s.Adv[2:], bit(on)); return s }
func (s Settings) WithLineFix(on bool) Settings    { pair(s.Adv[6:], bit(on)); return s }
func (s Settings) WithRipple(on bool) Settings     { pair(s.Adv[8:], bit(on)); return s }
