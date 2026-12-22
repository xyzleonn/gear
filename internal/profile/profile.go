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

	"gear/internal/keyboard"
	"gear/internal/mouse"
)

type Keyboard struct {
	Light  string          `json:"licht"`
	Colors keyboard.Colors `json:"tastenfarben"`
	Travel keyboard.Travel `json:"ausloesepunkte_um"`
	Rapid  keyboard.Rapids `json:"rapid_trigger"`
	Keymap keyboard.Keymap `json:"belegung"`
	Extra  *keyboard.Extra `json:"extras,omitempty"`      // seit v2
	Pairs  *keyboard.Pairs `json:"tastenpaare,omitempty"` // seit v3
}

type Mouse struct {
	System string `json:"system"`
	LOD    string `json:"liftoff"`
	DPI    string `json:"dpi"`
	Keys   string `json:"tasten,omitempty"`    // seit v2
	Adv    string `json:"erweitert,omitempty"` // seit v2
}

// Profile: ein fehlender Teil bleibt beim Laden unveraendert.
type Profile struct {
	Version  int       `json:"version"`
	Keyboard *Keyboard `json:"tastatur,omitempty"`
	Mouse    *Mouse    `json:"maus,omitempty"`
}

func FromKeyboard(s keyboard.State) *Keyboard {
	return &Keyboard{hex.EncodeToString(s.Light.Bytes()), s.Colors, s.Travel, s.Rapid, s.Keymap, &s.Extra, &s.Pairs}
}

// Over legt das Profil ueber den Stand base.
func (p *Keyboard) Over(base keyboard.State) (keyboard.State, error) {
	b, err := hex.DecodeString(p.Light)
	if err != nil {
		return base, err
	}
	l, err := keyboard.LightFromBytes(b)
	if err != nil {
		return base, err
	}
	s := keyboard.State{Light: l, Colors: p.Colors, Travel: p.Travel, Rapid: p.Rapid, Keymap: p.Keymap, Extra: base.Extra, Pairs: base.Pairs}
	if p.Extra != nil {
		s.Extra = *p.Extra
	}
	if p.Pairs != nil {
		s.Pairs = *p.Pairs
	}
	return s.KeepLocked(base), nil
}

func FromMouse(s mouse.Settings) *Mouse {
	h := hex.EncodeToString
	return &Mouse{h(s.System[:]), h(s.LOD[:]), h(s.DPI[:]), h(s.Keys[:]), h(s.Adv[:])}
}

// Over legt das Profil ueber den Stand s.
func (p *Mouse) Over(s mouse.Settings) (mouse.Settings, error) {
	for _, f := range []struct {
		dst      []byte
		src      string
		optional bool
	}{{s.System[:], p.System, false}, {s.LOD[:], p.LOD, false}, {s.DPI[:], p.DPI, false}, {s.Keys[:], p.Keys, true}, {s.Adv[:], p.Adv, true}} {
		if f.optional && f.src == "" {
			continue
		}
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
	return filepath.Join(base, "gear", "profile")
}

var nameOK = regexp.MustCompile(`^[\p{L}\p{N}_-]{1,40}$`)

func Path(name string) (string, error) {
	if !nameOK.MatchString(name) {
		return "", fmt.Errorf("Profilname %q: nur Buchstaben, Ziffern, - und _", name)
	}
	return filepath.Join(Dir(), name+".json"), nil
}

// Rename benennt um, ohne ein vorhandenes Profil zu ersetzen.
func Rename(from, to string) error {
	a, err := Path(from)
	if err != nil {
		return err
	}
	b, err := Path(to)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(b); err == nil {
		return fmt.Errorf("Profil %q gibt es schon", to)
	}
	return os.Rename(a, b)
}

func Delete(name string) error {
	p, err := Path(name)
	if err != nil {
		return err
	}
	return os.Remove(p)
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
		return p, fmt.Errorf("%s ist kein gear-Profil", path)
	}
	return p, nil
}
