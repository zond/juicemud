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

	got := human().Retreating(ctx, 1, 1.5)
	if !got.Skills["footwork"] || got.Distance != 3 || got.Reach != 1.5 || got.Turned {
		t.Errorf("a person in reach retreats with %+v", got)
	}
	// Out of reach there is no distance at which the body would stop,
	// however far off the opponent already is.
	for _, distance := range []float64{3, 30, 3000} {
		if got = human().Retreating(ctx, distance, 1.5); !got.Skills["footwork"] || !math.IsInf(got.Distance, 1) || !got.Turned || got.Reach != 1.5 {
			t.Errorf("a person %v m off, out of reach, retreats with %+v, want turned and with no end to the run", distance, got)
		}
	}
	// Nobody is pressed by one with no weapon to hand.
	if got = human().Retreating(ctx, 1, 0); !got.Turned {
		t.Errorf("a person retreating from no weapon does not turn to run: %+v", got)
	}
	// The object body has no retreat skills: it rolls at level 0.
	if got := fighter("crate", 10, nil).Retreating(ctx, 1, inReach); len(got.Skills) != 0 {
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
		line := Line{"h": {At: from, Far: true}, "chaser": {}}
		away := runner.Retreating(ctx, from, inReach)
		var after *Footing
		if contested {
			footing := chaser.Footing(ctx, 1)
			after = &footing
		}
		line.Move(Act(ctx), runner, chaser, away, after, fixedRng(t, rolls...))
		return line.Distance(newTestContext(ctx.ServerConfig(), ctx.Now().Add(time.Minute)), "h", "chaser")
	}

	// Rolls of 0.75 against 0.25 are a margin of a half: half a stride.
	if got := step(1, true, 0.75, 0.25); !near(got, 2) {
		t.Errorf("a won step back ends at %v m, want 2", got)
	}
	// The chaser can win, and closes half the way back to 1 metre. Nobody's
	// weapon is in their way, so the closing pace does not slow them.
	if got := step(3, true, 0.25, 0.75); !near(got, 2) {
		t.Errorf("a lost step back ends at %v m, want 2", got)
	}
	// Nobody contests: a full stride.
	if got := step(1, false); !near(got, 3) {
		t.Errorf("an uncontested step back ends at %v m, want 3", got)
	}
}

// flight is a runner 3 m from a chaser whose weapon reaches 1.5 m, with a
// speed that rolls nothing.
func flight(t *testing.T) (Context, *Object, *Object, Line) {
	t.Helper()
	ctx := kitContext()
	ctx.ServerConfig().SetSpeed(Speed{Pace: 8})
	runner, chaser := human(), human()
	chaser.Unsafe.ID = "chaser"
	return ctx, runner, chaser, Line{"h": {At: 3, Far: true}, "chaser": {}}
}

// sound fails the test if anything on the line is not a number, and
// returns the distance between the two after a time.
func sound(t *testing.T, ctx Context, line Line, look time.Time, after time.Duration) float64 {
	t.Helper()
	for id, place := range line {
		if math.IsNaN(place.At) || math.IsInf(place.At, 0) || math.IsNaN(place.Speed) || math.IsInf(place.Speed, 0) {
			t.Fatalf("%s is at %v going %v m/s, want numbers", id, place.At, place.Speed)
		}
	}
	if step := ctx.ServerConfig().GetCombatRules().Step.Duration(); !look.IsZero() && (!look.After(ctx.Now()) || look.After(ctx.Now().Add(step))) {
		t.Fatalf("the two are looked at again after %v, want within the step of %v", look.Sub(ctx.Now()), step)
	}
	got := line.Distance(newTestContext(ctx.ServerConfig(), ctx.Now().Add(after)), "h", "chaser")
	if math.IsNaN(got) || math.IsInf(got, 0) {
		t.Fatalf("after %v the two are %v m apart, want a number", after, got)
	}
	return got
}

func TestOneWhoFleesOutOfReachRunsWithNoEnd(t *testing.T) {
	// Nobody follows: at the full pace of one who has turned, step after
	// step, with no distance at which they stop.
	ctx, runner, chaser, line := flight(t)
	start, look := ctx.Now(), time.Time{}
	for ctx.Now().Before(start.Add(time.Hour)) {
		distance := line.Distance(ctx, "h", "chaser")
		look = line.Move(Act(ctx), runner, chaser, runner.Retreating(ctx, distance, 1.5), nil, fixedRng(t))
		if got := line["h"].Speed; got != 8 {
			t.Fatalf("%v m off, one who flees out of reach goes at %v m/s, want 8", distance, got)
		}
		sound(t, ctx, line, look, 0)
		if look.IsZero() {
			t.Fatalf("%v m off, one who runs is not looked at again", distance)
		}
		ctx = newTestContext(ctx.ServerConfig(), look)
	}
	if got := line.Distance(ctx, "h", "chaser"); !near(got, 3+8*3600) {
		t.Errorf("after an hour the runner is %v m off, want %v", got, 3+8*3600)
	}

	// One follows as fast: the two keep their distance and both go on.
	ctx, runner, chaser, line = flight(t)
	after := chaser.Footing(ctx, 1)
	look = line.Move(Act(ctx), runner, chaser, runner.Retreating(ctx, 3, 1.5), &after, fixedRng(t))
	if look.IsZero() || line["h"].Speed != 8 || line["chaser"].Speed != 8 {
		t.Errorf("runner and chaser go at %v and %v m/s, looked at again: %v; want 8 and 8", line["h"].Speed, line["chaser"].Speed, !look.IsZero())
	}
	if got := sound(t, ctx, line, look, time.Minute); !near(got, 3) {
		t.Errorf("a chaser as fast is %v m behind after a minute, want 3", got)
	}

	// One who has the runner where they want them goes along. Footwork
	// is not rolled even if the runner's weapon reaches them: a turned
	// back keeps nobody off.
	for _, reach := range []float64{0, 5} {
		ctx, runner, chaser, line = flight(t)
		after = chaser.Footing(ctx, 3)
		after.Reach = reach
		look = line.Move(Act(ctx), runner, chaser, runner.Retreating(ctx, 3, 1.5), &after, fixedRng(t))
		if line["h"].Speed != 8 || line["chaser"].Speed != 8 {
			t.Errorf("reach %v: runner and one who wants them at 3 m go at %v and %v m/s, want 8 and 8", reach, line["h"].Speed, line["chaser"].Speed)
		}
		if got := sound(t, ctx, line, look, time.Minute); !near(got, 3) {
			t.Errorf("reach %v: after a minute they are %v m apart, want 3", reach, got)
		}
	}

	// Nor does one who wants the runner nearer have to win their way in,
	// whichever of the two the movement is worked out for.
	for _, runnerFirst := range []bool{true, false} {
		ctx, runner, chaser, line = flight(t)
		after = chaser.Footing(ctx, 1)
		after.Reach = 5
		away := runner.Retreating(ctx, 3, 1.5)
		if runnerFirst {
			line.Move(Act(ctx), runner, chaser, away, &after, fixedRng(t))
		} else {
			line.Move(Act(ctx), chaser, runner, after, &away, fixedRng(t))
		}
		if line["h"].Speed != 8 || line["chaser"].Speed != 8 {
			t.Errorf("runner first %v: runner and one who wants them at 1 m go at %v and %v m/s, want 8 and 8", runnerFirst, line["h"].Speed, line["chaser"].Speed)
		}
	}

	// The pursuer's own weapon still counts: a quicker one is looked at
	// again when the runner comes into its reach.
	ctx, runner, chaser, line = flight(t)
	ctx.ServerConfig().SetSpeed(Speed{Challenge: Challenge{Skills: map[string]bool{"running": true}, Level: 10}, Pace: 8})
	chaser.Unsafe.Skills["running"] = Skill{Name: "running", Practical: 40, Theoretical: 40}
	after = chaser.Footing(ctx, 1)
	after.Reach = 5
	look = line.Move(Act(ctx), runner, chaser, runner.Retreating(ctx, 3, 1.5), &after, fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5))
	if got := line.Distance(newTestContext(ctx.ServerConfig(), look), "h", "chaser"); !near(got, 1.5) {
		t.Errorf("a quicker pursuer is looked at again %v m behind the runner, want at the 1.5 m their weapon reaches", got)
	}
}
