package structs

import (
	"strings"
	"testing"
)

// An object that grows between the reading of its size and the copy must
// not overrun the buffer.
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
