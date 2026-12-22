package profile

import (
	"os"
	"testing"

	"atk/internal/keyboard"
	"atk/internal/mouse"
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
