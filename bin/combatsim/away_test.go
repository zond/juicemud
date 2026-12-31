package main

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/zond/juicemud/structs"
)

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

// afresh has everybody's movement worked out as if for the first time.
func (b *battle) afresh() {
	for _, f := range slices.Concat(b.teams[0], b.teams[1]) {
		f.wish, f.look, f.keep = wish{}, time.Time{}, time.Time{}
	}
	b.steer()
}

// One who won their way out of a reach by footwork goes on to where
// they won, and turns to run there. Passing the edge of the reach on
// the way is no reason to work their movement out anew when something
// else happens in the fight: structs.Plane.Move said when to look.
func TestOneWhoWonTheirWayOutOfReachGoesOnToWhereTheyWon(t *testing.T) {
	nimble := func(s *side) { s.FleeAt, s.Skills["footwork"] = 1, 60 }
	b := mustered(t, scenario{A: with(person("A", 10), nimble), B: person("B", 10)})
	a, pursuer := b.teams[0][0], b.teams[1][0]
	reach := pursuer.reach(b.ctx)
	b.stand(a, 0)
	b.stand(pursuer, reach-0.3)
	b.afresh()
	start, look := b.ctx.now, a.look
	places := func() [2]structs.Place {
		return [2]structs.Place{b.plane[a.object.Unsafe.ID], b.plane[pursuer.object.Unsafe.ID]}
	}
	won := places()
	if a.turned || !look.Before(start.Add(b.ctx.config.GetCombatRules().Step.Duration())) || !pursuer.look.Equal(look) || won[0].Velocity.X >= 0 {
		t.Fatalf("one who flees with far better footwork did not win their way out of reach: turned %v, looked at after %v, going %+v", a.turned, look.Sub(start), won[0].Velocity)
	}
	// Most of the way there they are past the edge, and a blow lands
	// somewhere.
	b.ctx.now = start.Add(look.Sub(start) * 9 / 10)
	if got := b.distance(a, pursuer); got <= reach+0.01 {
		t.Fatalf("most of the way to where they won the two are %v m apart, want out of the reach of %v m; the test shows nothing", got, reach)
	}
	b.steer()
	if got := places(); got != won || !a.look.Equal(look) || !pursuer.look.Equal(look) || a.turned {
		t.Errorf("past the edge of the reach and short of where they won, the two are worked out anew: %+v, was %+v; looked at %v and %v after the first time; turned %v",
			got, won, a.look.Sub(look), pursuer.look.Sub(look), a.turned)
	}
	// They still back away there, so they face the pursuer: a blow of
	// that one's comes from in front, though they are out of the reach.
	b.strike(pursuer, pursuer.main)
	if got := a.defences.Side; math.Abs(got) > 1e-9 {
		t.Errorf("a blow of the pursuer at one past the edge who has not turned comes from %v round, want from in front", got)
	}
	// Where they won, they turn and run, and the pursuer runs after.
	b.ctx.now = look
	b.steer()
	if got := places(); !a.turned || !a.look.After(look) || got[0].Since != look || got[1].Since != look || got[1].Velocity.X >= 0 {
		t.Errorf("where they won, turned %v, looked at again %v later, the two set moving %v and %v after it, the pursuer going %+v; want turned, and both set moving anew there",
			a.turned, a.look.Sub(look), got[0].Since.Sub(look), got[1].Since.Sub(look), got[1].Velocity)
	}
}

// One who runs and is caught up with is looked at when the pursuer's
// weapon reaches them again, and it is footwork from there: the plane
// says when that is, and nothing else has to watch for it.
func TestOneWhoRunsIsLookedAtWhenTheyAreCaughtUpWith(t *testing.T) {
	slow := func(s *side) { s.FleeAt, s.Skills["running"] = 1, -30 }
	b := mustered(t, scenario{A: with(person("A", 10), slow), B: person("B", 10)})
	a, pursuer := b.teams[0][0], b.teams[1][0]
	reach := pursuer.reach(b.ctx)
	b.stand(a, 0)
	b.stand(pursuer, reach+1)
	b.afresh()
	start, look := b.ctx.now, a.look
	if !a.turned || !look.Before(start.Add(b.ctx.config.GetCombatRules().Step.Duration())) {
		t.Fatalf("a slow runner a metre out of reach: turned %v, looked at after %v, want turned and caught up with within the step", a.turned, look.Sub(start))
	}
	// Halfway there nothing is worked out.
	was := b.plane[a.object.Unsafe.ID]
	b.ctx.now = start.Add(look.Sub(start) / 2)
	b.steer()
	if got := b.plane[a.object.Unsafe.ID]; got != was || !a.turned || !a.look.Equal(look) {
		t.Errorf("halfway to being caught up with the runner is worked out anew: %+v, was %+v, turned %v", got, was, a.turned)
	}
	b.ctx.now = look
	if got := b.distance(a, pursuer); math.Abs(got-reach) > 1e-5 {
		t.Fatalf("when the runner is looked at the two are %v m apart, want at the edge of the reach of %v m", got, reach)
	}
	b.steer()
	if a.turned || !a.look.After(look) {
		t.Errorf("caught up with, the runner has turned still: %v, looked at again %v later; want footwork from there", a.turned, a.look.Sub(look))
	}
}

// Who a fighter moves for is what they want, and another opponent has
// their movement worked out at once.
func TestANewOpponentWorksTheMovementOutAnew(t *testing.T) {
	b := mustered(t, scenario{A: person("A", 10), B: person("B", 10), Abreast: 2})
	a, first, second := b.teams[0][0], b.teams[1][0], b.teams[1][1]
	if a.wish.partner != first {
		t.Fatalf("the fighter moves for %v, want the first of the two", a.wish.partner)
	}
	look := a.look
	b.ctx.now = b.ctx.now.Add(time.Millisecond)
	a.targets[a.main] = second
	b.steer()
	if a.wish.partner != second || a.look.Equal(look) || b.plane[a.object.Unsafe.ID].Since != b.ctx.now {
		t.Errorf("with a new target the fighter moves for %v, looked at anew %v, set moving %v ago; want the second, at once", a.wish.partner.Name, !a.look.Equal(look), b.ctx.now.Sub(b.plane[a.object.Unsafe.ID].Since))
	}
}
