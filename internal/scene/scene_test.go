package scene

import (
	"os"
	"path/filepath"
	"testing"

	"gear/internal/keyboard"
)

func TestLoadSave(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	f, err := Load()
	if err != nil || len(f.Scenes) != 4 {
		t.Fatal(f, err)
	}
	for _, s := range f.Scenes {
		if err := s.check(); err != nil {
			t.Error(err)
		}
	}
	f.Follow = true
	f.Scenes = append(f.Scenes, Scene{Name: "Nacht", Board: "#010203"})
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	g, err := Load()
	if err != nil || !g.Follow || len(g.Scenes) != 5 || g.Scenes[4] != f.Scenes[4] {
		t.Fatal(g, err)
	}
	if _, ok := g.ByName("gaming"); !ok {
		t.Fatal("Groß und klein")
	}
	for _, bad := range []Scene{{Name: ""}, {Name: "Nacht"}, {Name: "x", Preset: "gibtsnicht"}, {Name: "x", Board: "rot"}, {Name: "x", Pods: "laut"}} {
		h := g
		h.Scenes = append(append([]Scene{}, g.Scenes...), bad)
		if h.Save() == nil {
			t.Errorf("%+v angenommen", bad)
		}
	}
}

func TestAccentIsVivid(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	if _, err := Accent(); err == nil {
		t.Fatal("ohne Datei")
	}
	_ = os.Mkdir(filepath.Join(dir, "rice"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "rice", "colors.json"), []byte(`{"primary":"#ffb0ca"}`), 0o644)
	c, err := Accent()
	if err != nil || c[0] != 255 || c[1] > 60 || c[2] < c[1]+40 || c[2] > 140 {
		t.Fatal(c, err)
	}
	if g := (keyboard.RGB{200, 200, 205}); vivid(g) != g {
		t.Fatal("Grau wird bunt", vivid(g))
	}
	_ = vivid(keyboard.RGB{})
}
