package storage

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/zond/juicemud/structs"
)

type lockContext struct {
	context.Context
	config *structs.ServerConfig
}

func (c lockContext) Now() time.Time                      { return time.Now() }
func (c lockContext) ServerConfig() *structs.ServerConfig { return c.config }

// stored puts an object in storage and returns the one storage keeps.
func stored(t *testing.T, s *Storage, id, location string, content ...string) *structs.Object {
	t.Helper()
	do := &structs.ObjectDO{ID: id, Location: location, SourcePath: "/x.js"}
	do.PostUnmarshal()
	for _, c := range content {
		do.Content[c] = true
	}
	o := &structs.Object{Unsafe: do}
	if err := s.UNSAFEEnsureObject(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	return o
}

// sideBySide runs each of the given a few thousand times, all at once,
// with two movers and two rooms "a" and "b" in storage. It fails if they
// are not done in time: they have then locked each other out, which in a
// server stops everything.
func sideBySide(t *testing.T, each ...func(s *Storage, turn int, first, second *structs.Object)) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s, err := New(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stored(t, s, "", "", "a", "b")
	stored(t, s, "a", "", "first", "second")
	stored(t, s, "b", "")
	first, second := stored(t, s, "first", "a"), stored(t, s, "second", "a")
	var wg sync.WaitGroup
	for _, f := range each {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for turn := range 5000 {
				f(s, turn, first, second)
			}
		}()
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		wg.Wait()
	}()
	select {
	case <-done:
		cancel()
		s.Close()
	case <-time.After(20 * time.Second):
		// The storage is left open: closing one that is locked up never
		// returns.
		t.Fatal("they never finished: two of them each hold what the other waits for")
	}
}

func moveFirst(s *Storage, turn int, first, _ *structs.Object) {
	s.MoveObject(context.Background(), first, []string{"b", "a"}[turn%2])
}

func moveSecond(s *Storage, turn int, _, second *structs.Object) {
	s.MoveObject(context.Background(), second, []string{"b", "a"}[turn%2])
}

// Letting go of an object tells storage it has changed. That must not
// need the object again: the one who moves holds it while it waits for
// storage.
func TestMovingWhileRollingDoesNotLockUp(t *testing.T) {
	ctx := lockContext{context.Background(), structs.NewServerConfig()}
	challenge := structs.Challenge{Skills: map[string]bool{"perception": true}, Level: 10}
	sideBySide(t, moveFirst, func(_ *Storage, _ int, first, _ *structs.Object) {
		challenge.Check(ctx, first, "target", nil)
	})
}

func TestMovingWhileSettingDoesNotLockUp(t *testing.T) {
	sideBySide(t, moveFirst, func(_ *Storage, turn int, first, _ *structs.Object) {
		first.SetLearning(turn%2 == 0)
	})
}

// A move lets go of the objects it held one at a time, so it tells
// storage of the first while it still holds the others.
func TestTwoMovingBetweenTheSameRoomsDoNotLockUp(t *testing.T) {
	sideBySide(t, moveFirst, moveSecond)
}

// What is in a room is read to load it while others walk in and out.
// This one only fails under -race: the reader must get its own copy.
func TestContentCanBeReadWhileThingsMove(t *testing.T) {
	sideBySide(t, moveFirst, func(s *Storage, _ int, first, _ *structs.Object) {
		room, err := s.AccessObject(context.Background(), "a", nil)
		if err != nil {
			t.Error(err)
			return
		}
		for range room.GetContent() {
		}
	})
}
