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
		return Approach(ctx, runner, chaser, away, chaser.Footing(ctx, 1), from, fixedRng(t, rolls...))
	}

	// Rolls of 0.75 against 0.25 are a margin of a half: half a stride.
	if got := step(1, 0.75, 0.25); !near(got, 2) {
		t.Errorf("a won step back ends at %v m, want 2", got)
	}
	// The chaser can win, and closes half the way back to 1 metre.
	if got := step(3, 0.25, 0.75); !near(got, 2) {
		t.Errorf("a lost step back ends at %v m, want 2", got)
	}
	// Nobody contests: a full stride.
	away, _ := runner.Retreating(ctx, 1)
	if got := Approach(ctx, runner, chaser, away, Footing{}, 1, fixedRng(t)); got != 3 {
		t.Errorf("an uncontested step back ends at %v m, want 3", got)
	}
}

func TestRetreatIntervalFollowsTheSpeedRoll(t *testing.T) {
	ctx := kitContext()
	steps := Retreat{MinInterval: 1, MaxInterval: 3}

	if got := steps.Interval(ctx, human(), fixedRng(t)); got != 2*time.Second {
		t.Errorf("without a speed challenge a step takes %v, want 2s", got)
	}
	steps.Speed = Challenge{Skills: map[string]bool{"speed": true}}
	if got := steps.Interval(ctx, human(), fixedRng(t, 0.75, 0.25)); got.Round(time.Millisecond) != 1500*time.Millisecond {
		t.Errorf("a good speed roll gives %v, want 1.5s", got)
	}
}

func TestFootingIsLameByTheShareOfStandingPartsLost(t *testing.T) {
	ctx := kitContext()
	for _, c := range []struct {
		name  string
		parts map[string]BodyPartState
		want  float64
	}{
		{"whole", nil, 0},
		{"a disabled foot", map[string]BodyPartState{"leftFoot": {Damage: 10}}, 0.5},
		// The foot is whole, but the leg above it does not work.
		{"a disabled leg", map[string]BodyPartState{"leftLeg": {Damage: 30}}, 0.5},
		{"a lost leg and a disabled foot", map[string]BodyPartState{"leftLeg": {Severed: true}, "rightFoot": {Damage: 10}}, 1},
		{"a disabled arm", map[string]BodyPartState{"leftArm": {Damage: 20}}, 0},
	} {
		who := human()
		who.Unsafe.BodyParts = c.parts
		if got := who.Footing(ctx, 1).Lame; got != c.want {
			t.Errorf("%s: lame %v, want %v", c.name, got, c.want)
		}
		if got, _ := who.Retreating(ctx, 1); got.Lame != c.want {
			t.Errorf("%s: retreating lame %v, want %v", c.name, got.Lame, c.want)
		}
	}
	// A body that stands on nothing in particular is never lame.
	if got := fighter("crate", 10, nil).Footing(ctx, 1).Lame; got != 0 {
		t.Errorf("a crate is lame by %v", got)
	}
}

func TestApproachLameFighterMovesLess(t *testing.T) {
	ctx := kitContext()
	a, d := human(), human()
	d.Unsafe.ID = "d"
	feet := map[string]bool{"footwork": true}
	move := func(mine, theirs float64, rolls ...float64) float64 {
		return Approach(ctx, a, d, Footing{Skills: feet, Distance: 0.5, Lame: mine}, Footing{Skills: feet, Distance: 2.5, Lame: theirs}, 1.5, fixedRng(t, rolls...))
	}

	// A margin of a half would go half way, and half lame goes half of that.
	if got := move(0.5, 0, 0.75, 0.25); !near(got, 1.25) {
		t.Errorf("a half lame attacker who won ends at %v m, want 1.25", got)
	}
	if got := move(0, 0.5, 0.25, 0.75); !near(got, 1.75) {
		t.Errorf("a half lame defender who won ends at %v m, want 1.75", got)
	}
	if got := move(1, 0, 0.75, 0.25); !near(got, 1.5) {
		t.Errorf("an attacker who cannot move ends at %v m, want 1.5", got)
	}
	// A defender who cannot move does not contest: nothing is rolled.
	if got := move(0, 1); got != 0.5 {
		t.Errorf("against a defender who cannot move the attacker ends at %v m, want 0.5", got)
	}
	// Uncontested, a half lame attacker gets half way.
	if got := Approach(ctx, a, d, Footing{Skills: feet, Distance: 0.5, Lame: 0.5}, Footing{}, 1.5, fixedRng(t)); !near(got, 1) {
		t.Errorf("an uncontested half lame attacker ends at %v m, want 1", got)
	}
}
