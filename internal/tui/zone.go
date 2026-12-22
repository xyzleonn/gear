package tui

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// zones merkt sich, wo anklickbare Teile auf dem Bildschirm liegen. mark
// umschliesst sie mit unsichtbaren Marken, scan entfernt diese wieder.
type zones struct {
	ids   []string
	rects []rect
}

type rect struct {
	id       string
	y, x, to int
}

const zoneBase = 7000

var zoneMark = regexp.MustCompile(`\x1b\[(7\d{3})z`)

func (z *zones) reset() { z.ids, z.rects = z.ids[:0], z.rects[:0] }

func (z *zones) mark(id, s string) string {
	m := "\x1b[" + strconv.Itoa(zoneBase+len(z.ids)) + "z"
	z.ids = append(z.ids, id)
	return m + strings.ReplaceAll(s, "\n", m+"\n"+m) + m
}

func (z *zones) scan(s string) string {
	lines := strings.Split(s, "\n")
	for y, l := range lines {
		open := map[int]int{}
		x, last := 0, 0
		var out strings.Builder
		for _, m := range zoneMark.FindAllStringSubmatchIndex(l, -1) {
			part := l[last:m[0]]
			out.WriteString(part)
			x += ansi.StringWidth(part)
			last = m[1]
			n, _ := strconv.Atoi(l[m[2]:m[3]])
			if from, ok := open[n]; ok {
				z.rects = append(z.rects, rect{z.ids[n-zoneBase], y, from, x})
				delete(open, n)
			} else {
				open[n] = x
			}
		}
		out.WriteString(l[last:])
		lines[y] = out.String()
	}
	return strings.Join(lines, "\n")
}

// hit liefert die innerste Zone unter dem Punkt und die Lage darin (0 bis 1).
func (z *zones) hit(x, y int) (id string, at float64) {
	best := 1 << 30
	for _, r := range z.rects {
		if r.y == y && x >= r.x && x < r.to && r.to-r.x < best {
			best = r.to - r.x
			id, at = r.id, float64(x-r.x)/float64(max(best-1, 1))
		}
	}
	return id, at
}
