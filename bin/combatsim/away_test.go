package main

import (
	"math"
	"testing"

	"github.com/zond/juicemud/structs"
)

// bearing is which way a way leads, in radians anticlockwise from the X
// axis.
func bearing(way structs.Point) float64 {
	return math.Atan2(way.Y, way.X)
}

// One who flees keeps the way they picked for a step at the least,
// whoever moves meanwhile, and picks anew the first time their movement
// is worked out after that: the step being up is no reason to work it
// out.
func TestOneWhoFleesKeepsTheirWayForAStepAtTheLeast(t *testing.T) {
	b, a, first, second := between(t)
	up := func() bool { return math.Abs(bearing(a.way)-math.Pi/2) <= 1e-9 }
	if !up() {
		t.Fatalf("one who flees between two up and down the X axis picked the way %v, want up the Y axis", bearing(a.way))
	}
	keep := a.keep
	// Half a step on, the other pursuer is where the way leads, and the
	// movement is worked out anew. A new pick would lead away from both.
	b.ctx.now = b.ctx.now.Add(b.ctx.config.GetCombatRules().Step.Duration() / 2)
	b.put(a, structs.Point{})
	b.put(second, structs.Point{Y: 3})
	a.look = b.ctx.now
	b.plan()
	if !up() || !a.keep.Equal(keep) {
		t.Errorf("before the step is up the way is %v and kept until %v, want up the Y axis still, until %v", bearing(a.way), a.keep, keep)
	}
	if got := b.plane[a.object.Unsafe.ID].Velocity; got.Y <= 0 || math.Abs(got.X) > 1e-9 {
		t.Errorf("before the step is up one who flees goes at %+v, want up the Y axis still", got)
	}
	look := a.look
	if !look.After(keep) {
		t.Fatalf("the movement worked out half a step on is looked at again at %v, want after the step is up at %v; the checks below show nothing", look, keep)
	}
	b.ctx.now = keep
	b.put(a, structs.Point{})
	b.plan()
	if !up() || !a.keep.Equal(keep) || !a.look.Equal(look) {
		t.Errorf("when the step is up and nothing is worked out the way is %v, kept until %v, looked at %v; want all as they were", bearing(a.way), a.keep, a.look)
	}
	b.ctx.now = look
	b.put(a, structs.Point{})
	b.plan()
	if got, want := bearing(a.way), -3*math.Pi/4; math.Abs(got-want) > 1e-9 || !a.keep.After(keep) {
		t.Errorf("at the first working out after the step the way is %v, kept until %v, want %v, away from both, and a new step", got, a.keep, want)
	}
	if b.partner(a) != first {
		t.Fatalf("one who flees runs from %s, want the first still", b.partner(a).Name)
	}
}

// A way that was kept never leads back towards the pursuer, wherever
// they have got to since it was picked.
func TestAWayThatIsKeptDoesNotLeadBackToThePursuer(t *testing.T) {
	for name, c := range map[string]struct {
		first structs.Point
		want  float64
	}{
		"the pursuer where they were":     {structs.Point{X: 3}, -math.Pi / 2},
		"the pursuer a little round":      {structs.Point{X: 3, Y: -1}, -math.Pi/2 + math.Atan2(1, 3)},
		"the pursuer most of the way":     {structs.Point{X: -3, Y: 3}, math.Pi / 2},
		"the pursuer round the other way": {structs.Point{X: 3, Y: 3}, -math.Pi / 2},
		"the pursuer nearly behind them":  {structs.Point{X: -1, Y: -3}, math.Atan2(1, 3)},
	} {
		b, a, first, _ := between(t)
		b.put(first, c.first)
		if got := b.turn(a, b.wishes()); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s: with the way up the Y axis kept, the turn is %v, want %v", name, got, c.want)
		}
	}
}

// A fighter who does not flee has the stride of their body too.
func TestTheFootingOfOneWhoFightsHasTheStrideOfTheirBody(t *testing.T) {
	b := mustered(t, scenario{A: person("A", 10), B: person("B", 10)})
	a, other := b.teams[0][0], b.teams[1][0]
	body, _ := b.ctx.config.GetBodyConfig(a.object.Unsafe.BodyConfigID)
	body.Stride = 5
	b.ctx.config.SetBodyConfig(a.object.Unsafe.BodyConfigID, body)
	footing, _ := a.footing(b.ctx, other, b.distance(a, other))
	if footing.Stride != 5 || footing.Reach != other.reach(b.ctx) || footing.Distance != a.attacks[a.main].Distance {
		t.Errorf("one who fights has the footing %+v, want the body's stride of 5, the opponent's reach of %v and the best distance of their attack", footing, other.reach(b.ctx))
	}
}
