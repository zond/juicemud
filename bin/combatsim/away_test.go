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

// footworks is the footwork skill of each fighter, as rolling it leaves
// it.
func footworks(fighters ...*fighter) []structs.Skill {
	var result []structs.Skill
	for _, f := range fighters {
		result = append(result, f.object.Unsafe.Skills["footwork"])
	}
	return result
}

// One whose foot is wounded on the way goes slower from when it
// happens, not from when their time to be looked at comes, which can be
// a step later. With nothing in anybody's way, they and the one who
// moves for them are worked out anew for it, and no footwork is rolled.
func TestOneWhoseFootIsWoundedIsSlowedAtOnce(t *testing.T) {
	b := mustered(t, scenario{A: with(person("A", 10), fleer), B: person("B", 10), Start: 5})
	a, pursuer := b.teams[0][0], b.teams[1][0]
	b.ctx.now = b.ctx.now.Add(50 * time.Millisecond)
	before, rolled := b.plane[a.object.Unsafe.ID], footworks(a, pursuer)
	if before.Velocity == (structs.Point{}) || !b.ctx.now.Before(a.look) || b.plane.Contested(b.ctx, a.object.Unsafe.ID) {
		t.Fatalf("the runner goes %+v and is looked at %v from now, want them on their way with nothing in it and not due: the test shows nothing", before, a.look.Sub(b.ctx.now))
	}
	a.object.Unsafe.BodyParts = map[string]structs.BodyPartState{"leftFoot": {Severed: true}}
	b.plan()
	for _, f := range []*fighter{a, pursuer} {
		if got := b.plane[f.object.Unsafe.ID]; got.Since != b.ctx.now || got.Velocity == (structs.Point{}) {
			t.Errorf("when the runner lost a foot, %s goes %+v, want worked out anew from now", f.Name, got)
		}
	}
	if got := b.plane[a.object.Unsafe.ID]; got.Left != 0.5 || got.Velocity.X >= before.Velocity.X*0.8 {
		t.Errorf("one who lost a foot goes %+v, want by half their speed and well under the %v they went", got, before.Velocity.X)
	}
	if got := footworks(a, pursuer); !slices.Equal(got, rolled) {
		t.Errorf("footwork was rolled for a wound: %+v, was %+v", got, rolled)
	}
}

// struggling is a fight in which one who flees with far better footwork
// is winning their way out of the pursuer's reach.
func struggling(t *testing.T) (*battle, *fighter, *fighter) {
	t.Helper()
	nimble := func(s *side) { s.FleeAt, s.Skills["footwork"] = 1, 60 }
	b := mustered(t, scenario{A: with(person("A", 10), nimble), B: person("B", 10)})
	a, pursuer := b.teams[0][0], b.teams[1][0]
	b.stand(a, 0)
	b.stand(pursuer, pursuer.reach(b.ctx)-0.3)
	b.afresh()
	for _, f := range []*fighter{a, pursuer} {
		if !b.plane.Contested(b.ctx, f.object.Unsafe.ID) || b.plane[f.object.Unsafe.ID].Velocity == (structs.Point{}) {
			t.Fatalf("footwork did not set %s moving: %+v; the test shows nothing", f.Name, b.plane[f.object.Unsafe.ID])
		}
	}
	return b, a, pursuer
}

// What footwork decided stands when one of the two is wounded in a
// foot: they go on slower from where they are, the other as they went,
// and nothing is worked out anew before its time.
func TestAWoundInAStruggleSlowsAndRollsNothing(t *testing.T) {
	b, a, pursuer := struggling(t)
	look := a.look
	b.ctx.now = b.ctx.now.Add(look.Sub(b.ctx.now) / 10)
	before, other, rolled := b.plane[a.object.Unsafe.ID], b.plane[pursuer.object.Unsafe.ID], footworks(a, pursuer)
	a.object.Unsafe.BodyParts = map[string]structs.BodyPartState{"leftFoot": {Severed: true}}
	b.plan()
	got := b.plane[a.object.Unsafe.ID]
	if want := before.Velocity.X / 2; got.Since != b.ctx.now || math.Abs(got.Velocity.X-want) > 1e-9 || got.Until != before.Until {
		t.Errorf("one who lost a foot in a struggle goes %+v, want at %v from now until %v", got, want, before.Until)
	}
	if now := b.plane[pursuer.object.Unsafe.ID]; now != other || !a.look.Equal(look) || !pursuer.look.Equal(look) || !slices.Equal(footworks(a, pursuer), rolled) {
		t.Errorf("the struggle was worked out anew for a wound: the pursuer goes %+v, was %+v; looked at %v and %v, was %v", now, other, a.look, pursuer.look, look)
	}
}

// One who is stopped in a struggle and can move again before it is
// looked at is set moving then, and does not stand until its time.
func TestOneWhoCanMoveAgainIsSetMovingAtOnce(t *testing.T) {
	speared := func(s *side) { s.Holds = map[string]string{"rightHand": "spear"} }
	b := mustered(t, scenario{A: person("A", 10), B: with(person("B", 10), speared), Start: 1.9})
	a := b.teams[0][0]
	look := a.look
	if !b.plane.Contested(b.ctx, a.object.Unsafe.ID) || b.plane[a.object.Unsafe.ID].Velocity == (structs.Point{}) {
		t.Fatalf("footwork did not set the swordsman moving: %+v; the test shows nothing", b.plane[a.object.Unsafe.ID])
	}
	until := b.hold(a, 1, look.Sub(b.ctx.now)/4)
	b.plan()
	if got := b.plane.Going(b.ctx, a.object.Unsafe.ID); got != (structs.Point{}) || !a.look.Equal(look) {
		t.Fatalf("held fast in a struggle, the swordsman goes %+v and is looked at %v from now; want them stopped and looked at as before, %v from now", got, a.look.Sub(b.ctx.now), look.Sub(b.ctx.now))
	}
	b.ctx.now = until
	b.plan()
	if got := b.plane[a.object.Unsafe.ID]; got.Since != b.ctx.now || got.Velocity == (structs.Point{}) {
		t.Errorf("free again before the struggle is looked at, the swordsman goes %+v, want set moving from now", got)
	}
}

// played plays the movement of a fight for that long, and calls seen
// after each look at it.
func (b *battle) played(lasts time.Duration, seen func()) {
	end := b.ctx.now.Add(lasts)
	for {
		at := b.horizon()
		if at.IsZero() || at.After(end) || !b.plan() {
			return
		}
		b.ctx.now = at
		b.plan()
		seen()
	}
}

// One who gets their speed back when a hold ends gets no further than
// they were going: not past the place they want, and not through the
// opponent.
func TestOneWhoseHoldEndsDoesNotRunPastTheirPlace(t *testing.T) {
	b := mustered(t, scenario{A: person("A", 10), B: with(person("B", 10), noFeet), Start: 4})
	a, still := b.teams[0][0], b.teams[1][0]
	b.hold(a, 0.49, 200*time.Millisecond)
	b.afresh()
	want := a.attacks[a.main].Distance
	b.played(2*time.Second, func() {
		if got := b.distance(a, still); got < want-0.01 {
			t.Errorf("%v into the fight the one who was held is %v m from the other, want no nearer than the %v m they want", b.ctx.now.Sub(b.ctx.start), got, want)
		}
	})
	if got := b.distance(a, still); math.Abs(got-want) > 0.01 {
		t.Errorf("the one who was held ends %v m from the other, want at the %v m they want", got, want)
	}
}

// One who chases a runner who is all but stopped by a hold stops at
// them, and does not run on past to where the runner would have been.
func TestAPursuerDoesNotRunPastOneWhoIsHeld(t *testing.T) {
	b := mustered(t, scenario{A: with(person("A", 10), fleer), B: person("B", 10), Start: 3})
	a, pursuer := b.teams[0][0], b.teams[1][0]
	ahead := func() float64 {
		return b.plane.At(b.ctx, a.object.Unsafe.ID).X - b.plane.At(b.ctx, pursuer.object.Unsafe.ID).X
	}
	if ahead() <= 0 {
		t.Fatalf("the runner starts %v m up the axis from the pursuer, want ahead: the test shows nothing", ahead())
	}
	b.hold(a, 0.49, 5*time.Second)
	b.plan()
	b.played(4*time.Second, func() {
		if got := ahead(); got < 1 {
			t.Errorf("%v into the fight the runner is %v m ahead of the pursuer, want the pursuer stopped a weapon's length short", b.ctx.now.Sub(b.ctx.start), got)
		}
	})
}

// One who moves for somebody in a struggle, without being the one that
// somebody moves for, has nothing in their way: when the one they move
// for is slowed they are worked out anew, though the struggle is not.
func TestOneWhoFollowsSomebodySlowedInAStruggleIsWorkedOutAnew(t *testing.T) {
	speared := func(s *side) { s.Holds = map[string]string{"rightHand": "spear"} }
	b := mustered(t, scenario{A: person("A", 10), B: with(person("B", 10), speared), Abreast: 2, Start: 1.9})
	a := b.teams[0][0]
	faced, follower := b.teams[1][0], b.teams[1][1]
	if a.wish.partner == follower {
		faced, follower = follower, faced
	}
	b.ctx.now = b.ctx.now.Add(20 * time.Millisecond)
	moving := func(f *fighter) bool { return b.plane.Going(b.ctx, f.object.Unsafe.ID) != (structs.Point{}) }
	if !b.plane.Contested(b.ctx, a.object.Unsafe.ID) || b.plane.Contested(b.ctx, follower.object.Unsafe.ID) || follower.wish.partner != a || !moving(a) || !moving(follower) {
		t.Fatalf("want the one in a struggle and moving, and the second opponent moving for them with nothing in the way: the test shows nothing")
	}
	other, look := b.plane[faced.object.Unsafe.ID], a.look
	a.object.Unsafe.BodyParts = map[string]structs.BodyPartState{"leftFoot": {Severed: true}}
	b.plan()
	if got := b.plane[follower.object.Unsafe.ID]; got.Since != b.ctx.now {
		t.Errorf("the one who follows goes %+v, want worked out anew from now", got)
	}
	if got := b.plane[faced.object.Unsafe.ID]; got != other || !a.look.Equal(look) {
		t.Errorf("the struggle was worked out anew: the other goes %+v, was %+v; looked at %v, was %v", got, other, a.look, look)
	}
}

// One who moves for somebody who does not move for them, and gets
// their speed back on the way, is worked out anew at once, and does
// not stand where the little they had left would have taken them.
func TestOneWhoFollowsAndIsQuickerAgainIsWorkedOutAnew(t *testing.T) {
	b := mustered(t, scenario{A: person("A", 10), B: person("B", 10), Abreast: 2, Start: 8})
	a := b.teams[0][0]
	follower := b.teams[1][0]
	if a.wish.partner == follower {
		follower = b.teams[1][1]
	}
	until := b.hold(follower, 0.49, 100*time.Millisecond)
	b.plan()
	if follower.wish.partner != a || b.plane.Going(b.ctx, follower.object.Unsafe.ID) == (structs.Point{}) {
		t.Fatalf("want the second opponent on their way to the one: the test shows nothing")
	}
	b.ctx.now = until
	b.plan()
	if got := b.plane[follower.object.Unsafe.ID]; !got.Until.Equal(follower.look) || got.Since != b.ctx.now || got.Left != 1 {
		t.Errorf("free of the hold, the one who follows goes %+v and is looked at %v from now, want worked out anew from now with all their speed", got, follower.look.Sub(b.ctx.now))
	}
}
