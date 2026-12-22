package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"atk/internal/device"
	"atk/internal/keyboard"
	"atk/internal/mouse"
	"atk/internal/profile"
	"atk/internal/tui"
)

const usage = `atk                          Oberfläche öffnen
atk status                   Geräte anzeigen
atk light effect NAME|NR     Effekt wählen (ohne Angabe: Liste)
atk light color HEX          z. B. ff0044
atk light brightness 0-100
atk light speed 0-255
atk mouse dpi WERT [STUFE]   ohne Stufe: die aktive
atk mouse stage NR           DPI-Stufe aktivieren
atk mouse rate HZ            125 bis 8000
atk mouse liftoff MM         0.7 bis 1.7
atk profile [NAME]           Profil laden (ohne Name: Liste)
atk profile save NAME        aktuellen Stand speichern
atk backup [DATEI]           alles sichern
atk restore DATEI            Sicherung zurückspielen
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Fehler:", err)
		os.Exit(1)
	}
}

func run(a []string) error {
	if len(a) == 0 {
		return tui.Run()
	}
	arg := func(i int) string {
		if i < len(a) {
			return a[i]
		}
		return ""
	}
	switch {
	case a[0] == "status" && len(a) == 1:
		return status()
	case a[0] == "light" && arg(1) == "effect" && len(a) == 2:
		for _, e := range keyboard.Effects {
			fmt.Printf("%2d  %s\n", e.ID, e.Name)
		}
		return nil
	case a[0] == "light" && len(a) >= 3:
		return light(a[1], strings.Join(a[2:], " "))
	case a[0] == "mouse" && (len(a) == 3 || len(a) == 4 && a[1] == "dpi"):
		return mouseSet(a[1], a[2], arg(3))
	case a[0] == "profile" && len(a) == 1:
		for _, n := range profile.List() {
			fmt.Println(n)
		}
		return nil
	case a[0] == "profile" && len(a) == 2:
		path, err := profile.Path(a[1])
		if err != nil {
			return err
		}
		return restore(path)
	case a[0] == "profile" && a[1] == "save" && len(a) == 3:
		path, err := profile.Path(a[2])
		if err != nil {
			return err
		}
		return backup(path)
	case a[0] == "backup" && len(a) <= 2:
		path := arg(1)
		if path == "" {
			path = filepath.Join(filepath.Dir(profile.Dir()), "sicherung", time.Now().Format("2006-01-02_150405")+".json")
		}
		return backup(path)
	case a[0] == "restore" && len(a) == 2:
		return restore(a[1])
	case a[0] == "help" || a[0] == "-h" || a[0] == "--help":
		fmt.Print(usage)
		return nil
	}
	fmt.Fprint(os.Stderr, usage)
	return errors.New("unbekannter Aufruf")
}

func number(s string, lo, hi int) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("%q: Zahl von %d bis %d erwartet", s, lo, hi)
	}
	return n, nil
}

func light(what, v string) error {
	return device.Keyboard(func(k *keyboard.Keyboard) error {
		l, err := k.Light()
		if err != nil {
			return err
		}
		switch what {
		case "color":
			c, err := keyboard.ParseColor(v)
			if err != nil {
				return err
			}
			l = l.WithColor(c)
		case "brightness":
			n, err := number(v, 0, 100)
			if err != nil {
				return err
			}
			l = l.WithBrightness(byte(n))
		case "speed":
			n, err := number(v, 0, 255)
			if err != nil {
				return err
			}
			l = l.WithSpeed(byte(n))
		case "effect":
			found := false
			for _, e := range keyboard.Effects {
				if strings.EqualFold(e.Name, v) || strconv.Itoa(int(e.ID)) == v {
					l, found = l.WithEffect(e.ID), true
				}
			}
			if !found {
				return fmt.Errorf("Effekt %q unbekannt, Liste: atk light effect", v)
			}
		default:
			return fmt.Errorf("light %s gibt es nicht", what)
		}
		if err := k.SetLight(l); err != nil {
			return err
		}
		fmt.Println(l)
		return nil
	})
}

func mouseSet(what, v, stage string) error {
	return device.Mouse(func(m *mouse.Mouse) error {
		s, err := m.Settings()
		if err != nil {
			return err
		}
		switch what {
		case "dpi":
			i, n := s.Active(), 0
			if stage != "" {
				if i, err = number(stage, 1, s.Stages()); err != nil {
					return err
				}
				i--
			}
			if n, err = number(v, mouse.MinDPI, mouse.MaxDPI); err == nil {
				s, err = s.WithDPI(i, n)
			}
		case "stage":
			var n int
			if n, err = number(v, 1, s.Stages()); err == nil {
				s, err = s.WithActive(n - 1)
			}
		case "rate":
			var n int
			if n, err = number(v, 125, 8000); err == nil {
				s, err = s.WithRate(n)
			}
		case "liftoff":
			var f float64
			if f, err = strconv.ParseFloat(strings.Replace(v, ",", ".", 1), 64); err == nil {
				s, err = s.WithLiftOff(f)
			}
		default:
			err = fmt.Errorf("mouse %s gibt es nicht", what)
		}
		if err != nil {
			return err
		}
		if err := m.SetSettings(s); err != nil {
			return err
		}
		printMouse(s)
		return nil
	})
}

func printMouse(s mouse.Settings) {
	fmt.Printf("  %d Hz, Lift-off %.1f mm, DPI:", s.Rate(), s.LiftOff())
	for i := range s.Stages() {
		x, _ := s.StageDPI(i)
		mark := ""
		if i == s.Active() {
			mark = "*"
		}
		fmt.Printf(" %d%s", x, mark)
	}
	fmt.Println()
}

func status() error {
	e1 := device.Keyboard(func(k *keyboard.Keyboard) error {
		v, err := k.Version()
		if err != nil {
			return err
		}
		l, err := k.Light()
		if err != nil {
			return err
		}
		lim, err := k.Limits()
		if err != nil {
			return err
		}
		fmt.Printf("Tastatur ATK RS6 Plus, Firmware %s\n  %s: %s\n  Auslösepunkt %.2f–%.2f mm, Rapid Trigger %.2f–%.2f mm\n", v,
			keyboard.EffectByID(l.Effect()).Name, l,
			float64(lim.TravelMin)/1000, float64(lim.TravelMax)/1000, float64(lim.RapidMin)/1000, float64(lim.RapidMax)/1000)
		return nil
	})
	e2 := device.Mouse(func(m *mouse.Mouse) error {
		i, err := m.Info()
		if err != nil {
			return err
		}
		s, err := m.Settings()
		if err != nil {
			return err
		}
		fmt.Printf("Maus (Modell %d,%d), Firmware %s, Akku %d%%\n", i.CID, i.MID, i.Version, i.Battery)
		printMouse(s)
		return nil
	})
	return errors.Join(e1, e2)
}

func backup(path string) error {
	p, err := device.Capture()
	if p.Keyboard == nil && p.Mouse == nil {
		return err
	}
	if werr := p.Write(path); werr != nil {
		return werr
	}
	fmt.Println("Gespeichert:", path)
	if err != nil {
		return fmt.Errorf("Sicherung ist unvollständig: %w", err)
	}
	return nil
}

func restore(path string) error {
	p, err := profile.Read(path)
	if err != nil {
		return err
	}
	if err := device.Apply(p); err != nil {
		return err
	}
	fmt.Println("Geladen:", path)
	return nil
}
