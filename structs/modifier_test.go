package structs

import (
	"math"
	"testing"
	"time"
)

var feet = map[string]bool{"footwork": true}

func TestEffectiveSkillsAreLoweredByPartsThatDoNotWork(t *testing.T) {
	ctx := kitContext()
	for _, c := range []struct {
		name  string
		parts map[string]BodyPartState
		want  float64
	}{
		{"whole", nil, 20},
		{"a disabled foot", map[string]BodyPartState{"leftFoot": {Damage: 10}}, 17},
		// The foot is whole, but the leg above it does not work.
		{"a disabled leg", map[string]BodyPartState{"leftLeg": {Damage: 30}}, 17},
		{"a lost leg and a disabled foot", map[string]BodyPartState{"leftLeg": {Severed: true}, "rightFoot": {Damage: 10}}, 14},
		{"a disabled arm", map[string]BodyPartState{"leftArm": {Damage: 20}}, 20},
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
		"ale":     {ConfigID: "drunk", ExpiresAt: Stamp(now.Add(time.Minute)).Uint64()},
		"prayer":  {ConfigID: "blessed"},
		"old":     {ConfigID: "drunk", ExpiresAt: Stamp(now).Uint64()},
		"unknown": {ConfigID: "no such type"},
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

func TestKitWeaponInFewerHandsTakesMoreEffort(t *testing.T) {
	ctx := kitContext()
	heavy, _ := ctx.ServerConfig().GetWeaponConfig("greatsword")
	effort := Challenge{Skills: map[string]bool{"stamina": true}, Level: 10}
	cut := heavy.Attacks["cut"]
	cut.Effort = effort
	heavy.Attacks = map[string]Attack{"cut": cut}
	// The bonus keeps it a better parry than the free fist, even one-handed.
	heavy.Parry.Effort, heavy.Parry.Bonus = effort, 5
	ctx.ServerConfig().SetWeaponConfig("greatsword", heavy)
	great := weapon("greatsword", 10)

	both, defences := human().Kit(ctx, map[string]*Object{"leftHand": great, "rightHand": great}, nil)
	if both["leftHand"].Effort.Level != 10 || defences.Parry.Effort.Level != 10 {
		t.Errorf("in both hands: effort %v and %v, want 10", both["leftHand"].Effort.Level, defences.Parry.Effort.Level)
	}

	// One hand does the work of two: twice the challenge is three levels.
	one, defences := human().Kit(ctx, map[string]*Object{"rightHand": great}, map[string]string{"rightHand": "d"})
	want := 10 + 10*math.Log10(2)
	if got := float64(one["rightHand"].Effort.Level); !near(got, want) {
		t.Errorf("in one hand: attack effort %v, want %v", got, want)
	}
	if got := float64(defences.Parry.Effort.Level); !near(got, want) {
		t.Errorf("in one hand: parry effort %v, want %v", got, want)
	}
}
