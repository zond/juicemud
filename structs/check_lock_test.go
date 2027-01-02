package structs

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// hidden is an object with some descriptions that take a skill to see.
func hidden(id string) *Object {
	challenge := Challenge{Skills: map[string]bool{"perception": true}, Level: 10}
	return &Object{Unsafe: &ObjectDO{
		ID: id,
		Descriptions: []Description{
			{Short: "a plain thing"},
			{Short: "a hidden thing", Challenge: challenge},
			{Short: "another hidden thing", Challenge: challenge},
		},
		Exits: []Exit{{Destination: "elsewhere", Descriptions: []Description{{Short: "a hidden door", Challenge: challenge}}}},
	}}
}

// looker is one who can roll for what hidden hides.
func looker(id string) *Object {
	return &Object{Unsafe: &ObjectDO{
		ID:     id,
		Skills: map[string]Skill{"perception": {Name: "perception", Practical: 10, Theoretical: 10}},
	}}
}

// within fails the test if f has not returned in a few seconds: a lock
// taken twice by one goroutine never returns.
func within(t *testing.T, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not return: something locks an object it already holds", what)
	}
}

// A roll writes to the one who rolls. Events and connections look for
// the same viewer side by side, so every way of looking must take the
// viewer for its rolls: run with -race, and without the lock it is a
// concurrent map write that stops the process.
func TestManyCanLookForOneViewerAtOnce(t *testing.T) {
	ctx := newTestContext(NewServerConfig(), time.Unix(1000, 0))
	viewer, target := looker("viewer"), hidden("target")
	room := &Location{Container: hidden("room"), Content: Content{"viewer": viewer, "target": target}}
	challenge := Challenge{Skills: map[string]bool{"perception": true}, Level: 10}
	looks := map[string]func(){
		"Object.Filter": func() {
			if _, err := target.Filter(ctx, viewer); err != nil {
				t.Error(err)
			}
		},
		"Location.Filter": func() {
			if _, err := room.Filter(ctx, viewer); err != nil {
				t.Error(err)
			}
		},
		"Location.Observers": func() {
			for range room.Observers(ctx, "target", challenge) {
			}
		},
		"Location.Detections": func() {
			for _, err := range room.Detections(ctx, target, Perspective{Here: true}) {
				if err != nil {
					t.Error(err)
				}
			}
		},
		"Challenge.Check":            func() { challenge.Check(ctx, viewer, "target", nil) },
		"Challenge.CheckWithDetails": func() { challenge.CheckWithDetails(ctx, viewer, "target") },
	}
	within(t, "looking for one viewer from many places", func() {
		var wg sync.WaitGroup
		for _, look := range looks {
			for range 8 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for range 50 {
						look()
					}
				}()
			}
		}
		wg.Wait()
	})
}

// Storage saves an object when it is unlocked. A roll made without the
// lock trains a skill that is then never saved.
func TestWhatALookTrainsIsSaved(t *testing.T) {
	ctx := newTestContext(NewServerConfig(), time.Unix(1000, 0))
	challenge := Challenge{Skills: map[string]bool{"perception": true}, Level: 10}
	for name, look := range map[string]func(viewer *Object){
		"Object.Filter": func(viewer *Object) {
			if _, err := hidden("target").Filter(ctx, viewer); err != nil {
				t.Error(err)
			}
		},
		"Challenge.Check":            func(viewer *Object) { challenge.Check(ctx, viewer, "target", nil) },
		"Challenge.CheckWithDetails": func(viewer *Object) { challenge.CheckWithDetails(ctx, viewer, "target") },
	} {
		viewer := looker("viewer")
		var saved atomic.Int32
		var used uint64
		viewer.PostUnlock = func(o *Object) {
			saved.Add(1)
			used = o.Unsafe.Skills["perception"].LastUsedAt
		}
		look(viewer)
		if saved.Load() == 0 || used == 0 {
			t.Errorf("%s: the viewer was unlocked %d times after rolling, with the skill last used at %d: want the roll stored and the viewer then unlocked", name, saved.Load(), used)
		}
	}
}

// One who looks at themselves, or at the room they are in and are the
// container of, is both the viewer and what is looked at: the copy is
// taken and let go before the viewer is taken for the roll.
func TestOneCanLookAtThemselves(t *testing.T) {
	ctx := newTestContext(NewServerConfig(), time.Unix(1000, 0))
	viewer := hidden("viewer")
	viewer.Unsafe.Skills = looker("viewer").Unsafe.Skills
	within(t, "looking at oneself", func() {
		filtered, err := viewer.Filter(ctx, viewer)
		if err != nil {
			t.Fatal(err)
		}
		if len(filtered.GetDescriptions()) == 0 {
			t.Error("one who looks at themselves sees nothing, not even what takes no skill")
		}
		room := &Location{Container: viewer, Content: Content{"other": hidden("other")}}
		if _, err := room.Filter(ctx, viewer); err != nil {
			t.Fatal(err)
		}
	})
}

// What a getter returns is read after the lock is let go, while a roll
// or a move writes to the object: it has to be the caller's own.
func TestAGetterHandsOutACopy(t *testing.T) {
	ctx := newTestContext(NewServerConfig(), time.Unix(1000, 0))
	viewer := looker("viewer")
	viewer.Unsafe.Content = map[string]bool{"a": true}
	viewer.Unsafe.Descriptions = []Description{{Short: "one"}}

	skills, content, descriptions := viewer.GetSkills(), viewer.GetContent(), viewer.GetDescriptions()
	delete(skills, "perception")
	content["b"] = true
	descriptions[0].Short = "another"
	if _, found := viewer.Unsafe.Skills["perception"]; !found {
		t.Error("the getter of a map of skills gave out the object's own map")
	}
	if viewer.Unsafe.Content["b"] {
		t.Error("the getter of a map of content gave out the object's own map")
	}
	if got := viewer.Unsafe.Descriptions[0].Short; got != "one" {
		t.Errorf("the getter of a list gave out the object's own list: it now says %q", got)
	}

	challenge := Challenge{Skills: map[string]bool{"perception": true, "smell": true}, Level: 10}
	within(t, "reading skills while they are rolled", func() {
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			for range 2000 {
				challenge.Check(ctx, viewer, "target", nil)
			}
		}()
		go func() {
			defer wg.Done()
			for range 2000 {
				for range viewer.GetSkills() {
				}
			}
		}()
		wg.Wait()
	})
}

// Every walk through an exit nobody guards asks for a check: it must not
// mark the walker as changed.
func TestNoChallengeTouchesNobody(t *testing.T) {
	ctx := newTestContext(NewServerConfig(), time.Unix(1000, 0))
	viewer := looker("viewer")
	viewer.PostUnlock = func(*Object) { t.Error("a check of no challenge let go of the one checked") }
	open := Challenge{}
	if got := open.Check(ctx, viewer, "target", nil); got != 1 {
		t.Errorf("Check of no challenge: %v, want 1", got)
	}
	if got, blamed := open.CheckWithDetails(ctx, viewer, "target"); got != 1 || blamed != "" {
		t.Errorf("CheckWithDetails of no challenge: %v blaming %q, want 1 and nobody", got, blamed)
	}
}

// An object built in Go has no map of skills until something makes one.
func TestOneWithNoSkillMapCanRoll(t *testing.T) {
	ctx := newTestContext(NewServerConfig(), time.Unix(1000, 0))
	bare := &Object{Unsafe: &ObjectDO{ID: "bare"}}
	challenge := Challenge{Skills: map[string]bool{"perception": true}, Level: 10}
	challenge.Check(ctx, bare, "target", nil)
	if _, found := bare.Unsafe.Skills["perception"]; !found {
		t.Error("the roll was not stored in the skills of one that had none")
	}
}
