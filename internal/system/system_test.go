package system

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAudio(t *testing.T) {
	if a, err := parseVolume("Volume: 0.40 [MUTED]"); err != nil || a.Volume != 40 || !a.Muted {
		t.Fatal(a, err)
	}
	if _, err := parseVolume(""); err == nil {
		t.Fatal("leer angenommen")
	}
	if n := parseName("id 55\n    node.name = \"x\"\n  * node.nick = \"DAC Pro S\"\n"); n != "DAC Pro S" {
		t.Fatal(n)
	}
}

func TestSensors(t *testing.T) {
	root := t.TempDir()
	for i, s := range [][2]string{{"k10temp", "29250"}, {"asus", ""}, {"nvme", "kaputt"}} {
		d := filepath.Join(root, "hwmon"+string(rune('0'+i)))
		_ = os.Mkdir(d, 0o755)
		_ = os.WriteFile(filepath.Join(d, "name"), []byte(s[0]+"\n"), 0o644)
		if s[1] != "" {
			_ = os.WriteFile(filepath.Join(d, "temp1_input"), []byte(s[1]+"\n"), 0o644)
		}
	}
	if got := sensors(root); len(got) != 1 || got[0] != (Temp{"Prozessor", 29}) {
		t.Fatal(got)
	}
}
