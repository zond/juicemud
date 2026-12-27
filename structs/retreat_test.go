package structs

import (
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

func TestRetreatingWantsTheOpponentOneStrideFurtherAway(t *testing.T) {
	ctx := kitContext()

	got, can := human().Retreating(ctx, 1)
	if !can || !got.Skills["footwork"] || got.Distance != 3 {
		t.Errorf("a person retreats with %+v, can %v", got, can)
	}
	if _, can := fighter("crate", 10, nil).Retreating(ctx, 1); can {
		t.Errorf("a crate can retreat")
	}
}

func TestRetreatMovesTheDistanceByTheContest(t *testing.T) {
	ctx := kitContext()
	runner, chaser := human(), human()
	chaser.Unsafe.ID = "chaser"
	step := func(from float64, rolls ...float64) float64 {
		away, _ := runner.Retreating(ctx, from)
		after := chaser.Footing(ctx, 1)
		away.Time, after.Time = ample, ample
		return Approach(ctx, runner, chaser, away, after, from, fixedRng(t, rolls...))
	}

	// Rolls of 0.75 against 0.25 are a margin of a half: half a stride.
	if got := step(1, 0.75, 0.25); !near(got, 2) {
		t.Errorf("a won step back ends at %v m, want 2", got)
	}
	// The chaser can win, and closes half the way back to 1 metre. Nobody
	// is striking at them, so the closing pace does not slow them.
	if got := step(3, 0.25, 0.75); !near(got, 2) {
		t.Errorf("a lost step back ends at %v m, want 2", got)
	}
	// Nobody contests: a full stride.
	away, _ := runner.Retreating(ctx, 1)
	away.Time = ample
	if got := Approach(ctx, runner, chaser, away, Footing{}, 1, fixedRng(t)); got != 3 {
		t.Errorf("an uncontested step back ends at %v m, want 3", got)
	}
}

func TestRetreatIntervalFollowsTheSpeedRoll(t *testing.T) {
	ctx := kitContext()
	steps := Retreat{Pace: 2}

	if got := steps.Interval(ctx, human(), fixedRng(t)); got != 3*time.Second {
		t.Errorf("without a speed challenge a step takes %v, want 3s", got)
	}
	steps.Speed = Challenge{Skills: map[string]bool{"speed": true}}
	if got := steps.Interval(ctx, human(), fixedRng(t, 0.75, 0.25)); got.Round(time.Millisecond) != 2500*time.Millisecond {
		t.Errorf("a good speed roll gives %v, want 2.5s", got)
	}
}
