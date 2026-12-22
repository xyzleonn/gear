package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"gear/internal/device"
	"gear/internal/keyboard"
	"gear/internal/mchose"
)

func mchoseStatus() error {
	s, err := mchose.Read()
	if s.HasBoard {
		b := s.Board
		w := mchose.WASD[0]
		fmt.Printf("Tastatur MCHOSE Ace 68 GT, Speicherplatz %d\n  %s: %s, %d %%\n  W: Auslösepunkt %.2f mm, Rapid Trigger %t, %.2f mm\n  %d Hz, SOCD %t, Win-Sperre %t\n",
			b.Profile+1, b.EffectName(), b.Color(), b.Brightness(), float64(b.Point(w))/100, b.RapidOn(w), b.Rapid(w)/100, b.Rate(), b.SOCD(), b.WinLock())
	}
	for i := range s.N {
		m := s.Mice[i]
		var dpi []string
		for j := range m.Set.Stages() {
			d := fmt.Sprint(m.Set.DPI(j))
			if j == m.Active() {
				d = "[" + d + "]"
			}
			dpi = append(dpi, d)
		}
		fmt.Printf("Maus MCHOSE %s, Firmware %s, Akku %d%%\n  %d Hz, DPI %s\n", m.Name, m.Version, m.Battery, m.Rate(), strings.Join(dpi, " "))
	}
	return err
}

func mchoseCmd(a []string) error {
	if len(a) == 0 {
		if mchose.Paths() == "" {
			fmt.Println("Kein MCHOSE-Gerät angesteckt.")
			return nil
		}
		return mchoseStatus()
	}
	base, rerr := mchose.Read()
	s, err := mchoseChange(base, a)
	if err != nil {
		return errors.Join(err, rerr)
	}
	return mchose.Apply(s, base)
}

// anySOCD: SOCD ist an einer der beiden Tastaturen an.
func anySOCD() (bool, error) {
	on := false
	err := device.Keyboard(func(k *keyboard.Keyboard) error {
		s, err := k.PairState()
		on = s.SOCD(keyboard.KeyA, keyboard.KeyD) != keyboard.SOCDOff
		return err
	})
	return on, errors.Join(err, mchose.ChangeBoard(func(b mchose.Board) (mchose.Board, error) {
		on = on || b.SOCD()
		return b, nil
	}))
}

// aceSOCD rechnet den Aufruf von gear socd fuer die Ace aus.
func aceSOCD(b mchose.Board, arg string) (mchose.Board, error) {
	switch arg {
	case "":
		return b, nil
	case "toggle":
		return b.WithSOCD(!b.SOCD())
	case "on", "off":
		return b.WithSOCD(arg == "on")
	}
	return b, errors.New("den SOCD-Modus der Ace gibt es nur in der MCHOSE-Software, hier gehen on, off und toggle")
}

func hundredths(v string) (int, error) {
	x, err := millimeter(v)
	return int(x+5) / 10, err
}

// mchoseChange rechnet den neuen Stand aus, ohne ein Geraet anzufassen.
func mchoseChange(s mchose.State, a []string) (mchose.State, error) {
	bad := errors.New("unbekannter Aufruf, siehe gear help")
	if len(a) < 2 {
		return s, bad
	}
	if a[0] == "a7" || a[0] == "l7" {
		i := slices.IndexFunc(s.Mice[:s.N], func(m mchose.Mouse) bool { return strings.HasPrefix(strings.ToLower(m.Name), a[0]) })
		if i < 0 {
			return s, fmt.Errorf("Maus %s ist nicht da", strings.ToUpper(a[0]))
		}
		if len(a) != 3 {
			return s, bad
		}
		m := s.Mice[i]
		n, err := number(a[2], 0, 100000)
		if err != nil {
			return s, err
		}
		switch a[1] {
		case "dpi":
			m, err = m.WithDPI(m.Active(), n)
		case "stage":
			m, err = m.WithActive(n - 1)
		case "rate":
			m, err = m.WithRate(n)
		default:
			err = bad
		}
		s.Mice[i] = m
		return s, err
	}
	if !s.HasBoard {
		return s, errors.New("Ace 68 GT ist nicht da")
	}
	b := s.Board
	at := mchose.Keys
	if (a[0] == "point" || a[0] == "rapid") && len(a) == 3 && strings.EqualFold(a[2], "wasd") {
		at, a = mchose.WASD, a[:2]
	}
	var err error
	switch {
	case a[0] == "light" && len(a) > 2 && a[1] == "color":
		var c keyboard.RGB
		c, err = keyboard.ParseColor(a[2])
		b = b.WithColor(c)
	case a[0] == "light" && len(a) == 3 && a[1] == "brightness":
		var n int
		n, err = number(a[2], 0, 100)
		b = b.WithBrightness(n)
	case a[0] == "light" && a[1] == "effect":
		name := strings.Join(a[2:], " ")
		var all []string
		for _, e := range mchose.Effects {
			if strings.EqualFold(e.Name, name) {
				s.Board = b.WithEffect(e.ID)
				return s, nil
			}
			all = append(all, e.Name)
		}
		err = fmt.Errorf("Effekte: %s", strings.Join(all, ", "))
	case a[0] == "point" && len(a) == 2:
		var n int
		if n, err = hundredths(a[1]); err == nil {
			b, err = b.WithPoint(at, n)
		}
	case a[0] == "rapid" && len(a) == 2:
		if on, e := onOff(a[1]); e == nil {
			b = b.WithRapidOn(at, on)
			break
		}
		var n int
		if n, err = hundredths(a[1]); err == nil {
			b, err = b.WithRapid(at, n)
			b = b.WithRapidOn(at, true)
		}
	case a[0] == "winlock" && len(a) == 2:
		var on bool
		if on, err = onOff(a[1]); err == nil {
			b = b.WithWinLock(on)
		}
	case a[0] == "rate" && len(a) == 2:
		var n int
		if n, err = number(a[1], 0, 100000); err == nil {
			b, err = b.WithRate(n)
		}
	default:
		err = bad
	}
	s.Board = b
	return s, err
}
