package mchose

import (
	"bytes"
	"errors"

	"gear/internal/keyboard"
)

// Die Ace in der Form der RS6 Plus, damit Licht, Auslösung, Belegung und Extras
// fuer beide dieselben sind. Effekte haben hier ihre Nummer plus aceEffect.

const aceEffect = 100

// Limits in Tausendsteln wie bei der RS6 Plus.
var Limits = keyboard.Limits{TravelMin: MinPoint * 10, TravelMax: MaxPoint * 10, TravelStep: 10,
	RapidMin: MinRapid * 10, RapidMax: MaxRapid * 10, RapidStep: 10}

// StateEffects sind die Effekte mit den Nummern aus State.
var StateEffects = func() []keyboard.Effect {
	var out []keyboard.Effect
	for _, e := range Effects {
		out = append(out, keyboard.Effect{ID: stateEffect(e.ID), Name: e.Name, Color: e.Color, Speed: e.ID != EffectCustom && e.ID != 2 && e.ID != 3})
	}
	return out
}()

func stateEffect(id byte) byte {
	if id == EffectCustom {
		return keyboard.EffectCustom
	}
	return id + aceEffect
}

const (
	typeMedia = 48
	typeFn    = 240
)

var (
	fnKey = [3]byte{typeFn, 255, 1}
	off   = [3]byte{typeKey, 0, 0}
	// durchreichen heisst hier: mit Fn dasselbe wie ohne
	through, _  = keyboard.ParseAction("durchreichen")
	none, _     = keyboard.ParseAction("none")
	fnAction, _ = keyboard.ParseAction("fn")
)

// media: Name in gear und Nummer der Medientaste.
var media = func() map[keyboard.Action]uint16 {
	out := map[keyboard.Action]uint16{}
	for n, v := range map[string]uint16{"stumm": 0xe2, "lauter": 0xe9, "leiser": 0xea, "play/pause": 0xcd,
		"nächster titel": 0xb5, "voriger titel": 0xb6, "stopp": 0xb7, "rechner": 0x192, "mail": 0x18a,
		"browser start": 0x223, "browser zurück": 0x224, "browser vor": 0x225} {
		a, err := keyboard.ParseAction(n)
		if err != nil {
			panic(err)
		}
		out[a] = v
	}
	return out
}()

// CanDo: die Ace kennt diese Belegung.
func CanDo(a keyboard.Action) bool { _, ok := encode(a); return ok || a == through }

func encode(a keyboard.Action) ([3]byte, bool) {
	switch {
	case a == none:
		return off, true
	case a == fnAction:
		return fnKey, true
	case a == through:
		return off, false
	}
	if v, ok := media[a]; ok {
		return [3]byte{typeMedia, byte(v), byte(v >> 8)}, true
	}
	switch {
	case a[0] != 0:
		return off, false
	case a[1] >= 0xe0 && a[1] <= 0xe7: // Umschalttasten als Bit
		return [3]byte{typeKey, 1 << (a[1] - 0xe0), 0}, true
	}
	return [3]byte{typeKey, 0, a[1]}, true
}

func decode(r [3]byte) keyboard.Action {
	switch {
	case r == off || r == [3]byte{}:
		return none
	case r == fnKey:
		return fnAction
	case r[0] == typeKey && r[1] == 0:
		return keyboard.Action{0, r[2]}
	case r[0] == typeKey && r[2] == 0:
		for i := range 8 {
			if r[1] == 1<<i {
				return keyboard.Action{0, 0xe0 + byte(i)}
			}
		}
	case r[0] == typeMedia:
		for a, v := range media {
			if v == uint16(r[1])|uint16(r[2])<<8 {
				return a
			}
		}
	}
	return keyboard.Action{r[0], r[1]} // nur zur Anzeige
}

// plain ist die Hauptbelegung, bei SOCD die Taste dahinter.
func (b *Board) plain(slot int) [3]byte {
	a := *b.action(slot)
	if a[0] == typeSOCD && a[1] < pairCount {
		copy(a[:], b.pair(int(a[1]))[:3])
	}
	return a
}

func (b *Board) fn(slot int) *[3]byte { return (*[3]byte)(b.Map[1][3*slot:]) }

func each(fn func(k keyboard.Key, slot int)) {
	for _, row := range keyboard.Layout {
		for _, k := range row {
			if s, ok := Slot(k); ok {
				fn(k, s)
			}
		}
	}
}

func (b Board) State() keyboard.State {
	var s keyboard.State
	s.Light = s.Light.WithEffect(stateEffect(b.Effect())).WithSpeed(byte(b.Speed() * 255 / 4)).
		WithBrightness(byte(b.Brightness())).WithColor(b.Color())
	s.Extra = s.Extra.WithWinLock(b.WinLock())
	s.Extra.Rate = b.Rate()
	each(func(k keyboard.Key, slot int) {
		i := k.Slot()
		for _, l := range k.LEDs() {
			s.Colors[l] = b.KeyColor(slot)
		}
		s.Travel[i] = uint16(b.Point(slot) * 10)
		s.Rapid[i] = keyboard.Rapid{On: b.RapidOn(slot), Press: uint16(b.Rapid(slot)*10 + 0.5), Release: uint16(b.RapidUp(slot)*10 + 0.5)}
		main := b.plain(slot)
		s.Keymap[0][i] = decode(main)
		s.Keymap[1][i] = through
		if f := *b.fn(slot); !bytes.Equal(f[:], main[:]) {
			s.Keymap[1][i] = decode(f)
		}
	})
	return s
}

// WithState uebernimmt nur, was want gegenueber b.State() aendert. Werte, die
// State nicht zeigt, bleiben so, wie sie sind.
func (b Board) WithState(want keyboard.State) (Board, error) {
	was, orig := b.State(), b
	if l := want.Light; l != was.Light {
		switch e := l.Effect(); {
		case e == was.Light.Effect():
		case e == keyboard.EffectCustom:
			b = b.WithEffect(EffectCustom)
		case e > aceEffect:
			b = b.WithEffect(e - aceEffect)
		default: // Einfarbig der RS6 Plus
			b = b.WithEffect(3)
		}
		if l.Color() != was.Light.Color() {
			b = b.WithColor(l.Color())
		}
		if l.Brightness() != was.Light.Brightness() {
			b = b.WithBrightness(int(l.Brightness()))
		}
		if l.Speed() != was.Light.Speed() {
			b = b.WithSpeed((int(l.Speed())*4 + 127) / 255)
		}
	}
	if on := want.Extra.WinLock(); on != was.Extra.WinLock() {
		b = b.WithWinLock(on)
	}
	var err error
	if want.Extra.Rate != was.Extra.Rate {
		b, err = b.WithRate(want.Extra.Rate)
	}
	each(func(k keyboard.Key, slot int) {
		i, at := k.Slot(), []int{slot}
		if err != nil {
			return
		}
		for _, l := range k.LEDs() {
			if want.Colors[l] != was.Colors[l] {
				b = b.WithKeyColor(slot, want.Colors[l])
				break
			}
		}
		if want.Travel[i] != was.Travel[i] {
			if b, err = b.WithPoint(at, int(want.Travel[i]+5)/10); err != nil {
				return
			}
		}
		if r, o := want.Rapid[i], was.Rapid[i]; r != o {
			b = b.WithRapidOn(at, r.On)
			if r.Press != o.Press || r.Release != o.Release {
				if b, err = b.withRapidPaths(at, int(r.Press+5)/10, int(r.Release+5)/10); err != nil {
					return
				}
			}
		}
		same := *b.fn(slot) == b.plain(slot)
		if a := want.Keymap[0][i]; a != was.Keymap[0][i] {
			n, ok := encode(a)
			switch {
			case b.action(slot)[0] >= typeMT && b.action(slot)[0] <= typeLast:
				err = errors.New(k.Label + " gehört zu einem Tastenpaar. Ist SOCD an, schaltet s es aus")
				return
			case !ok:
				err = errors.New("das kann die Ace 68 GT nicht")
				return
			}
			*b.action(slot) = n
			if same { // mit Fn weiter dasselbe
				*b.fn(slot) = n
			}
		}
		if a := want.Keymap[1][i]; a != was.Keymap[1][i] {
			n, ok := encode(a)
			if a == through {
				n, ok = b.plain(slot), true
			}
			if !ok {
				err = errors.New("das kann die Ace 68 GT nicht")
				return
			}
			*b.fn(slot) = n
		}
	})
	if err != nil {
		return orig, err
	}
	return b, nil
}
