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
		if got := shot.Resolve(Act(ctx), attacker, defender, parry, paced(&shot), 0, fixedRng(t, 0.5, 0.9)); got.StoppedBy != ParryPhase {
			t.Fatalf("stopped by %q, want the parry", got.StoppedBy)
		}
		return attacker.opening(ctx, Opened) > 0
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
	if got := swing.Resolve(Act(ctx), attacker, fighter("d", 100, nil), Defences{}, paced(&swing), 0, fixedRng(t, 0.5, 0, 0)).Force; !near(got, 50) {
		t.Errorf("aimed at the head of a thing without one the blow has force %v, want the whole 50", got)
	}
	// Nor has someone who lost it.
	headless := headed("d", nil)
	headless.Unsafe.BodyParts = map[string]BodyPartState{"head": {Severed: true}}
	if got := swing.Resolve(Act(ctx), attacker, headless, Defences{}, paced(&swing), 0, fixedRng(t, 0.5, 0, 0, 0, 0, 0, 0, 0)).Force; !near(got, 50) {
		t.Errorf("aimed at a severed head the blow has force %v, want the whole 50", got)
	}
	// The aim is still there for the next target that has a head.
	if got, want := swing.Resolve(Act(ctx), attacker, headed("e", nil), Defences{}, paced(&swing), 0, fixedRng(t, 0.5, 0, 0, 0, 0, 0, 0, 0)).Force, math.Pow(10, 1.5)/2; !near(got/want, 1) {
		t.Errorf("aimed at a head after those the blow has force %v, want the %v of an aimed blow", got, want)
	}
}

func TestTwoWhoAgreeMoveInsideAReach(t *testing.T) {
	f := face(t, 4)
	// Both want to be nearer than 4 m, and each is inside the other's
	// reach of 5. They close at 8 m/s each, and nothing is rolled.
	mine := Footing{Skills: testFootwork, Distance: 0.5, Reach: 5}
	theirs := Footing{Skills: testFootwork, Distance: 1, Reach: 5}
	look := f.move(0, mine, theirs)
	if got := f.distance(100 * ms); !near(got, 2.4) {
		t.Errorf("two who both want to be nearer are %v m apart after 100 ms, want 2.4", got)
	}
	// They run to where the first has what they want. The other, who
	// wants to go on, has a weapon that reaches there, so the rest is
	// footwork: a roll of 0.75 against 0.25 wins half of the half metre
	// left.
	if got := f.distance(look.Sub(then)); !near(got, 1) {
		t.Fatalf("the run ended at %v m, want 1", got)
	}
	mine.Reach = 0
	f.move(look.Sub(then), mine, theirs, 0.75, 0.25)
	if got := f.distance(time.Minute); !near(got, 0.75) {
		t.Errorf("after the struggle they ended at %v m, want 0.75", got)
	}
}

func TestProtectingAPartTheBodyLacksCostsNothing(t *testing.T) {
	ctx := kitContext()
	defences := Defences{Dodge: testDodge.Dodge, Protect: Focus{Parts: head, Strength: 5, Cost: 1}}
	attacker := fighter("a", 100, map[string]float32{"sword": 40})
	crate := fighter("d", 100, map[string]float32{"dodge": 20})

	got := testSword.Resolve(Act(ctx), attacker, crate, defences, paced(testSword), 0, fixedRng(t, 0.9, 0.5, 0, 0))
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
	if got := swing.Resolve(Act(ctx), attacker, defender, Defences{}, paced(&swing), 0, fixedRng(t, 0.5, 0, 0, 0, 0, 0, 0, 0)).Force; !near(got, 50) {
		t.Errorf("aimed at every part the blow has force %v, want the whole 50", got)
	}
}

func TestProtectingEveryPartCostsNothing(t *testing.T) {
	ctx := kitContext()
	// A crate is one part.
	defences := Defences{Dodge: testDodge.Dodge, Protect: Focus{Parts: map[string]bool{"body": true}, Strength: 5, Cost: 1}}
	attacker := fighter("a", 100, map[string]float32{"sword": 40})
	crate := fighter("d", 100, map[string]float32{"dodge": 20})

	got := testSword.Resolve(Act(ctx), attacker, crate, defences, paced(testSword), 0, fixedRng(t, 0.9, 0.5, 0, 0))
	if want := math.Pow(10, (20-DefaultCombatRules().DefencePenalty)/10) / 2; !near(got.Removed[DodgePhase]/want, 1) {
		t.Errorf("dodge took %v, want the %v of an unspoilt dodge", got.Removed[DodgePhase], want)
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
		swing.Resolve(Act(ctx), attacker, defender, defences, paced(&swing), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5))
		return attacker.Unsafe.Skills["stance"].LastUsedAt != 0, defender.Unsafe.Skills["stance"].LastUsedAt != 0
	}
	parrying := func(stance Stance) bool {
		defender := fighter("d", 1000, map[string]float32{"parry": 10, "dodge": 10})
		defences := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}}, Dodge: testDodge.Dodge, Stance: stance}
		testSword.Resolve(Act(ctx), fighter("a", 100, map[string]float32{"sword": 10}), defender, defences, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5))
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

// The dead neither bleed nor heal: one brought back bleeds from then on.
func TestOneBroughtBackDoesNotBleedForTheTimeTheyWereDead(t *testing.T) {
	ctx, defender := bodiedAs(t, bleeder())
	// The wound drains 0.2 a second at first and closes after 100.
	chop(t, ctx, defender, "slashing", 20, 0.9)
	defender.Unsafe.Health = 1
	later(ctx, 10)
	defender.SettleBody(ctx)
	if !defender.Dead() {
		t.Fatalf("health %v after bleeding 1.9, want dead", defender.Unsafe.Health)
	}

	later(ctx, 95)
	defender.SettleBody(ctx)
	defender.Unsafe.Health = 1
	later(ctx, 200)
	defender.SettleBody(ctx)

	// Five seconds are left of the wound, at 0.01 a second and falling.
	if got := float64(defender.Unsafe.Health); !near(got, 0.975) {
		t.Errorf("health %v after being brought back with five seconds of the wound left, want 0.975", got)
	}
}

func TestAPartBelowACutIsForgottenAtOnce(t *testing.T) {
	ctx, defender := bodiedAs(t, healer())
	if got := chop(t, ctx, defender, "slashing", 4, 0.3, 0.5, 0.5); got.Part != "hand" {
		t.Fatalf("hit the %s, want the hand", got.Part)
	}
	if got := chop(t, ctx, defender, "slashing", 61, 0.1, 0.5, 0.5); !got.Severed {
		t.Fatalf("the arm is still on")
	}

	later(ctx, 1)
	defender.SettleBody(ctx)

	if hand, hurt := defender.Unsafe.BodyParts["hand"]; hurt {
		t.Errorf("the hand that went with the arm is still healing: %+v", hand)
	}
	if !defender.Unsafe.BodyParts["arm"].Severed {
		t.Errorf("the cut is forgotten")
	}
}

func TestForgettingNeverRaisesASkill(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("sword", SkillConfig{Forget: Duration(time.Hour)})
	now := time.Unix(1000000, 0)
	who := &Object{Unsafe: &ObjectDO{ID: "a", Skills: map[string]Skill{
		"sword": {Name: "sword", Practical: 10, Theoretical: 50, LastUsedAt: Stamp(now.Add(-200 * time.Hour)).Uint64()},
	}}}

	if got := who.EffectiveSkills(newTestContext(config, now), map[string]bool{"sword": true}); !near(got, 10) {
		t.Errorf("a skill at 10 of 50, long unused, is rolled at %v, want 10", got)
	}

	half := &Object{Unsafe: &ObjectDO{ID: "b", Skills: map[string]Skill{
		"sword": {Name: "sword", Practical: 25, Theoretical: 50, LastUsedAt: Stamp(now.Add(-200 * time.Hour)).Uint64()},
	}}}
	if got := half.EffectiveSkills(newTestContext(config, now), map[string]bool{"sword": true}); got != 25 {
		t.Errorf("a skill at half of what was learnt, long unused, is rolled at %v, want 25", got)
	}

	fresh := &Object{Unsafe: &ObjectDO{ID: "c", Skills: map[string]Skill{
		"sword": {Name: "sword", Practical: 50, Theoretical: 50, LastUsedAt: Stamp(now.Add(-time.Nanosecond)).Uint64()},
	}}}
	if got := fresh.EffectiveSkills(newTestContext(config, now), map[string]bool{"sword": true}); got > 50 {
		t.Errorf("a skill at 50 just used is rolled at %v, above what it is", got)
	}
}

// An opening lowers the guard, not what is worn: a shield strapped on as
// armour protects as well after it was knocked aside.
func TestAnOpeningDoesNotWeakenArmour(t *testing.T) {
	strapped := plate(10)
	strapped.Gear = Gear{Item: item(10)}
	strapped.Item.open(Opened, math.MaxUint64)

	// The numbers past the blow's own are for the wear of the layer.
	got, _ := armoured(t, testSword, map[string][]Armour{"torso": {strapped}}, 0.5, 0.5, 0.5, 0.5)

	if !near(got.Removed[ArmourPhase], 5) {
		t.Errorf("armour that was just parried removed %v, want the 5 it always does", got.Removed[ArmourPhase])
	}
}

// What went beyond the health a part had counts towards cutting it off,
// not what went beyond the health it would have had below nothing.
func TestOverkillOnAPartBelowNothingIsTheWholeHitAndNoMore(t *testing.T) {
	ctx, defender := bodiedAs(t, severable)
	chop(t, ctx, defender, "slashing", 30, 0.1)
	if left, _ := defender.partHealth("arm", severable.Parts["arm"]); !near(left, -10) {
		t.Fatalf("the arm has %v left, want -10", left)
	}

	// 39 halved by slashing is 19.5: not the 20 it takes.
	if got := chop(t, ctx, defender, "slashing", 39, 0.1); got.Severed {
		t.Errorf("a blow of 39 cut off an arm of 20 that was at -10")
	}
	if got := chop(t, ctx, defender, "slashing", 41, 0.1); !got.Severed {
		t.Errorf("a blow of 41 did not cut off an arm of 20 that was below nothing")
	}
}

func TestThePartsDamageMultiplierCountsTowardsSevering(t *testing.T) {
	soft := BodyConfig{Parts: maps.Clone(severable.Parts)}
	arm := soft.Parts["arm"]
	arm.DamageMult = 2
	soft.Parts["arm"] = arm

	// 29 doubled is 58, which is 38 over the arm's 20. Slashing halves
	// that to 19: not enough. 31 gives 21.
	ctx, defender := bodiedAs(t, soft)
	if got := chop(t, ctx, defender, "slashing", 29, 0.1); got.Part != "arm" || got.Severed {
		t.Errorf("a blow of 29 hit the %s and cut %v, want the arm still on", got.Part, got.Severed)
	}
	ctx, defender = bodiedAs(t, soft)
	if got := chop(t, ctx, defender, "slashing", 31, 0.1); !got.Severed {
		t.Errorf("a blow of 31 on an arm that takes double did not cut it off")
	}
}

// A skill used with something slow recovers in the longer of the two
// times, not in both after each other.
func TestTheLongerOfRecoveryAndRechargeCounts(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("parry", SkillConfig{Recharge: 10})
	now := time.Unix(1000, 0)
	level := func(recovery SkillDuration) float64 {
		who := &Object{Unsafe: &ObjectDO{ID: "a", Skills: map[string]Skill{
			"parry": {Name: "parry", Practical: 10, Theoretical: 10, LastUsedAt: Stamp(now.Add(-5 * time.Second)).Uint64()},
		}}}
		return who.effectiveSkills(newTestContext(config, now), map[string]bool{"parry": true}, recovery)
	}
	// Half the time gives a quarter of the skill back.
	quarter, sixteenth := 10+10*math.Log10(0.25), 10+10*math.Log10(1.0/16)
	if got := level(0); !near(got, quarter) {
		t.Errorf("half its own 10 seconds later the skill is at %v, want %v", got, quarter)
	}
	if got := level(10); !near(got, quarter) {
		t.Errorf("with a recovery time as long as its own the skill is at %v, want %v", got, quarter)
	}
	if got := level(20); !near(got, sixteenth) {
		t.Errorf("with a recovery time of 20 seconds the skill is at %v, want %v", got, sixteenth)
	}
	// A quick weapon does not make a skill that tires recover faster.
	if got := level(4); !near(got, quarter) {
		t.Errorf("with a recovery time of 4 seconds the skill is at %v, want %v: its own 10 seconds count", got, quarter)
	}
}

// The blame goes by the levels the skills were rolled at, with what an
// effect or a hurt part takes off them.
func TestCheckWithDetailsBlamesASkillAnEffectLowers(t *testing.T) {
	config := testConfig()
	config.SetEffect("numb", EffectConfig{Skills: map[string]float64{"left": -19}})
	challenge := &Challenge{Skills: map[string]bool{"left": true, "right": true}, Level: 40}
	blamed := map[string]int{}
	for i := range 500 {
		challenger := fighter("c", 100, map[string]float32{"left": 20, "right": 20})
		challenger.Unsafe.Effects = map[string]Effect{"cold": {ConfigID: "numb", Strength: 1}}
		ctx := newTestContext(config, time.Unix(int64(1000+i*100), 0))
		if _, name := challenge.CheckWithDetails(ctx, challenger, "target"); name != "" {
			blamed[name]++
		}
	}
	if blamed["left"] <= 4*blamed["right"] {
		t.Errorf("the lowered skill was blamed %v times and the other %v, want it blamed far more often", blamed["left"], blamed["right"])
	}
}

// The numbers the design states for the built-in person and for where a
// fight starts.
func TestBuiltInNumbersAreTheOnesTheDesignStates(t *testing.T) {
	person := DefaultBodyConfigs()["humanoid"]
	if got := DefaultWeaponConfigs()["fist"].HandPenalty; got != 3 {
		t.Errorf("the built-in fist loses %v levels for a missing hand, want 3", got)
	}
	if person.BleedFactor != 0.01 || person.LightBleed != 0.01 || person.WoundDuration != 60 || person.HealTime != 3600 {
		t.Errorf("a person bleeds %v a second per point of damage, not below %v, for %v seconds, and heals in %v; want 0.01, 0.01, 60 and 3600",
			person.BleedFactor, person.LightBleed, person.WoundDuration, person.HealTime)
	}
	type size struct {
		weight, health float64
		carries        bool
	}
	parts := map[string]size{
		"head": {0.09, 0.2, false}, "torso": {0.36, 0.5, false},
		"leftArm": {0.07, 0.2, false}, "rightArm": {0.07, 0.2, false},
		"leftHand": {0.02, 0.1, false}, "rightHand": {0.02, 0.1, false},
		"leftLeg": {0.14, 0.3, false}, "rightLeg": {0.14, 0.3, false},
		"leftFoot": {0.04, 0.1, true}, "rightFoot": {0.04, 0.1, true},
	}
	if len(person.Parts) != len(parts) {
		t.Errorf("a person has %v parts, want %v", len(person.Parts), len(parts))
	}
	for name, want := range parts {
		part := person.Parts[name]
		if part.HitWeight != want.weight || part.HealthFraction != want.health {
			t.Errorf("%s has hit weight %v and health %v, want %v and %v", name, part.HitWeight, part.HealthFraction, want.weight, want.health)
		}
		if part.Carries != want.carries {
			t.Errorf("%s carries the body: %v, want %v", name, part.Carries, want.carries)
		}
	}
	if got := DefaultCombatRules().Start; got != 3 {
		t.Errorf("fights start %v metres apart, want 3", got)
	}
}

// Aiming at three targets is two more than one, and costs twice what one
// more does.
func TestMultiTargetingCostsForEachExtraTarget(t *testing.T) {
	ctx := kitContext()
	arm := BodyPartConfig{Parent: "body", HealthFraction: 0.2, HitWeight: 1, NaturalAttack: "fist"}
	ctx.ServerConfig().SetBodyConfig("three arms", BodyConfig{
		Parts: map[string]BodyPartConfig{
			"body": {HealthFraction: 1, HitWeight: 1},
			"a":    arm, "b": arm, "c": arm,
		},
		MultiTarget: Requirement{Challenge: Challenge{Skills: map[string]bool{"multi targeting": true}}, Penalty: 8},
	})
	who := fighter("h", 100, nil)
	who.Unsafe.BodyConfigID = "three arms"

	for targets, aims := range map[int]map[string]string{
		1: {"a": "x", "b": "x", "c": "x"},
		2: {"a": "x", "b": "y", "c": "y"},
		3: {"a": "x", "b": "y", "c": "z"},
	} {
		attacks, _ := who.Kit(ctx, nil, nil, aims, nil)
		if got := attacks["a"].Handicaps; len(attacks) != 3 || len(got) != 0 {
			t.Fatalf("at %d targets: %d attacks and the main one handicapped by %+v, want 3 and none", targets, len(attacks), got)
		}
		for _, part := range []string{"b", "c"} {
			got := attacks[part].Handicaps
			if targets == 1 {
				if len(got) != 0 {
					t.Errorf("%s at one target is handicapped: %+v", part, got)
				}
				continue
			}
			if want := 8 * float64(targets-1); len(got) != 1 || got[0].Penalty != want {
				t.Errorf("%s at %d targets: handicaps %+v, want one of %v", part, targets, got, want)
			}
		}
	}
}

// One who has passed out does nothing, so warding off is no effort for
// them: it is not rolled, and it neither tires nor trains them.
func TestAnUnconsciousDefenderDoesNoEffort(t *testing.T) {
	ctx, defender := bodied(t)
	defender.Unsafe.Skills = map[string]Skill{"stamina": {Name: "stamina", Practical: 10, Theoretical: 10}}
	defences := Defences{
		Dodge:  Defence{Bonus: defended},
		Effort: Requirement{Challenge: Challenge{Skills: map[string]bool{"stamina": true}, Level: 10}, Penalty: 10},
	}
	strike(t, ctx, defender, 0.3)
	if !defender.Unconscious(ctx) {
		t.Fatalf("a blow to the head did not put the defender out")
	}
	attacker := fighter("a", 100, map[string]float32{"sword": 20})

	// Attack, dodge, where the body is hit: an effort roll would ask for
	// one more.
	got := testSword.Resolve(Act(ctx), attacker, defender, defences, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.9))

	if !near(got.Removed[DodgePhase], 5) {
		t.Errorf("dodge removed %v, want 5: the bonus, with nothing off it for effort", got.Removed[DodgePhase])
	}
	if stamina := defender.Unsafe.Skills["stamina"]; stamina.LastUsedAt != 0 || stamina.Theoretical != 10 {
		t.Errorf("stamina after a blow taken unconscious is %+v, want it untouched", stamina)
	}
}

// A block wears the shield by the share of the whole blow it stopped,
// whatever a parry took before it.
func TestABlockAfterAParryWearsByItsShareOfTheWholeBlow(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	defender := fighter("d", 100, map[string]float32{"parry": defended, "block": defended})
	shield := item(10)
	defences := Defences{
		Parry: Defence{Skills: map[string]bool{"parry": true}},
		Block: Defence{Skills: map[string]bool{"block": true}, Gear: Gear{Item: shield}},
	}

	// Attack, parry, dodge, block, where the shield is hit, where the
	// body is hit.
	got := testSword.Resolve(Act(ctx), attacker, defender, defences, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0, 0.5, 0, 0))

	// Parry and block each took 5 of 50. A tenth of the 20 written damage
	// is 2; a ninth, of what the parry left, would be more.
	if !near(got.Removed[ParryPhase], 5) || !near(got.Removed[BlockPhase], 5) || !near(float64(shield.Unsafe.Health), 8) {
		t.Errorf("parry removed %v, block %v, and the shield has %v left; want 5, 5 and 8", got.Removed[ParryPhase], got.Removed[BlockPhase], shield.Unsafe.Health)
	}
}

// A parry made with something broken is not made, also when the caller
// put the defences together by hand.
func TestBrokenWeaponCannotParry(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	defender := fighter("d", 100, map[string]float32{"parry": defended})
	defences := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}, Gear: Gear{Item: item(0)}}}

	got := testSword.Resolve(Act(ctx), attacker, defender, defences, paced(testSword), 0, fixedRng(t, 0.5, 0, 0))

	if _, found := got.Removed[ParryPhase]; found {
		t.Errorf("parried with a broken weapon: %v", got.Removed)
	}
	if used := defender.Unsafe.Skills["parry"].LastUsedAt; used != 0 {
		t.Errorf("the parry skill was used with a broken weapon")
	}
}

// A weapon type that says nothing about hands wants one, so a hurt hand
// is missing a share of it.
func TestAWeaponThatNamesNoHandsWantsOne(t *testing.T) {
	ctx := kitContext()
	kind, _ := ctx.ServerConfig().GetWeaponConfig("sword")
	if kind.Hands != 0 {
		t.Fatalf("the test sword names %d hands, want none", kind.Hands)
	}
	kind.HandPenalty = 4
	ctx.ServerConfig().SetWeaponConfig("sword", kind)
	who := human()
	who.Unsafe.BodyParts = map[string]BodyPartState{"rightHand": {Damage: 5}}

	attacks, _ := who.Kit(ctx, map[string]*Object{"rightHand": weapon("sword", 10)}, nil, map[string]string{"rightHand": "foe"}, nil)

	if got := attacks["rightHand"]; !near(got.Penalty, 2) || !near(got.Overwork, 0.5) {
		t.Errorf("a sword in a hand with half its health: penalty %v and overwork %v, want 2 and 0.5", got.Penalty, got.Overwork)
	}
}

// Gear with a load below 0 does not make fighting less work than
// fighting bare.
func TestALoadBelowNothingCountsAsNone(t *testing.T) {
	ctx := kitContext()
	body, _ := ctx.ServerConfig().GetBodyConfig("humanoid")
	body.Effort = Requirement{Challenge: Challenge{Skills: map[string]bool{"stamina": true}, Level: 2}, Penalty: 10}
	ctx.ServerConfig().SetBodyConfig("humanoid", body)
	_, bare := human().Kit(ctx, nil, nil, nil, nil)

	_, light := human().Kit(ctx, nil, map[string][]Armour{"torso": {{Load: -0.5}}}, nil, nil)

	if got, want := light.Effort.Challenge.Level, bare.Effort.Challenge.Level; got != want {
		t.Errorf("under a load of -0.5 the effort level is %v, want the bare body's %v", got, want)
	}
}

// No aims is every part that can attack. Aims that name no part is a
// fighter who attacks with nothing and still defends.
func TestEmptyAimsAttackWithNothing(t *testing.T) {
	ctx := kitContext()
	held := map[string]*Object{"rightHand": weapon("sword", 10)}

	every, _ := human().Kit(ctx, held, nil, nil, nil)
	none, defences := human().Kit(ctx, held, nil, map[string]string{}, nil)

	if len(every) != 2 {
		t.Errorf("without aims %d parts attack, want the sword and the free fist", len(every))
	}
	if len(none) != 0 {
		t.Errorf("with aims that name no part %d parts attack, want none", len(none))
	}
	if defences.Parry.Item != held["rightHand"] {
		t.Errorf("one who attacks with nothing parries with %+v, want the sword", defences.Parry.Gear)
	}
}
