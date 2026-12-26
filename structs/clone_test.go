package structs

import (
	"strings"
	"testing"
)

// Clone used to read the size and then copy in two separate steps, so an
// object that grew in between overran the buffer and panicked.
func TestCloneWhileObjectChanges(t *testing.T) {
	o := &Object{Unsafe: &ObjectDO{}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 20000 {
			o.SetState(strings.Repeat("x", i%500))
		}
	}()
	for {
		select {
		case <-done:
			return
		default:
		}
		if _, err := Clone(o); err != nil {
			t.Fatal(err)
		}
	}
}
