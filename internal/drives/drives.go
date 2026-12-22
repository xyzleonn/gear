// Package drives zeigt USB-Laufwerke und Speicherkarten, haengt sie ein und
// wirft sie aus. Die Arbeit macht udisks2; formatiert wird hier nichts.
package drives

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

type Volume struct {
	Path, Label, FS string
	Size, Used      int64
	Mounts          []string
	Encrypted       bool   // LUKS
	Opened          string // Pfad des entsperrten Inhalts
}

type Drive struct {
	Path, Name string
	Card       bool
	Size       int64 // 0: kein Medium
	Volumes    []Volume
}

type node struct {
	Name, Path, Type string
	Tran             *string
	RM               bool
	Size             int64
	FSType, Label    *string
	Model, Vendor    *string
	Mountpoints      []*string
	FSUsed           *int64
	Children         []node
}

func text(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}

func (n node) mounts() []string {
	var out []string
	for _, m := range n.Mountpoints {
		if t := text(m); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// external: nur, was man abziehen kann und nicht zum System gehoert.
func (n node) external() bool {
	if n.Type != "disk" || text(n.Tran) != "usb" && !n.RM && !strings.HasPrefix(n.Name, "mmcblk") {
		return false
	}
	return !n.system()
}

func (n node) system() bool {
	for _, m := range n.mounts() {
		if !slices.ContainsFunc([]string{"/run/media/", "/media/", "/mnt/"}, func(p string) bool { return strings.HasPrefix(m, p) }) {
			return true
		}
	}
	return slices.ContainsFunc(n.Children, node.system)
}

func (n node) volume() Volume {
	v := Volume{Path: n.Path, Label: text(n.Label), FS: text(n.FSType), Size: n.Size, Mounts: n.mounts()}
	if n.FSUsed != nil {
		v.Used = *n.FSUsed
	}
	if v.FS == "crypto_LUKS" {
		v.Encrypted = true
		if len(n.Children) > 0 {
			in := n.Children[0].volume()
			v.Opened, v.FS, v.Used, v.Mounts = in.Path, in.FS, in.Used, in.Mounts
			if in.Label != "" {
				v.Label = in.Label
			}
		}
	}
	return v
}

func parse(b []byte) ([]Drive, error) {
	var in struct{ Blockdevices []node }
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, fmt.Errorf("lsblk: %w", err)
	}
	var out []Drive
	for _, n := range in.Blockdevices {
		if !n.external() {
			continue
		}
		d := Drive{Path: n.Path, Size: n.Size, Card: strings.HasPrefix(n.Name, "mmcblk")}
		d.Name = strings.TrimSpace(text(n.Vendor) + " " + text(n.Model))
		if d.Name == "" {
			d.Name = map[bool]string{true: "Speicherkarte", false: "Laufwerk"}[d.Card]
		}
		if text(n.FSType) != "" { // Dateisystem ohne Partitionen
			d.Volumes = append(d.Volumes, n.volume())
		} else {
			for _, c := range n.Children {
				d.Volumes = append(d.Volumes, c.volume())
			}
		}
		out = append(out, d)
	}
	return out, nil
}

func List() ([]Drive, error) {
	b, err := exec.Command("lsblk", "-J", "-b", "-o", "NAME,PATH,TYPE,TRAN,RM,SIZE,FSTYPE,LABEL,MODEL,VENDOR,MOUNTPOINTS,FSUSED").Output()
	if err != nil {
		return nil, fmt.Errorf("lsblk: %w", err)
	}
	return parse(b)
}

func udisks(args ...string) (string, error) {
	c := exec.Command("udisksctl", append(args, "--no-user-interaction")...)
	c.Env = append(os.Environ(), "LC_ALL=C")
	b, err := c.CombinedOutput()
	s := strings.TrimSpace(string(b))
	if err == nil {
		return s, nil
	}
	if s == "" {
		return s, err
	}
	// "Error unmounting /dev/sdb1: GDBus.Error:org…DeviceBusy: Text"
	if i := strings.LastIndex(s, "GDBus.Error:"); i >= 0 {
		s = s[i+len("GDBus.Error:"):]
	}
	return s, errors.New(s)
}

// Mount haengt v ein und nennt den Ordner.
func Mount(v Volume) (string, error) {
	switch {
	case len(v.Mounts) > 0:
		return v.Mounts[0], nil
	case v.Encrypted && v.Opened == "":
		return "", errors.New("Verschlüsselt, bitte zuerst im Dateimanager entsperren")
	case v.FS == "":
		return "", errors.New("Kein lesbares Dateisystem darauf")
	}
	path := v.Path
	if v.Opened != "" {
		path = v.Opened
	}
	s, err := udisks("mount", "-b", path)
	if err != nil {
		return "", fmt.Errorf("Einhängen: %w", err)
	}
	_, at, _ := strings.Cut(s, " at ") // "Mounted /dev/sdb1 at /run/media/…"
	return strings.TrimSuffix(at, "."), nil
}

func (v Volume) release() error {
	path := v.Path
	if v.Opened != "" {
		path = v.Opened
	}
	for _, m := range v.Mounts {
		if s, err := udisks("unmount", "-b", path); err != nil {
			if strings.Contains(s, "busy") || strings.Contains(s, "DeviceBusy") {
				who := users(m)
				if who == "" {
					who = "einem anderen Programm"
				}
				return fmt.Errorf("Wird noch benutzt von %s. Nicht abziehen", who)
			}
			return fmt.Errorf("Aushängen: %w", err)
		}
	}
	if v.Opened != "" {
		if _, err := udisks("lock", "-b", v.Path); err != nil {
			return fmt.Errorf("Sperren: %w", err)
		}
	}
	return nil
}

// users nennt die Programme, die auf dem Laufwerk noch etwas offen haben.
func users(mount string) string {
	b, _ := exec.Command("fuser", "-m", mount).Output()
	var out []string
	for _, pid := range strings.Fields(string(b)) {
		c, err := os.ReadFile("/proc/" + strings.TrimRight(pid, "abcdefghijklmnopqrstuvwxyz") + "/comm")
		if n := strings.TrimSpace(string(c)); err == nil && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return strings.Join(out, ", ")
}

// Eject haengt alles aus und schaltet das Laufwerk ab. Ohne Fehler darf man
// es abziehen. Karten im eingebauten Leser brauchen kein Abschalten.
func Eject(d Drive) error {
	for _, v := range d.Volumes {
		if err := v.release(); err != nil {
			return err
		}
	}
	if d.Card {
		return nil
	}
	if _, err := udisks("power-off", "-b", d.Path); err != nil {
		return fmt.Errorf("Ausgehängt, aber nicht abgeschaltet: %w", err)
	}
	return nil
}

// Size schreibt Groessen wie auf der Verpackung, in Zehnerschritten.
func Size(n int64) string {
	f, i := float64(n), 0
	for f >= 999.5 && i < 4 {
		f, i = f/1000, i+1
	}
	unit := []string{"B", "KB", "MB", "GB", "TB"}[i]
	if f < 10 && i > 0 {
		return strings.Replace(fmt.Sprintf("%.1f %s", f, unit), ".", ",", 1)
	}
	return fmt.Sprintf("%.0f %s", f, unit)
}
