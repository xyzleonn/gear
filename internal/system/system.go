// Package system liest Temperaturen und den aktiven Tonausgang.
package system

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Temp struct {
	Name string
	C    int
}

func run(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, name, args...).Output()
	return strings.TrimSpace(string(b)), err
}

func Temps() []Temp {
	out := sensors("/sys/class/hwmon")
	if s, err := run("nvidia-smi", "--query-gpu=temperature.gpu", "--format=csv,noheader,nounits"); err == nil {
		first, _, _ := strings.Cut(s, "\n")
		if n, err := strconv.Atoi(strings.TrimSpace(first)); err == nil {
			out = append(out, Temp{"Grafikkarte", n})
		}
	}
	return out
}

func sensors(root string) []Temp {
	var out []Temp
	dirs, _ := filepath.Glob(filepath.Join(root, "hwmon*"))
	for _, d := range dirs {
		name, _ := os.ReadFile(filepath.Join(d, "name"))
		label := map[string]string{"k10temp": "Prozessor", "coretemp": "Prozessor", "nvme": "SSD", "amdgpu": "Grafikkarte"}[strings.TrimSpace(string(name))]
		b, err := os.ReadFile(filepath.Join(d, "temp1_input")) // bei allen vieren der Hauptwert
		if label == "" || err != nil {
			continue
		}
		if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
			out = append(out, Temp{label, (n + 500) / 1000})
		}
	}
	return out
}

type Audio struct {
	Name   string
	Volume int // Prozent
	Muted  bool
}

const sink = "@DEFAULT_AUDIO_SINK@"

func ReadAudio() (Audio, error) {
	v, err := run("wpctl", "get-volume", sink)
	if err != nil {
		return Audio{}, errors.New("kein Tonausgang")
	}
	a, err := parseVolume(v)
	if err != nil {
		return a, err
	}
	s, _ := run("wpctl", "inspect", sink)
	a.Name = parseName(s)
	return a, nil
}

// parseVolume liest "Volume: 0.40 [MUTED]".
func parseVolume(s string) (Audio, error) {
	f := strings.Fields(s)
	if len(f) < 2 {
		return Audio{}, fmt.Errorf("Lautstärke unlesbar: %q", s)
	}
	v, err := strconv.ParseFloat(f[1], 64)
	if err != nil {
		return Audio{}, fmt.Errorf("Lautstärke unlesbar: %q", s)
	}
	return Audio{Volume: int(v*100 + 0.5), Muted: strings.Contains(s, "MUTED")}, nil
}

func parseName(s string) string {
	found := map[string]string{}
	for l := range strings.SplitSeq(s, "\n") {
		k, v, ok := strings.Cut(strings.TrimLeft(l, " *\t"), " = ")
		if ok {
			found[k] = strings.Trim(v, `"`)
		}
	}
	for _, k := range []string{"node.nick", "node.description", "node.name"} {
		if found[k] != "" {
			return found[k]
		}
	}
	return "Tonausgang"
}

func SetVolume(pct int) error {
	_, err := run("wpctl", "set-volume", sink, fmt.Sprintf("%d%%", min(max(pct, 0), 100)))
	return err
}

func ToggleMute() error {
	_, err := run("wpctl", "set-mute", sink, "toggle")
	return err
}
