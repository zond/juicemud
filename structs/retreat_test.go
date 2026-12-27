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
	// The built-in object body has no footwork: a crate does not contest.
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

	got, can := human().Retreating(ctx, 1, 1.5)
	if !can || !got.Skills["footwork"] || got.Distance != 3 || got.Reach != 1.5 || got.Turned {
		t.Errorf("a person in reach retreats with %+v, can %v", got, can)
	}
	body, _ := human().bodyConfig(ctx)
	if body.Retreat.Distance != 20 {
		t.Errorf("a person gets away at %v m, want 20", body.Retreat.Distance)
	}
	got, can = human().Retreating(ctx, 3, 1.5)
	if !can || !got.Skills["footwork"] || got.Distance != body.Retreat.Distance || !got.Turned {
		t.Errorf("a person out of reach retreats with %+v, can %v", got, can)
	}
	// One who is already further off than they need to be does not run
	// back towards the opponent.
	if got, _ = human().Retreating(ctx, 30, 1.5); got.Distance != 30 {
		t.Errorf("a person 30 m off retreats to %v m, want to stay at 30", got.Distance)
	}
	// Nobody is pressed by one with no weapon to hand.
	if got, _ = human().Retreating(ctx, 1, 0); !got.Turned {
		t.Errorf("a person retreating from no weapon does not turn to run: %+v", got)
	}
	if _, can := fighter("crate", 10, nil).Retreating(ctx, 1, inReach); can {
		t.Errorf("a crate can retreat")
	}
}

func TestRetreatMovesTheDistanceByTheContest(t *testing.T) {
	ctx := kitContext()
	runner, chaser := human(), human()
	chaser.Unsafe.ID = "chaser"
	step := func(from float64, rolls ...float64) float64 {
		away, _ := runner.Retreating(ctx, from, inReach)
		after := chaser.Footing(ctx, 1)
		away.Time, after.Time = ample, ample
		return Approach(Act(ctx), runner, chaser, away, after, from, fixedRng(t, rolls...)).Distance
	}

	// Rolls of 0.75 against 0.25 are a margin of a half: half a stride.
	if got := step(1, 0.75, 0.25); !near(got, 2) {
		t.Errorf("a won step back ends at %v m, want 2", got)
	}
	// The chaser can win, and closes half the way back to 1 metre. Nobody's
	// weapon is in their way, so the closing pace does not slow them.
	if got := step(3, 0.25, 0.75); !near(got, 2) {
		t.Errorf("a lost step back ends at %v m, want 2", got)
	}
	// Nobody contests: a full stride.
	away, _ := runner.Retreating(ctx, 1, inReach)
	away.Time = ample
	if got := Approach(Act(ctx), runner, chaser, away, Footing{}, 1, fixedRng(t)).Distance; got != 3 {
		t.Errorf("an uncontested step back ends at %v m, want 3", got)
	}
}

func TestRetreatIntervalFollowsTheSpeedRoll(t *testing.T) {
	ctx := kitContext()
	steps := Retreat{Pace: 2}

	if got := steps.Interval(Act(ctx), human(), fixedRng(t)); got != 2*time.Second {
		t.Errorf("without a speed challenge a step takes %v, want 2s", got)
	}
	steps.Speed = Challenge{Skills: map[string]bool{"speed": true}}
	// A roll three times the challenge's is 4.8 levels better.
	if got, want := steps.Interval(Act(ctx), human(), fixedRng(t, 0.75, 0.25)).Seconds(), 2/math.Pow(3, 0.1); !near(got, want) {
		t.Errorf("a good speed roll gives %v s, want %v", got, want)
	}
}
