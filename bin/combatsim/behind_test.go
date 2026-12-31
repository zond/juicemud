package main

import (
	"io"
	"math"
	"testing"
	"time"

	"github.com/zond/juicemud/structs"
)

// A fighter faces the one they move for: a blow from that one comes from
// in front, and one from anybody else from as far round as they stand.
func TestABlowComesFromAsFarRoundAsItsAttackerStandsFromTheOneFaced(t *testing.T) {
	for name, c := range map[string]struct {
		turn, want float64
	}{
		"opposite":              {math.Pi, math.Pi},
		"to the left":           {math.Pi / 2, math.Pi / 2},
		"to the right":          {-math.Pi / 2, math.Pi / 2},
		"a little round":        {0.5, 0.5},
		"most of the way round": {4, 2*math.Pi - 4},
	} {
		b := mustered(t, scenario{A: with(person("A", 10), hardy), B: with(person("B", 10), hardy), Abreast: 2})
		one, two := b.teams[0][0], b.teams[1]
		best := two[0].attacks[two[0].main].Distance
		b.stand(one, 0)
		b.stand(two[0], best)
		b.put(two[1], structs.Point{X: best * math.Cos(c.turn), Y: best * math.Sin(c.turn)})
		one.targets[one.main] = two[0]
		for _, f := range append(two, one) {
			f.wish, f.look = wish{}, time.Time{}
		}
		b.steer()
		if b.partner(one) != two[0] || b.partner(two[0]) != one || b.partner(two[1]) != one {
			t.Fatalf("%s: the three do not move for each other as the test wants", name)
		}
		b.strike(two[1], two[1].main)
		if got := one.defences.Side; math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s: the blow of the one not faced comes from %v round, want %v", name, got, c.want)
		}
		// What one blow came from is nothing to the next.
		b.strike(two[0], two[0].main)
		if got := one.defences.Side; got != 0 {
			t.Errorf("%s: the blow of the one faced comes from %v round, want 0", name, got)
		}
		b.strike(one, one.main)
		if got := two[0].defences.Side; got != 0 {
			t.Errorf("%s: a blow at one who faces its attacker comes from %v round, want 0", name, got)
		}
		if b.result.Attacks != 3 {
			t.Fatalf("%s: %v of the three blows could land", name, b.result.Attacks)
		}
	}
}

// One who has turned to run faces the way they go, whoever they run
// from: a blow from a pursuer behind them comes from behind.
func TestOneWhoHasTurnedToRunFacesTheWayTheyGo(t *testing.T) {
	b := mustered(t, scenario{A: person("A", 10), B: with(with(person("B", 10), fleer), hardy), Allies: 2})
	runner, first, second := b.teams[1][0], b.teams[0][0], b.teams[0][1]
	b.stand(runner, 0)
	b.stand(first, 3)
	b.stand(second, -3)
	for _, f := range []*fighter{runner, first, second} {
		f.wish, f.look, f.keep = wish{}, time.Time{}, time.Time{}
	}
	b.steer()
	if runner.wish.partner != first || !runner.wish.turned || b.partner(runner) != first {
		t.Fatalf("the one fleeing has not turned to run from the first pursuer as the test wants: %+v", runner.wish)
	}
	id := runner.object.Unsafe.ID
	side := func(attacker *fighter) float64 {
		b.strike(attacker, attacker.main)
		return runner.defences.Side
	}
	// Between two up and down the X axis they go up the Y axis.
	for _, pursuer := range []*fighter{first, second} {
		if got := side(pursuer); math.Abs(got-math.Pi/2) > 1e-9 {
			t.Errorf("a blow from beside one who runs out sideways comes from %v round, want a quarter turn", got)
		}
	}
	for name, c := range map[string]struct {
		going                 structs.Point
		fromFirst, fromSecond float64
	}{
		"away from the first":       {structs.Point{X: -5}, math.Pi, 0},
		"away from the second":      {structs.Point{X: 5}, 0, math.Pi},
		"a little off from the one": {structs.Point{X: -5 * math.Cos(0.3), Y: -5 * math.Sin(0.3)}, math.Pi - 0.3, 0.3},
		"nowhere":                   {structs.Point{}, 0, 0},
	} {
		place := b.plane[id]
		place.Velocity, place.Since, place.Until = c.going, b.ctx.now, b.ctx.now.Add(time.Second)
		b.plane[id] = place
		if got := side(first); math.Abs(got-c.fromFirst) > 1e-9 {
			t.Errorf("running %s: the blow of the first pursuer comes from %v round, want %v", name, got, c.fromFirst)
		}
		if got := side(second); math.Abs(got-c.fromSecond) > 1e-9 {
			t.Errorf("running %s: the blow of the second pursuer comes from %v round, want %v", name, got, c.fromSecond)
		}
	}
}

// One who flees and is still in reach backs away with their face to the
// pursuer they back away from.
func TestOneWhoBacksAwayFacesThePursuer(t *testing.T) {
	b := mustered(t, scenario{A: person("A", 10), B: with(with(person("B", 10), fleer), hardy), Allies: 2})
	runner, first, second := b.teams[1][0], b.teams[0][0], b.teams[0][1]
	b.stand(runner, 0)
	b.stand(first, 0.8)
	b.put(second, structs.Point{Y: 1})
	for _, f := range []*fighter{runner, first, second} {
		f.wish, f.look, f.keep = wish{}, time.Time{}, time.Time{}
	}
	b.steer()
	if runner.wish.partner != first || runner.wish.turned || b.partner(runner) != first {
		t.Fatalf("the one fleeing does not back away from the first pursuer as the test wants: %+v", runner.wish)
	}
	if going := b.plane.Going(b.ctx, runner.object.Unsafe.ID); going.X >= 0 {
		t.Fatalf("the one fleeing goes %+v, want away from the pursuer up the X axis", going)
	}
	b.strike(first, first.main)
	if got := runner.defences.Side; got != 0 {
		t.Errorf("the blow of the pursuer backed away from comes from %v round, want 0", got)
	}
	b.strike(second, second.main)
	if got := runner.defences.Side; math.Abs(got-math.Pi/2) > 1e-9 {
		t.Errorf("the blow of the pursuer beside them comes from %v round, want a quarter turn", got)
	}
}

// One who moves for nobody faces no way, and nobody is behind them.
func TestABlowAtOneWhoMovesForNobodyComesFromNowhere(t *testing.T) {
	b := mustered(t, scenario{A: with(person("A", 10), hardy), B: with(person("B", 10), hardy), Abreast: 2})
	one, two := b.teams[0][0], b.teams[1]
	b.stand(one, 0)
	b.stand(two[0], 1)
	b.stand(two[1], -1)
	clear(one.targets)
	if b.partner(one) != nil {
		t.Fatalf("the one without a target moves for %v", b.partner(one).Name)
	}
	for _, attacker := range two {
		b.strike(attacker, attacker.main)
		if got := one.defences.Side; got != 0 {
			t.Errorf("the blow of %s at one who moves for nobody comes from %v round, want 0", attacker.Name, got)
		}
	}
}

// withBehind simulates a scenario with that behind penalty.
func withBehind(t *testing.T, penalty float64, name string) *summary {
	t.Helper()
	defer func(was float64) { behind = was }(behind)
	behind = penalty
	for _, sc := range scenarios() {
		if sc.Name == name {
			return simulate(sc, invariantFights, 1, io.Discard, 0)
		}
	}
	t.Fatalf("no scenario named %q", name)
	return nil
}

// Being got round is what numbers cost: without the behind penalty one
// against two does better, and a duel is the same fight.
func TestTheBehindPenaltyCostsTheOneWhoIsSurrounded(t *testing.T) {
	const many = "many: one, 5 better, against two"
	if with, without := aWins(withBehind(t, structs.DefaultCombatRules().BehindPenalty, many)), aWins(withBehind(t, 0, many)); with > without-0.03 {
		t.Errorf("%s: A wins %.3f with the behind penalty and %.3f without, want at least 0.03 fewer with", many, with, without)
	}
	const duel = "parry and dodge, equal"
	if with, without := withBehind(t, 6, duel), withBehind(t, 0, duel); aWins(with) != aWins(without) || seconds(with) != seconds(without) {
		t.Errorf("%s: A wins %.3f in %.1f s with a behind penalty and %.3f in %.1f s without, want the same fight", duel, aWins(with), seconds(with), aWins(without), seconds(without))
	}
}
