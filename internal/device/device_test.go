package device

import (
	"errors"
	"fmt"
	"testing"

	"gear/internal/hidraw"
)

func TestMissingKeyboardIsFineWithAnother(t *testing.T) {
	gone := wrap("Tastatur", fmt.Errorf("Gerät %w", hidraw.ErrNotFound))
	broken := errors.New("kaputt")
	for _, c := range []struct {
		rs, ace error
		hasAce  bool
		done    int
		bad     bool
	}{
		{nil, nil, true, 2, false},
		{gone, nil, true, 1, false},
		{nil, nil, false, 1, false},
		{gone, nil, false, 0, true},
		{broken, nil, true, 1, true},
		{nil, broken, true, 1, true},
		{gone, broken, true, 0, true},
	} {
		done, err := keyboards(c.rs, c.ace, c.hasAce)
		if len(done) != c.done || (err != nil) != c.bad {
			t.Errorf("%+v: %v %v", c, done, err)
		}
	}
}
