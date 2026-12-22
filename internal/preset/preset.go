// Package preset enthaelt fertige Einstellungen fuer Spiele und Arbeit sowie
// Farbthemen. Es rechnet nur auf Werten, geschrieben wird anderswo.
package preset

import (
	"fmt"
	"strings"

	"gear/internal/keyboard"
	"gear/internal/mchose"
	"gear/internal/mouse"
)

// Part waehlt, was ein Preset aendern darf.
type Part int

const (
	Light Part = 1 << iota
	Keys
	Mouse
	DPI
	WinLock
	SOCDOff // wirkt nur bei Presets fuer Spiele, die SOCD verbieten

	// Default laesst DPI (Zielgefuehl) und die Win-Taste (Hotkeys) in Ruhe.
	Default = Light | Keys | Mouse | SOCDOff
)

type look struct {
	base, main, second keyboard.RGB
	mainKeys           string
	secondKeys         string
	brightness         byte
	off                bool
}

type Preset struct {
	ID, Name, Desc string
	look           look

	travel     uint16 // alle uebrigen Tasten, Tausendstel mm
	fastTravel uint16 // fuer fastKeys
	fastKeys   string
	rapid      uint16 // 0: Rapid Trigger ueberall aus

	winLock    bool
	noSOCD     bool
	rate       int
	liftOff    float64
	debounce   int
	motionSync bool
	sleep      int
	dpi        int
}

const wasd = "W A S D"

var (
	red    = keyboard.RGB{255, 30, 30}
	orange = keyboard.RGB{255, 110, 0}
	gold   = keyboard.RGB{255, 190, 30}
	green  = keyboard.RGB{40, 255, 90}
	cyan   = keyboard.RGB{0, 210, 255}
	blue   = keyboard.RGB{30, 80, 255}
	violet = keyboard.RGB{150, 50, 255}
	pink   = keyboard.RGB{255, 50, 160}
	warm   = keyboard.RGB{255, 170, 90}
	white  = keyboard.RGB{255, 255, 255}
)

func dimmed(c keyboard.RGB) keyboard.RGB {
	for i := range c {
		c[i] = byte(int(c[i]) * 14 / 100)
	}
	return c
}

var All = []Preset{
	{ID: "fps", Name: "FPS taktisch", Desc: "CS2, Valorant: schnelles Gegenstrafen, ruhiges Zielen",
		look:   look{base: dimmed(red), main: red, second: gold, mainKeys: wasd, secondKeys: "Shift Ctrl Space R E Q 1 2 3 4", brightness: 100},
		travel: 1200, fastTravel: 600, fastKeys: wasd, rapid: 150,
		winLock: true, noSOCD: true, rate: 2000, liftOff: 1.0, debounce: 1, sleep: 600, dpi: 800},
	{ID: "shooter", Name: "Shooter schnell", Desc: "Overwatch, Apex, Fortnite: viel Bewegung und Tracking",
		look:   look{base: dimmed(cyan), main: cyan, second: orange, mainKeys: wasd, secondKeys: "Shift Ctrl Space Q E R F C V 1 2 3 4", brightness: 100},
		travel: 1200, fastTravel: 700, fastKeys: wasd + " Space Shift Ctrl", rapid: 200,
		winLock: true, rate: 2000, liftOff: 1.0, debounce: 1, sleep: 600, dpi: 1600},
	{ID: "moba", Name: "MOBA", Desc: "LoL, Dota 2: Fähigkeiten schnell, Items ohne Vertipper",
		look:   look{base: dimmed(violet), main: violet, second: cyan, mainKeys: "Q W E R", secondKeys: "D F 1 2 3 4 5 6 7 B Space Tab", brightness: 100},
		travel: 1400, fastTravel: 900, fastKeys: "Q W E R D F", rapid: 400,
		winLock: true, rate: 1000, liftOff: 1.0, debounce: 2, sleep: 600, dpi: 1600},
	{ID: "mmo", Name: "MMO und Rollenspiel", Desc: "WoW, FFXIV: Zahlenreihe sicher, lange Sitzungen",
		look:   look{base: dimmed(gold), main: gold, second: green, mainKeys: "1 2 3 4 5 6 7 8 9 0 - =", secondKeys: wasd + " Q E R F Shift Ctrl Space", brightness: 90},
		travel: 1500, winLock: true, rate: 1000, liftOff: 1.0, debounce: 4, sleep: 900, dpi: 1200},
	{ID: "rts", Name: "Strategie", Desc: "StarCraft, Age of Empires: viele Befehle pro Minute",
		look:   look{base: dimmed(blue), main: blue, second: gold, mainKeys: "Q W E R T A S D F G Z X C V B", secondKeys: "1 2 3 4 5 6 7 8 9 0 Shift Ctrl Alt Tab", brightness: 90},
		travel: 1000, winLock: true, rate: 1000, liftOff: 1.0, debounce: 2, sleep: 600, dpi: 1600},
	{ID: "rhythm", Name: "Rhythmus", Desc: "osu!, osu!mania: extrem kurze Wege auf Z X und D F J K",
		look:   look{base: dimmed(pink), main: pink, second: cyan, mainKeys: "Z X D F J K", secondKeys: "Space Esc", brightness: 100},
		travel: 1500, fastTravel: 300, fastKeys: "Z X D F J K", rapid: 100,
		winLock: true, rate: 1000, liftOff: 1.0, debounce: 1, sleep: 600, dpi: 1200},
	{ID: "racing", Name: "Rennspiel", Desc: "Forza, Rocket League: ruhige Lenkung ohne Flattern",
		look:   look{base: dimmed(orange), main: orange, second: white, mainKeys: wasd + " ↑ ↓ ← →", secondKeys: "Space Shift Ctrl E Q R", brightness: 100},
		travel: 1600, winLock: true, rate: 1000, liftOff: 1.0, debounce: 4, sleep: 900, dpi: 1200},
	{ID: "typing", Name: "Schreiben", Desc: "Texte und Mails: tiefer Auslösepunkt gegen Vertipper",
		look:   look{base: warm, main: warm, second: warm, brightness: 60},
		travel: 1900, rate: 1000, liftOff: 1.0, debounce: 4, sleep: 300, dpi: 1200},
	{ID: "coding", Name: "Programmieren", Desc: "Strg, Alt, Win und Klammern hervorgehoben",
		look:   look{base: keyboard.RGB{40, 55, 90}, main: violet, second: green, mainKeys: "Ctrl Shift Alt Win Fn Tab Esc", secondKeys: "[ ] ; ' \\ / - = , .", brightness: 80},
		travel: 1700, rate: 1000, liftOff: 1.0, debounce: 4, sleep: 300, dpi: 1200},
	{ID: "design", Name: "Bild und Video", Desc: "Neutralweißes Licht, Werkzeugtasten betont, genaue Maus",
		look:   look{base: keyboard.RGB{70, 70, 70}, main: white, second: cyan, mainKeys: "V B P T H Z C S", secondKeys: "Ctrl Shift Alt Space [ ]", brightness: 70},
		travel: 1700, rate: 1000, liftOff: 0.7, debounce: 4, sleep: 600, dpi: 800},
	{ID: "eco", Name: "Akku sparen", Desc: "Maus mit 500 Hz, schläft nach einer Minute",
		look:   look{base: dimmed(green), main: green, second: green, brightness: 40},
		travel: 1500, rate: 500, liftOff: 1.0, debounce: 4, sleep: 60, dpi: 1200},
	{ID: "night", Name: "Film und Nacht", Desc: "Licht aus, Maus schläft früh",
		look: look{off: true}, travel: 1500, rate: 500, liftOff: 1.0, debounce: 4, sleep: 60, dpi: 1200},
}

func ByID(s string) (Preset, bool) {
	for _, p := range All {
		if strings.EqualFold(p.ID, s) || strings.EqualFold(p.Name, s) {
			return p, true
		}
	}
	return Preset{}, false
}

// each ruft fn fuer jede sichtbare Taste, die in der Liste steht.
func each(labels string, fn func(keyboard.Key)) {
	want := map[string]bool{}
	for l := range strings.FieldsSeq(labels) {
		want[l] = true
	}
	for _, row := range keyboard.Layout {
		for _, k := range row {
			if want[k.Label] {
				fn(k)
			}
		}
	}
}

func paint(c *keyboard.Colors, k keyboard.Key, v keyboard.RGB) {
	for _, i := range k.LEDs() {
		c[i] = v
	}
}

// Keyboard wendet die gewaehlten Teile an. Belegung und Abtastrate bleiben.
func (p Preset) Keyboard(s keyboard.State, lim keyboard.Limits, parts Part) keyboard.State {
	if parts&SOCDOff != 0 && p.noSOCD {
		s, _ = s.WithSOCD(keyboard.KeyA, keyboard.KeyD, keyboard.SOCDOff) // Ausschalten geht immer
	}
	base := s
	if parts&Light != 0 {
		if p.look.off {
			s.Light = s.Light.WithEffect(0)
		} else {
			for _, row := range keyboard.Layout {
				for _, k := range row {
					paint(&s.Colors, k, p.look.base)
				}
			}
			each(p.look.secondKeys, func(k keyboard.Key) { paint(&s.Colors, k, p.look.second) })
			each(p.look.mainKeys, func(k keyboard.Key) { paint(&s.Colors, k, p.look.main) })
			s.Light = s.Light.WithEffect(keyboard.EffectCustom).WithBrightness(p.look.brightness)
		}
	}
	if parts&Keys != 0 {
		clamp := func(v uint16) uint16 { return min(max(v, lim.TravelMin), lim.TravelMax) }
		for _, row := range keyboard.Layout {
			for _, k := range row {
				s.Travel[k.Slot()] = clamp(p.travel)
				s.Rapid[k.Slot()].On = false
			}
		}
		each(p.fastKeys, func(k keyboard.Key) {
			s.Travel[k.Slot()] = clamp(p.fastTravel)
			if p.rapid > 0 {
				v := min(max(p.rapid, lim.RapidMin), lim.RapidMax)
				s.Rapid[k.Slot()] = keyboard.Rapid{On: true, Press: v, Release: v}
			}
		})
	}
	if parts&WinLock != 0 {
		s.Extra = s.Extra.WithWinLock(p.winLock)
	}
	return s.KeepLocked(base)
}

// Ace wendet die gewaehlten Teile auf die Ace 68 GT an.
func (p Preset) Ace(b mchose.Board, parts Part) (mchose.Board, error) {
	if parts&SOCDOff != 0 && p.noSOCD {
		var err error
		if b, err = b.WithSOCD(false); err != nil {
			return b, err
		}
	}
	if parts&WinLock != 0 {
		b = b.WithWinLock(p.winLock)
	}
	if parts&Light != 0 {
		if p.look.off {
			b = b.WithBrightness(0)
		} else {
			color := func(c keyboard.RGB) func(keyboard.Key) {
				return func(k keyboard.Key) {
					if s, ok := mchose.Slot(k); ok {
						b = b.WithKeyColor(s, c)
					}
				}
			}
			for _, row := range keyboard.Layout {
				for _, k := range row {
					color(p.look.base)(k)
				}
			}
			each(p.look.secondKeys, color(p.look.second))
			each(p.look.mainKeys, color(p.look.main))
			b = b.WithEffect(mchose.EffectCustom).WithBrightness(int(p.look.brightness))
		}
	}
	if parts&Keys == 0 {
		return b, nil
	}
	b = b.WithRapidOn(mchose.Keys, false)
	b, err := b.WithPoint(mchose.Keys, int(p.travel)/10) // Tausendstel in Hundertstel
	if err != nil || p.fastKeys == "" {
		return b, err
	}
	var fast []int
	each(p.fastKeys, func(k keyboard.Key) {
		if s, ok := mchose.Slot(k); ok {
			fast = append(fast, s)
		}
	})
	if b, err = b.WithPoint(fast, int(p.fastTravel)/10); err != nil || p.rapid == 0 {
		return b, err
	}
	b, err = b.WithRapid(fast, int(p.rapid)/10)
	return b.WithRapidOn(fast, true), err
}

// Mouse wendet die Mauswerte an; DPI aendert nur die aktive Stufe.
func (p Preset) Mouse(s mouse.Settings, parts Part) (mouse.Settings, error) {
	var err error
	step := func(n mouse.Settings, e error) {
		if err == nil {
			s, err = n, e
		}
	}
	if parts&Mouse != 0 {
		step(s.WithRate(p.rate))
		step(s.WithLiftOff(p.liftOff))
		step(s.WithDebounce(p.debounce))
		step(s.WithSleep(p.sleep))
		step(s.WithMotionSync(p.motionSync), nil)
	}
	if parts&DPI != 0 {
		step(s.WithDPI(s.Active(), p.dpi))
	}
	return s, err
}

// Details beschreibt die Wirkung zeilenweise, passend zu den Parts.
func (p Preset) Details() [6]string {
	light := "Tasten farbig markiert, Helligkeit " + fmt.Sprint(p.look.brightness)
	switch {
	case p.look.off:
		light = "Licht aus"
	case p.look.mainKeys == "":
		light = fmt.Sprintf("ruhige Fläche %s, Helligkeit %d", p.look.base, p.look.brightness)
	}
	keys := fmt.Sprintf("alle %.1f mm, Rapid Trigger aus", float64(p.travel)/1000)
	if p.fastKeys != "" {
		keys = fmt.Sprintf("%s %.1f mm, RT %.2f; Rest %.1f mm", p.fastKeys, float64(p.fastTravel)/1000, float64(p.rapid)/1000, float64(p.travel)/1000)
	}
	socd := "bleibt, wie es ist"
	if p.noSOCD {
		socd = "A + D aus, in CS2 verboten"
	}
	win := "Win-Taste frei"
	if p.winLock {
		win = "Win-Taste gesperrt"
	}
	return [6]string{light, keys,
		fmt.Sprintf("%d Hz, Lift-off %.1f mm, Entprellen %d ms, Schlaf %d min", p.rate, p.liftOff, p.debounce, p.sleep/60),
		fmt.Sprintf("aktive Stufe auf %d", p.dpi), win, socd}
}

// Theme ist ein Farbverlauf von links nach rechts, leicht schraeg.
type Theme struct {
	Name  string
	stops []keyboard.RGB
}

var Themes = []Theme{
	{"Feuer", []keyboard.RGB{{255, 0, 0}, {255, 90, 0}, {255, 200, 0}}},
	{"Ozean", []keyboard.RGB{{0, 30, 160}, {0, 130, 255}, {0, 255, 210}}},
	{"Wald", []keyboard.RGB{{10, 90, 20}, {60, 200, 40}, {200, 230, 60}}},
	{"Sonnenuntergang", []keyboard.RGB{{90, 20, 160}, {255, 40, 110}, {255, 150, 30}}},
	{"Vaporwave", []keyboard.RGB{{255, 60, 200}, {140, 80, 255}, {0, 230, 255}}},
	{"Nordlicht", []keyboard.RGB{{0, 255, 140}, {0, 160, 220}, {130, 50, 230}}},
	{"Kirschblüte", []keyboard.RGB{{255, 110, 160}, {255, 190, 210}, {255, 90, 140}}},
	{"Lavendel", []keyboard.RGB{{110, 80, 255}, {190, 130, 255}, {240, 180, 255}}},
	{"Eis", []keyboard.RGB{{255, 255, 255}, {130, 210, 255}, {40, 120, 255}}},
	{"Matrix", []keyboard.RGB{{0, 60, 10}, {0, 255, 60}, {0, 60, 10}}},
	{"Regenbogen", []keyboard.RGB{{255, 0, 0}, {255, 200, 0}, {0, 255, 0}, {0, 220, 255}, {40, 40, 255}, {255, 0, 200}}},
}

// Pos liefert die Lage der Taste, beide Achsen 0 bis 1.
func Pos(k keyboard.Key) (x, y float64) {
	at := 0
	for _, o := range keyboard.Layout[k.Row] {
		if o.Col == k.Col {
			break
		}
		at += o.Width
	}
	return (float64(at) + float64(k.Width)/2) / 64, float64(k.Row) / 4
}

func (t Theme) Apply(s keyboard.State) keyboard.State {
	for _, row := range keyboard.Layout {
		for _, k := range row {
			x, y := Pos(k)
			paint(&s.Colors, k, t.at(x*0.88+y*0.12))
		}
	}
	s.Light = s.Light.WithEffect(keyboard.EffectCustom)
	if s.Light.Brightness() == 0 {
		s.Light = s.Light.WithBrightness(100)
	}
	return s
}

func (t Theme) at(p float64) keyboard.RGB {
	p = min(max(p, 0), 1) * float64(len(t.stops)-1)
	i := min(int(p), len(t.stops)-2)
	f := p - float64(i)
	var c keyboard.RGB
	for ch := range c {
		c[ch] = byte(float64(t.stops[i][ch])*(1-f) + float64(t.stops[i+1][ch])*f + 0.5)
	}
	return c
}

func ThemeByName(s string) (Theme, bool) {
	for _, t := range Themes {
		if strings.EqualFold(t.Name, s) {
			return t, true
		}
	}
	return Theme{}, false
}
