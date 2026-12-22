package profile

import (
	"os"
	"path/filepath"
	"testing"

	"gear/internal/aura"
	"gear/internal/keyboard"
	"gear/internal/mouse"
)

// Sicherungen von v1 kennen weder Extras noch Maustasten.
func TestOldProfileKeepsNewSettings(t *testing.T) {
	base := keyboard.State{Extra: keyboard.Extra{Rate: 8000, DeadTop: 160}}
	old := FromKeyboard(keyboard.State{})
	old.Extra, old.Pairs = nil, nil
	base.Pairs[2] = keyboard.NewPair(keyboard.SOCDLast, 31, 33, 1500, true)
	if s, err := old.Over(base); err != nil || s.Extra != base.Extra || s.Pairs != base.Pairs {
		t.Fatal(s.Extra, err)
	}
	var ms mouse.Settings
	ms.Adv[0], ms.Keys[0] = 7, 9
	p := FromMouse(mouse.Settings{})
	p.Keys, p.Adv = "", ""
	if s, err := p.Over(ms); err != nil || s != ms {
		t.Fatal(s, err)
	}
	p.DPI = "00"
	if _, err := p.Over(ms); err == nil {
		t.Fatal("beschädigtes Profil angenommen")
	}
}

func TestToggleSOCDRemembersMode(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var s keyboard.State
	s.Travel[keyboard.KeyA], s.Rapid[keyboard.KeyA].On = 1510, true
	on, _ := s.WithSOCD(keyboard.KeyA, keyboard.KeyD, keyboard.SOCDNeutral)
	off, err := ToggleSOCD(on)
	if err != nil || off != s {
		t.Fatal(err)
	}
	if again, err := ToggleSOCD(off); err != nil || again != on {
		t.Fatal("nicht wie vorher", again.Pairs[0], err)
	}
}

func TestRenameNeverOverwrites(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, n := range []string{"a", "b"} {
		path, _ := Path(n)
		if err := (Profile{Mouse: FromMouse(mouse.Settings{})}).Write(path); err != nil {
			t.Fatal(err)
		}
	}
	if Rename("a", "b") == nil || Rename("a", "../x") == nil {
		t.Fatal("überschrieben oder ausgebrochen")
	}
	if err := Rename("a", "c"); err != nil || Delete("b") != nil || len(List()) != 1 {
		t.Fatal(err, List())
	}
	if _, err := os.Stat(Dir()); err != nil {
		t.Fatal(err)
	}
}

func TestMigrateCopiesOnce(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	if err := Migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(base, "gear")); err == nil {
		t.Fatal("ohne alten Ordner etwas angelegt")
	}
	old := filepath.Join(base, "atk", "profile", "gaming.json")
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte("eins"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(); err != nil || len(List()) != 1 {
		t.Fatal(err, List())
	}
	path, _ := Path("gaming")
	if err := os.WriteFile(path, []byte("neu"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(); err != nil {
		t.Fatal(err)
	}
	a, _ := os.ReadFile(path)
	b, _ := os.ReadFile(old)
	if string(a) != "neu" || string(b) != "eins" {
		t.Fatal("zweiter Lauf hat etwas geändert:", string(a), string(b))
	}
	if left, _ := filepath.Glob(filepath.Join(base, ".gear-*")); len(left) != 0 {
		t.Fatal("Rest übrig", left)
	}
}

func TestBoardRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if l, err := ReadBoard(); err != nil || l != aura.Default {
		t.Fatal(l, err)
	}
	want := aura.Light{Effect: 2, Color: keyboard.RGB{1, 2, 255}, Brightness: 40}
	if err := WriteBoard(want); err != nil {
		t.Fatal(err)
	}
	if l, err := ReadBoard(); err != nil || l != want {
		t.Fatal(l, err)
	}
	if err := os.WriteFile(boardFile(), []byte(`{"farbe":"rot"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadBoard(); err == nil {
		t.Fatal("beschädigte Datei angenommen")
	}
}
