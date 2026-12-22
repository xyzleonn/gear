// Package profile sichert und laedt alle Werte, die das Tool aendern kann.
package profile

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"atk/internal/keyboard"
	"atk/internal/mouse"
)

type Keyboard struct {
	Light  string          `json:"licht"`
	Colors keyboard.Colors `json:"tastenfarben"`
	Travel keyboard.Travel `json:"ausloesepunkte_um"`
	Rapid  keyboard.Rapids `json:"rapid_trigger"`
	Keymap keyboard.Keymap `json:"belegung"`
}

type Mouse struct {
	System string `json:"system"`
	LOD    string `json:"liftoff"`
	DPI    string `json:"dpi"`
}

// Profile: ein fehlender Teil bleibt beim Laden unveraendert.
type Profile struct {
	Version  int       `json:"version"`
	Keyboard *Keyboard `json:"tastatur,omitempty"`
	Mouse    *Mouse    `json:"maus,omitempty"`
}

func FromKeyboard(k *keyboard.Keyboard) (*Keyboard, error) {
	l, e1 := k.Light()
	c, e2 := k.Colors()
	t, e3 := k.Travel()
	r, e4 := k.Rapid()
	m, e5 := k.Keymap()
	if err := errors.Join(e1, e2, e3, e4, e5); err != nil {
		return nil, err
	}
	return &Keyboard{hex.EncodeToString(l.Bytes()), c, t, r, m}, nil
}

func (p *Keyboard) Apply(k *keyboard.Keyboard) error {
	b, err := hex.DecodeString(p.Light)
	if err != nil {
		return err
	}
	l, err := keyboard.LightFromBytes(b)
	if err != nil {
		return err
	}
	return errors.Join(k.SetColors(p.Colors), k.SetLight(l), k.SetTravel(p.Travel), k.SetRapid(p.Rapid), k.SetKeymap(p.Keymap))
}

func FromMouse(m *mouse.Mouse) (*Mouse, error) {
	s, err := m.Settings()
	if err != nil {
		return nil, err
	}
	h := hex.EncodeToString
	return &Mouse{h(s.System[:]), h(s.LOD[:]), h(s.DPI[:])}, nil
}

func (p *Mouse) Settings() (mouse.Settings, error) {
	var s mouse.Settings
	for _, f := range []struct {
		dst []byte
		src string
	}{{s.System[:], p.System}, {s.LOD[:], p.LOD}, {s.DPI[:], p.DPI}} {
		b, err := hex.DecodeString(f.src)
		if err != nil || len(b) != len(f.dst) {
			return s, errors.New("Mausteil des Profils ist beschädigt")
		}
		copy(f.dst, b)
	}
	return s, nil
}

func Dir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	return filepath.Join(base, "atk", "profile")
}

var nameOK = regexp.MustCompile(`^[\p{L}\p{N}_-]{1,40}$`)

func Path(name string) (string, error) {
	if !nameOK.MatchString(name) {
		return "", fmt.Errorf("Profilname %q: nur Buchstaben, Ziffern, - und _", name)
	}
	return filepath.Join(Dir(), name+".json"), nil
}

func List() []string {
	files, _ := filepath.Glob(filepath.Join(Dir(), "*.json"))
	var out []string
	for _, f := range files {
		out = append(out, strings.TrimSuffix(filepath.Base(f), ".json"))
	}
	return out
}

// Write legt die Datei an. Vorhandene Dateien werden nicht ueberschrieben.
func (p Profile) Write(path string) error {
	p.Version = 1
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s gibt es schon", path)
	}
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	return errors.Join(err, f.Close())
}

func Read(path string) (Profile, error) {
	var p Profile
	b, err := os.ReadFile(path)
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return p, fmt.Errorf("%s: %w", path, err)
	}
	if p.Version != 1 || p.Keyboard == nil && p.Mouse == nil {
		return p, fmt.Errorf("%s ist kein atk-Profil", path)
	}
	return p, nil
}
