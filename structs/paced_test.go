package structs

import (
	"testing"
	"time"
)

// tiringConfig is a test config in which the named skills take a minute
// to recharge.
func tiringConfig(skills ...string) *ServerConfig {
	config := testConfig()
	for _, name := range skills {
		config.SetSkillConfig(name, SkillConfig{Recharge: 60})
	}
	return config
}

func TestAttackRollsIgnoreRecharge(t *testing.T) {
	ctx := newTestContext(tiringConfig("sword", "speed", "strength"), time.Unix(1000, 0))
	swing := *testSword
	swing.Speed, swing.Power, swing.Handling = map[string]bool{"speed": true}, map[string]bool{"sword": true, "strength": true}, 10
	attacker := fighter("a", 100, map[string]float32{"sword": 10, "speed": 10, "strength": 10})

	// Two blows in one instant, each rolling the sword skill for its
	// force and again for its power, and the speed skill for its timing.
	// The rolls are the attack's, a dodge that takes nothing off, the
	// part, the power roll and its challenge, and the speed roll and its
	// challenge.
	for blow := range 2 {
		got := swing.Resolve(ctx, attacker, fighter("d", 1000, nil), Defences{}, 0, fixedRng(t, 0.5, 0, 0, 0.5, 0.5, 0.5, 0.5))
		if !near(got.Force, 5) {
			t.Errorf("blow %d: force %v, want 5", blow, got.Force)
		}
		if !near(got.Damage["slashing"], 20) {
			t.Errorf("blow %d: damage %v, want the written 20 of an even power roll", blow, got.Damage["slashing"])
		}
		if got.Next != 2*time.Second {
			t.Errorf("blow %d: next attack in %v, want the pace of 2s", blow, got.Next)
		}
	}
}

func TestRechargeStillCountsOutsideTheAttackersRolls(t *testing.T) {
	ctx := newTestContext(tiringConfig("sword", "dodge", "stamina"), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 10, "stamina": 10})
	defender := fighter("d", 1000, map[string]float32{"dodge": defended})
	tiring := *testSword
	tiring.Effort = testEffort

	// The first blow's dodge takes half the force of 5 off, and the
	// second, in the same instant, next to nothing. The rolls are the
	// effort and its challenge, the attack, the dodge and the part.
	first := tiring.Resolve(ctx, attacker, defender, testDodge, 0, fixedRng(t, 0.5, 0.5, 0.5, 0.25, 0))
	second := tiring.Resolve(ctx, attacker, defender, testDodge, 0, fixedRng(t, 0.5, 0.5, 0.5, 0.25, 0))
	if !near(first.Removed[DodgePhase], 2.5) || second.Removed[DodgePhase] > 0.01 {
		t.Errorf("the dodge took %v and then %v off, want 2.5 and then almost nothing", first.Removed[DodgePhase], second.Removed[DodgePhase])
	}
	// The attacker's effort tires too: even rolls cost nothing the first
	// time and the whole penalty the second.
	if !near(first.Force, 5) || second.Force > 0.5 {
		t.Errorf("the blows had force %v and then %v, want 5 and then far less from tiredness", first.Force, second.Force)
	}

	// The same skill used through an ordinary check is spent after the
	// attack has used it.
	check := Challenge{Skills: map[string]bool{"sword": true}, Level: 10}
	if got := check.Check(ctx, attacker, "d", fixedRng(t, 0.5, 0.5)); got > -50 {
		t.Errorf("a check of the sword skill right after an attack scored %v, want it spent", got)
	}
}

func TestAnAttackLeavesItsSkillAsTiredAsAnyOtherUse(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("sword", SkillConfig{Recharge: 600, Reuse: 0.5})
	ctx := newTestContext(config, time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 10})
	check := Challenge{Skills: map[string]bool{"sword": true}, Level: 10}
	base := func() float32 { return attacker.Unsafe.Skills["sword"].LastBase }

	// Used again and again in one instant, the skill has half as much
	// left each time. An attack is one more such use, though its own
	// roll is at full strength.
	check.Check(ctx, attacker, "d", fixedRng(t, 0.5, 0.5))
	check.Check(ctx, attacker, "d", fixedRng(t, 0.5, 0.5))
	before := base()
	if got := testSword.Resolve(ctx, attacker, fighter("d", 1000, nil), Defences{}, 0, fixedRng(t, 0.5, 0, 0)).Force; !near(got, 5) {
		t.Errorf("the attack had force %v, want 5", got)
	}
	if got := base(); !near(float64(got), float64(before)/2) {
		t.Errorf("after an attack the skill has %v left, want half of the %v before it", got, before)
	}
}

func TestStepsBackIgnoreRecharge(t *testing.T) {
	ctx := newTestContext(tiringConfig("speed"), time.Unix(1000, 0))
	steps := Retreat{Pace: 2, Speed: Challenge{Skills: map[string]bool{"speed": true}, Level: 10}}
	runner := fighter("a", 100, map[string]float32{"speed": 10})
	for step := range 2 {
		if got := steps.Interval(ctx, runner, fixedRng(t, 0.5, 0.5)); got != 2*time.Second {
			t.Errorf("step %d takes %v, want the pace of 2s", step, got)
		}
	}
}
