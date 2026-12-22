package keyboard

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
)

const (
	subFeature    = 0x11
	subDeadZone   = 0x0b
	subReportRate = 0x46
	subRestart    = 0x4e
	subPair       = 0x20
	pairGet       = 1
	pairCount     = 20

	// MaxDeadZone ist eine eigene, vorsichtige Grenze (Tausendstel mm).
	MaxDeadZone = 500
)

// Rates: Index ist zugleich der umgekehrte Geraetecode.
var Rates = []int{1000, 2000, 4000, 8000}

// Extra sind die Einstellungen, die fuer die ganze Tastatur gelten.
type Extra struct {
	// Feature sind die Rohbytes: Lichtbereich, WASD-Tausch, Mac, Win-Sperre, NKRO.
	Feature             [5]byte `json:"schalter"`
	DeadTop, DeadBottom uint16
	Rate                int
}

func (e Extra) WinLock() bool { return e.Feature[3] != 0 }
func (e Extra) WithWinLock(on bool) Extra {
	e.Feature[3] = 0
	if on {
		e.Feature[3] = 1
	}
	return e
}

func (k *Keyboard) Extra() (Extra, error) {
	var e Extra
	f, e1 := k.send([packetSize]byte{cmdGetValue, subCustom, subFeature})
	d, e2 := k.send([packetSize]byte{cmdGetValue, subCustom, subDeadZone})
	r, e3 := k.send([packetSize]byte{cmdGetValue, subCustom, subReportRate})
	if err := errors.Join(e1, e2, e3); err != nil {
		return e, err
	}
	copy(e.Feature[:], f[3:8])
	e.DeadTop, e.DeadBottom = binary.BigEndian.Uint16(d[3:]), binary.BigEndian.Uint16(d[5:])
	if int(r[3]) >= len(Rates) {
		return e, fmt.Errorf("unbekannte Abtastrate (Code %d)", r[3])
	}
	e.Rate = Rates[len(Rates)-1-int(r[3])]
	return e, nil
}

// SetExtra schreibt nur Geaendertes. restarted meldet, dass die Tastatur
// wegen einer neuen Abtastrate kurz neu startet; dann muss der Aufrufer
// neu verbinden und selbst zuruecklesen.
func (k *Keyboard) SetExtra(e Extra) (restarted bool, err error) {
	old, err := k.Extra()
	if err != nil || old == e {
		return false, err
	}
	if max(e.DeadTop, e.DeadBottom) > MaxDeadZone && (e.DeadTop != old.DeadTop || e.DeadBottom != old.DeadBottom) {
		return false, fmt.Errorf("Totzone höchstens %.2f mm", mm(MaxDeadZone))
	}
	i := slices.Index(Rates, e.Rate)
	if i < 0 {
		return false, fmt.Errorf("Abtastrate %d Hz gibt es nicht (%v)", e.Rate, Rates)
	}
	if e.Feature != old.Feature {
		p := [packetSize]byte{cmdSetValue, subCustom, subFeature}
		copy(p[3:], e.Feature[:])
		if _, err := k.send(p); err != nil {
			return false, err
		}
	}
	if e.DeadTop != old.DeadTop || e.DeadBottom != old.DeadBottom {
		p := [packetSize]byte{cmdSetValue, subCustom, subDeadZone}
		binary.BigEndian.PutUint16(p[3:], e.DeadTop)
		binary.BigEndian.PutUint16(p[5:], e.DeadBottom)
		if _, err := k.send(p); err != nil {
			return false, err
		}
	}
	want := e
	want.Rate = old.Rate
	got, err := k.Extra()
	if err != nil {
		return false, err
	}
	if err := same("Extras", got == want); err != nil || e.Rate == old.Rate {
		return false, err
	}
	// Wie ATK HUB: erst Neustart nach Ratenwechsel erlauben, dann die Rate.
	if _, err := k.send([packetSize]byte{cmdSetValue, subCustom, subRestart, 1}); err != nil {
		return false, err
	}
	// Die Antwort kann im Neustart untergehen, geprueft wird danach.
	_, _ = k.send([packetSize]byte{cmdSetValue, subCustom, subReportRate, byte(len(Rates) - 1 - i)})
	return true, nil
}

// Pair verbindet zwei Tasten (SOCD, Rappy Snappy). Solange es besteht, sperrt
// die Tastatur Ausloesepunkt und Rapid Trigger beider Tasten.
type Pair struct {
	Mode byte // 0: nicht belegt
	A, B int8 // Plaetze
}

func (p Pair) Name() string {
	switch {
	case p.Mode == 1:
		return "Rappy Snappy"
	case p.Mode >= 2 && p.Mode <= 5:
		return "SOCD"
	}
	return "Tastenpaar"
}

type Pairs [pairCount]Pair

// Find liefert das Paar, zu dem die Taste gehoert.
func (p Pairs) Find(slot int) (Pair, bool) {
	for _, x := range p {
		if x.Mode != 0 && (int(x.A) == slot || int(x.B) == slot) {
			return x, true
		}
	}
	return Pair{}, false
}

func (k *Keyboard) Pairs() (Pairs, error) {
	var out Pairs
	for i := range out {
		r, err := k.send([packetSize]byte{cmdGetValue, subCustom, subPair, 0, 0, pairGet, byte(i), 0, byte(i)})
		if err != nil {
			return out, err
		}
		if r[7] == 0 || r[13] >= Rows || r[14] >= Cols || r[15] >= Rows || r[16] >= Cols {
			continue
		}
		out[i] = Pair{r[7], int8(r[13]*Cols + r[14]), int8(r[15]*Cols + r[16])}
	}
	return out, nil
}

// State ist alles, was das Tool an der Tastatur aendern kann. Pairs wird nur
// gelesen.
type State struct {
	Pairs  Pairs
	Light  Light
	Colors Colors
	Travel Travel
	Rapid  Rapids
	Keymap Keymap
	Extra  Extra
}

func (k *Keyboard) State() (State, error) {
	var s State
	var e [7]error
	s.Light, e[0] = k.Light()
	s.Colors, e[1] = k.Colors()
	s.Travel, e[2] = k.Travel()
	s.Rapid, e[3] = k.Rapid()
	s.Keymap, e[4] = k.Keymap()
	s.Extra, e[5] = k.Extra()
	s.Pairs, e[6] = k.Pairs()
	return s, errors.Join(e[:]...)
}

// KeepLocked uebernimmt, was die Tastatur nicht aendern laesst, aus base.
func (s State) KeepLocked(base State) State {
	s.Pairs = base.Pairs
	for i := range Slots {
		if _, ok := base.Pairs.Find(i); ok {
			s.Travel[i], s.Rapid[i] = base.Travel[i], base.Rapid[i]
		}
	}
	return s
}

// Apply schreibt die Teile, die sich von base unterscheiden.
func (k *Keyboard) Apply(s, base State) (restarted bool, err error) {
	s = s.KeepLocked(base)
	var e []error
	if s.Colors != base.Colors {
		e = append(e, k.SetColors(s.Colors))
	}
	if !s.Light.Equal(base.Light) {
		e = append(e, k.SetLight(s.Light))
	}
	if s.Travel != base.Travel {
		e = append(e, k.SetTravel(s.Travel))
	}
	if s.Rapid != base.Rapid {
		e = append(e, k.SetRapid(s.Rapid))
	}
	if s.Keymap != base.Keymap {
		e = append(e, k.SetKeymap(s.Keymap))
	}
	if s.Extra != base.Extra {
		var err error
		restarted, err = k.SetExtra(s.Extra)
		e = append(e, err)
	}
	return restarted, errors.Join(e...)
}
