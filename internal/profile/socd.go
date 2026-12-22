package profile

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gear/internal/keyboard"
)

// Der Schnellschalter merkt sich den zuletzt benutzten SOCD-Modus.
func socdFile() string { return filepath.Join(filepath.Dir(Dir()), "socd-modus") }

func LastSOCD() keyboard.SOCD {
	b, err := os.ReadFile(socdFile())
	if err == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && n >= int(keyboard.SOCDLast) && n <= int(keyboard.SOCDNeutral) {
			return keyboard.SOCD(n)
		}
	}
	return keyboard.SOCDLast
}

func RememberSOCD(m keyboard.SOCD) error {
	if m == keyboard.SOCDOff || m == LastSOCD() {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(socdFile()), 0o755); err != nil {
		return err
	}
	return os.WriteFile(socdFile(), []byte(strconv.Itoa(int(m))+"\n"), 0o644)
}

// ToggleSOCD schaltet A + D aus oder mit dem letzten Modus wieder ein.
func ToggleSOCD(s keyboard.State) (keyboard.State, error) {
	now := s.SOCD(keyboard.KeyA, keyboard.KeyD)
	if now != keyboard.SOCDOff {
		// Nicht merken zu koennen darf das Ausschalten nicht verhindern.
		_ = RememberSOCD(now)
		return s.WithSOCD(keyboard.KeyA, keyboard.KeyD, keyboard.SOCDOff)
	}
	return s.WithSOCD(keyboard.KeyA, keyboard.KeyD, LastSOCD())
}
