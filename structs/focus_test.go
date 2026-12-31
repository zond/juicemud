package structs

import (
	"math"
	"math/rand/v2"
	"testing"
)

var head = map[string]bool{"head": true}

func TestHitPartShiftsMoveTheWeights(t *testing.T) {
	body := BodyConfig{Parts: map[string]BodyPartConfig{"a": {HitWeight: 1}, "b": {HitWeight: 1}}}
	// Ten levels up makes a ten times as likely as b, ten down a tenth.
	for _, c := range []struct {
		shift, roll float64
		want        string
	}{
		{10, 0.9, "a"}, {10, 0.92, "b"}, {-10, 0.08, "a"}, {-10, 0.1, "b"},
	} {
		if got := fighter("d", 100, nil).hitPart(body, map[string]float64{"a": c.shift}, fixedRng(t, c.roll)); got != c.want {
			t.Errorf("shift %v, roll %v landed on %q, want %q", c.shift, c.roll, got, c.want)
		}
	}
}

func TestFocusRollScalesShiftAndCostByTheRoll(t *testing.T) {
	ctx := kitContext()
	focus := Focus{Parts: head, Strength: 4, Cost: 0.5, Challenge: Challenge{Skills: map[string]bool{"aim": true}}}
	// The challenge is rolled four levels up, so the opposing roll is
	// scaled down here to give the wanted share of the two.
	harder := math.Pow(10, 0.4)
	for _, c := range []struct{ mine, theirs, shift, cost float64 }{
		{0.5, 0.5 / harder, 4, 2},
		{0.75, 0.25 / harder, 6, 1},
		{0.25, 0.75 / harder, 2, 3},
	} {
		shift, cost := focus.roll(ctx, fighter("a", 100, nil), "d", 0, fixedRng(t, c.mine, c.theirs))
		if !near(shift, c.shift) || !near(cost, c.cost) {
			t.Errorf("roll %v against %v: shift %v cost %v, want %v and %v", c.mine, c.theirs, shift, cost, c.shift, c.cost)
		}
	}
}

func TestFocusRollIsHarderTheStrongerItIs(t *testing.T) {
	ctx := kitContext()
	focus := Focus{Parts: head, Strength: 10, Cost: 1, Challenge: Challenge{Skills: map[string]bool{"aim": true}}}

	// Equal rolls against a challenge ten levels up: one part in eleven.
	shift, cost := focus.roll(ctx, fighter("a", 100, nil), "d", 0, fixedRng(t, 0.5, 0.5))

	if !near(shift, 20.0/11) || !near(cost, 200.0/11) {
		t.Errorf("shift %v cost %v, want %v and %v", shift, cost, 20.0/11, 200.0/11)
	}
}

func TestFocusRollWithoutPartsOrStrengthDoesNothing(t *testing.T) {
	ctx := kitContext()
	for _, focus := range []Focus{{Parts: head, Cost: 1}, {Strength: 5, Cost: 1}} {
		// No random numbers are given, so a roll would fail the test.
		if shift, cost := focus.roll(ctx, fighter("a", 100, nil), "d", 0, fixedRng(t)); shift != 0 || cost != 0 {
			t.Errorf("%+v: shift %v cost %v, want none", focus, shift, cost)
		}
	}
}

// headed returns a fighter with a head to aim at and to protect.
func headed(id string, skills map[string]float32) *Object {
	o := fighter(id, 100, skills)
	o.Unsafe.BodyConfigID = "humanoid"
	return o
}

func TestResolveAimCostsTheAttackForce(t *testing.T) {
	ctx := kitContext()
	swing := *testSword
	swing.Aim = Focus{Parts: head, Strength: 5, Cost: 1}
	attacker := fighter("a", 100, map[string]float32{"sword": 20})

	got := swing.Resolve(Act(ctx), attacker, headed("d", nil), Defences{}, paced(&swing), 0, fixedRng(t, 0.5, 0, 0, 0, 0, 0, 0, 0))

	if want := math.Pow(10, 1.5) / 2; !near(got.Force/want, 1) {
		t.Errorf("force %v, want %v", got.Force, want)
	}
}

func TestResolveAimIsRolledAgainstTheHandlingLevel(t *testing.T) {
	ctx := kitContext()
	swing := *testSword
	swing.Handling = 10
	swing.Aim = Focus{Parts: head, Strength: 5, Cost: 1, Challenge: Challenge{Skills: map[string]bool{"aim": true}}}
	// Aim at 15 is level with handling 10 plus strength 5, so equal rolls
	// are an even roll, which costs the 5 levels.
	attacker := fighter("a", 100, map[string]float32{"sword": 20, "aim": 15})

	got := swing.Resolve(Act(ctx), attacker, headed("d", nil), Defences{}, paced(&swing), 0, fixedRng(t, 0.5, 0.5, 0.5, 0, 0, 0, 0, 0, 0, 0))

	if want := math.Pow(10, 1.5) / 2; !near(got.Force/want, 1) {
		t.Errorf("force %v, want %v", got.Force, want)
	}
}

func TestResolveProtectCostsTheDefenceRolls(t *testing.T) {
	ctx := kitContext()
	defences := Defences{Dodge: testDodge.Dodge, Protect: Focus{Parts: head, Strength: 5, Cost: 1}}
	attacker := fighter("a", 100, map[string]float32{"sword": 40})
	defender := headed("d", map[string]float32{"dodge": 20})

	got := testSword.Resolve(Act(ctx), attacker, defender, defences, paced(testSword), 0, fixedRng(t, 0.9, 0.5, 0, 0, 0, 0))

	if want := math.Pow(10, (15.0-DefaultCombatRules().DefencePenalty)/10) / 2; !near(got.Removed[DodgePhase]/want, 1) {
		t.Errorf("dodge took %v, want %v", got.Removed[DodgePhase], want)
	}
}

func TestResolveProtectIsNotRolledAgainstTheAttacksHandling(t *testing.T) {
	ctx := kitContext()
	protect := Focus{Parts: head, Strength: 5, Cost: 1, Challenge: Challenge{Skills: map[string]bool{"protect": true}}}
	defences := Defences{Dodge: testDodge.Dodge, Protect: protect}
	attacker := fighter("a", 100, map[string]float32{"sword": 40})
	// Protect at 5 is level with the strength, so equal rolls are even and
	// cost the 5 levels, however hard the attacker's weapon is to handle.
	defender := headed("d", map[string]float32{"dodge": 20, "protect": 5})
	awkward := *testSword
	awkward.Handling = 10

	got := awkward.Resolve(Act(ctx), attacker, defender, defences, paced(&awkward), 0, fixedRng(t, 0.5, 0.5, 0.9, 0.5, 0, 0, 0, 0))

	if want := math.Pow(10, (15.0-DefaultCombatRules().DefencePenalty)/10) / 2; !near(got.Removed[DodgePhase]/want, 1) {
		t.Errorf("dodge took %v, want %v", got.Removed[DodgePhase], want)
	}
}

func TestResolveAimAndProtectMoveWhereTheHitLands(t *testing.T) {
	ctx := kitContext()
	attacker := fighter("a", 100, map[string]float32{"sword": 40})
	aimed := *testSword
	aimed.Aim = Focus{Parts: head, Strength: 10, Cost: 0.01}
	protect := Defences{Protect: Focus{Parts: head, Strength: 10, Cost: 0.01}}
	hits := func(swing Attack, defences Defences) int {
		rng, n := rand.New(rand.NewPCG(1, 2)), 0
		for range 2000 {
			if swing.Resolve(Act(ctx), attacker, human(), defences, paced(&swing), 0, rng).Part == "head" {
				n++
			}
		}
		return n
	}

	plain := hits(*testSword, Defences{})
	if got := hits(aimed, Defences{}); got < 3*plain {
		t.Errorf("aiming hit the head %d times against %d without", got, plain)
	}
	if got := hits(*testSword, protect); 3*got > plain {
		t.Errorf("protecting let the head be hit %d times against %d without", got, plain)
	}
	// Without a cost neither can be done at all: nothing written must not
	// mean aiming for free.
	free := *testSword
	free.Aim = Focus{Parts: head, Strength: 10}
	if got := hits(free, Defences{Protect: Focus{Parts: head, Strength: 10}}); got != plain {
		t.Errorf("aim and protection without a cost hit the head %d times against %d without", got, plain)
	}
	if got := hits(free, Defences{}); got != plain {
		t.Errorf("aiming without a cost hit the head %d times against %d without", got, plain)
	}
	// Equal aim and protection cancel out.
	if got := hits(aimed, protect); math.Abs(float64(got-plain)) > float64(plain)/3 {
		t.Errorf("aim against equal protection hit the head %d times against %d without", got, plain)
	}
}

func TestKitGivesAttacksAndDefencesTheStoredFocus(t *testing.T) {
	ctx := kitContext()
	who := human()
	who.Unsafe.AimedParts, who.Unsafe.AimStrength = head, 3
	who.Unsafe.ProtectedParts, who.Unsafe.ProtectStrength = map[string]bool{"torso": true}, 2

	attacks, defences := who.Kit(ctx, nil, nil, nil, nil)

	if !defences.Protect.Parts["torso"] || defences.Protect.Strength != 2 {
		t.Errorf("defences protect %+v", defences.Protect)
	}
	if len(attacks) == 0 {
		t.Fatal("no attacks")
	}
	for part, attack := range attacks {
		if !attack.Aim.Parts["head"] || attack.Aim.Strength != 3 {
			t.Errorf("%s aims %+v", part, attack.Aim)
		}
	}
}
