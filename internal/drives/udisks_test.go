//go:build udisks

package drives

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Einhaengen und Aushaengen an einem Laufwerk in einer Datei:
// go test -tags udisks ./internal/drives
func TestLoopDrive(t *testing.T) {
	img := filepath.Join(t.TempDir(), "stick.img")
	f, err := os.Create(img)
	if err != nil {
		t.Fatal(err)
	}
	_ = f.Truncate(16 << 20)
	_ = f.Close()
	if b, err := exec.Command("mkfs.vfat", "-n", "GEARTEST", img).CombinedOutput(); err != nil {
		t.Skip(string(b))
	}
	s, err := udisks("loop-setup", "-f", img)
	if strings.Contains(s, "NotAuthorized") {
		t.Skip("udisks erlaubt hier keine Loop-Geräte ohne Passwort")
	}
	if err != nil {
		t.Fatal(err)
	}
	dev := strings.TrimSuffix(s[strings.LastIndex(s, " ")+1:], ".")
	if !strings.HasPrefix(dev, "/dev/loop") {
		t.Fatal(s)
	}
	defer func() { _, _ = udisks("loop-delete", "-b", dev) }()
	v := Volume{Path: dev, FS: "vfat"}
	at, err := Mount(v)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(dev, at)
	v.Mounts = []string{at}
	open, err := os.Create(filepath.Join(at, "offen.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if err := v.release(); err == nil || !strings.Contains(err.Error(), "drives.test") {
		t.Error("belegtes Laufwerk:", err)
	}
	_ = open.Close()
	if err := v.release(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(at, "offen.txt")); err == nil {
		t.Fatal("noch eingehängt")
	}
}
