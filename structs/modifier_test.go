package structs

import (
	"math"
	"testing"
	"time"
)

var feet = map[string]bool{"footwork": true}

// How much use a part gives goes by the worst hurt part from it up to
// the root. The shares of use lost are in lameness_test.go.
func TestAPartWorksAsWellAsTheWorstPartAboveIt(t *testing.T) {
	ctx := kitContext()
	for _, c := range []struct {
		name  string
		parts map[string]BodyPartState
		want  float64
	}{
		// The foot is whole, but the leg above it does not work.
		{"a disabled leg", map[string]BodyPartState{"leftLeg": {Damage: 30}}, 17},
		{"a leg at half health", map[string]BodyPartState{"leftLeg": {Damage: 15}}, 18.5},
		// The worst hurt part on the way up counts, not the sum.
		{"a leg at half health and its foot less hurt", map[string]BodyPartState{"leftLeg": {Damage: 15}, "leftFoot": {Damage: 2}}, 18.5},
		{"a foot at half health and its leg less hurt", map[string]BodyPartState{"leftLeg": {Damage: 6}, "leftFoot": {Damage: 5}}, 18.5},
		// Wounds to the root do not lame anybody.
		{"a hurt torso", map[string]BodyPartState{"torso": {Damage: 25}}, 20},
	} {
		who := human()
		who.Unsafe.Skills["footwork"] = Skill{Name: "footwork", Practical: 20, Theoretical: 20}
		who.Unsafe.BodyParts = c.parts
		if got := who.EffectiveSkills(ctx, feet); !near(got, c.want) {
			t.Errorf("%s: footwork at %v, want %v", c.name, got, c.want)
		}
		if got := who.Unsafe.Skills["footwork"].Practical; got != 20 {
			t.Errorf("%s: the skill itself changed to %v", c.name, got)
		}
	}
}

func TestAPartLowersTheSkillsItListsByTheUseItHasLost(t *testing.T) {
	ctx := kitContext()
	fingers := map[string]float64{"lockpicking": -4}
	ctx.ServerConfig().SetBodyConfig("thief", BodyConfig{Parts: map[string]BodyPartConfig{
		"body":      {HealthFraction: 1, HitWeight: 1, Impairs: map[string]float64{"lockpicking": -10}},
		"leftArm":   {Parent: "body", HealthFraction: 0.2, HitWeight: 1},
		"leftHand":  {Parent: "leftArm", HealthFraction: 0.1, HitWeight: 1, Impairs: fingers},
		"rightHand": {Parent: "body", HealthFraction: 0.1, HitWeight: 1, Impairs: fingers},
	}})
	for _, c := range []struct {
		name  string
		parts map[string]BodyPartState
		want  float64
	}{
		{"whole", nil, 20},
		{"a hand at half health", map[string]BodyPartState{"leftHand": {Damage: 5}}, 18},
		{"a useless hand", map[string]BodyPartState{"leftHand": {Damage: 10}}, 16},
		{"a hand cut off", map[string]BodyPartState{"leftHand": {Severed: true}}, 16},
		// The hand is whole, but the arm above it does not work.
		{"a useless arm", map[string]BodyPartState{"leftArm": {Damage: 20}}, 16},
		// The worst hurt part on the way up counts, not the sum.
		{"an arm at half health and its hand less hurt", map[string]BodyPartState{"leftArm": {Damage: 10}, "leftHand": {Damage: 2}}, 18},
		// Each part that lists the skill lowers it.
		{"a useless hand and the other at half health", map[string]BodyPartState{"leftHand": {Damage: 10}, "rightHand": {Damage: 5}}, 14},
		{"both hands useless", map[string]BodyPartState{"leftHand": {Damage: 10}, "rightHand": {Damage: 10}}, 12},
		// Wounds to the root count through the body's health, not here.
		{"a hurt body", map[string]BodyPartState{"body": {Damage: 50}}, 20},
	} {
		who := fighter("thief", 100, map[string]float32{"lockpicking": 20, "sword": 20})
		who.Unsafe.BodyConfigID, who.Unsafe.BodyParts = "thief", c.parts
		if got := level(ctx, who, "lockpicking"); !near(got, c.want) {
			t.Errorf("%s: lockpicking at %v, want %v", c.name, got, c.want)
		}
		if got := level(ctx, who, "sword"); !near(got, 20) {
			t.Errorf("%s: a skill no part lists at %v, want 20", c.name, got)
		}
	}
}

func TestEffectiveSkillsModifierCountsOnlyForItsSkill(t *testing.T) {
	ctx := kitContext()
	who := human()
	who.Unsafe.Skills["footwork"] = Skill{Name: "footwork", Practical: 20, Theoretical: 20}
	who.Unsafe.Skills["sword"] = Skill{Name: "sword", Practical: 20, Theoretical: 20}
	who.Unsafe.BodyParts = map[string]BodyPartState{"leftFoot": {Damage: 10}}

	if got := who.EffectiveSkills(ctx, map[string]bool{"sword": true}); !near(got, 20) {
		t.Errorf("sword at %v, want 20", got)
	}
	// Rolled together they are averaged, so half the three levels are lost.
	if got := who.EffectiveSkills(ctx, map[string]bool{"sword": true, "footwork": true}); !near(got, 18.5) {
		t.Errorf("sword and footwork at %v, want 18.5", got)
	}
}

func TestEffectiveSkillsAreChangedByEffectsUntilTheyRunOut(t *testing.T) {
	config := testConfig()
	config.SetEffect("drunk", EffectConfig{Skills: map[string]float64{"footwork": -5}})
	config.SetEffect("blessed", EffectConfig{Skills: map[string]float64{"footwork": 2}})
	now := time.Unix(1000, 0)
	ctx := newTestContext(config, now)
	who := fighter("a", 100, map[string]float32{"footwork": 20})
	who.Unsafe.Effects = map[string]Effect{
		"ale":     {ConfigID: "drunk", ExpiresAt: Stamp(now.Add(time.Minute)).Uint64(), Strength: 1},
		"prayer":  {ConfigID: "blessed", Strength: 1},
		"old":     {ConfigID: "drunk", ExpiresAt: Stamp(now).Uint64(), Strength: 1},
		"unknown": {ConfigID: "no such type", Strength: 1},
	}

	if got := who.EffectiveSkills(ctx, feet); !near(got, 17) {
		t.Errorf("footwork at %v, want 17", got)
	}
	if _, found := who.Unsafe.Effects["old"]; found {
		t.Errorf("an effect that had run out was kept")
	}

	later := newTestContext(config, now.Add(2*time.Minute))
	if got := who.EffectiveSkills(later, feet); math.Abs(got-22) > 0.01 {
		t.Errorf("footwork after the ale wore off at %v, want 22", got)
	}
	if len(who.Unsafe.Effects) != 2 {
		t.Errorf("effects left: %v, want the two that never run out", who.Unsafe.Effects)
	}
}

func TestKitWeaponInFewerHandsIsMoreWork(t *testing.T) {
	ctx := kitContext()
	heavy, _ := ctx.ServerConfig().GetWeaponConfig("greatsword")
	// The bonus keeps it a better parry than the free fist, even one-handed.
	heavy.Parry.Bonus = 5
	ctx.ServerConfig().SetWeaponConfig("greatsword", heavy)
	great := weapon("greatsword", 10)
	both := map[string]*Object{"leftHand": great, "rightHand": great}

	for _, c := range []struct {
		name    string
		parts   map[string]BodyPartState
		held    map[string]*Object
		missing float64
	}{
		{"in both hands", nil, both, 0},
		{"in one hand", nil, map[string]*Object{"rightHand": great}, 1},
		{"with one hand at half health", map[string]BodyPartState{"leftHand": {Damage: 5}}, both, 0.5},
		{"with one arm at a quarter health", map[string]BodyPartState{"leftArm": {Damage: 15}}, both, 0.75},
	} {
		who := human()
		who.Unsafe.BodyParts = c.parts
		attacks, defences := who.Kit(ctx, c.held, nil, map[string]string{"rightHand": "d", "leftHand": "d"}, nil)
		for _, attack := range attacks {
			// The free fist of a one-handed grip attacks too.
			if attack.Weapon.Item != great {
				continue
			}
			if !near(attack.Overwork, c.missing) || !near(attack.Penalty, 5*c.missing) {
				t.Errorf("%s: attack overwork %v and penalty %v, want %v and %v", c.name, attack.Overwork, attack.Penalty, c.missing, 5*c.missing)
			}
		}
		if !near(defences.Parry.Overwork, c.missing) {
			t.Errorf("%s: parry overwork %v, want %v", c.name, defences.Parry.Overwork, c.missing)
		}
	}
}

func TestOverworkSpendsEffortWithoutMakingTheRollHarder(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	effort := Requirement{Challenge: Challenge{Skills: map[string]bool{"stamina": true}, Level: 10}, Penalty: 10}
	// A fresh fighter 20 levels above the challenge does not lose the
	// roll, however much the work tires them after it.
	// The blow takes the sword's pace of 2 s: two uses for a rested
	// fighter.
	for times, want := range map[float64]float64{0: 0.25, 0.5: 0.125, 2: 1.0 / 64} {
		ctx := newTestContext(config, time.Unix(1000, 0))
		tiring := *testSword
		tiring.Effort, tiring.Overwork = effort, times
		attacker := fighter("a", 100, map[string]float32{"sword": 20, "stamina": 30})
		began := begun(t, ctx, &tiring, attacker, 0.5, 0.1)
		got := tiring.Resolve(Act(ctx), attacker, fighter("d", 100, nil), Defences{}, began, 0, fixedRng(t, 0.5, 0, 0))
		if !near(got.Force, 50) {
			t.Errorf("overwork %v: force %v, want the full 50", times, got.Force)
		}
		if base := attacker.Unsafe.Skills["stamina"].LastBase; !near(float64(base), want) {
			t.Errorf("overwork %v: stamina left at %v, want %v", times, base, want)
		}
	}

	// A defence in too few hands is that many times more work than
	// warding off the blow, which is the 2 s the blow took.
	for times, want := range map[float64]float64{0: 0.25, 0.5: 0.125, 1: 1.0 / 16, 2: 1.0 / 64} {
		ctx := newTestContext(config, time.Unix(1000, 0))
		defender := fighter("d", 100, map[string]float32{"parry": defended, "stamina": 30})
		defences := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}, Overwork: times}, Effort: effort}
		testSword.Resolve(Act(ctx), fighter("a", 100, map[string]float32{"sword": 20}), defender, defences, paced(testSword), 0, fixedRng(t, 0.5, 0.1, 0.9, 0.5, 0, 0))
		if base := defender.Unsafe.Skills["stamina"].LastBase; !near(float64(base), want) {
			t.Errorf("parry overworked %v: stamina left at %v, want %v", times, base, want)
		}
	}

	// No effort means nothing to tire.
	lazy := *testSword
	lazy.Overwork = 3
	idle := fighter("a", 100, map[string]float32{"sword": 20, "stamina": 30})
	lazy.Resolve(Act(newTestContext(config, time.Unix(1000, 0))), idle, fighter("d", 100, nil), Defences{}, paced(&lazy), 0, fixedRng(t, 0.5, 0, 0))
	if idle.Unsafe.Skills["stamina"].LastUsedAt != 0 {
		t.Errorf("overwork without an effort challenge used stamina")
	}
}

// The levels several hurt parts take off a skill come out the same
// every time, whatever order the parts are read in.
func TestTheSkillsUnderSeveralHurtPartsAreTheSameEveryTime(t *testing.T) {
	ctx := kitContext()
	parts := map[string]BodyPartConfig{"body": {HealthFraction: 1, HitWeight: 1}}
	hurt := map[string]BodyPartState{}
	for name, levels := range map[string]float64{"one": -0.1, "two": -0.2, "three": -0.3, "four": -0.7, "five": -1.1} {
		parts[name] = BodyPartConfig{Parent: "body", HealthFraction: 0.1, HitWeight: 1, Impairs: map[string]float64{"lockpicking": levels}}
		hurt[name] = BodyPartState{Severed: true}
	}
	ctx.ServerConfig().SetBodyConfig("spider", BodyConfig{Parts: parts})
	level := func() float64 {
		// With no skill of their own, so that nothing rounds the sum of
		// the parts away.
		who := fighter("a", 100, nil)
		who.Unsafe.BodyConfigID, who.Unsafe.BodyParts = "spider", hurt
		return who.EffectiveSkills(ctx, map[string]bool{"lockpicking": true})
	}
	first := level()
	for range 200 {
		if got := level(); got != first {
			t.Fatalf("lockpicking is at %v and then at %v with the same parts hurt", first, got)
		}
	}
}
