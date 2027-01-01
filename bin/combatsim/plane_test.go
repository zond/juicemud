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
			if got := mate.At.X - enemy.At.X; got*float64(1-2*c.team) <= 0 {
				t.Errorf("%s: the %v. of the team came in %v m up the X axis from the enemy, want on the side of their team", name, i+1, got)
			}
			if i == 0 {
				continue
			}
			last := mates[i-1]
			if got := math.Hypot(mate.At.X-last.At.X, mate.At.Y-last.At.Y); got < 0.9 || got > 1.01 {
				t.Errorf("%s: the %v. of the team came in %v m from the one before, want a metre", name, i+1, got)
			}
		}
		if got := math.Hypot(mates[2].At.X-mates[0].At.X, mates[2].At.Y-mates[0].At.Y); got < 1.8 {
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
	b.enter(ctx, a1.Fighter, b1.Fighter)
	b.enter(ctx, a2.Fighter, b2.Fighter)
	b.enter(ctx, b2.Fighter, a2.Fighter)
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

// Those who move for the same opponent have places evenly round them,
// one of them straight in front, where the one the opponent moves for
// is. One who has the opponent to themselves has no turn to take.
func TestTheTurnSpreadsThoseWhoMoveForTheSameOpponent(t *testing.T) {
	b := mustered(t, scenario{A: person("A", 10), B: person("B", 10)})
	for _, f := range []*fighter{b.teams[0][0], b.teams[1][0]} {
		if got := b.turn(f); got != 0 {
			t.Errorf("in a fight of two %s has a turn of %v to take, want none", f.Name, got)
		}
	}

	b = mustered(t, scenario{A: person("A", 10), B: person("B", 10), Allies: 3})
	first, middle, last, target := b.teams[0][0], b.teams[0][1], b.teams[0][2], b.teams[1][0]
	if target.Wish.Partner != first.Fighter {
		t.Fatalf("the target moves for %v, want the first of the three", target.Wish.Partner)
	}
	// They came in a third of a radian apart, anticlockwise.
	const apart = 1.0 / 3
	third := 2 * math.Pi / 3
	turns := func(want map[*fighter]float64, when string) {
		t.Helper()
		for f, turn := range want {
			if got := b.turn(f); math.Abs(got-turn) > 1e-9 {
				t.Errorf("%s %s has a turn of %v to take, want %v", when, f.Name, got, turn)
			}
		}
	}
	turns(map[*fighter]float64{
		first:  0,
		middle: third - apart,
		// The short way round to two thirds of a turn is back past the first.
		last:   2*third - 2*apart - 2*math.Pi,
		target: 0,
	}, "of three,")
	// One who flees is not one to make room for, and nor is one who
	// moves for somebody else.
	last.Fleeing = true
	turns(map[*fighter]float64{first: 0, middle: math.Pi - apart}, "with the last of three fleeing,")
	last.Fleeing = false
	middle.Wish.Partner = nil
	turns(map[*fighter]float64{first: 0, last: math.Pi - 2*apart}, "with the middle one of three moving for nobody,")
	middle.Wish.Partner = target.Fighter
	// The place in front is where the one the opponent moves for is.
	target.Wish.Partner = last.Fighter
	turns(map[*fighter]float64{last: 0, first: third + 2*apart, middle: 2*third + apart - 2*math.Pi}, "with the target moving for the last,")
	target.Wish.Partner = first.Fighter
	// There is no getting round one who has turned to run.
	target.Turned = true
	turns(map[*fighter]float64{first: 0, middle: 0, last: 0}, "with the target turned to run,")
	target.Turned = false
	// With a target who moves for nobody, the first of the team is in front.
	target.Wish.Partner = nil
	turns(map[*fighter]float64{first: 0, middle: third - apart, last: 2*third - 2*apart - 2*math.Pi}, "with the target moving for nobody,")

	// Two against two, each with an opponent of their own: no turn.
	b = mustered(t, scenario{A: person("A", 10), B: person("B", 10), Allies: 2, Abreast: 2})
	a1, a2 := b.teams[0][0], b.teams[0][1]
	if a1.Wish.Partner == a2.Wish.Partner {
		t.Fatalf("two against two both move for %s: the test shows nothing", b.of[a1.Wish.Partner].Name)
	}
	for _, f := range slices.Concat(b.teams[0], b.teams[1]) {
		if got := b.turn(f); got != 0 {
			t.Errorf("two against two, each with their own opponent: %s has a turn of %v to take, want none", f.Name, got)
		}
	}
	// In front is whoever the opponent moves for, though they fight
	// somebody else: one alone on such an opponent goes behind them.
	b1 := b.of[a1.Wish.Partner]
	b1.Wish.Partner = a2.Fighter
	bearing := func(to *fighter) float64 {
		way := b.fight.Plane.Way(b.ctx, b1.Object.Unsafe.ID, to.Object.Unsafe.ID)
		return math.Atan2(way.Y, way.X)
	}
	if got, want := b.turn(a1), math.Remainder(bearing(a2)+math.Pi-bearing(a1), 2*math.Pi); math.Abs(got-want) > 1e-9 || math.Abs(got) < 1 {
		t.Errorf("one alone on an opponent who moves for somebody else has a turn of %v to take, want %v: to behind them", got, want)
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
			if got, want := b.distance(f, target), f.Attacks[f.Lead].Distance; math.Abs(got-want) > 0.3 {
				t.Errorf("%s: after 5 s %s is %v m from the target, want about their distance of %v", name, f.Name, got, want)
			}
		}
		// One of them is where the target looks: the one it moves for.
		if faced := target.Wish.Partner; faced == nil || slices.Contains(b.teams[0], b.of[faced]) && math.Abs(b.turn(b.of[faced])) > 1e-9 {
			t.Errorf("%s: after 5 s the one the target moves for is not in front of it", name)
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
		b := mustered(t, sc)
		two, one := b.teams[1], b.teams[0][0]
		if sc.Allies == 2 {
			two, one = b.teams[0], b.teams[1][0]
		}
		// The two stand at their distance from the one, half a radian apart.
		best := two[0].Attacks[two[0].Lead].Distance
		b.stand(one, 0)
		b.stand(two[0], best)
		b.put(two[1], structs.Point{X: best * math.Cos(0.5), Y: best * math.Sin(0.5)})
		one.turnTo(one.Lead, two[0])
		for _, f := range append(two, one) {
			f.Wish, f.Look = structs.Wish{}, time.Time{}
		}
		b.steer()
		if one.Wish.Partner != two[0].Fighter || two[0].Wish.Partner != one.Fighter || two[1].Wish.Partner != one.Fighter {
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
	b = mustered(t, scenario{A: with(person("A", 10), fleer), B: with(person("B", 10), noFeet), Abreast: 2})
	a, first, second = b.teams[0][0], b.teams[1][0], b.teams[1][1]
	b.stand(a, 0)
	b.stand(first, 3)
	b.stand(second, -3)
	a.Keep, a.Wish = time.Time{}, structs.Wish{}
	if !b.plan() || len(b.holding(a)) != 2 {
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
	if got := b.turn(a); math.Abs(got+math.Pi/2) > 1e-9 {
		t.Errorf("one who flees between two has a turn of %v to take, want a quarter turn back, %v", got, -math.Pi/2)
	}
	velocity := b.fight.Plane[a.Object.Unsafe.ID].Velocity
	if velocity.Y <= 0 || math.Abs(velocity.X) > 1e-9 {
		t.Errorf("one who flees between two up and down the X axis goes at %+v, want up the Y axis", velocity)
	}
	// With one of them out of the fight it is straight away from the other.
	b.kill(second)
	a.Keep, a.Wish = time.Time{}, structs.Wish{}
	b.plan()
	if got := b.fight.Plane[a.Object.Unsafe.ID].Velocity; got.X >= 0 || math.Abs(got.Y) > 1e-9 {
		t.Errorf("one who flees from one up the X axis goes at %+v, want down the X axis", got)
	}

	b, a, first, second = between(t)
	b.run()
	if b.escaped[0] != 1 || b.result.Duration > time.Minute {
		t.Fatalf("one who flees between two who cannot follow: %v got away, after %v", b.escaped[0], b.result.Duration)
	}
	// They are as far from the one as from the other, and never came
	// nearer either than they began.
	if one, other := math.Hypot(a.At.X-first.At.X, a.At.Y-first.At.Y), math.Hypot(a.At.X-second.At.X, a.At.Y-second.At.Y); math.Abs(one-other) > 0.01 || one < 20 {
		t.Errorf("one who fled from between two was let go %v m from the one and %v m from the other, want as far from both", one, other)
	}
}

// The turn a fighter has to take is not part of what they want: it
// changes all the time as others move, and nobody's movement is worked
// out anew for that alone.
func TestANewTurnAloneIsNoReasonToWorkOutMovementAnew(t *testing.T) {
	b := mustered(t, scenario{A: with(person("A", 10), hardy), B: with(person("B", 10), stuck), Allies: 3})
	// Two of the three who are not the one the target has in front.
	first, middle, target := b.teams[0][1], b.teams[0][2], b.teams[1][0]
	if target.Object.Mobile(b.ctx) {
		t.Fatal("the target can move: the test shows nothing")
	}
	b.fought(t, 5*time.Second)
	b.plan()
	later := b.ctx.now.Add(30 * time.Second)
	for _, f := range slices.Concat(b.teams[0], b.teams[1]) {
		b.fight.Plane.Stand(b.ctx, f.Object.Unsafe.ID)
		if !f.Look.IsZero() {
			f.Look = later
		}
	}
	b.steer()
	was, wish := b.turn(first), first.Wish
	// The other is now a tenth of a radian from where the first is round
	// the target, on the side they were not on: the two have changed
	// places in the order they stand in.
	off := structs.Point{X: first.At.X - target.At.X, Y: first.At.Y - target.At.Y}
	side := 0.1
	if (middle.At.X-target.At.X)*off.Y-(middle.At.Y-target.At.Y)*off.X < 0 {
		side = -side
	}
	sin, cos := math.Sincos(side)
	b.put(middle, structs.Point{X: target.At.X + off.X*cos - off.Y*sin, Y: target.At.Y + off.X*sin + off.Y*cos})
	b.steer()
	if got := b.turn(first); math.Abs(got-was) < 0.1 {
		t.Fatalf("with a team mate moved next to them the first has a turn of %v to take, and had %v: the test shows nothing", got, was)
	}
	if first.Wish != wish {
		t.Errorf("a new turn to take changed what the first wants from %+v to %+v", wish, first.Wish)
	}
	for _, f := range []*fighter{first, middle, target} {
		if !f.Look.IsZero() && !f.Look.Equal(later) {
			t.Errorf("the movement of %s was worked out anew for a new turn alone", f.Name)
		}
	}
}

// The turn of one who flees is taken also when their movement is worked
// out from the side of the pursuer they are a pair with.
func TestOneWhoFleesTakesTheirTurnWhenThePursuerIsWorkedOutFirst(t *testing.T) {
	b := mustered(t, scenario{A: person("A", 10), B: with(person("B", 10), fleer), Allies: 2})
	runner, first, second := b.teams[1][0], b.teams[0][0], b.teams[0][1]
	b.stand(runner, 0)
	b.stand(first, 3)
	b.stand(second, -3)
	b.afresh()
	if runner.Wish.Partner != first.Fighter || first.Wish.Partner != runner.Fighter || !runner.Turned {
		t.Fatalf("the one fleeing and the first pursuer are no pair as the test wants: %+v, %+v", runner.Wish, first.Wish)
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
			at := b.fight.Next(b.ctx)
			if at.IsZero() || at.After(until) {
				break
			}
			if after := at.Sub(b.ctx.now); after > 0 && after < 100*time.Microsecond {
				quick++
			}
			if at.After(b.ctx.now) {
				events++
			}
			b.step(until)
		}
	}
	if events < 1000 {
		t.Fatalf("40 fights took %v events: the test shows nothing", events)
	}
	if quick > 50 {
		t.Errorf("of %v events %v came less than a tenth of a millisecond after the one before, want next to none", events, quick)
	}
}
