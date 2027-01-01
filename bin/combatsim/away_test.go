package main

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/zond/juicemud/structs"
)

// One who won their way out of a reach by footwork goes on to where
// they won, and turns to run there. Passing the edge of the reach on
// the way is no reason to work their movement out anew when something
// else happens in the fight: structs.Plane.Move said when to look.
func TestOneWhoWonTheirWayOutOfReachGoesOnToWhereTheyWon(t *testing.T) {
	b, a, pursuer := struggling(t)
	reach := b.weapon(pursuer).Reach(b.ctx)
	start, look := b.ctx.now, b.due(a)
	places := func() [2]structs.Place { return [2]structs.Place{b.place(a), b.place(pursuer)} }
	won := places()
	if !look.Before(start.Add(stride(b))) || !b.due(pursuer).Equal(look) || won[0].Velocity.X >= 0 {
		t.Fatalf("one who flees with far better footwork did not win their way out of reach: their struggle is over after %v, the pursuer's after %v, going %+v", look.Sub(start), b.due(pursuer).Sub(start), won[0].Velocity)
	}
	// Most of the way there they are past the edge, and something
	// happens in the fight.
	b.ctx.now = start.Add(look.Sub(start) * 9 / 10)
	if got := b.distance(a, pursuer); got <= reach+0.01 {
		t.Fatalf("most of the way to where they won the two are %v m apart, want out of the reach of %v m; the test shows nothing", got, reach)
	}
	b.plan()
	if got := places(); got != won {
		t.Errorf("past the edge of the reach and short of where they won, the two are worked out anew: %+v, was %+v", got, won)
	}
	// Where they won, they turn and run, and the pursuer runs after.
	b.ctx.now = look
	b.plan()
	if got := places(); b.contested(a) || !b.due(a).After(look) || got[0].Since != look || got[1].Since != look || got[1].Velocity.X >= 0 {
		t.Errorf("where they won, footwork still decides: %v, their movement is over %v later, the two set moving %v and %v after it, the pursuer going %+v; want the one running, and both set moving anew there",
			b.contested(a), b.due(a).Sub(look), got[0].Since.Sub(look), got[1].Since.Sub(look), got[1].Velocity)
	}
}

// One who runs and is caught up with is looked at when the pursuer's
// weapon reaches them again, and it is footwork from there: the plane
// says when that is, and nothing else has to watch for it.
func TestOneWhoRunsIsLookedAtWhenTheyAreCaughtUpWith(t *testing.T) {
	slow := func(s *side) { s.FleeAt, s.Skills["running"] = 1, -30 }
	var reach float64
	b := arranged(t, scenario{A: with(person("A", 10), slow), B: person("B", 10)}, func(b *battle) {
		reach = b.weapon(b.teams[1][0]).Reach(b.ctx)
		b.stand(b.teams[0][0], 0)
		b.stand(b.teams[1][0], reach+1)
	})
	a, pursuer := b.teams[0][0], b.teams[1][0]
	start, look := b.ctx.now, b.due(a)
	if b.contested(a) || b.going(a).X >= 0 || !look.Before(start.Add(stride(b))) {
		t.Fatalf("a slow runner a metre out of reach: footwork decides %v, going %+v, caught up with after %v; want them running, and caught up with within the step", b.contested(a), b.going(a), look.Sub(start))
	}
	// Halfway there nothing is worked out.
	was := b.place(a)
	b.ctx.now = start.Add(look.Sub(start) / 2)
	b.plan()
	if got := b.place(a); got != was {
		t.Errorf("halfway to being caught up with the runner is worked out anew: %+v, was %+v", got, was)
	}
	b.ctx.now = look
	if got := b.distance(a, pursuer); math.Abs(got-reach) > 1e-5 {
		t.Fatalf("when the runner is looked at the two are %v m apart, want at the edge of the reach of %v m", got, reach)
	}
	b.plan()
	if !b.contested(a) || !b.due(a).After(look) {
		t.Errorf("caught up with, footwork decides how the runner moves: %v, until %v later; want footwork from there", b.contested(a), b.due(a).Sub(look))
	}
}

// Who a fighter moves for is what they want, and another opponent has
// their movement worked out at once.
func TestANewOpponentWorksTheMovementOutAnew(t *testing.T) {
	b := mustered(t, scenario{A: person("A", 10), B: person("B", 10), Abreast: 2})
	a, first, second := b.teams[0][0], b.teams[1][0], b.teams[1][1]
	if got := b.partner(a); got != first {
		t.Fatalf("the fighter moves for %v, want the first of the two", got.Name)
	}
	b.ctx.now = b.ctx.now.Add(time.Millisecond)
	a.retarget(b.leads(a), second)
	b.plan()
	if got := b.partner(a); got != second || b.place(a).Since != b.ctx.now {
		t.Errorf("with a new target the fighter moves for %v, set moving %v ago; want the second, at once", got.Name, b.ctx.now.Sub(b.place(a).Since))
	}
}

// footworks is the footwork skill of each fighter, as rolling it leaves
// it.
func footworks(fighters ...*fighter) []structs.Skill {
	var result []structs.Skill
	for _, f := range fighters {
		result = append(result, f.Object.Unsafe.Skills["footwork"])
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
	before, rolled := b.fight.Plane[a.Object.Unsafe.ID], footworks(a, pursuer)
	if before.Velocity == (structs.Point{}) || !b.ctx.now.Before(b.due(a)) || b.contested(a) {
		t.Fatalf("the runner goes %+v for %v more, want them on their way with nothing in it and not due: the test shows nothing", before, b.due(a).Sub(b.ctx.now))
	}
	a.Object.Unsafe.BodyParts = map[string]structs.BodyPartState{"leftFoot": {Severed: true}}
	b.plan()
	for _, f := range []*fighter{a, pursuer} {
		if got := b.fight.Plane[f.Object.Unsafe.ID]; got.Since != b.ctx.now || got.Velocity == (structs.Point{}) {
			t.Errorf("when the runner lost a foot, %s goes %+v, want worked out anew from now", f.Name, got)
		}
	}
	if got := b.fight.Plane[a.Object.Unsafe.ID]; got.Left != 0.5 || got.Velocity.X >= before.Velocity.X*0.8 {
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
	b := arranged(t, scenario{A: with(person("A", 10), nimble), B: person("B", 10)}, func(b *battle) {
		b.stand(b.teams[0][0], 0)
		b.stand(b.teams[1][0], b.weapon(b.teams[1][0]).Reach(b.ctx)-0.3)
	})
	a, pursuer := b.teams[0][0], b.teams[1][0]
	for _, f := range []*fighter{a, pursuer} {
		if !b.fight.Plane.Contested(b.ctx, f.Object.Unsafe.ID) || b.fight.Plane[f.Object.Unsafe.ID].Velocity == (structs.Point{}) {
			t.Fatalf("footwork did not set %s moving: %+v; the test shows nothing", f.Name, b.fight.Plane[f.Object.Unsafe.ID])
		}
	}
	return b, a, pursuer
}

// What footwork decided stands when one of the two is wounded in a
// foot: they go on slower from where they are, the other as they went,
// and nothing is worked out anew before its time.
func TestAWoundInAStruggleSlowsAndRollsNothing(t *testing.T) {
	b, a, pursuer := struggling(t)
	b.ctx.now = b.ctx.now.Add(b.due(a).Sub(b.ctx.now) / 10)
	b.plan()
	before, other, rolled := b.fight.Plane[a.Object.Unsafe.ID], b.fight.Plane[pursuer.Object.Unsafe.ID], footworks(a, pursuer)
	next, _, _ := b.next()
	a.Object.Unsafe.BodyParts = map[string]structs.BodyPartState{"leftFoot": {Severed: true}}
	b.plan()
	if got, _, _ := b.next(); !got.Equal(next) {
		t.Errorf("after a wound in a struggle the fight needs attention %v from now, and needed it %v from now before", got.Sub(b.ctx.now), next.Sub(b.ctx.now))
	}
	got := b.fight.Plane[a.Object.Unsafe.ID]
	// The rest of the way takes twice as long.
	until := b.ctx.now.Add(2 * before.Until.Sub(b.ctx.now))
	if want := before.Velocity.X / 2; got.Since != b.ctx.now || math.Abs(got.Velocity.X-want) > 1e-9 || got.Until != until || got.Contest != before.Contest {
		t.Errorf("one who lost a foot in a struggle goes %+v, want at %v from now until %v, with footwork deciding until %v as before", got, want, until, before.Contest)
	}
	if now := b.fight.Plane[pursuer.Object.Unsafe.ID]; now != other || !slices.Equal(footworks(a, pursuer), rolled) {
		t.Errorf("the struggle was worked out anew for a wound: the pursuer goes %+v, was %+v", now, other)
	}
}

// One who is stopped in a struggle and can move again before its time
// is up goes on then to where the footwork had them going. The struggle
// stands all the while: no footwork is rolled for being held or for
// being let go.
func TestOneWhoCanMoveAgainInAStruggleGoesOnWhereTheyWereGoing(t *testing.T) {
	speared := func(s *side) { s.Holds = map[string]string{"rightHand": "spear"} }
	b := mustered(t, scenario{A: person("A", 10), B: with(person("B", 10), speared), Start: 1.9})
	a, other := b.teams[0][0], b.teams[1][0]
	before, look, rolled := b.place(a), b.place(a).Contest, footworks(a, other)
	if !b.contested(a) || before.Velocity == (structs.Point{}) {
		t.Fatalf("footwork did not set the swordsman moving: %+v; the test shows nothing", before)
	}
	to := before.At.X + before.Velocity.X*before.Until.Sub(before.Since).Seconds()
	until := b.hold(a, 1, look.Sub(b.ctx.now)/4)
	b.plan()
	if got := b.going(a); got != (structs.Point{}) || !b.place(a).Contest.Equal(look) {
		t.Fatalf("held fast in a struggle, the swordsman goes %+v and footwork decides for %v more; want them stopped and the struggle left as it was, over in %v", got, b.place(a).Contest.Sub(b.ctx.now), look.Sub(b.ctx.now))
	}
	b.ctx.now = until
	b.plan()
	got := b.place(a)
	if got.Since != b.ctx.now || got.Velocity != before.Velocity || !got.Contest.Equal(look) {
		t.Errorf("free again before the time of the struggle is up, the swordsman goes %+v, want as the footwork had them going, %+v, from now, and the struggle left as it was", got, before.Velocity)
	}
	if end := got.At.X + got.Velocity.X*got.Until.Sub(got.Since).Seconds(); math.Abs(end-to) > 1e-6 {
		t.Errorf("free again, the swordsman is on their way to %v, want to where the footwork had them going, %v", end, to)
	}
	if now := footworks(a, other); !slices.Equal(now, rolled) {
		t.Errorf("footwork was rolled for a hold in a struggle: %+v, was %+v", now, rolled)
	}
}

// played plays a fight for that long, and calls seen after each thing
// that happens in it.
func (b *battle) played(lasts time.Duration, seen func()) {
	end := b.ctx.now.Add(lasts)
	for !b.finished() && b.step(end) {
		seen()
	}
}

// One who gets their speed back when a hold ends gets no further than
// they were going: not past the place they want, and not through the
// opponent.
func TestOneWhoseHoldEndsDoesNotRunPastTheirPlace(t *testing.T) {
	// Too healthy for the blows that land on the way to matter.
	b := arranged(t, scenario{A: with(person("A", 10), hardy), B: with(person("B", 10), stuck), Start: 4}, func(b *battle) {
		b.hold(b.teams[0][0], 0.49, 200*time.Millisecond)
	})
	a, still := b.teams[0][0], b.teams[1][0]
	want := b.weapon(a).Distance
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
	// Too healthy for the blows of the pursuer to matter.
	b := mustered(t, scenario{A: with(with(person("A", 10), fleer), hardy), B: person("B", 10), Start: 3})
	a, pursuer := b.teams[0][0], b.teams[1][0]
	ahead := func() float64 { return b.at(a).X - b.at(pursuer).X }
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
	if b.partner(a) == follower {
		faced, follower = follower, faced
	}
	b.ctx.now = b.ctx.now.Add(20 * time.Millisecond)
	moving := func(f *fighter) bool { return b.fight.Plane.Going(b.ctx, f.Object.Unsafe.ID) != (structs.Point{}) }
	if !b.fight.Plane.Contested(b.ctx, a.Object.Unsafe.ID) || b.fight.Plane.Contested(b.ctx, follower.Object.Unsafe.ID) || b.partner(follower) != a || !moving(a) || !moving(follower) {
		t.Fatalf("want the one in a struggle and moving, and the second opponent moving for them with nothing in the way: the test shows nothing")
	}
	other, struggle := b.place(faced), b.place(a).Contest
	a.Object.Unsafe.BodyParts = map[string]structs.BodyPartState{"leftFoot": {Severed: true}}
	b.plan()
	if got := b.fight.Plane[follower.Object.Unsafe.ID]; got.Since != b.ctx.now {
		t.Errorf("the one who follows goes %+v, want worked out anew from now", got)
	}
	if got := b.fight.Plane[faced.Object.Unsafe.ID]; got != other || !b.place(a).Contest.Equal(struggle) {
		t.Errorf("the struggle was worked out anew: the other goes %+v, was %+v; footwork decides until %v, was %v", got, other, b.place(a).Contest, struggle)
	}
}

// One who moves for somebody who does not move for them, and gets
// their speed back on the way, is worked out anew at once, and does
// not stand where the little they had left would have taken them.
func TestOneWhoFollowsAndIsQuickerAgainIsWorkedOutAnew(t *testing.T) {
	b := mustered(t, scenario{A: person("A", 10), B: person("B", 10), Abreast: 2, Start: 8})
	a := b.teams[0][0]
	follower := b.teams[1][0]
	if b.partner(a) == follower {
		follower = b.teams[1][1]
	}
	until := b.hold(follower, 0.49, 100*time.Millisecond)
	b.plan()
	if b.partner(follower) != a || b.going(follower) == (structs.Point{}) {
		t.Fatalf("want the second opponent on their way to the one: the test shows nothing")
	}
	way := func() float64 {
		place := b.place(follower)
		return math.Hypot(place.Velocity.X, place.Velocity.Y) * place.Until.Sub(b.ctx.now).Seconds()
	}
	b.ctx.now = until
	little := way()
	b.plan()
	if got := b.place(follower); got.Since != b.ctx.now || got.Left != 1 || way() < 1.5*little {
		t.Errorf("free of the hold, the one who follows goes %+v, %v m in all; want worked out anew from now with all their speed, and further than the %v m that the little they had left would have taken them", got, way(), little)
	}
}
