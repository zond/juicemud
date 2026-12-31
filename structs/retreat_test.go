package structs

import (
	"math"
	"testing"
	"time"
)

func TestFootingUsesTheFootworkOfTheBodyType(t *testing.T) {
	ctx := kitContext()

	if got := human().Footing(ctx, 1.2); !got.Skills["footwork"] || got.Distance != 1.2 {
		t.Errorf("a person's footing is %+v", got)
	}
	// The built-in object body has no footwork: a crate has no skills to roll.
	if got := fighter("crate", 10, nil).Footing(ctx, 1.2); len(got.Skills) != 0 {
		t.Errorf("a crate's footing is %+v", got)
	}
	bodiless := &Object{Unsafe: &ObjectDO{ID: "ghost"}}
	if got := bodiless.Footing(ctx, 1.2); len(got.Skills) != 0 {
		t.Errorf("footing without a body is %+v", got)
	}
}

func TestRetreatingBacksOffInReachAndRunsOutOfIt(t *testing.T) {
	ctx := kitContext()
	const reach, margin = 1.5, 20.0

	// In reach: for where the margin ends too, with the body's
	// footwork, and not yet turned.
	got := human().Retreating(ctx, 1, reach, margin)
	if !got.Skills["footwork"] || got.Distance != reach+margin || got.Reach != reach || !got.Flees || got.Turned(1) || Clear(1, reach, margin) {
		t.Errorf("a person in reach retreats with %+v, turned %v, clear %v", got, got.Turned(1), Clear(1, reach, margin))
	}
	// Out of reach and short of the margin beyond it: turned, and
	// running for where the margin ends.
	for _, distance := range []float64{1.6, 3, 21} {
		got = human().Retreating(ctx, distance, reach, margin)
		if !got.Skills["footwork"] || got.Distance != reach+margin || got.Reach != reach || !got.Turned(distance) || Clear(distance, reach, margin) {
			t.Errorf("a person %v m off retreats with %+v, turned %v, clear %v; want turned, for %v m, not clear", distance, got, got.Turned(distance), Clear(distance, reach, margin), reach+margin)
		}
	}
	// There, a hair short of it, and beyond: they have what they want,
	// never run towards the opponent, and are free to go.
	for _, distance := range []float64{reach + margin - hair/10, reach + margin, 30, 3000} {
		got = human().Retreating(ctx, distance, reach, margin)
		if got.Distance != distance || !got.Turned(distance) || !Clear(distance, reach, margin) {
			t.Errorf("a person %v m off retreats with %+v, clear %v; want to stay that far and be clear", distance, got, Clear(distance, reach, margin))
		}
	}
	if Clear(reach+margin-hair*10, reach, margin) {
		t.Errorf("a person ten hairs short of the margin is clear")
	}
	// Being clear goes by where the two are now, not by where one of
	// them was when they last wanted something: a stride out of reach
	// is not the margin, and far enough is far enough.
	if Clear(3, reach, margin) || !Clear(25, reach, margin) {
		t.Errorf("with a reach of %v m and a margin of %v m, clear at 3 m: %v, at 25 m: %v; want no and yes", reach, margin, Clear(3, reach, margin), Clear(25, reach, margin))
	}
	// A hair is no distance at the edge of the reach either.
	if Clear(reach+hair/10, reach, 0) || !Clear(reach+hair*10, reach, 0) {
		t.Errorf("with no margin, a tenth of a hair past the reach is clear: %v, and ten hairs past: %v", Clear(reach+hair/10, reach, 0), Clear(reach+hair*10, reach, 0))
	}
	if made := (Footing{Distance: 20}); made.Turned(30) {
		t.Errorf("one who does not flee has turned")
	}
	// One with no weapon to hand, or with a bow, holds nobody: the
	// fighter is clear of them anywhere, has turned, and wants them
	// where they are, whatever the margin.
	for _, distance := range []float64{0, 1, margin - 1, margin, 3000} {
		got = human().Retreating(ctx, distance, 0, margin)
		if !got.Flees || !got.Turned(distance) || got.Distance != distance || !Clear(distance, 0, margin) {
			t.Errorf("a person %v m from no weapon retreats with %+v, clear %v; want turned, to stay that far, and clear", distance, got, Clear(distance, 0, margin))
		}
	}
	if !Clear(0, 0, 0) {
		t.Errorf("from no weapon and with no margin, one is not clear at no distance")
	}
	// With no margin, out of reach is enough.
	if got = human().Retreating(ctx, 1.6, reach, 0); !Clear(1.6, reach, 0) || got.Distance != 1.6 {
		t.Errorf("with no margin a person out of reach is not clear: %+v", got)
	}
	if Clear(reach, reach, 0) {
		t.Errorf("with no margin a person at the edge of the reach is clear")
	}
	// In reach with a margin of less than a stride: a stride beyond the
	// reach, so that a win is a share of a whole stride.
	for _, small := range []float64{0, 1} {
		if got = human().Retreating(ctx, 1, reach, small); got.Distance != reach+DefaultStride {
			t.Errorf("with a margin of %v m a person in reach retreats for %v m, want a stride beyond the reach of %v m", small, got.Distance, reach)
		}
	}
	// Out of reach the margin is all they want, however small: there
	// they are clear, and that is when they are looked at.
	if got = human().Retreating(ctx, 1.6, reach, 0.5); got.Distance != reach+0.5 || !got.Turned(1.6) || Clear(1.6, reach, 0.5) {
		t.Errorf("with a margin of 0.5 m a person 1.6 m off retreats with %+v, clear %v; want turned, for %v m, not clear", got, Clear(1.6, reach, 0.5), reach+0.5)
	}
	f := face(t, 1.6)
	look := f.move(0, got, Footing{}, 0.5, 0.5)
	if at := f.distance(look.Sub(then)); !near(at, reach+0.5) || !Clear(at, reach, 0.5) {
		t.Errorf("one who runs for a margin of 0.5 m is looked at %v m off, clear %v; want at %v m, clear", at, Clear(at, reach, 0.5), reach+0.5)
	}
	// The object body has no footwork skills: it rolls at level 0.
	if got := fighter("crate", 10, nil).Retreating(ctx, 1, inReach, margin); len(got.Skills) != 0 {
		t.Errorf("a crate retreats with %+v", got)
	}
}

func TestRetreatMovesTheDistanceByTheContest(t *testing.T) {
	ctx := kitContext()
	// A speed that rolls nothing: the rolls are those of footwork.
	ctx.ServerConfig().SetSpeed(Speed{Pace: 8})
	runner, chaser := human(), human()
	chaser.Unsafe.ID = "chaser"
	step := func(from float64, contested bool, rolls ...float64) float64 {
		plane := Plane{"h": {At: Point{X: from}}, "chaser": {}}
		away := runner.Retreating(ctx, from, inReach, 20)
		var after *Footing
		if contested {
			footing := chaser.Footing(ctx, 1)
			after = &footing
		}
		plane.Move(Act(ctx), runner, chaser, away, after, fixedRng(t, rolls...))
		return plane.Distance(newTestContext(ctx.ServerConfig(), ctx.Now().Add(time.Minute)), "h", "chaser")
	}

	// Rolls of 0.75 against 0.25 are a margin of a half: half a stride
	// of 2 m, however far they want to get.
	if got := step(1, true, 0.75, 0.25); !near(got, 2) {
		t.Errorf("a won step back ends at %v m, want 2", got)
	}
	// The chaser can win, and closes half the way back to 1 metre. Nobody's
	// weapon is in their way, so the closing pace does not slow them.
	if got := step(3, true, 0.25, 0.75); !near(got, 2) {
		t.Errorf("a lost step back ends at %v m, want 2", got)
	}
	// Nobody contests: the whole step at the backing pace of 5.6 m/s.
	if got := step(1, false); !near(got, 1+5.6*1.5) {
		t.Errorf("an uncontested step back ends at %v m, want %v", got, 1+5.6*1.5)
	}
}

// flight is a runner 3 m from a chaser whose weapon reaches 1.5 m, with a
// speed that rolls nothing.
func flight(t *testing.T) (Context, *Object, *Object, Plane) {
	t.Helper()
	ctx := kitContext()
	ctx.ServerConfig().SetSpeed(Speed{Pace: 8})
	runner, chaser := human(), human()
	chaser.Unsafe.ID = "chaser"
	return ctx, runner, chaser, Plane{"h": {At: Point{X: 3}}, "chaser": {}}
}

// sound fails the test if anything on the plane is not a number, and
// returns the distance between the two after a time.
func sound(t *testing.T, ctx Context, plane Plane, look time.Time, after time.Duration) float64 {
	t.Helper()
	for id, place := range plane {
		for _, number := range []float64{place.At.X, place.At.Y, place.Velocity.X, place.Velocity.Y} {
			if math.IsNaN(number) || math.IsInf(number, 0) {
				t.Fatalf("%s is at %v going %v m/s, want numbers", id, place.At, place.Velocity)
			}
		}
	}
	if step := ctx.ServerConfig().GetCombatRules().Step.Duration(); !look.IsZero() && (!look.After(ctx.Now()) || look.After(ctx.Now().Add(step))) {
		t.Fatalf("the two are looked at again after %v, want within the step of %v", look.Sub(ctx.Now()), step)
	}
	got := plane.Distance(newTestContext(ctx.ServerConfig(), ctx.Now().Add(after)), "h", "chaser")
	if math.IsNaN(got) || math.IsInf(got, 0) {
		t.Fatalf("after %v the two are %v m apart, want a number", after, got)
	}
	return got
}

func TestOneWhoFleesOutOfReachRunsUntilTheyAreClear(t *testing.T) {
	const reach, margin = 1.5, 20.0
	// Nobody follows: at the full pace of one who has turned, and no
	// further than the margin beyond the reach.
	ctx, runner, chaser, plane := flight(t)
	start := ctx.Now()
	for looks := 0; ; looks++ {
		distance := plane.Distance(ctx, "h", "chaser")
		away := runner.Retreating(ctx, distance, reach, margin)
		look := plane.Move(Act(ctx), runner, chaser, away, nil, fixedRng(t))
		sound(t, ctx, plane, look, 0)
		if Clear(distance, reach, margin) {
			if !look.IsZero() || along(t, plane["h"].Velocity) != 0 || !near(distance, reach+margin) {
				t.Errorf("one who is clear at %v m goes at %v m/s and is looked at again: %v; want to stand at %v m", distance, along(t, plane["h"].Velocity), !look.IsZero(), reach+margin)
			}
			break
		}
		if got := along(t, plane["h"].Velocity); got != 8 {
			t.Fatalf("%v m off, one who flees out of reach goes at %v m/s, want 8", distance, got)
		}
		if look.IsZero() || looks > 100 {
			t.Fatalf("%v m off after %v looks, one who runs is looked at again: %v", distance, looks, !look.IsZero())
		}
		ctx = newTestContext(ctx.ServerConfig(), look)
	}
	if got, want := ctx.Now().Sub(start).Seconds(), (reach+margin-3)/8; !near(got, want) {
		t.Errorf("the run from 3 m to clear took %v s, want %v", got, want)
	}

	// One follows as fast: the two keep their distance and both go on.
	ctx, runner, chaser, plane = flight(t)
	after := chaser.Footing(ctx, 1)
	look := plane.Move(Act(ctx), runner, chaser, runner.Retreating(ctx, 3, reach, margin), &after, fixedRng(t))
	if look.IsZero() || along(t, plane["h"].Velocity) != 8 || along(t, plane["chaser"].Velocity) != 8 {
		t.Errorf("runner and chaser go at %v and %v m/s, looked at again: %v; want 8 and 8", along(t, plane["h"].Velocity), along(t, plane["chaser"].Velocity), !look.IsZero())
	}
	if got := sound(t, ctx, plane, look, time.Minute); !near(got, 3) {
		t.Errorf("a chaser as fast is %v m behind after a minute, want 3", got)
	}

	// One who has the runner where they want them goes along. Footwork
	// is not rolled even if the runner's weapon reaches them: one who
	// flees keeps nobody off.
	for _, own := range []float64{0, 5} {
		ctx, runner, chaser, plane = flight(t)
		after = chaser.Footing(ctx, 3)
		after.Reach = own
		look = plane.Move(Act(ctx), runner, chaser, runner.Retreating(ctx, 3, reach, margin), &after, fixedRng(t))
		if along(t, plane["h"].Velocity) != 8 || along(t, plane["chaser"].Velocity) != 8 {
			t.Errorf("reach %v: runner and one who wants them at 3 m go at %v and %v m/s, want 8 and 8", own, along(t, plane["h"].Velocity), along(t, plane["chaser"].Velocity))
		}
		if got := sound(t, ctx, plane, look, time.Minute); !near(got, 3) {
			t.Errorf("reach %v: after a minute they are %v m apart, want 3", own, got)
		}
	}

	// Nor does one who wants the runner nearer have to win their way in,
	// whichever of the two the movement is worked out for.
	for _, runnerFirst := range []bool{true, false} {
		ctx, runner, chaser, plane = flight(t)
		after = chaser.Footing(ctx, 1)
		after.Reach = 5
		away := runner.Retreating(ctx, 3, reach, margin)
		if runnerFirst {
			plane.Move(Act(ctx), runner, chaser, away, &after, fixedRng(t))
		} else {
			plane.Move(Act(ctx), chaser, runner, after, &away, fixedRng(t))
		}
		if along(t, plane["h"].Velocity) != 8 || along(t, plane["chaser"].Velocity) != 8 {
			t.Errorf("runner first %v: runner and one who wants them at 1 m go at %v and %v m/s, want 8 and 8", runnerFirst, along(t, plane["h"].Velocity), along(t, plane["chaser"].Velocity))
		}
	}

	// The pursuer's own weapon still counts: a quicker one is looked at
	// again when the runner comes into its reach.
	ctx, runner, chaser, plane = flight(t)
	ctx.ServerConfig().SetSpeed(Speed{Challenge: Challenge{Skills: map[string]bool{"running": true}, Level: 10}, Pace: 8})
	chaser.Unsafe.Skills["running"] = Skill{Name: "running", Practical: 40, Theoretical: 40}
	after = chaser.Footing(ctx, 1)
	after.Reach = 5
	look = plane.Move(Act(ctx), runner, chaser, runner.Retreating(ctx, 3, reach, margin), &after, fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5))
	if got := plane.Distance(newTestContext(ctx.ServerConfig(), look), "h", "chaser"); !near(got, reach) {
		t.Errorf("a quicker pursuer is looked at again %v m behind the runner, want at the %v m their weapon reaches", got, reach)
	}
}

// The weapon of one who flees is in nobody's way while they are still
// backing off inside the pursuer's reach, either.
func TestOneWhoBacksOffInReachKeepsNobodyOff(t *testing.T) {
	const reach, margin = 1.5, 20.0
	backing := 8 * DefaultCombatRules().BackingPace
	for _, runnerFirst := range []bool{true, false} {
		// The pursuer has the runner where they want them, inside the
		// runner's own long weapon. Only the runner is pressed, and
		// wants away: that is a struggle. Won by a half by the runner,
		// half a stride of 2 m takes them out of the pursuer's reach, and the
		// two are looked at again there, though the runner's weapon
		// still reaches: it holds nobody.
		ctx, runner, chaser, plane := flight(t)
		plane["h"] = Place{At: Point{X: 1}}
		after := chaser.Footing(ctx, 1)
		after.Reach = 5
		away := runner.Retreating(ctx, 1, reach, margin)
		var look time.Time
		if runnerFirst {
			look = plane.Move(Act(ctx), runner, chaser, away, &after, fixedRng(t, 0.75, 0.25))
		} else {
			look = plane.Move(Act(ctx), chaser, runner, after, &away, fixedRng(t, 0.25, 0.75))
		}
		if got := along(t, plane["h"].Velocity); !near(got, backing) {
			t.Errorf("runner first %v: one who backs off in reach goes at %v m/s, want the backing pace of %v", runnerFirst, got, backing)
		}
		if step := ctx.ServerConfig().GetCombatRules().Step.Duration(); !look.Before(ctx.Now().Add(step)) {
			t.Errorf("runner first %v: one who won their way out of the pursuer's reach is looked at after %v, want before the step of %v is over", runnerFirst, look.Sub(ctx.Now()), step)
		}
		if got := sound(t, ctx, plane, look, look.Sub(ctx.Now())); !near(got, 2) {
			t.Errorf("runner first %v: the two are looked at again %v m apart, want the 2 m the stride won", runnerFirst, got)
		}
	}
}

// One who is clear of an opponent wants them no nearer. They do not go
// after one who leaves, and keep away from one who comes.
func TestOneWhoIsClearDoesNotFollow(t *testing.T) {
	for name, c := range map[string]struct {
		wanted, runner, chaser float64
	}{
		"an opponent who backs off": {42, 0, -8 * 0.7},
		"an opponent who comes":     {1, 8, 8},
	} {
		ctx, runner, chaser, plane := flight(t)
		plane["h"] = Place{At: Point{X: 30}}
		after := chaser.Footing(ctx, c.wanted)
		away := runner.Retreating(ctx, 30, 1.5, 20)
		if !Clear(30, 1.5, 20) || away.Distance != 30 {
			t.Fatalf("one 30 m from a weapon that reaches 1.5 m, with a margin of 20, wants %v m", away.Distance)
		}
		plane.Move(Act(ctx), runner, chaser, away, &after, fixedRng(t))
		if got := along(t, plane["h"].Velocity); !near(got, c.runner) {
			t.Errorf("%s: one who is clear of them goes at %v m/s, want %v", name, got, c.runner)
		}
		if got := along(t, plane["chaser"].Velocity); !near(got, c.chaser) {
			t.Errorf("%s: they go at %v m/s, want %v", name, got, c.chaser)
		}
	}
}
