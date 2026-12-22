package preset

import (
	"strings"
	"testing"

	"gear/internal/keyboard"
	"gear/internal/mchose"
	"gear/internal/mouse"
)

var lim = keyboard.Limits{TravelMax: 3300, TravelMin: 50, RapidMax: 3300, RapidMin: 5}

func ms(t *testing.T) mouse.Settings {
	var s mouse.Settings
	s.System[2] = 4
	s, err := s.WithActive(3)
	if err != nil {
		t.Fatal(err)
	}
	s, _ = s.WithDPI(3, 1250)
	return s
}

func TestPresetsAreValidAndRespectParts(t *testing.T) {
	labels := map[string]bool{}
	for _, row := range keyboard.Layout {
		for _, k := range row {
			labels[k.Label] = true
		}
	}
	base := keyboard.State{Extra: keyboard.Extra{Rate: 8000}}
	base.Keymap[1][3] = keyboard.Action{1, 2}
	seen := map[string]bool{}
	for _, p := range All {
		if seen[p.ID] {
			t.Error("doppelt:", p.ID)
		}
		seen[p.ID] = true
		for l := range strings.FieldsSeq(p.look.mainKeys + " " + p.look.secondKeys + " " + p.fastKeys) {
			if !labels[l] {
				t.Errorf("%s: Taste %q gibt es nicht", p.ID, l)
			}
		}
		if (p.fastKeys == "") != (p.fastTravel == 0) || (p.fastKeys == "") != (p.rapid == 0) {
			t.Errorf("%s: schnelle Tasten unvollständig", p.ID)
		}
		if got := p.Keyboard(base, lim, 0); got != base {
			t.Errorf("%s: ändert ohne Teile etwas", p.ID)
		}
		got := p.Keyboard(base, lim, Default)
		if got.Keymap != base.Keymap || got.Extra != base.Extra {
			t.Errorf("%s: Belegung, Rate oder Win-Sperre verändert", p.ID)
		}
		s := ms(t)
		n, err := p.Mouse(s, Default)
		if err != nil {
			t.Errorf("%s: %v", p.ID, err)
		}
		if n.DPI != s.DPI || n.Rate() != p.rate {
			t.Errorf("%s: DPI ohne Wunsch geändert oder Rate falsch", p.ID)
		}
		n, err = p.Mouse(s, DPI)
		if x, _ := n.StageDPI(3); err != nil || x != p.dpi || n.Adv != s.Adv {
			t.Errorf("%s: DPI %d %v", p.ID, x, err)
		}
	}
}

func TestPresetLeavesPairedKeysAlone(t *testing.T) {
	var base keyboard.State
	base.Pairs[0] = keyboard.NewPair(keyboard.SOCDLast, 31, 33, 1510, true)
	base.Travel[31], base.Rapid[31].On = 1510, true
	got := All[0].Keyboard(base, lim, Default&^SOCDOff)
	if got.Travel[31] != 1510 || !got.Rapid[31].On || got.Travel[17] != 600 || got.Colors[31] == (keyboard.RGB{}) {
		t.Fatal(got.Travel[31], got.Travel[17])
	}
}

func TestFPSPresetTurnsSOCDOff(t *testing.T) {
	var base keyboard.State
	base.Pairs[0] = keyboard.NewPair(keyboard.SOCDLast, 31, 33, 1510, true)
	got := All[0].Keyboard(base, lim, Default)
	if got.SOCD(31, 33) != keyboard.SOCDOff || got.Travel[31] != 600 {
		t.Fatal(got.SOCD(31, 33), got.Travel[31])
	}
	moba, _ := ByID("moba")
	if moba.Keyboard(base, lim, Default).SOCD(31, 33) != keyboard.SOCDLast {
		t.Fatal("anderes Preset schaltet SOCD um")
	}
}

func TestThemesPaintEveryKey(t *testing.T) {
	for _, th := range Themes {
		s := th.Apply(keyboard.State{})
		for _, row := range keyboard.Layout {
			for _, k := range row {
				if s.Colors[k.Slot()] == (keyboard.RGB{}) {
					t.Errorf("%s: %s bleibt schwarz", th.Name, k.Label)
				}
			}
		}
		if s.Light.Effect() != keyboard.EffectCustom || s.Light.Brightness() == 0 {
			t.Error(th.Name, "nicht sichtbar")
		}
	}
}

func TestAce(t *testing.T) {
	var base mchose.Board
	base, _ = base.WithPoint(mchose.Keys, 200)
	base, _ = base.WithRapid(mchose.Keys, 40)
	base = base.WithRapidOn(mchose.Keys, true)
	for _, p := range All {
		if got, err := p.Ace(base, 0); err != nil || got != base {
			t.Errorf("%s: ändert ohne Teile etwas (%v)", p.ID, err)
		}
		if _, err := p.Ace(base, Default); err != nil {
			t.Errorf("%s: %v", p.ID, err)
		}
	}
	fps, _ := All[0].Ace(base, Default)
	for _, s := range mchose.WASD {
		if fps.Point(s) != 60 || !fps.RapidOn(s) || fps.Rapid(s) != 15 {
			t.Errorf("Platz %d: %d %t %v", s, fps.Point(s), fps.RapidOn(s), fps.Rapid(s))
		}
	}
	if fps.Point(0) != 120 || fps.RapidOn(0) || fps.Effect() != mchose.EffectCustom || fps.KeyColor(34) != red || fps.KeyColor(77) != dimmed(red) || fps.KeyColor(38) != gold || fps.Brightness() != 100 {
		t.Error("FPS", fps.Point(0), fps.RapidOn(0), fps.EffectName(), fps.KeyColor(34), fps.Brightness())
	}
	if keys, _ := All[0].Ace(base, Keys); keys.Set != base.Set {
		t.Error("nur Tasten gewählt, Licht geändert")
	}
	// SOCD und Win-Sperre
	copy(base.Map[0][3*14:], []byte{16, 0, 4})
	copy(base.Map[0][3*34:], []byte{16, 0, 7})
	on, err := base.WithSOCD(true)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := All[0].Ace(on, Default); err != nil || n.SOCD() || n.WinLock() {
		t.Error("FPS lässt SOCD an", err)
	}
	if n, _ := All[0].Ace(on, Default&^SOCDOff|WinLock); !n.SOCD() || !n.WinLock() {
		t.Error("+socd +win")
	}
	if n, _ := All[1].Ace(on, Default); !n.SOCD() {
		t.Error("anderes Preset schaltet SOCD um")
	}
	night, _ := ByID("night")
	if n, _ := night.Ace(fps, Default); n.Brightness() != 0 {
		t.Error("Nacht leuchtet")
	}
}
