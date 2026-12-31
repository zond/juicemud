package structs

import (
	"math"
	"testing"
	"time"
)

func stance(attack, dodge float64) Stance {
	return Stance{Attack: attack, Dodge: dodge, Time: 4, Challenge: Challenge{Skills: map[string]bool{"stance": true}}}
}

func TestResolveStanceScalesTheAttackModifierByHowWellItIsHeld(t *testing.T) {
	ctx := kitContext()
	for _, c := range []struct{ modifier, mine, theirs, level float64 }{
		{10, 0.5, 0.5, 30},    // An even roll gives the bonus as written.
		{10, 0.75, 0.25, 35},  // A better roll gives up to twice the bonus.
		{-10, 0.5, 0.5, 10},   // An even roll gives the penalty as written.
		{-10, 0.75, 0.25, 15}, // A better roll takes away up to all of it.
	} {
		swing := *testSword
		swing.Stance = stance(c.modifier, 0)
		attacker := fighter("a", 100, map[string]float32{"sword": 20})
		got := swing.Resolve(Act(ctx), attacker, fighter("d", 100, nil), Defences{}, paced(&swing), 0, fixedRng(t, c.mine, c.theirs, 0.5, 0, 0, 0))
		if want := math.Pow(10, c.level/10) / 2; !near(got.Force/want, 1) {
			t.Errorf("modifier %v, roll %v against %v: force %v, want %v", c.modifier, c.mine, c.theirs, got.Force, want)
		}
	}
}

func TestResolveStanceScalesTheDefenceModifier(t *testing.T) {
	ctx := kitContext()
	defences := Defences{Dodge: testDodge.Dodge, Stance: stance(0, 10)}
	attacker := fighter("a", 100, map[string]float32{"sword": 40})
	defender := fighter("d", 100, map[string]float32{"dodge": 10})

	// The stance roll is three quarters of the way to perfect, so the
	// bonus is 15: dodge 10, plus 15, less the defence penalty.
	got := testSword.Resolve(Act(ctx), attacker, defender, defences, paced(testSword), 0, fixedRng(t, 0.75, 0.25, 0.9, 0.5, 0, 0, 0, 0))

	if want := math.Pow(10, (25.0-DefaultCombatRules().DefencePenalty)/10) / 2; !near(got.Removed[DodgePhase]/want, 1) {
		t.Errorf("dodge took %v, want %v", got.Removed[DodgePhase], want)
	}
}

func TestResolveStanceWithoutChallengeAppliesAsWritten(t *testing.T) {
	ctx := kitContext()
	swing := *testSword
	swing.Stance = Stance{Attack: -10}
	attacker := fighter("a", 100, map[string]float32{"sword": 20})

	got := swing.Resolve(Act(ctx), attacker, fighter("d", 100, nil), Defences{}, paced(&swing), 0, fixedRng(t, 0.5, 0, 0, 0))

	if want := 10.0 / 2; !near(got.Force, want) {
		t.Errorf("force %v, want %v", got.Force, want)
	}
}

func TestStanceTakeTimeIsShorterTheBetterTheRoll(t *testing.T) {
	ctx := kitContext()
	for _, c := range []struct {
		mine, theirs float64
		want         time.Duration
	}{
		{0.5, 0.5, 4 * time.Second},
		{0.75, 0.25, 2 * time.Second},
	} {
		if got := stance(0, 0).TakeTime(ctx, fighter("a", 100, nil), fixedRng(t, c.mine, c.theirs)); got.Round(time.Millisecond) != c.want {
			t.Errorf("roll %v against %v: takes %v, want %v", c.mine, c.theirs, got, c.want)
		}
	}
}

func TestKitGivesAttacksAndDefencesTheStoredStance(t *testing.T) {
	ctx := kitContext()
	ctx.ServerConfig().SetStance("low", stance(-2, 3))
	who := human()
	who.Unsafe.StanceConfigID = "low"

	attacks, defences := who.Kit(ctx, nil, nil, nil, nil)

	if defences.Stance.Dodge != 3 {
		t.Errorf("defences have stance %+v", defences.Stance)
	}
	for part, attack := range attacks {
		if attack.Stance.Attack != -2 {
			t.Errorf("%s has stance %+v", part, attack.Stance)
		}
	}

	who.Unsafe.StanceConfigID = "unknown"
	if _, defences := who.Kit(ctx, nil, nil, nil, nil); defences.Stance.Dodge != 0 || defences.Stance.Challenge.HasChallenge() {
		t.Errorf("an unknown stance gives %+v", defences.Stance)
	}
}

func TestServerConfigKeepsStancesThroughJSON(t *testing.T) {
	config := NewServerConfig()
	config.SetStance("low", stance(-2, 3))
	data, err := config.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	loaded := NewServerConfig()
	if err := loaded.UnmarshalJSON(data); err != nil {
		t.Fatal(err)
	}
	if got, found := loaded.GetStance("low"); !found || got.Attack != -2 || got.Dodge != 3 || !got.Challenge.Skills["stance"] {
		t.Errorf("loaded stance %+v, found %v", got, found)
	}
}
