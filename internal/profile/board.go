package profile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"gear/internal/aura"
	"gear/internal/keyboard"
)

// Der Lichtcontroller laesst sich nicht auslesen, deshalb steht hier, was
// zuletzt eingestellt wurde.
type board struct {
	Effect     byte   `json:"effekt"`
	Color      string `json:"farbe"`
	Brightness byte   `json:"helligkeit"`
}

func boardFile() string { return filepath.Join(filepath.Dir(Dir()), "mainboard.json") }

func ReadBoard() (aura.Light, error) {
	b, err := os.ReadFile(boardFile())
	if errors.Is(err, fs.ErrNotExist) {
		return aura.Default, nil
	}
	if err != nil {
		return aura.Default, err
	}
	var s board
	var c keyboard.RGB
	if err := json.Unmarshal(b, &s); err != nil {
		return aura.Default, fmt.Errorf("%s: %w", boardFile(), err)
	}
	if n, err := fmt.Sscanf(s.Color, "#%02x%02x%02x", &c[0], &c[1], &c[2]); n != 3 || err != nil || s.Brightness > 100 {
		return aura.Default, fmt.Errorf("%s ist beschädigt", boardFile())
	}
	return aura.Light{Effect: s.Effect, Color: c, Brightness: s.Brightness}, nil
}

func WriteBoard(l aura.Light) error {
	b, err := json.Marshal(board{l.Effect, l.Color.String(), l.Brightness})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(boardFile()), 0o755); err != nil {
		return err
	}
	tmp := boardFile() + ".neu"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, boardFile())
}
