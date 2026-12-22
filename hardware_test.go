//go:build hardware

// Prueft jeden Schreibweg am echten Geraet und stellt danach alles zurueck:
// go test -tags hardware -run 'Tastatur$|Maus' -v .
// TestTastaturRate startet die Tastatur zweimal neu.
package main

import (
	"fmt"
	"testing"
	"time"

	"gear/internal/device"
	"gear/internal/keyboard"
)

func keepKeyboard(t *testing.T) keyboard.State {
	old, err := device.ReadKeyboard()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		now, err := device.ReadKeyboard()
		if err == nil {
			_, err = device.ApplyKeyboard(old, now)
		}
		if err != nil {
			t.Fatal("ZURÜCKSTELLEN FEHLGESCHLAGEN: ", err)
		}
		if now, err = device.ReadKeyboard(); err != nil || now != old {
			t.Fatal("Zustand nach dem Test weicht ab: ", err)
		}
		t.Log("Ausgangszustand vollständig wiederhergestellt")
	})
	return old
}

func TestTastatur(t *testing.T) {
	old := keepKeyboard(t)
	try := func(name string, change func(*keyboard.State)) {
		base, err := device.ReadKeyboard()
		if err != nil {
			t.Fatal(err)
		}
		s := base
		change(&s)
		if _, err := device.ApplyKeyboard(s, base); err != nil {
			t.Errorf("%s: %v", name, err)
		} else {
			t.Log(name, "ok")
		}
	}
	try("Tastenfarben und Effekt", func(s *keyboard.State) {
		for i := range s.Colors {
			s.Colors[i] = keyboard.RGB{byte(i * 3), 0, byte(255 - i*3)}
		}
		s.Light = s.Light.WithEffect(keyboard.EffectCustom)
	})
	time.Sleep(time.Second)
	try("Auslösepunkt", func(s *keyboard.State) { s.Travel[14] = old.Travel[14] + 100 })
	try("Rapid Trigger", func(s *keyboard.State) { s.Rapid[14].Press += 100; s.Rapid[14].On = !s.Rapid[14].On })
	try("Fn-Ebene", func(s *keyboard.State) { s.Keymap[1][14], _ = keyboard.ParseAction("stumm") })
	try("Win-Sperre", func(s *keyboard.State) { s.Extra = s.Extra.WithWinLock(!s.Extra.WinLock()) })
	for _, m := range []keyboard.SOCD{keyboard.SOCDOff, keyboard.SOCDFirst, keyboard.SOCDSecond, keyboard.SOCDNeutral, keyboard.SOCDLast, keyboard.SOCDOff} {
		try(fmt.Sprint("SOCD ", m), func(s *keyboard.State) { *s, _ = s.WithSOCD(31, 33, m) })
		s, err := device.ReadKeyboard()
		if err != nil || s.SOCD(31, 33) != m {
			t.Error("SOCD nicht übernommen", m, s.SOCD(31, 33), err)
		}
		t.Log("   A:", s.Travel[31], s.Rapid[31], " D:", s.Travel[33], s.Rapid[33])
	}
	try("A und D ohne SOCD", func(s *keyboard.State) {
		for _, i := range []int{31, 33} {
			s.Travel[i], s.Rapid[i] = 600, keyboard.Rapid{On: true, Press: 150, Release: 150}
		}
	})
	try("Totzonen", func(s *keyboard.State) { s.Extra.DeadTop += 20; s.Extra.DeadBottom += 30 })
}

func TestTastaturRate(t *testing.T) {
	base := keepKeyboard(t)
	s := base
	s.Extra.Rate = 4000
	if base.Extra.Rate == 4000 {
		s.Extra.Rate = 8000
	}
	start := time.Now()
	if _, err := device.ApplyKeyboard(s, base); err != nil {
		t.Fatal(err)
	}
	t.Log("Abtastrate ok, Dauer", time.Since(start).Round(100*time.Millisecond))
}

func TestMaus(t *testing.T) {
	old, err := device.ReadMouse()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := device.ApplyMouse(old); err != nil {
			t.Fatal("ZURÜCKSTELLEN FEHLGESCHLAGEN: ", err)
		}
		t.Log("Ausgangszustand vollständig wiederhergestellt")
	})
	s, _ := old.WithDPI(0, 450)
	s, _ = s.WithLiftOff(1.1)
	s, _ = s.WithRate(500)
	s, _ = s.WithDebounce(4)
	s, _ = s.WithSleep(600)
	s = s.WithMotionSync(!s.MotionSync()).WithRipple(!s.Ripple()).WithLineFix(!s.LineFix())
	s, _ = s.WithButton(4, "Rad hoch")
	if err := device.ApplyMouse(s); err != nil {
		t.Fatal(err)
	}
	t.Log("alle Mauswerte ok")
}
