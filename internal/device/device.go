// Package device oeffnet die Geraete kurz fuer einzelne Vorgaenge. So
// uebersteht das Programm Aus- und Einstecken.
package device

import (
	"errors"
	"fmt"
	"io/fs"

	"atk/internal/keyboard"
	"atk/internal/mouse"
	"atk/internal/profile"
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

func wrap(who string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("%s: kein Zugriff, udev-Regel fehlt (udev/70-atk.rules)", who)
	}
	return fmt.Errorf("%s: %w", who, err)
}

// Capture liest beide Geraete. Fehlt eins, enthaelt das Profil nur das
// andere und err nennt den Grund.
func Capture() (profile.Profile, error) {
	var p profile.Profile
	e1 := Keyboard(func(k *keyboard.Keyboard) (err error) { p.Keyboard, err = profile.FromKeyboard(k); return })
	e2 := Mouse(func(m *mouse.Mouse) (err error) { p.Mouse, err = profile.FromMouse(m); return })
	return p, errors.Join(e1, e2)
}

func Apply(p profile.Profile) error {
	var e1, e2 error
	if p.Keyboard != nil {
		e1 = Keyboard(p.Keyboard.Apply)
	}
	if p.Mouse != nil {
		e2 = Mouse(func(m *mouse.Mouse) error {
			s, err := p.Mouse.Settings()
			if err != nil {
				return err
			}
			return m.SetSettings(s)
		})
	}
	return errors.Join(e1, e2)
}
