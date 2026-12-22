package main

import (
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"gear/internal/aura"
	"gear/internal/device"
	"gear/internal/drives"
	"gear/internal/keyboard"
	"gear/internal/mchose"
	"gear/internal/mouse"
	"gear/internal/pods"
	"gear/internal/preset"
	"gear/internal/profile"
	"gear/internal/scene"
	"gear/internal/tui"
)

const usage = `gear                         Oberfläche öffnen
gear status                  Geräte anzeigen
gear light effect NAME|NR    Effekt wählen (ohne Angabe: Liste)
gear light color HEX         z. B. ff0044
gear light brightness 0-100
gear light speed 0-255
gear board                   Licht am Mainboard: Stand
gear board color HEX         einfarbig
gear board effect NAME|NR    ohne Angabe: Liste
gear board brightness 0-100
gear board apply             zuletzt eingestelltes Licht setzen
gear board save              dauerhaft im Mainboard speichern
gear scene [NAME]            alles zusammen umstellen (ohne Name: Liste)
gear accent                  PC-Licht an die Akzentfarbe, wenn das eingeschaltet ist
gear pods                    AirPods: Akku und Modus
gear pods connect|disconnect [NAME]
gear pods mode off|anc|transparency|adaptive
gear mchose                  Ace 68 GT, A7 V2 Ultra, L7 Pro: Stand
gear mchose light color HEX | brightness 0-100 | effect NAME
gear mchose point MM [wasd]  Auslösepunkt, 0.10 bis 3.30
gear mchose rapid MM|on|off [wasd]   Rapid Trigger, 0.02 bis 3.30
gear mchose rate HZ          Tastatur, 1000 bis 8000
gear mchose winlock on|off
gear mchose a7|l7 dpi WERT | stage NR | rate HZ
gear drives                  USB-Sticks und Speicherkarten
gear drives mount|eject NAME   Name, Label oder z. B. sdb1
gear mouse dpi WERT [STUFE]  ohne Stufe: die aktive
gear mouse stage NR          DPI-Stufe aktivieren
gear mouse rate HZ           125 bis 8000
gear mouse liftoff MM        0.7 bis 1.7
gear mouse debounce MS       0 1 2 4 8 15 20
gear mouse sleep SEKUNDEN    30 bis 1800
gear mouse motionsync|ripple|linefix on|off
gear mouse button 2-6 NAME   ohne Name: Liste
gear keyboard winlock on|off
gear keyboard deadzone OBEN UNTEN  in mm, 0 bis 0.5
gear socd toggle [--notify]  A + D schnell an/aus, z. B. als Hotkey
gear socd [on|off|last|a|d|neutral]   ohne Angabe: Stand; Ace 68 GT nur on|off
gear keyboard rate HZ        1000 bis 8000, Tastatur startet kurz neu
gear theme [NAME]            Farbthema (ohne Name: Liste)
gear preset [ID] [+dpi] [+win] [+socd]  ohne ID: Liste, +socd lässt SOCD an
gear profile [NAME]          Profil laden (ohne Name: Liste)
gear profile save NAME       aktuellen Stand speichern
gear backup [DATEI]          alles sichern
gear restore DATEI           Sicherung zurückspielen
`

func main() {
	if err := profile.Migrate(); err != nil {
		fmt.Fprintln(os.Stderr, "Alte Profile nicht übernommen:", err)
	}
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
	case a[0] == "scene":
		return sceneCmd(strings.Join(a[1:], " "))
	case a[0] == "accent" && len(a) == 1:
		return accent()
	case a[0] == "pods":
		return podsCmd(a[1:])
	case a[0] == "mchose":
		return mchoseCmd(a[1:])
	case a[0] == "drives":
		return drivesCmd(a[1:])
	case a[0] == "board":
		return boardSet(a[1:])
	case a[0] == "socd":
		return socd(a[1:])
	case a[0] == "keyboard" && len(a) >= 2:
		return keyboardSet(a[1:])
	case a[0] == "theme" && len(a) == 1:
		for _, t := range preset.Themes {
			fmt.Println(t.Name)
		}
		return nil
	case a[0] == "theme":
		t, ok := preset.ThemeByName(strings.Join(a[1:], " "))
		if !ok {
			return errors.New("Farbthema unbekannt, Liste: gear theme")
		}
		return changeKeyboard(func(s *keyboard.State) error { *s = t.Apply(*s); return nil })
	case a[0] == "preset" && len(a) == 1:
		for _, p := range preset.All {
			fmt.Printf("%-9s %-20s %s\n", p.ID, p.Name, p.Desc)
		}
		return nil
	case a[0] == "preset":
		return applyPreset(a[1:])
	case a[0] == "mouse" && arg(1) == "button" && len(a) <= 3:
		for _, f := range mouse.Functions {
			fmt.Println(f.Name)
		}
		return nil
	case a[0] == "mouse" && arg(1) == "button":
		return mouseSet("button", strings.Join(a[3:], " "), a[2])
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

func onOff(v string) (bool, error) {
	switch strings.ToLower(v) {
	case "on", "an", "1":
		return true, nil
	case "off", "aus", "0":
		return false, nil
	}
	return false, fmt.Errorf("%q: on oder off erwartet", v)
}

func millimeter(v string) (uint16, error) {
	f, err := strconv.ParseFloat(strings.Replace(v, ",", ".", 1), 64)
	if err != nil || !(f >= 0 && f <= 10) {
		return 0, fmt.Errorf("%q ist kein Wert in mm", v)
	}
	return uint16(f*1000 + 0.5), nil
}

// changeKeyboard liest den Stand, aendert ihn und schreibt den Unterschied.
func changeKeyboard(fn func(*keyboard.State) error) error {
	base, err := device.ReadKeyboard()
	if err != nil {
		return err
	}
	s := base
	if err := fn(&s); err != nil {
		return err
	}
	_, err = device.ApplyKeyboard(s, base)
	return err
}

func keyboardSet(a []string) error {
	return changeKeyboard(func(s *keyboard.State) (err error) {
		switch {
		case a[0] == "winlock" && len(a) == 2:
			on, err := onOff(a[1])
			s.Extra = s.Extra.WithWinLock(on)
			return err
		case a[0] == "deadzone" && len(a) == 3:
			var e2 error
			s.Extra.DeadTop, err = millimeter(a[1])
			s.Extra.DeadBottom, e2 = millimeter(a[2])
			return errors.Join(err, e2)
		case a[0] == "rate" && len(a) == 2:
			s.Extra.Rate, err = number(a[1], 1000, 8000)
			return err
		}
		return errors.New("erwartet: winlock on|off, deadzone OBEN UNTEN oder rate HZ")
	})
}

var socdModes = []struct {
	arg, name string
	mode      keyboard.SOCD
}{
	{"off", "aus", keyboard.SOCDOff}, {"last", "letzte Taste gewinnt", keyboard.SOCDLast},
	{"a", "A hat Vorrang", keyboard.SOCDFirst}, {"d", "D hat Vorrang", keyboard.SOCDSecond},
	{"neutral", "beide heben sich auf", keyboard.SOCDNeutral},
}

// socd liest und schreibt nur das Noetigste, damit ein Hotkey sofort wirkt.
func socd(a []string) error {
	notify := len(a) > 0 && a[len(a)-1] == "--notify"
	if notify {
		a = a[:len(a)-1]
	}
	err := setSOCD(a, notify)
	if err != nil && notify {
		_ = exec.Command("notify-send", "-u", "critical", "-a", "gear", "SOCD nicht umgeschaltet", err.Error()).Run()
	}
	return err
}

func setSOCD(a []string, notify bool) error {
	change := func(s keyboard.State) (keyboard.State, error) { return s, nil }
	switch {
	case len(a) > 1:
		return errors.New("erwartet: gear socd [toggle|off|last|a|d|neutral] [--notify]")
	case len(a) == 1 && (a[0] == "toggle" || a[0] == "on"):
		change = func(s keyboard.State) (keyboard.State, error) {
			if a[0] == "on" && s.SOCD(keyboard.KeyA, keyboard.KeyD) != keyboard.SOCDOff {
				return s, nil
			}
			return profile.ToggleSOCD(s)
		}
	case len(a) == 1:
		i := slices.IndexFunc(socdModes, func(m struct {
			arg, name string
			mode      keyboard.SOCD
		}) bool {
			return m.arg == strings.ToLower(a[0])
		})
		if i < 0 {
			return fmt.Errorf("%q: toggle, on, off, last, a, d oder neutral erwartet", a[0])
		}
		change = func(s keyboard.State) (keyboard.State, error) {
			_ = profile.RememberSOCD(s.SOCD(keyboard.KeyA, keyboard.KeyD))
			return s.WithSOCD(keyboard.KeyA, keyboard.KeyD, socdModes[i].mode)
		}
	}
	say := func(who, mode string) {
		fmt.Printf("SOCD A + D, %s: %s\n", who, mode)
		if notify {
			_ = exec.Command("notify-send", "-a", "gear", "-t", "1500", "SOCD A + D", mode).Run()
		}
	}
	rs := func() error {
		return device.Keyboard(func(k *keyboard.Keyboard) error {
			base, err := k.PairState()
			if err != nil {
				return err
			}
			s, err := change(base)
			if err != nil {
				return err
			}
			if s, _, err = k.Apply(s, base); err != nil {
				return err
			}
			for _, m := range socdModes {
				if m.mode == s.SOCD(keyboard.KeyA, keyboard.KeyD) {
					say("RS6 Plus", m.name)
				}
			}
			return nil
		})
	}
	if !mchose.BoardPresent() {
		return rs()
	}
	arg := ""
	if len(a) == 1 {
		arg = strings.ToLower(a[0])
	}
	both := len(keyboard.Paths()) > 0
	if both && arg == "toggle" { // ist es irgendwo an, geht es ueberall aus
		on, err := anySOCD()
		if err != nil {
			return err
		}
		arg = map[bool]string{true: "off", false: "on"}[on]
		return setSOCD([]string{arg}, notify)
	}
	var e1 error
	if both {
		e1 = rs()
	}
	on := false
	e2 := mchose.ChangeBoard(func(b mchose.Board) (mchose.Board, error) {
		n, err := aceSOCD(b, arg)
		on = n.SOCD()
		return n, err
	})
	if e2 == nil {
		say("Ace 68 GT", map[bool]string{true: "an", false: "aus"}[on])
	}
	return errors.Join(e1, e2)
}

func applyPreset(a []string) error {
	p, ok := preset.ByID(a[0])
	if !ok {
		return fmt.Errorf("Preset %q unbekannt, Liste: gear preset", a[0])
	}
	parts := preset.Default
	for _, x := range a[1:] {
		switch x {
		case "+dpi":
			parts |= preset.DPI
		case "+win":
			parts |= preset.WinLock
		case "+socd":
			parts &^= preset.SOCDOff
		default:
			return fmt.Errorf("%q unbekannt, möglich sind +dpi, +win und +socd", x)
		}
	}
	done, e1, e2 := device.ApplyPreset(p, parts)
	for _, k := range done {
		fmt.Printf("Tastatur %s: %s\n", k, p.Name)
	}
	if e2 == nil {
		fmt.Println("Maus:", p.Name)
	}
	return errors.Join(e1, e2)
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
				return fmt.Errorf("Effekt %q unbekannt, Liste: gear light effect", v)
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

func setPodMode(d pods.Device, want pods.Mode) error {
	s, err := pods.Dial(d)
	if err != nil {
		return err
	}
	defer s.Close()
	// Erst den alten Stand abwarten, damit er nicht als Antwort zaehlt.
	if _, err := s.Ask(6*time.Second, func(st pods.State) bool { return st.Mode != 0 }); err != nil {
		return err
	}
	if err := s.Set(want); err != nil {
		return err
	}
	if _, err := s.Ask(4*time.Second, func(st pods.State) bool { return st.Mode == want }); err != nil {
		return fmt.Errorf("Modus nicht bestätigt, sind sie im Ohr? (%w)", err)
	}
	return nil
}

func sceneCmd(name string) error {
	f, err := scene.Load()
	if err != nil {
		return err
	}
	if name == "" {
		for _, s := range f.Scenes {
			fmt.Println(s.Name)
		}
		return nil
	}
	s, ok := f.ByName(name)
	if !ok {
		return fmt.Errorf("Szene %q unbekannt, Liste: gear scene", name)
	}
	var set func(pods.Mode) error
	if s.Pods != "" {
		all, _ := pods.List() // ohne Bluetooth: nicht erreichbar
		if i := slices.IndexFunc(all, func(d pods.Device) bool { return d.Connected }); i >= 0 {
			set = func(m pods.Mode) error { return setPodMode(all[i], m) }
		}
	}
	missing, err := s.Apply(set)
	if err != nil {
		return err
	}
	fmt.Printf("Szene %s ist an.\n", s.Name)
	if len(missing) > 0 {
		fmt.Println("Aber:", strings.Join(missing, ", "))
	}
	return nil
}

// accent ruft die Shell nach einem Farbwechsel auf.
func accent() error {
	f, err := scene.Load()
	if err != nil || !f.Follow || !aura.Present() {
		return err
	}
	return scene.FollowAccent()
}

func podsCmd(a []string) error {
	all, err := pods.List()
	if err != nil {
		return err
	}
	if len(all) == 0 {
		return errors.New("keine AirPods gekoppelt")
	}
	live := slices.IndexFunc(all, func(d pods.Device) bool { return d.Connected })
	if len(a) > 0 && (a[0] == "connect" || a[0] == "disconnect") {
		i := max(live, 0)
		if len(a) > 1 {
			name := strings.Join(a[1:], " ")
			if i = slices.IndexFunc(all, func(d pods.Device) bool { return strings.EqualFold(d.Name, name) }); i < 0 {
				return fmt.Errorf("%q ist nicht gekoppelt", name)
			}
		} else if live < 0 && len(all) > 1 {
			return errors.New("mehrere gekoppelt, bitte den Namen angeben")
		}
		if a[0] == "disconnect" {
			return all[i].Disconnect()
		}
		return all[i].Connect()
	}
	modes := map[string]pods.Mode{"off": pods.Off, "anc": pods.Cancelling, "transparency": pods.Transparency, "adaptive": pods.Adaptive}
	var want pods.Mode
	if len(a) > 0 {
		if len(a) == 2 && a[0] == "mode" {
			want = modes[a[1]]
		}
		if want == 0 {
			return errors.New("erwartet: gear pods [connect|disconnect|mode off|anc|transparency|adaptive]")
		}
	}
	if live < 0 {
		return errors.New("AirPods sind nicht verbunden")
	}
	if want != 0 {
		if err := setPodMode(all[live], want); err != nil {
			return err
		}
		fmt.Println(want)
		return nil
	}
	s, err := pods.Dial(all[live])
	if err != nil {
		return err
	}
	defer s.Close()
	st, err := s.Ask(6*time.Second, func(st pods.State) bool { return st.Mode != 0 && len(st.Parts) > 0 })
	fmt.Printf("%s %s, Modus: %s\n", all[live].Name, st.Model, st.Mode)
	for _, p := range st.Parts {
		if !p.Away {
			fmt.Printf("  %s %d %%\n", p.Name, p.Level)
		}
	}
	return err
}

func drivesCmd(a []string) error {
	all, err := drives.List()
	if err != nil {
		return err
	}
	if len(a) == 0 {
		if len(all) == 0 {
			fmt.Println("Nichts eingesteckt.")
		}
		for _, d := range all {
			fmt.Printf("%s  %s, %s\n", d.Path, d.Name, drives.Size(d.Size))
			for _, v := range d.Volumes {
				fmt.Printf("  %s  %s  %s  %s\n", v.Path, v.Label, v.FS, strings.Join(v.Mounts, " "))
			}
		}
		return nil
	}
	if len(a) < 2 || a[0] != "mount" && a[0] != "eject" {
		return errors.New("erwartet: gear drives [mount|eject NAME]")
	}
	want := strings.Join(a[1:], " ")
	is := func(s string) bool { return s != "" && (s == want || s == "/dev/"+want) }
	var hits []drives.Drive
	var vols []drives.Volume
	for _, d := range all {
		var in []drives.Volume
		for _, v := range d.Volumes {
			if is(v.Path) || is(v.Label) {
				in = append(in, v)
			}
		}
		if is(d.Path) || is(d.Name) {
			in = d.Volumes
			hits = append(hits, d)
		} else if len(in) > 0 {
			hits = append(hits, d)
		}
		vols = append(vols, in...)
	}
	if a[0] == "eject" {
		if len(hits) != 1 {
			return fmt.Errorf("%q passt auf %d Laufwerke, Liste: gear drives", want, len(hits))
		}
		if err := drives.Eject(hits[0]); err != nil {
			return err
		}
		fmt.Println(hits[0].Name, "kann jetzt abgezogen werden.")
		return nil
	}
	if len(vols) != 1 {
		return fmt.Errorf("%q passt auf %d Bereiche, Liste: gear drives", want, len(vols))
	}
	dir, err := drives.Mount(vols[0])
	if err != nil {
		return err
	}
	fmt.Println(dir)
	return nil
}

func boardSet(a []string) error {
	l, err := profile.ReadBoard()
	if err != nil {
		return err
	}
	switch {
	case len(a) == 0:
		fmt.Println(l)
		return nil
	case len(a) == 1 && a[0] == "effect":
		for _, e := range aura.Effects {
			fmt.Printf("%2d  %s\n", e.ID, e.Name)
		}
		return nil
	case len(a) == 1 && a[0] == "apply":
		return device.ApplyBoard(l)
	case len(a) == 1 && a[0] == "save":
		return device.SaveBoard(l)
	case len(a) < 2:
		return errors.New("erwartet: gear board [color|effect|brightness|apply|save]")
	}
	v := strings.Join(a[1:], " ")
	switch a[0] {
	case "color":
		b, err := hex.DecodeString(strings.TrimPrefix(v, "#"))
		if err != nil || len(b) != 3 {
			return errors.New("Farbe als HEX angeben, z. B. ffb46b")
		}
		l.Color = keyboard.RGB(b)
		if !aura.EffectByID(l.Effect).Color {
			l.Effect = 1
		}
	case "brightness":
		n, err := number(v, 0, 100)
		if err != nil {
			return err
		}
		l.Brightness = byte(n)
	case "effect":
		i := slices.IndexFunc(aura.Effects, func(e aura.Effect) bool {
			return strings.EqualFold(e.Name, v) || strconv.Itoa(int(e.ID)) == v
		})
		if i < 0 {
			return fmt.Errorf("Effekt %q unbekannt, Liste: gear board effect", v)
		}
		l.Effect = aura.Effects[i].ID
	default:
		return fmt.Errorf("board %s gibt es nicht", a[0])
	}
	if err := device.ApplyBoard(l); err != nil {
		return err
	}
	fmt.Println(l)
	return nil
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
		case "debounce":
			var n int
			if n, err = number(v, 0, 20); err == nil {
				s, err = s.WithDebounce(n)
			}
		case "sleep":
			var n int
			if n, err = number(v, 30, 1800); err == nil {
				s, err = s.WithSleep(n)
			}
		case "motionsync", "ripple", "linefix":
			var on bool
			if on, err = onOff(v); err == nil {
				switch what {
				case "motionsync":
					s = s.WithMotionSync(on)
				case "ripple":
					s = s.WithRipple(on)
				default:
					s = s.WithLineFix(on)
				}
			}
		case "button":
			var n int
			if n, err = number(stage, 2, mouse.Buttons); err == nil {
				s, err = s.WithButton(n-1, v)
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
	fmt.Printf("\n  Entprellen %d ms, Schlaf %d s, Motion Sync %t, Ripple %t, Linie %t\n ", s.Debounce(), s.Sleep(), s.MotionSync(), s.Ripple(), s.LineFix())
	for i := range mouse.Buttons {
		fmt.Printf(" %d=%s", i+1, s.Button(i))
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
		e, err := k.Extra()
		if err != nil {
			return err
		}
		fmt.Printf("  %d Hz, Totzonen %.2f/%.2f mm, Win-Sperre %t\n", e.Rate, float64(e.DeadTop)/1000, float64(e.DeadBottom)/1000, e.WinLock())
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
	e3 := mchoseStatus()
	return errors.Join(e1, e2, e3)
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
