// Package scene stellt mehrere Geraete zusammen um.
package scene

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gear/internal/aura"
	"gear/internal/device"
	"gear/internal/keyboard"
	"gear/internal/pods"
	"gear/internal/preset"
	"gear/internal/profile"
)

// Scene: ein leeres Feld laesst das Geraet, wie es ist.
type Scene struct {
	Name   string `json:"name"`
	Preset string `json:"preset,omitempty"`
	Board  string `json:"pc_licht,omitempty"` // aus, akzent oder #rrggbb
	Pods   string `json:"kopfhoerer,omitempty"`
}

// File ist der Inhalt von szenen.json.
type File struct {
	Follow bool    `json:"licht_folgt_akzent"`
	Scenes []Scene `json:"szenen"`
}

var defaults = File{Scenes: []Scene{
	{Name: "Gaming", Preset: "fps", Board: "#ff1e1e", Pods: "anc"},
	{Name: "Arbeit", Preset: "coding", Board: "#ffb46b", Pods: "anc"},
	{Name: "Film", Preset: "night", Board: "aus"},
	{Name: "Wallpaper", Board: "akzent"},
}}

var Modes = map[string]pods.Mode{"aus": pods.Off, "anc": pods.Cancelling, "transparenz": pods.Transparency, "adaptiv": pods.Adaptive}

func path() string { return filepath.Join(filepath.Dir(profile.Dir()), "szenen.json") }

func (s Scene) check() error {
	if n := strings.TrimSpace(s.Name); n == "" || len([]rune(n)) > 24 {
		return errors.New("Szenenname: 1 bis 24 Zeichen")
	}
	if _, ok := preset.ByID(s.Preset); s.Preset != "" && !ok {
		return fmt.Errorf("Szene %s: Preset %q unbekannt", s.Name, s.Preset)
	}
	if _, err := hexColor(s.Board); s.Board != "" && s.Board != "aus" && s.Board != "akzent" && err != nil {
		return fmt.Errorf("Szene %s: PC-Licht %q unbekannt", s.Name, s.Board)
	}
	if _, ok := Modes[s.Pods]; s.Pods != "" && !ok {
		return fmt.Errorf("Szene %s: Kopfhörer-Modus %q unbekannt", s.Name, s.Pods)
	}
	return nil
}

func Load() (File, error) {
	fresh := File{Scenes: slices.Clone(defaults.Scenes)}
	b, err := os.ReadFile(path())
	if errors.Is(err, fs.ErrNotExist) {
		return fresh, nil
	}
	if err != nil {
		return fresh, err
	}
	var f File
	if err := json.Unmarshal(b, &f); err != nil {
		return File{}, fmt.Errorf("%s: %w", path(), err)
	}
	for _, s := range f.Scenes {
		if err := s.check(); err != nil {
			return File{}, err
		}
	}
	return f, nil
}

func (f File) Save() error {
	for i, s := range f.Scenes {
		if err := s.check(); err != nil {
			return err
		}
		if slices.ContainsFunc(f.Scenes[:i], func(o Scene) bool { return strings.EqualFold(o.Name, s.Name) }) {
			return fmt.Errorf("Szene %q gibt es schon", s.Name)
		}
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path()), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path()+".neu", append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(path()+".neu", path())
}

func (f File) ByName(n string) (Scene, bool) {
	i := slices.IndexFunc(f.Scenes, func(s Scene) bool { return strings.EqualFold(s.Name, n) })
	if i < 0 {
		return Scene{}, false
	}
	return f.Scenes[i], true
}

func hexColor(s string) (keyboard.RGB, error) {
	b, err := hex.DecodeString(strings.TrimPrefix(s, "#"))
	if err != nil || len(b) != 3 {
		return keyboard.RGB{}, fmt.Errorf("%q ist keine Farbe", s)
	}
	return keyboard.RGB(b), nil
}

// Accent ist die Akzentfarbe der Shell, kraeftiger als am Bildschirm: Pastell
// sieht auf LEDs fast weiss aus.
func Accent() (keyboard.RGB, error) {
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return keyboard.RGB{}, err
		}
		state = filepath.Join(home, ".local", "state")
	}
	b, err := os.ReadFile(filepath.Join(state, "rice", "colors.json"))
	if err != nil {
		return keyboard.RGB{}, fmt.Errorf("Akzentfarbe: %w", err)
	}
	var c struct{ Primary string }
	if err := json.Unmarshal(b, &c); err != nil {
		return keyboard.RGB{}, fmt.Errorf("Akzentfarbe: %w", err)
	}
	v, err := hexColor(c.Primary)
	if err != nil {
		return v, err
	}
	return vivid(v), nil
}

func vivid(c keyboard.RGB) keyboard.RGB {
	lo, hi := int(min(c[0], c[1], c[2])), int(max(c[0], c[1], c[2]))
	if hi == 0 || (hi-lo)*100 < hi*12 { // Grau bleibt Grau
		return c
	}
	keep := lo / 4 // so viel Weiss darf bleiben
	for i := range c {
		c[i] = byte(((int(c[i])-lo)*(hi-keep)/(hi-lo) + keep) * 255 / hi)
	}
	return c
}

// FollowAccent setzt das PC-Licht auf die Akzentfarbe, Helligkeit bleibt.
func FollowAccent() error {
	c, err := Accent()
	if err != nil {
		return err
	}
	return setBoard(c)
}

func setBoard(c keyboard.RGB) error {
	l, err := profile.ReadBoard()
	if err != nil {
		return err
	}
	l.Color, l.Effect = c, 1
	return device.ApplyBoard(l)
}

// Apply stellt alles um, was da ist. missing nennt, was nicht ging und
// warum; der Rest wird trotzdem umgestellt. setPods ist nil, wenn keine Kopfhoerer verbunden sind.
func (s Scene) Apply(setPods func(pods.Mode) error) (missing []string, err error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	var errs []error
	if p, ok := preset.ByID(s.Preset); ok {
		_, e1, e2 := device.ApplyPreset(p, preset.Default)
		if e1 != nil {
			missing = append(missing, e1.Error())
		}
		if e2 != nil {
			missing = append(missing, e2.Error())
		}
	}
	if s.Board != "" {
		switch {
		case !aura.Present():
			missing = append(missing, "kein PC-Licht gefunden")
		case s.Board == "akzent":
			errs = append(errs, FollowAccent())
		case s.Board == "aus":
			l, err := profile.ReadBoard()
			if err == nil {
				l.Effect = 0
				err = device.ApplyBoard(l)
			}
			errs = append(errs, err)
		default:
			c, _ := hexColor(s.Board)
			errs = append(errs, setBoard(c))
		}
	}
	if s.Pods != "" {
		if setPods == nil {
			missing = append(missing, "Kopfhörer nicht verbunden")
		} else {
			errs = append(errs, setPods(Modes[s.Pods]))
		}
	}
	return missing, errors.Join(errs...)
}
