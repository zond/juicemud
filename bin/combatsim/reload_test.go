package main

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/zond/juicemud/structs"
)

// reloaded has every fighter of the battle, and everything they hold
// and wear, loaded anew: each object is a copy of what it was.
func (b *battle) reloaded(t *testing.T) {
	t.Helper()
	copied := func(o *structs.Object) *structs.Object {
		c, err := structs.Clone(o)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	for _, f := range b.all() {
		f.Object = copied(f.Object)
		for name, item := range f.items {
			fresh := copied(item)
			f.items[name] = fresh
			for part, held := range f.Held {
				if held == item {
					f.Held[part] = fresh
				}
			}
			for _, layers := range f.Worn {
				for i := range layers {
					if layers[i].Item == item {
						layers[i].Item = fresh
					}
				}
			}
		}
	}
}

// The fight keeps nothing of the objects from one call to the next, so
// every fight of the table is the same fight when all its objects are
// loaded anew before every call, down to the wear of what was used.
func TestEveryFightIsTheSameWithItsObjectsLoadedAnew(t *testing.T) {
	play := func(sc scenario, reload bool) (told string, worn bool) {
		var out bytes.Buffer
		b := muster(sc, rand.New(rand.NewPCG(1, 1)), &out)
		first := b.teams[0][0]
		fresh := func() {
			if reload {
				b.reloaded(t)
			}
		}
		for until := b.ctx.start.Add(fightLimit); !b.finished(); {
			fresh()
			if b.settle() {
				continue
			}
			fresh()
			at := b.fight.Next(b.ctx, b.cast)
			if at.IsZero() || at.After(until) {
				break
			}
			b.ctx.now = at
			fresh()
			b.saw(b.fight.Advance(b.ctx, b.cast, b.rng))
		}
		for _, lost := range first.wear() {
			worn = worn || lost > 0
		}
		return out.String() + fmt.Sprint(first.wear()), worn
	}
	worn := false
	for _, sc := range scenarios() {
		want, wore := play(sc, false)
		if got, _ := play(sc, true); got != want {
			t.Errorf("%s: with its objects loaded anew the fight went\n%s\nwant\n%s", sc.Name, got, want)
		}
		worn = worn || wore
	}
	if !worn {
		t.Fatalf("nothing was worn in any fight: the test shows nothing")
	}
}
