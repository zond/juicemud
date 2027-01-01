package main

import (
	"io"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/zond/juicemud/structs"
)

// bearings are the ways from a fighter to others, in turns of the full
// circle anticlockwise from the first of them, sorted.
func (b *battle) bearings(from *fighter, to ...*fighter) []float64 {
	way := func(f *fighter) float64 {
		to := b.fight.Plane.Way(b.ctx, from.Object.Unsafe.ID, f.Object.Unsafe.ID)
		return math.Atan2(to.Y, to.X)
	}
	var turns []float64
	for _, f := range to {
		turn := math.Mod(way(f)-way(to[0]), 2*math.Pi) / (2 * math.Pi)
		if turn < 0 {
			turn++
		}
		turns = append(turns, turn)
	}
	slices.Sort(turns)
	return turns
}

// fought runs a battle for a time, or until it is over.
func (b *battle) fought(t *testing.T, lasting time.Duration) {
	t.Helper()
	until := b.ctx.now.Add(lasting)
	b.fight.Changed()
	for !b.finished() && b.step(until) {
	}
	if len(b.teams[0]) > 0 && len(b.teams[1]) > 0 {
		b.ctx.now = until
	}
}

// hardy makes a side too healthy to go down in a short fight.
func hardy(s *side) { s.Health = 1e6 }

// stuck is hardy without feet that work: what disables a part goes by
// the health of the body, so noFeet does not do it for one so healthy.
func stuck(s *side) {
	hardy(s)
	s.Hurt = map[string]float32{"leftFoot": 1e7, "rightFoot": 1e7}
}

// A team comes in side by side: each as far from the enemy as the fight
// starts at, and a metre round them from the last.
func TestTeamMatesComeOntoThePlaneSideBySide(t *testing.T) {
	for name, c := range map[string]struct {
		sc   scenario
		team int
	}{
		"three against one":               {scenario{A: person("A", 10), B: person("B", 10), Allies: 3}, 0},
		"one against three":               {scenario{A: person("A", 10), B: person("B", 10), Abreast: 3}, 1},
		"three against one, from 30 m":    {scenario{A: person("A", 10), B: person("B", 10), Allies: 3, Start: 30}, 0},
		"three archers against one, 30 m": {scenario{A: with(person("A", 10), holding("bow", "bow")), B: person("B", 10), Allies: 3, Start: 30}, 0},
	} {
		b := mustered(t, c.sc)
		start := b.apart()
		mates, enemy := b.teams[c.team], b.teams[1-c.team][0]
		if len(mates) != 3 {
			t.Fatalf("%s: the team is %v, want three", name, len(mates))
		}
		for i, mate := range mates {
			if got := b.distance(mate, enemy); math.Abs(got-start) > 1e-9 {
				t.Errorf("%s: the %v. of the team came in %v m from the enemy, want %v", name, i+1, got, start)
			}
			// Their own side of the enemy is up the X axis for the first
			// team and down it for the second.
			if got := b.at(mate).X - b.at(enemy).X; got*float64(1-2*c.team) <= 0 {
				t.Errorf("%s: the %v. of the team came in %v m up the X axis from the enemy, want on the side of their team", name, i+1, got)
			}
			if i == 0 {
				continue
			}
			if got := b.distance(mate, mates[i-1]); got < 0.9 || got > 1.01 {
				t.Errorf("%s: the %v. of the team came in %v m from the one before, want a metre", name, i+1, got)
			}
		}
		if got := b.distance(mates[2], mates[0]); got < 1.8 {
			t.Errorf("%s: the third of the team came in %v m from the first, want two metres", name, got)
		}
	}
}

// One whose target is not on the plane yet comes in facing one of the
// target's team who is, next to their own, and the target then comes in
// facing them: nobody comes in on top of another, and each stands nearer
// their own team than the enemy is.
func TestATeamComesOntoThePlaneTogetherAndTheDeadLeaveIt(t *testing.T) {
	ctx := &simContext{config: structs.NewServerConfig(), now: time.Unix(1000, 0)}
	b := newBattle(scenario{A: side{Name: "A"}, B: side{Name: "B"}, Allies: 2, Abreast: 2}, ctx, rand.New(rand.NewPCG(1, 1)), io.Discard)
	a1, a2, b1, b2 := b.teams[0][0], b.teams[0][1], b.teams[1][0], b.teams[1][1]
	// Each comes in to fight one who is not on the plane yet.
	b.enter(ctx, a1.id(), b1.id())
	b.enter(ctx, a2.id(), b2.id())
	b.enter(ctx, b2.id(), a2.id())
	start := structs.DefaultCombatRules().Start
	apart := func(x, y *fighter) float64 {
		return b.fight.Plane.Distance(b.ctx, x.Object.Unsafe.ID, y.Object.Unsafe.ID)
	}
	if len(b.fight.Plane) != 4 || apart(a1, b1) != start || apart(a2, b1) != start || math.Abs(apart(b2, a2)-start) > 1e-9 {
		t.Errorf("two against two came onto the plane as %+v, want each %v m from the enemy they came in facing", b.fight.Plane, start)
	}
	for _, mates := range b.teams {
		if got := apart(mates[0], mates[1]); got < 0.9 || got >= start {
			t.Errorf("two of a team came onto the plane %v m apart, want side by side: %+v", got, b.fight.Plane)
		}
	}
	b.kill(a1)
	if _, found := b.fight.Plane["A"]; found {
		t.Errorf("the dead are still on the plane")
	}
}

// Attackers of one opponent get round them as the fight goes on: after a
// few seconds they stand about evenly round, at their distance.
func TestAttackersOfOneEndUpRoundThem(t *testing.T) {
	for name, c := range map[string]struct {
		target side
		allies int
	}{
		"two, on one who moves":    {person("B", 10), 2},
		"two, on one who cannot":   {with(person("B", 10), stuck), 2},
		"three, on one who moves":  {person("B", 10), 3},
		"three, on one who cannot": {with(person("B", 10), stuck), 3},
		"three, on one far better": {person("B", 40), 3},
	} {
		b := mustered(t, scenario{A: with(person("A", 10), hardy), B: with(c.target, hardy), Allies: c.allies})
		target := b.teams[1][0]
		if got := b.bearings(target, b.teams[0]...); got[len(got)-1] > 0.15 {
			t.Fatalf("%s: the attackers come in %v of a turn round the target: the test shows nothing", name, got)
		}
		b.fought(t, 5*time.Second)
		if len(b.teams[0]) != c.allies || len(b.teams[1]) != 1 {
			t.Fatalf("%s: after 5 s %v attackers and %v targets are left: the test shows nothing", name, len(b.teams[0]), len(b.teams[1]))
		}
		even := 1 / float64(c.allies)
		turns := append(b.bearings(target, b.teams[0]...), 1)
		for i, turn := range turns[1:] {
			if got := turn - turns[i]; math.Abs(got-even) > 0.07 {
				t.Errorf("%s: after 5 s the attackers are %.3f of a turn round the target, want each %.3f from the next", name, turns[:c.allies], even)
				break
			}
		}
		for _, f := range b.teams[0] {
			if got, want := b.distance(f, target), b.weapon(f).Distance; math.Abs(got-want) > 0.3 {
				t.Errorf("%s: after 5 s %s is %v m from the target, want about their distance of %v", name, f.Name, got, want)
			}
		}
		// One of them is the one the target moves for, and so looks at.
		if faced := b.partner(target); !slices.Contains(b.teams[0], faced) {
			t.Errorf("%s: after 5 s the target moves for %v, want for one of the attackers", name, faced)
		}
	}
}

// The one the opponent moves for stays in front of them, and the other
// goes all the way round to the far side, whichever of the three the
// movement is worked out from.
func TestTheOneInFrontStaysAndTheOtherGetsRound(t *testing.T) {
	for name, sc := range map[string]scenario{
		"two on the side of B": {A: with(person("A", 10), hardy), B: with(person("B", 10), hardy), Abreast: 2},
		"two on the side of A": {A: with(person("A", 10), hardy), B: with(person("B", 10), hardy), Allies: 2},
	} {
		var two []*fighter
		var one *fighter
		var best float64
		b := arranged(t, sc, func(b *battle) {
			two, one = b.teams[1], b.teams[0][0]
			if sc.Allies == 2 {
				two, one = b.teams[0], b.teams[1][0]
			}
			// The two stand at their distance from the one, half a radian
			// apart.
			best = b.weapon(two[0]).Distance
			b.stand(one, 0)
			b.stand(two[0], best)
			b.put(two[1], structs.Point{X: best * math.Cos(0.5), Y: best * math.Sin(0.5)})
			one.retarget(b.leads(one), two[0])
		})
		if b.partner(one) != two[0] || b.partner(two[0]) != one || b.partner(two[1]) != one {
			t.Fatalf("%s: the three do not move for each other as the test wants", name)
		}
		for _, f := range []*fighter{one, two[0]} {
			if got := b.fight.Plane[f.Object.Unsafe.ID].Velocity; got != (structs.Point{}) {
				t.Errorf("%s: %s, of the two who have each other in front, goes at %+v, want to stand", name, f.Name, got)
			}
		}
		// Straight for the far side: the place half a turn round from the
		// one in front.
		got := b.fight.Plane[two[1].Object.Unsafe.ID].Velocity
		want := structs.Point{X: -best - best*math.Cos(0.5), Y: -best * math.Sin(0.5)}
		if speed := math.Hypot(got.X, got.Y); speed < 1 || math.Abs(got.X*want.Y-got.Y*want.X) > 1e-9*speed || got.X*want.X+got.Y*want.Y <= 0 {
			t.Errorf("%s: the one not in front goes at %+v, want straight for the far side, along %+v", name, got, want)
		}
		b.fought(t, 3*time.Second)
		if got := b.bearings(one, two...); len(b.teams[0])+len(b.teams[1]) != 3 || math.Abs(got[1]-0.5) > 0.05 {
			t.Errorf("%s: after 3 s the two are %.3f of a turn round the one, want opposite each other", name, got)
		}
	}
}

// between is a battle of one who flees with a swordsman who cannot
// follow on either side, 3 m off: out of reach, and not clear.
func between(t *testing.T) (b *battle, a, first, second *fighter) {
	t.Helper()
	b = arranged(t, scenario{A: with(person("A", 10), fleer), B: with(person("B", 10), noFeet), Abreast: 2}, func(b *battle) {
		a, first, second = b.teams[0][0], b.teams[1][0], b.teams[1][1]
		b.stand(a, 0)
		b.stand(first, 3)
		b.stand(second, -3)
	})
	if len(b.teams[0]) != 1 || len(b.holding(a)) != 2 {
		t.Fatalf("one who flees between two swordsmen is held by %v", len(b.holding(a)))
	}
	return b, a, first, second
}

// One who flees with a pursuer on either side runs out between them,
// and not into one of them.
func TestOneWhoFleesBetweenTwoRunsOutSideways(t *testing.T) {
	b, a, first, second := between(t)
	if got := b.partner(a); got != first {
		t.Fatalf("one who flees between two as near runs from %s, want the first", got.Name)
	}
	// The pursuers are a half turn apart, so both gaps are as wide: the
	// one anticlockwise from the pursuer they run from is taken, which
	// from one up the X axis is up the Y axis.
	velocity := b.fight.Plane[a.Object.Unsafe.ID].Velocity
	if velocity.Y <= 0 || math.Abs(velocity.X) > 1e-9 {
		t.Errorf("one who flees between two up and down the X axis goes at %+v, want up the Y axis", velocity)
	}
	// With one of them out of the fight it is straight away from the
	// other, from when their movement is next worked out.
	b.kill(second)
	began := b.ctx.now
	for range 3 {
		if b.place(a).Since != began {
			break
		}
		b.plan()
		b.ctx.now = b.fight.Next(b.ctx, b.cast)
		b.saw(b.fight.Advance(b.ctx, b.cast, b.rng))
		b.plan()
	}
	away, got := b.fight.Plane.Way(b.ctx, first.id(), a.id()), b.place(a).Velocity
	if b.place(a).Since == began || got.X*away.X+got.Y*away.Y <= 0 || math.Abs(got.X*away.Y-got.Y*away.X) > 1e-9 {
		t.Errorf("one who flees from one %+v off goes at %+v, set moving %v after the other left; want straight away from them", away, got, b.place(a).Since.Sub(began))
	}

	b, a, first, second = between(t)
	last := b.ran()
	if b.escaped[0] != 1 || b.result.Duration > time.Minute {
		t.Fatalf("one who flees between two who cannot follow: %v got away, after %v", b.escaped[0], b.result.Duration)
	}
	// They are as far from the one as from the other, and never came
	// nearer either than they began.
	if one, other := math.Hypot(last[a].X-last[first].X, last[a].Y-last[first].Y), math.Hypot(last[a].X-last[second].X, last[a].Y-last[second].Y); math.Abs(one-other) > 0.01 || one < 20 {
		t.Errorf("one who fled from between two was let go %v m from the one and %v m from the other, want as far from both", one, other)
	}
}

// The turn of one who flees is taken also when their movement is worked
// out from the side of the pursuer they are a pair with.
func TestOneWhoFleesTakesTheirTurnWhenThePursuerIsWorkedOutFirst(t *testing.T) {
	b := arranged(t, scenario{A: person("A", 10), B: with(person("B", 10), fleer), Allies: 2}, func(b *battle) {
		b.stand(b.teams[1][0], 0)
		b.stand(b.teams[0][0], 3)
		b.stand(b.teams[0][1], -3)
	})
	runner, first := b.teams[1][0], b.teams[0][0]
	if b.partner(runner) != first || b.partner(first) != runner || b.contested(runner) {
		t.Fatalf("the one fleeing and the first pursuer are no pair as the test wants: they move for %v and %v, with footwork deciding: %v", b.partner(runner), b.partner(first), b.contested(runner))
	}
	if got := b.fight.Plane[runner.Object.Unsafe.ID].Velocity; got.Y < 1 || math.Abs(got.X) > 1e-9 {
		t.Errorf("one who flees between two up and down the X axis goes at %+v, want up the Y axis", got)
	}
}

// One who backs off among several pursuers is nearest now the one and
// now the other. They pick whom to run from once a step, so their
// movement is not worked out over and over in no time: in 40 fights of
// a minute hardly an event comes a tenth of a millisecond after the one
// before. With a new pick at every look it is more than ten times as
// many.
func TestOneWhoFleesFromThreeIsNotWorkedOutOverAndOver(t *testing.T) {
	sc := scenario{A: with(person("A", 10), fleer), B: person("B", 10), Abreast: 3}
	events, quick := 0, 0
	for seed := uint64(1); seed <= 40; seed++ {
		b := muster(sc, rand.New(rand.NewPCG(seed, 1)), io.Discard)
		until := b.ctx.now.Add(time.Minute)
		for !b.finished() {
			before := b.ctx.now
			if !b.step(until) {
				break
			}
			if after := b.ctx.now.Sub(before); after > 0 {
				events++
				if after < 100*time.Microsecond {
					quick++
				}
			}
		}
	}
	if events < 1000 {
		t.Fatalf("40 fights took %v events: the test shows nothing", events)
	}
	if quick > 50 {
		t.Errorf("of %v events %v came less than a tenth of a millisecond after the one before, want next to none", events, quick)
	}
}
