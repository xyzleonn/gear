package keyboard

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"time"
)

const (
	subPair   = 0x20
	pairGet   = 1
	pairSet   = 3
	pairCount = 20

	pairRS = 1
)

// Plaetze der Tasten A und D.
const (
	KeyA = 2*Cols + 1
	KeyD = 2*Cols + 3
)

// SOCD legt fest, was gilt, wenn beide Tasten zugleich gedrueckt sind.
type SOCD byte

const (
	SOCDOff     SOCD = 0
	SOCDLast    SOCD = 2
	SOCDFirst   SOCD = 3
	SOCDSecond  SOCD = 4
	SOCDNeutral SOCD = 5
)

// Pair verbindet zwei Tasten (SOCD, Rappy Snappy). Solange es besteht, sperrt
// die Tastatur Ausloesepunkt und Rapid Trigger beider Tasten. Die Rohbytes
// bleiben erhalten: Modus, Kennung, Punkt (2), global, RT, Zeile und Spalte
// beider Tasten (4), Ebene, Verzoegerungen (4), Zufall, Schalter.
type Pair [17]byte

func NewPair(mode SOCD, a, b int, point uint16, rapid bool) Pair {
	p := Pair{0: byte(mode), 6: byte(a / Cols), 7: byte(a % Cols), 8: byte(b / Cols), 9: byte(b % Cols)}
	binary.BigEndian.PutUint16(p[2:], point)
	if rapid {
		p[5] = 1
	}
	return p
}

func (p Pair) Used() bool { return p[0] != 0 }
func (p Pair) A() int     { return int(p[6])*Cols + int(p[7]) }
func (p Pair) B() int     { return int(p[8])*Cols + int(p[9]) }

func (p Pair) Name() string {
	switch {
	case p[0] == pairRS:
		return "Rappy Snappy"
	case SOCD(p[0]) >= SOCDLast && SOCD(p[0]) <= SOCDNeutral:
		return "SOCD"
	}
	return "Tastenpaar"
}

// Pairs sind alle Plaetze; freie sind leer.
type Pairs [pairCount]Pair

// Find liefert das Paar, zu dem die Taste gehoert.
func (p Pairs) Find(slot int) (Pair, bool) {
	for _, x := range p {
		if x.Used() && (x.A() == slot || x.B() == slot) {
			return x, true
		}
	}
	return Pair{}, false
}

func (p Pairs) index(a, b int) int {
	return slices.IndexFunc(p[:], func(x Pair) bool {
		return x.Used() && x.Name() == "SOCD" && (x.A() == a && x.B() == b || x.A() == b && x.B() == a)
	})
}

// swap tauscht den Vorrang, wenn das Paar andersherum gespeichert ist.
func swap(m SOCD) SOCD {
	switch m {
	case SOCDFirst:
		return SOCDSecond
	case SOCDSecond:
		return SOCDFirst
	}
	return m
}

// SOCD liefert den Modus fuer das Paar a, b.
func (s State) SOCD(a, b int) SOCD {
	i := s.Pairs.index(a, b)
	if i < 0 {
		return SOCDOff
	}
	m := SOCD(s.Pairs[i][0])
	if s.Pairs[i].A() == b {
		m = swap(m)
	}
	return m
}

// WithSOCD setzt den Modus. Andere Paare bleiben unberuehrt.
func (s State) WithSOCD(a, b int, m SOCD) (State, error) {
	i := s.Pairs.index(a, b)
	switch {
	case m == SOCDOff:
		if i >= 0 {
			s.Pairs[i] = Pair{}
		}
		return s, nil
	case m < SOCDLast || m > SOCDNeutral:
		return s, fmt.Errorf("SOCD-Modus %d gibt es nicht", m)
	case i >= 0:
		if s.Pairs[i].A() == b {
			m = swap(m)
		}
		s.Pairs[i][0] = byte(m)
		return s, nil
	}
	for _, k := range []int{a, b} {
		if p, ok := s.Pairs.Find(k); ok {
			return s, fmt.Errorf("eine der Tasten gehört schon zu einem anderen Paar (%s)", p.Name())
		}
	}
	i = slices.Index(s.Pairs[:], Pair{})
	if i < 0 {
		return s, errors.New("alle Plätze für Tastenpaare sind belegt")
	}
	p := NewPair(m, a, b, s.Travel[a], s.Rapid[a].On)
	p[1] = byte(i)
	s.Pairs[i] = p
	return s, nil
}

func (k *Keyboard) Pairs() (Pairs, error) {
	var out Pairs
	for i := range out {
		r, err := k.send([packetSize]byte{cmdGetValue, subCustom, subPair, 0, 0, pairGet, byte(i), 0, byte(i)})
		if err != nil {
			return out, err
		}
		p := Pair(r[7:24])
		if p.Used() && p[6] < Rows && p[7] < Cols && p[8] < Rows && p[9] < Cols {
			out[i] = p
		}
	}
	return out, nil
}

// SetPairs schreibt nur geaenderte Plaetze und liest zurueck.
func (k *Keyboard) SetPairs(s Pairs) error {
	old, err := k.Pairs()
	if err != nil || old == s {
		return err
	}
	for i, p := range s {
		if p == old[i] {
			continue
		}
		if !p.Used() { // so meldet die Tastatur selbst einen freien Platz
			p = Pair{0, 0, 0x05, 0xdc, 1, 0, 0xff, 0xff, 0xff, 0xff}
		}
		out := [packetSize]byte{cmdSetValue, subCustom, subPair, 0, 0, pairSet, byte(i)}
		copy(out[7:], p[:])
		out[8] = byte(i)
		if _, err := k.send(out); err != nil {
			return err
		}
	}
	k.pause(200 * time.Millisecond)
	got, err := k.Pairs()
	if err != nil {
		return err
	}
	return same("Tastenpaare", got == s)
}
