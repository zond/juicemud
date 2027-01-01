package main

import (
	"maps"
	"slices"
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

// strike lands the blow of one part of a fighter now.
func (b *battle) strike(attacker *fighter, key string) {
	b.saw(b.fight.Strike(b.ctx, b.cast, attacker.id(), key, b.rng))
}

// kill takes a fighter out of the fight as one who died.
func (b *battle) kill(f *fighter) {
	b.fight.Leave(b.cast, f.id())
	b.bury(f)
}

// horizon is when the fight next needs attention if no blow lands
// first.
func (b *battle) horizon() time.Time {
	blows := map[*fighter]map[string]structs.Swing{}
	for _, f := range b.all() {
		blows[f], f.Blows = f.Blows, nil
	}
	at := b.fight.Next(b.ctx, b.cast)
	for f, was := range blows {
		f.Blows = was
	}
	return at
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
func (b *battle) pursuers(f *fighter) []*fighter {
	return b.fighters(b.fight.Pursuers(b.ctx, b.cast, f.id()))
}
func (b *battle) distance(x, y *fighter) float64 {
	return b.fight.Distance(b.ctx, x.id(), y.id())
}
func (b *battle) turn(f *fighter) float64 { return b.fight.Turn(b.ctx, b.cast, f.id()) }

// lead is the fighter's leading attack.
func (f *fighter) lead() *structs.Attack {
	attack := f.Attacks[f.Lead]
	return &attack
}

// steer has everybody's movement worked out where it must be. It is
// done with the rest of the working out.
func (b *battle) steer() { b.plan() }

// next is when the fight next needs attention, and whose blow lands
// then with which part, if one does.
func (b *battle) next() (time.Time, *fighter, string) {
	at := b.fight.Next(b.ctx, b.cast)
	for _, f := range b.all() {
		for _, key := range slices.Sorted(maps.Keys(f.Blows)) {
			if f.Blows[key].Lands.Equal(at) {
				return at, f, key
			}
		}
	}
	return at, nil, ""
}

// walked has the fight look at the present with no blow landing.
func (b *battle) walked() {
	b.plan()
	blows := map[*fighter]map[string]structs.Swing{}
	for _, f := range b.all() {
		blows[f], f.Blows = f.Blows, nil
	}
	b.saw(b.fight.Advance(b.ctx, b.cast, b.rng))
	for f, was := range blows {
		f.Blows = was
	}
}

// turnTo has a part of a fighter aimed at a target, as if the fight
// had been worked out for it.
func (f *fighter) turnTo(key string, target *fighter) {
	f.targets[key] = target
	f.Aims[key], f.Targets[key] = target.id(), target.id()
}

// out makes a fighter pass out.
func out(f *fighter) {
	f.Object.Unsafe.BodyParts = map[string]structs.BodyPartState{"head": {Damage: 10 * f.Health}}
}

// footing is what a fighter wants of the distance to an opponent now at
// distance, and whether they move for them.
func (b *battle) footing(f, opponent *fighter, distance float64) (structs.Footing, bool) {
	return b.fight.Footing(b.ctx, b.cast, f.id(), opponent.id(), distance)
}
