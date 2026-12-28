package structs

import (
	"maps"
	"math"
	"testing"
	"time"
)

func TestAParriedMissileDoesNotOpenTheAttacker(t *testing.T) {
	parry := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}}, Dodge: testDodge.Dodge}
	opened := func(missile bool) bool {
		ctx := newTestContext(testConfig(), time.Unix(1000, 0))
		attacker := fighter("a", 100, map[string]float32{"sword": 10})
		defender := fighter("d", 100, map[string]float32{"parry": 30})
		shot := *testSword
		shot.Missile = missile
		if got := shot.Resolve(Act(ctx), attacker, defender, parry, 0, fixedRng(t, 0.5, 0.9)); got.StoppedBy != ParryPhase {
			t.Fatalf("stopped by %q, want the parry", got.StoppedBy)
		}
		return attacker.opening(ctx) > 0
	}
	if !opened(false) {
		t.Errorf("a parried blow did not open the attacker")
	}
	if opened(true) {
		t.Errorf("a parried missile opened the attacker, who holds nothing that was knocked aside")
	}
}

func TestAimingAtAPartTheBodyLacksCostsNothing(t *testing.T) {
	ctx := kitContext()
	swing := *testSword
	swing.Aim = Focus{Parts: head, Strength: 5, Cost: 1}
	attacker := fighter("a", 100, map[string]float32{"sword": 20})

	// A crate has no head.
	if got := swing.Resolve(Act(ctx), attacker, fighter("d", 100, nil), Defences{}, 0, fixedRng(t, 0.5, 0, 0)).Force; !near(got, 50) {
		t.Errorf("aimed at the head of a thing without one the blow has force %v, want the whole 50", got)
	}
	// Nor has someone who lost it.
	headless := headed("d", nil)
	headless.Unsafe.BodyParts = map[string]BodyPartState{"head": {Severed: true}}
	if got := swing.Resolve(Act(ctx), attacker, headless, Defences{}, 0, fixedRng(t, 0.5, 0, 0, 0, 0, 0, 0, 0)).Force; !near(got, 50) {
		t.Errorf("aimed at a severed head the blow has force %v, want the whole 50", got)
	}
	// The aim is still there for the next target that has a head.
	if got, want := swing.Resolve(Act(ctx), attacker, headed("e", nil), Defences{}, 0, fixedRng(t, 0.5, 0, 0, 0, 0, 0, 0, 0)).Force, math.Pow(10, 1.5)/2; !near(got/want, 1) {
		t.Errorf("aimed at a head after those the blow has force %v, want the %v of an aimed blow", got, want)
	}
}

func TestTwoWhoAgreeMoveInsideAReach(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	a, d := fighter("a", 100, nil), fighter("d", 100, nil)
	// Both want to be nearer than 4 m, and each is inside the other's
	// reach of 5. With a tenth of a second at 8 m/s each they close
	// 1.6 m, and nothing is rolled.
	mine := Footing{Skills: testFootwork, Distance: 0.5, Time: time.Second / 10, Reach: 5}
	theirs := Footing{Skills: testFootwork, Distance: 1, Time: time.Second / 10, Reach: 5}
	if got := Approach(Act(ctx), a, d, mine, theirs, 4, fixedRng(t)).Distance; !near(got, 2.4) {
		t.Errorf("two who both want to be nearer ended at %v m, want 2.4", got)
	}
	// With time enough they run to where the first has what they want.
	// The other, who wants to go on, has a weapon that reaches there,
	// so the rest is footwork: a roll of 0.75 against 0.25 wins half of
	// the half metre left.
	mine.Time, theirs.Time = ample, ample
	mine.Reach = 0
	if got := Approach(Act(ctx), a, d, mine, theirs, 4, fixedRng(t, 0.75, 0.25)).Distance; !near(got, 0.75) {
		t.Errorf("with time enough they ended at %v m, want 0.75", got)
	}
}

func TestProtectingAPartTheBodyLacksCostsNothing(t *testing.T) {
	ctx := kitContext()
	defences := Defences{Dodge: testDodge.Dodge, Protect: Focus{Parts: head, Strength: 5, Cost: 1}}
	attacker := fighter("a", 100, map[string]float32{"sword": 40})
	crate := fighter("d", 100, map[string]float32{"dodge": 20})

	got := testSword.Resolve(Act(ctx), attacker, crate, defences, 0, fixedRng(t, 0.9, 0.5, 0, 0))
	if want := math.Pow(10, (20-DefaultCombatRules().DefencePenalty)/10) / 2; !near(got.Removed[DodgePhase]/want, 1) {
		t.Errorf("dodge took %v, want the %v of an unspoilt dodge", got.Removed[DodgePhase], want)
	}
}

func TestASkillAboveItsTheoreticalLevelGrowsNoFasterThanOneLevelWithIt(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	growth := func(practical float32) float32 {
		o := fighter("a", 100, nil)
		o.Unsafe.Learning = true
		o.Unsafe.Skills["sword"] = Skill{Name: "sword", Practical: practical, Theoretical: 10}
		check := Challenge{Skills: map[string]bool{"sword": true}, Level: 10}
		check.Check(ctx, o, "d", fixedRng(t, 0.5, 0.5))
		return o.Unsafe.Skills["sword"].Theoretical - 10
	}
	level := growth(10)
	for _, practical := range []float32{11, 15} {
		if got := growth(practical); got != level {
			t.Errorf("with Practical %v over Theoretical 10 the skill grew %v, want the %v of Practical 10", practical, got, level)
		}
	}
}

func TestRangeIsTheBestDistanceAndTheOuterBand(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	for _, tc := range []struct {
		attack Attack
		want   float64
	}{
		{Attack{Distance: 2, Outer: 1}, 3},
		{Attack{Distance: 2}, 2 + DefaultCombatRules().Outer},
		{Attack{Distance: 15, Outer: 45, Missile: true}, 60},
	} {
		if got := tc.attack.Range(ctx); !near(got, tc.want) {
			t.Errorf("%+v can be made from %v m, want %v", tc.attack, got, tc.want)
		}
	}
}

func TestAimingAtEveryPartCostsNothing(t *testing.T) {
	ctx := kitContext()
	// A body with a part that is never hit, on someone who lost a hand:
	// every part left to hit is all but those two.
	haloed := DefaultBodyConfigs()["humanoid"]
	haloed.Parts = maps.Clone(haloed.Parts)
	haloed.Parts["halo"] = BodyPartConfig{Parent: "head"}
	ctx.ServerConfig().SetBodyConfig("haloed", haloed)
	defender := fighter("d", 100, nil)
	defender.Unsafe.BodyConfigID = "haloed"
	defender.Unsafe.BodyParts = map[string]BodyPartState{"leftHand": {Severed: true}}

	swing := *testSword
	swing.Aim = Focus{Parts: map[string]bool{}, Strength: 5, Cost: 1}
	for part := range haloed.Parts {
		swing.Aim.Parts[part] = part != "halo" && part != "leftHand"
	}
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	if got := swing.Resolve(Act(ctx), attacker, defender, Defences{}, 0, fixedRng(t, 0.5, 0, 0, 0, 0, 0, 0, 0)).Force; !near(got, 50) {
		t.Errorf("aimed at every part the blow has force %v, want the whole 50", got)
	}
}

func TestProtectingEveryPartCostsNothing(t *testing.T) {
	ctx := kitContext()
	// A crate is one part.
	defences := Defences{Dodge: testDodge.Dodge, Protect: Focus{Parts: map[string]bool{"body": true}, Strength: 5, Cost: 1}}
	attacker := fighter("a", 100, map[string]float32{"sword": 40})
	crate := fighter("d", 100, map[string]float32{"dodge": 20})

	got := testSword.Resolve(Act(ctx), attacker, crate, defences, 0, fixedRng(t, 0.9, 0.5, 0, 0))
	if want := math.Pow(10, (20-DefaultCombatRules().DefencePenalty)/10) / 2; !near(got.Removed[DodgePhase]/want, 1) {
		t.Errorf("dodge took %v, want the %v of an unspoilt dodge", got.Removed[DodgePhase], want)
	}
}

func TestNobodyStrugglesWithoutTimeToMove(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	a := fighter("a", 100, map[string]float32{"footwork": 10, "stamina": 10})
	d := fighter("d", 100, map[string]float32{"footwork": 10})
	mine := Footing{Skills: testFootwork, Distance: 2.5, Effort: testEffort, Reach: inReach}
	theirs := Footing{Skills: testFootwork, Distance: 0.5, Reach: inReach}
	if got := Approach(Act(ctx), a, d, mine, theirs, 1.5, fixedRng(t)); got != (Settled{Distance: 1.5}) {
		t.Errorf("with no time to move the distance was settled as %+v, want nobody moved from 1.5", got)
	}
	if a.Unsafe.Skills["footwork"].LastUsedAt != 0 || a.Unsafe.Skills["stamina"].LastUsedAt != 0 {
		t.Errorf("with no time to move, footwork or stamina was used")
	}
}

func TestArmourTheBlowDoesNotReachIsNotRolled(t *testing.T) {
	used := func(skill string) Armour {
		layer := plate(10)
		layer.Use = Requirement{Challenge: Challenge{Skills: map[string]bool{skill: true}}, Penalty: 10}
		return layer
	}
	broken := used("outer")
	broken.Gear = Gear{Item: item(0)}
	got, defender := armoured(t, testSword, map[string][]Armour{"torso": {broken, plate(30), used("inner")}})
	if got.StoppedBy != ArmourPhase {
		t.Fatalf("stopped by %q, want the armour", got.StoppedBy)
	}
	for _, skill := range []string{"outer", "inner"} {
		if defender.Unsafe.Skills[skill].LastUsedAt != 0 {
			t.Errorf("the use skill of the %s layer was rolled, though the layer did nothing", skill)
		}
	}
}

func TestArmourAgainstADamageTypeItDoesNotCoverIsNotRolled(t *testing.T) {
	mail := plate(10)
	mail.Use = Requirement{Challenge: Challenge{Skills: map[string]bool{"armour": true}}, Penalty: 10}
	torch := *testSword
	torch.Damage = map[string]float64{"fire": 20}
	got, defender := armoured(t, &torch, map[string][]Armour{"torso": {mail}})
	if _, found := got.Removed[ArmourPhase]; found {
		t.Errorf("armour is in the record of a blow it does not protect against: %v", got.Removed)
	}
	if defender.Unsafe.Skills["armour"].LastUsedAt != 0 {
		t.Errorf("the use skill of armour that could stop nothing was rolled")
	}
}

func TestAStanceIsRolledOnlyForTheSideItChanges(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	held := Challenge{Skills: map[string]bool{"stance": true}}
	rolled := func(stance Stance) (attacking, defending bool) {
		attacker := fighter("a", 100, map[string]float32{"sword": 10})
		defender := fighter("d", 1000, map[string]float32{"dodge": 10})
		swing := *testSword
		swing.Stance = stance
		defences := Defences{Dodge: testDodge.Dodge, Stance: stance}
		swing.Resolve(Act(ctx), attacker, defender, defences, 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5))
		return attacker.Unsafe.Skills["stance"].LastUsedAt != 0, defender.Unsafe.Skills["stance"].LastUsedAt != 0
	}
	parrying := func(stance Stance) bool {
		defender := fighter("d", 1000, map[string]float32{"parry": 10, "dodge": 10})
		defences := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}}, Dodge: testDodge.Dodge, Stance: stance}
		testSword.Resolve(Act(ctx), fighter("a", 100, map[string]float32{"sword": 10}), defender, defences, 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5))
		return defender.Unsafe.Skills["stance"].LastUsedAt != 0
	}
	if !parrying(Stance{Parry: 3, Challenge: held}) {
		t.Errorf("a stance for parrying only was not rolled by a defender who parries")
	}
	if attacking, defending := rolled(Stance{Attack: 3, Challenge: held}); !attacking || defending {
		t.Errorf("a stance for attack only: rolled by the attacker %v and the defender %v, want only the attacker", attacking, defending)
	}
	if attacking, defending := rolled(Stance{Dodge: 3, Challenge: held}); attacking || !defending {
		t.Errorf("a stance for dodging only: rolled by the attacker %v and the defender %v, want only the defender", attacking, defending)
	}
	// The defender dodges and has nothing to parry or block with.
	if attacking, defending := rolled(Stance{Parry: 3, Block: 3, Challenge: held}); attacking || defending {
		t.Errorf("a stance for parry and block only, on one who can do neither: rolled by the attacker %v and the defender %v, want neither", attacking, defending)
	}
}
