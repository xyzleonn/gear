// Package device oeffnet die Geraete kurz fuer einzelne Vorgaenge. So
// uebersteht das Programm Aus- und Einstecken.
package device

import (
	"errors"
	"fmt"
	"io/fs"
	"time"

	"gear/internal/aura"
	"gear/internal/keyboard"
	"gear/internal/mouse"
	"gear/internal/preset"
	"gear/internal/profile"
)

func Keyboard(fn func(*keyboard.Keyboard) error) error {
	k, err := keyboard.Open()
	if err != nil {
		return wrap("Tastatur", err)
	}
	defer k.Close()
	return wrap("Tastatur", fn(k))
}

func Mouse(fn func(*mouse.Mouse) error) error {
	m, err := mouse.Open()
	if err != nil {
		return wrap("Maus", err)
	}
	defer m.Close()
	return wrap("Maus", fn(m))
}

func board(fn func(*aura.Board) error) error {
	b, err := aura.Open()
	if err != nil {
		return wrap("Mainboard-Licht", err)
	}
	defer b.Close()
	return wrap("Mainboard-Licht", fn(b))
}

// ApplyBoard stellt das Licht am Mainboard ein und merkt es sich.
func ApplyBoard(l aura.Light) error {
	if err := board(func(b *aura.Board) error { return b.Set(l) }); err != nil {
		return err
	}
	return profile.WriteBoard(l)
}

// SaveBoard legt l zusaetzlich dauerhaft im Controller ab.
func SaveBoard(l aura.Light) error {
	if err := ApplyBoard(l); err != nil {
		return err
	}
	return board(func(b *aura.Board) error { return b.Commit() })
}

func wrap(who string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("%s: kein Zugriff, udev-Regel fehlt (udev/70-atk.rules)", who)
	}
	return fmt.Errorf("%s: %w", who, err)
}

// ApplyKeyboard schreibt, was sich gegenueber base geaendert hat. Startet die
// Tastatur dabei neu, wartet es und prueft die neue Abtastrate. now ist der
// Stand, der danach gilt.
func ApplyKeyboard(s, base keyboard.State) (now keyboard.State, err error) {
	restarted := false
	err = Keyboard(func(k *keyboard.Keyboard) (err error) { now, restarted, err = k.Apply(s, base); return })
	if err != nil || !restarted {
		return now, err
	}
	for end := time.Now().Add(8 * time.Second); ; {
		time.Sleep(700 * time.Millisecond)
		var got keyboard.Extra
		err := Keyboard(func(k *keyboard.Keyboard) (err error) { got, err = k.Extra(); return })
		if err == nil && got == s.Extra {
			return now, nil
		}
		if time.Now().After(end) {
			if err == nil {
				err = errors.New("Tastatur: neue Abtastrate wurde nicht übernommen")
			}
			return now, err
		}
	}
}

// ReadKeyboard liest den Stand, von dem aus geaendert wird.
func ReadKeyboard() (keyboard.State, error) {
	var s keyboard.State
	err := Keyboard(func(k *keyboard.Keyboard) (err error) { s, err = k.State(); return })
	return s, err
}

func ReadMouse() (mouse.Settings, error) {
	var s mouse.Settings
	err := Mouse(func(m *mouse.Mouse) (err error) { s, err = m.Settings(); return })
	return s, err
}

func ApplyMouse(s mouse.Settings) error {
	return Mouse(func(m *mouse.Mouse) error { return m.SetSettings(s) })
}

// ApplyPreset stellt Tastatur und Maus unabhaengig voneinander um.
func ApplyPreset(p preset.Preset, parts preset.Part) (kb, ms error) {
	kb = Keyboard(func(k *keyboard.Keyboard) error {
		lim, err := k.Limits()
		if err != nil {
			return err
		}
		base, err := k.State()
		if err != nil {
			return err
		}
		_, _, err = k.Apply(p.Keyboard(base, lim, parts), base)
		return err
	})
	s, ms := ReadMouse()
	if ms == nil {
		if s, ms = p.Mouse(s, parts); ms == nil {
			ms = ApplyMouse(s)
		}
	}
	return kb, ms
}

// Capture liest beide Geraete. Fehlt eins, enthaelt das Profil nur das
// andere und err nennt den Grund.
func Capture() (profile.Profile, error) {
	var p profile.Profile
	k, e1 := ReadKeyboard()
	if e1 == nil {
		p.Keyboard = profile.FromKeyboard(k)
	}
	m, e2 := ReadMouse()
	if e2 == nil {
		p.Mouse = profile.FromMouse(m)
	}
	return p, errors.Join(e1, e2)
}

// Apply spielt ein Profil ein; was darin fehlt, bleibt am Geraet unveraendert.
func Apply(p profile.Profile) error {
	var e1, e2 error
	if p.Keyboard != nil {
		var base, want keyboard.State
		if base, e1 = ReadKeyboard(); e1 == nil {
			if want, e1 = p.Keyboard.Over(base); e1 == nil {
				_, e1 = ApplyKeyboard(want, base)
			}
		}
	}
	if p.Mouse != nil {
		var s mouse.Settings
		if s, e2 = ReadMouse(); e2 == nil {
			if s, e2 = p.Mouse.Over(s); e2 == nil {
				e2 = ApplyMouse(s)
			}
		}
	}
	return errors.Join(e1, e2)
}
