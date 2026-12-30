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
	body, _ := human().bodyConfig(ctx)
	if body.Retreat.Distance != 20 {
		t.Errorf("a person gets away at %v m, want 20", body.Retreat.Distance)
	}
	got = human().Retreating(ctx, 3, 1.5)
	if !got.Skills["footwork"] || got.Distance != body.Retreat.Distance || !got.Turned {
		t.Errorf("a person out of reach retreats with %+v", got)
	}
	// One who is already further off than they need to be does not run
	// back towards the opponent.
	if got = human().Retreating(ctx, 30, 1.5); got.Distance != 30 {
		t.Errorf("a person 30 m off retreats to %v m, want to stay at 30", got.Distance)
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
