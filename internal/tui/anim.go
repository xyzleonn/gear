package tui

import (
	"math"

	"gear/internal/keyboard"
	"gear/internal/preset"
)

// moving nennt die Effekte, die sich bewegen. Die Vorschau ist angenaehert.
func moving(effect byte) bool {
	switch similar(effect) {
	case 0, 1, 2, 3, 4, 5:
		return false
	}
	return true
}

// similar nennt zu Effekten der Ace (ab 100) einen aehnlichen der RS6 Plus. Ohne
// Gegenstueck zeigt die Vorschau nur die Farbe.
func similar(effect byte) byte {
	if effect < 100 {
		return effect
	}
	if e, ok := map[byte]byte{101: 13, 104: 6, 106: 7, 110: 11, 113: 39, 115: 31}[effect]; ok {
		return e
	}
	return 2
}

func wave(v float64) float64 { return 0.5 + 0.5*math.Sin(2*math.Pi*v) }

// peak ist 1 bei d=0 und faellt bis zur Breite w auf 0.
func peak(d, w float64) float64 { return math.Max(0, 1-math.Abs(d)/w) }

func frac(v float64) float64 { return v - math.Floor(v) }

// noise ist eine feste Pseudozufallszahl je Taste und Schritt.
func noise(a, b int) float64 {
	return frac(math.Sin(float64(a)*12.9898+float64(b)*78.233) * 43758.5453)
}

// effectColor: Farbe einer Taste zur Zeit t in Sekunden.
func effectColor(l keyboard.Light, k keyboard.Key, t float64) keyboard.RGB {
	x, y := preset.Pos(k)
	base := keyboard.RGB(l.Color())
	t *= 0.25 + float64(l.Speed())/100
	dx, dy := (x-0.5)*3, y-0.5
	angle, dist := math.Atan2(dy, dx)/(2*math.Pi), math.Hypot(dx, dy)
	on := func(v float64) keyboard.RGB { return scale(base, 0.08+0.92*min(max(v, 0), 1)) }
	hue := func(v float64) keyboard.RGB { return hsv(frac(v), 1, 1) }
	switch l.Effect() {
	case 3:
		return on(peak(dist, 1.2))
	case 4:
		return hue(y * 0.8)
	case 5:
		return hue(x)
	case 6:
		return on(wave(t / 4))
	case 7:
		return on(wave(x*2 - t/2 + y*0.3))
	case 8:
		return on(peak(frac(t/3)*1.4-0.2-x, 0.18))
	case 9:
		return on(wave(angle*3 - t/3))
	case 11:
		return on(wave(angle + dist*0.7 - t/2))
	case 13:
		return hue(t / 8)
	case 14:
		return hue(x - t/4)
	case 19:
		return hue(angle + dist*0.4 - t/4)
	case 23:
		return hue(math.Abs(x-0.5)*2 + y*0.3 - t/4)
	case 25:
		if (k.Slot()+int(t*1.5))%2 == 0 {
			return keyboard.RGB{255, 20, 20}
		}
		return keyboard.RGB{20, 220, 40}
	case 26:
		return scale(hue(t/8), 0.08+0.92*wave(t/4))
	case 28:
		return scale(hue(x*0.5-t/6), 0.3+0.7*wave(y-t/3))
	case 30:
		return scale(keyboard.RGB{0, 255, 70}, 0.06+0.94*peak(frac(t/2+noise(k.Col, 1))*1.6-0.3-y, 0.4))
	case 31, 36, 39: // reagiert auf Tasten: Anschlaege werden nachgestellt
		n := int(t / 1.2)
		age := frac(t / 1.2)
		row := int(noise(n, 5) * float64(len(keyboard.Layout)))
		keys := keyboard.Layout[row]
		hit := keys[int(noise(n, 9)*float64(len(keys)))]
		hx, hy := preset.Pos(hit)
		switch {
		case l.Effect() == 31 && hit == k, l.Effect() == 36 && (hit.Row == k.Row || math.Abs(hx-x) < 0.04):
			return on(1 - age)
		case l.Effect() == 39:
			return on(peak(math.Hypot((hx-x)*3, hy-y)-age*2, 0.35) * (1 - age))
		}
		return on(0)
	}
	return base
}

func scale(c keyboard.RGB, f float64) keyboard.RGB {
	for i := range c {
		c[i] = byte(min(float64(c[i])*f, 255))
	}
	return c
}

func hsv(h, s, v float64) keyboard.RGB {
	f := func(n float64) byte {
		k := math.Mod(n+h*6, 6)
		return byte(255*(v-v*s*max(0, min(k, 4-k, 1))) + 0.5)
	}
	return keyboard.RGB{f(5), f(3), f(1)}
}

func toHSV(c keyboard.RGB) (h, s, v float64) {
	r, g, b := float64(c[0])/255, float64(c[1])/255, float64(c[2])/255
	v = max(r, g, b)
	d := v - min(r, g, b)
	if d == 0 {
		return 0, 0, v
	}
	switch v {
	case r:
		h = (g - b) / d
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return frac(h / 6), d / v, v
}
