package mchose

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"sync"

	"gear/internal/hidraw"
)

// State ist der Stand aller angesteckten Geraete. Vergleichbar mit ==.
type State struct {
	HasBoard bool
	Board    Board
	N        int
	Mice     [4]Mouse
}

func (s State) Empty() bool { return !s.HasBoard && s.N == 0 }

// one: Lesen und Schreiben teilen sich die Antworten der Geraete.
var one sync.Mutex

// Paths nennt die angesteckten Geraete, um Aenderungen zu bemerken.
func Paths() string {
	all := hidraw.All(aceVendor, aceProduct, aceMarker)
	for _, id := range mouseIDs {
		all = append(all, hidraw.All(id.vendor, id.product, mouseMarker)...)
	}
	return strings.Join(all, " ")
}

func wrap(who string, err error) error {
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("%s: kein Zugriff, udev-Regel fehlt oder Gerät neu anstecken", who)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", who, err)
	}
	return nil
}

// Read liest, was da ist. err nennt nur Geraete, die angesteckt sind und
// nicht antworten.
func Read() (State, error) {
	one.Lock()
	defer one.Unlock()
	var s State
	var errs []error
	if BoardPresent() {
		p, err := openBoard()
		if err == nil {
			s.Board, err = p.read()
			_ = p.port.Close()
		}
		s.HasBoard = err == nil
		errs = append(errs, wrap("Ace 68 GT", err))
	}
	for _, id := range mouseIDs {
		for _, path := range hidraw.All(id.vendor, id.product, mouseMarker) {
			if s.N == len(s.Mice) {
				break
			}
			p, err := openMouse(path, id.wired)
			if err == nil {
				var m Mouse
				m, err = p.read(id.wired)
				_ = p.port.Close()
				if err == nil {
					m.Path = path
					s.Mice[s.N] = m
					s.N++
				}
			}
			errs = append(errs, wrap("MCHOSE-Maus", err))
		}
	}
	return s, errors.Join(errs...)
}

// BoardPresent: die Ace 68 GT ist angesteckt.
func BoardPresent() bool { return len(hidraw.All(aceVendor, aceProduct, aceMarker)) > 0 }

// ChangeBoard liest nur die Tastatur, rechnet mit fn und schreibt das Ergebnis.
func ChangeBoard(fn func(Board) (Board, error)) error {
	one.Lock()
	defer one.Unlock()
	p, err := openBoard()
	if err != nil {
		return wrap("Ace 68 GT", err)
	}
	defer p.port.Close()
	base, err := p.read()
	if err == nil {
		var want Board
		if want, err = fn(base); err == nil && want != base {
			err = p.write(want, base)
		}
	}
	return wrap("Ace 68 GT", err)
}

// Apply schreibt den Unterschied zwischen want und base.
func Apply(want, base State) error {
	one.Lock()
	defer one.Unlock()
	var errs []error
	if want.HasBoard && want.Board != base.Board {
		p, err := openBoard()
		if err == nil {
			err = p.write(want.Board, base.Board)
			_ = p.port.Close()
		}
		errs = append(errs, wrap("Ace 68 GT", err))
	}
	for i := range want.N {
		if want.Mice[i].Set == base.Mice[i].Set {
			continue
		}
		p, err := openMouse(want.Mice[i].Path, want.Mice[i].Wired)
		if err == nil {
			err = p.write(want.Mice[i].Set, base.Mice[i].Set)
			_ = p.port.Close()
		}
		errs = append(errs, wrap(want.Mice[i].Name, err))
	}
	return errors.Join(errs...)
}
