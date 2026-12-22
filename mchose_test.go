package main

import (
	"strings"
	"testing"

	"gear/internal/mchose"
)

func TestMchoseChange(t *testing.T) {
	var s mchose.State
	s.HasBoard, s.N = true, 1
	s.Mice[0] = mchose.Mouse{Name: "L7 Pro", Wired: true, MaxDPI: 26000}
	s.Mice[0].Set[16] = 6
	do := func(line string) mchose.State {
		t.Helper()
		n, err := mchoseChange(s, strings.Fields(line))
		if err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		return n
	}
	if n := do("point 1,2 wasd"); n.Board.Point(22) != 120 || n.Board.Point(0) == 120 {
		t.Error("point wasd")
	}
	if n := do("rapid 0.15"); n.Board.Rapid(5) != 15 || !n.Board.RapidOn(5) {
		t.Error("rapid")
	}
	if n := do("light effect Atmen"); n.Board.Effect() != 4 {
		t.Error("effect")
	}
	if n := do("light color ff0000"); n.Board.Color().String() != "#ff0000" {
		t.Error("color")
	}
	if n := do("l7 stage 3"); n.Mice[0].Active() != 2 {
		t.Error("stage")
	}
	for _, bad := range []string{"point 5", "point", "rapid 0.01", "rate 16000", "a7 dpi 800", "l7 dpi 30000", "l7 dpi", "light effect x", "light color rot2", "x y"} {
		if _, err := mchoseChange(s, strings.Fields(bad)); err == nil {
			t.Errorf("%q angenommen", bad)
		}
	}
}
