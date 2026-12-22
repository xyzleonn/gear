package mchose

import (
	"errors"

	"gear/internal/keyboard"
)

// SOCD steht in der Belegung: Taste = {148, Eintrag in Pairs, Platz des
// Partners}. Der Eintrag nennt die eigene Taste und die des Partners. Der Modus
// steckt in den oberen Bits von Byte 1 der Ausloesewerte; gear laesst ihn, wie
// er in der MCHOSE-Software gewaehlt wurde.
const (
	pairCount = 32

	typeKey  = 16
	typeMT   = 146 // 146 bis 149 benutzen Eintraege in Pairs
	typeSOCD = 148
	typeLast = 149
)

var (
	slotA, slotD = order[2][1], order[2][3]
	plainA       = [3]byte{typeKey, 0, 0x04}
	plainD       = [3]byte{typeKey, 0, 0x07}
)

func (b *Board) action(slot int) *[3]byte { return (*[3]byte)(b.Map[0][3*slot:]) }
func (b *Board) pair(i int) *[6]byte      { return (*[6]byte)(b.Pairs[6*i:]) }

// SOCD: A oder D gehoert zu einem SOCD-Paar.
func (b Board) SOCD() bool {
	return b.action(slotA)[0] == typeSOCD || b.action(slotD)[0] == typeSOCD
}

// WithSOCD schaltet SOCD fuer A und D. Andere Sonderbelegungen bleiben.
func (b Board) WithSOCD(on bool) (Board, error) {
	if on == b.SOCD() {
		return b, nil
	}
	old := b
	if !on {
		for _, s := range []int{slotA, slotD} {
			for a := b.action(s); a[0] == typeSOCD; { // Taste, danach ihr Partner
				i, partner := int(a[1]), int(a[2])
				if i >= pairCount || partner >= slots || b.pair(i)[0] != typeKey {
					return old, errors.New("SOCD ist unbekannt gespeichert, bitte in der MCHOSE-Software ausschalten")
				}
				copy(a[:], b.pair(i)[:3])
				*b.pair(i) = [6]byte{}
				a = b.action(partner)
			}
		}
		return b, nil
	}
	if *b.action(slotA) != plainA || *b.action(slotD) != plainD {
		return old, errors.New("A oder D ist auf der Ace anders belegt, SOCD geht so nicht")
	}
	var used [pairCount]bool
	for _, l := range b.Map {
		for i := 0; i < len(l); i += 3 {
			if l[i] >= typeMT && l[i] <= typeLast && l[i+1] < pairCount {
				used[l[i+1]] = true
			}
		}
	}
	var free []int
	for i, u := range used {
		if !u {
			free = append(free, i)
		}
	}
	if len(free) < 2 {
		return old, errors.New("auf der Ace ist kein Platz für ein weiteres Tastenpaar")
	}
	x, y := free[0], free[1]
	*b.pair(x) = [6]byte{plainA[0], plainA[1], plainA[2], plainD[0], plainD[1], plainD[2]}
	*b.pair(y) = [6]byte{plainD[0], plainD[1], plainD[2], plainA[0], plainA[1], plainA[2]}
	*b.action(slotA) = [3]byte{typeSOCD, byte(x), byte(slotD)}
	*b.action(slotD) = [3]byte{typeSOCD, byte(y), byte(slotA)}
	return b, nil
}

func (b Board) WinLock() bool { return b.Set[6]&1 != 0 }
func (b Board) WithWinLock(on bool) Board {
	b.Set[6] &^= 1
	if on {
		b.Set[6] |= 1
	}
	return b
}

// leds sind die Farbplaetze unter der Taste, unter der Leertaste mehrere.
func leds(slot int) []int {
	if slot == order[4][3] {
		return []int{slot, 82, 83, 84, 85}
	}
	return []int{slot}
}

// WithKeyColor faerbt eine Taste, sichtbar mit EffectCustom.
func (b Board) WithKeyColor(slot int, c keyboard.RGB) Board {
	for _, i := range leds(slot) {
		copy(b.Colors[3*i:], c[:])
	}
	return b
}

func (b Board) KeyColor(slot int) keyboard.RGB { return keyboard.RGB(b.Colors[3*slot : 3*slot+3]) }
