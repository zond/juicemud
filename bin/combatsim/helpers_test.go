package main

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/zond/juicemud/structs"
)

// plan has the fight worked out anew at the time of the battle, and
// lets those who got clear go. It reports whether both teams are still
// there.
func (b *battle) plan() bool {
	b.fight.Changed()
	for {
		if len(b.teams[0]) == 0 || len(b.teams[1]) == 0 {
			return false
		}
		if !b.settle() {
			return true
		}
	}
}

// blow lands the blow of one part of a fighter now, and returns what
// was struck, if anything was.
func (b *battle) blow(attacker *fighter, key string) (structs.Struck, bool) {
	events := b.fight.Strike(b.ctx, b.cast, attacker.id(), key, b.rng)
	b.saw(events)
	for _, event := range events {
		if struck, ok := event.(structs.Struck); ok {
			return struck, true
		}
	}
	return structs.Struck{}, false
}

// strike lands the blow of one part of a fighter now.
func (b *battle) strike(attacker *fighter, key string) {
	b.blow(attacker, key)
}

// kill takes a fighter out of the fight as one who died.
func (b *battle) kill(f *fighter) {
	b.fight.Leave(b.ctx, b.cast, f.id())
	b.bury(f)
}

func (b *battle) all() []*fighter {
	return append(append([]*fighter{}, b.teams[0]...), b.teams[1]...)
}

func (b *battle) fighters(of []string) []*fighter {
	var result []*fighter
	for _, f := range of {
		result = append(result, b.of[f])
	}
	return result
}

func (b *battle) partner(f *fighter) *fighter { return b.of[b.fight.Partner(b.ctx, b.cast, f.id())] }
func (b *battle) holding(f *fighter) []*fighter {
	return b.fighters(b.fight.Holding(b.ctx, b.cast, f.id()))
}
func (b *battle) distance(x, y *fighter) float64 {
	return b.fight.Distance(b.ctx, x.id(), y.id())
}
func (b *battle) blows(f *fighter) map[string]structs.Swing { return b.fight.Blows(f.id()) }
func (b *battle) place(f *fighter) structs.Place            { return b.fight.Plane[f.id()] }
func (b *battle) at(f *fighter) structs.Point               { return b.fight.Plane.At(b.ctx, f.id()) }
func (b *battle) going(f *fighter) structs.Point            { return b.fight.Plane.Going(b.ctx, f.id()) }
func (b *battle) contested(f *fighter) bool                 { return b.fight.Plane.Contested(b.ctx, f.id()) }

// attacks says a fighter has an attack aimed at another: then they are
// among those who hold that one. It is only so within the simulator's
// margin of the attack's reach, and never for a missile.
func (b *battle) attacks(f, target *fighter) bool {
	return slices.Contains(b.holding(target), f)
}

// due is when a fighter's place says their movement is over: when what
// footwork decided for them ends, or else when they stop. It is no time
// for one who stands.
func (b *battle) due(f *fighter) time.Time {
	place := b.place(f)
	if !place.Contest.IsZero() {
		return place.Contest
	}
	return place.Until
}

// leads is the part a fighter leads with, and weapon their leading
// attack, as what they hold gives them: a fight works both out from the
// same.
func (b *battle) leads(f *fighter) string {
	attacks, _ := f.Object.Kit(b.ctx, f.Held, f.Worn, nil, f.Fighter.Uses)
	part, _ := f.Object.MainAttack(b.ctx, attacks)
	return part
}

func (b *battle) weapon(f *fighter) *structs.Attack {
	attacks, _ := f.Object.Kit(b.ctx, f.Held, f.Worn, nil, f.Fighter.Uses)
	attack := attacks[b.leads(f)]
	return &attack
}

// next is when the fight next needs attention, and whose blow lands
// then with which part, if one does.
func (b *battle) next() (time.Time, *fighter, string) {
	at := b.fight.Next(b.ctx, b.cast)
	for _, f := range b.all() {
		blows := b.blows(f)
		for _, key := range slices.Sorted(maps.Keys(blows)) {
			if blows[key].Lands.Equal(at) {
				return at, f, key
			}
		}
	}
	return at, nil, ""
}

// struckBy plays the fight until a blow of a fighter lands or falls
// short, and returns it. The fight is not settled after it.
func (b *battle) struckBy(t *testing.T, attacker *fighter) structs.Struck {
	t.Helper()
	for range 1000 {
		if b.settle() {
			continue
		}
		at := b.fight.Next(b.ctx, b.cast)
		if at.IsZero() {
			break
		}
		b.ctx.now = at
		events := b.fight.Advance(b.ctx, b.cast, b.rng)
		b.saw(events)
		for _, event := range events {
			if struck, ok := event.(structs.Struck); ok && struck.Attacker == attacker.id() {
				return struck
			}
		}
	}
	t.Fatalf("no blow of %s landed or fell short", attacker.Name)
	return structs.Struck{}
}

// ran plays the fight to its end, like run, and returns where each
// fighter was on the plane when they were last on it.
func (b *battle) ran() map[*fighter]structs.Point {
	last := map[*fighter]structs.Point{}
	for !b.finished() {
		for _, f := range b.all() {
			if _, on := b.fight.Plane[f.id()]; on {
				last[f] = b.at(f)
			}
		}
		if !b.step(b.ctx.start.Add(fightLimit)) {
			break
		}
	}
	return last
}

// retarget has a part of a fighter aim at a target from when the fight
// is next worked out.
func (f *fighter) retarget(key string, target *fighter) {
	f.targets[key] = target
}

// out makes a fighter pass out.
func out(f *fighter) {
	f.Object.Unsafe.BodyParts = map[string]structs.BodyPartState{"head": {Damage: 10 * f.Health}}
}
