package structs

import (
	"math"
	"testing"
	"time"
)

// powerStrike resolves an undefended blow of the test sword with the given
// power skills, and returns its slashing damage. The attack rolls 0.5,
// the dodge of a body that has none takes nothing off, and the part is
// picked. The rolls given are the power roll and its challenge.
func powerStrike(t *testing.T, config *ServerConfig, swing Attack, strength float32, rolls ...float64) float64 {
	t.Helper()
	ctx := newTestContext(config, time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 20, "strength": strength})
	rolls = append([]float64{0.5, 0, 0}, rolls...)
	return swing.Resolve(Act(ctx), attacker, fighter("d", 100, nil), Defences{}, paced(&swing), 0, fixedRng(t, rolls...)).Damage["slashing"]
}

func TestPowerStretchesTheDamageOfABlow(t *testing.T) {
	heavy := *testSword
	heavy.Power, heavy.Handling = map[string]bool{"strength": true}, 10

	// Without power skills nothing is rolled: the written damage.
	if got := powerStrike(t, testConfig(), *testSword, 10); !near(got, 20) {
		t.Errorf("no power skills: damage %v, want the written 20", got)
	}
	// Strength against the handling level. Each twenty levels are worth
	// the same share: half the built-in stretch of 40, the square root of
	// ten.
	share := math.Sqrt(10)
	for strength, want := range map[float32]float64{10: 20, 30: 20 * share, -10: 20 / share, 50: 200} {
		if got := powerStrike(t, testConfig(), heavy, strength, 0.5, 0.5); !near(got, want) {
			t.Errorf("strength %v against handling 10: damage %v, want %v", strength, got, want)
		}
	}
	// A weapon that is harder to handle asks for more strength.
	heavy.Handling = 30
	if got := powerStrike(t, testConfig(), heavy, 30, 0.5, 0.5); !near(got, 20) {
		t.Errorf("strength 30 against handling 30: damage %v, want the written 20", got)
	}
	heavy.Handling = 10
	// What the weapon loses in too few hands comes off the power roll too.
	heavy.Penalty = 10
	if got := powerStrike(t, testConfig(), heavy, 20, 0.5, 0.5); got >= 20 {
		t.Errorf("ten levels stronger with ten lost to the grip: damage %v, want under the written 20 of a blow at full force", got)
	}
}

func TestPowerStretchesCriticalDamageToo(t *testing.T) {
	keen := *testSword
	keen.CriticalShare, keen.CriticalDamage = 0.5, map[string]float64{"slashing": 10}
	plain := powerStrike(t, testConfig(), keen, 10)
	keen.Power, keen.Handling = map[string]bool{"strength": true}, 10
	if got, want := powerStrike(t, testConfig(), keen, 30, 0.5, 0.5), plain*math.Sqrt(10); plain <= 20 || !near(got, want) {
		t.Errorf("a critical hit does %v without power and %v with twenty levels of it, want %v", plain, got, want)
	}
}

func TestServerRulesSetHowMuchPowerCounts(t *testing.T) {
	heavy := *testSword
	heavy.Power, heavy.Handling = map[string]bool{"strength": true}, 10
	damage := func(stretch float64) float64 {
		config := testConfig()
		rules := DefaultCombatRules()
		rules.PowerStretch = stretch
		config.SetCombatRules(rules)
		return powerStrike(t, config, heavy, 20, 0.5, 0.5)
	}
	if got := damage(10); !near(got, 200) {
		t.Errorf("with a power stretch of 10, ten levels stronger: damage %v, want 200", got)
	}
	if got := damage(0); !near(got, 20) {
		t.Errorf("with no power stretch: damage %v, want the written 20", got)
	}
}

func TestPowerIsRolledOnlyForABlowThatGetsThrough(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	heavy := *testSword
	heavy.Power, heavy.Handling = map[string]bool{"strength": true}, 10
	attacker := fighter("a", 100, map[string]float32{"sword": 10, "strength": 10})
	defender := fighter("d", 100, map[string]float32{"dodge": 40})
	// The rolls handed out are the attack's and the dodge's only.
	got := heavy.Resolve(Act(ctx), attacker, defender, testDodge, paced(&heavy), 0, fixedRng(t, 0.5, 0.5))
	if got.StoppedBy != DodgePhase {
		t.Fatalf("the blow was stopped by %q, want the dodge", got.StoppedBy)
	}
	if attacker.Unsafe.Skills["strength"].LastUsedAt != 0 {
		t.Errorf("a dodged blow used strength")
	}
	// Nor for one that armour stops: the rolls are the attack's, a dodge
	// that takes nothing off, and the part.
	plate := Armour{Protection: map[string]float64{"slashing": 100}}
	armoured := Defences{Armour: map[string][]Armour{"body": {plate}}}
	got = heavy.Resolve(Act(ctx), attacker, fighter("crate", 100, nil), armoured, paced(&heavy), 0, fixedRng(t, 0.5, 0, 0))
	if got.StoppedBy != ArmourPhase {
		t.Fatalf("the blow was stopped by %q, want the armour", got.StoppedBy)
	}
}

// Power stretches what a critical hit adds even when it is of a type the
// blow does not otherwise do.
func TestPowerStretchesCriticalDamageOfAnotherType(t *testing.T) {
	keen := *testSword
	keen.CriticalShare, keen.CriticalDamage = 0.5, map[string]float64{"piercing": 10}
	landed := func(swing Attack, rolls ...float64) map[string]float64 {
		ctx := newTestContext(testConfig(), time.Unix(1000, 0))
		attacker := fighter("a", 100, map[string]float32{"sword": 20, "strength": 30})
		rolls = append([]float64{0.5, 0, 0}, rolls...)
		return swing.Resolve(Act(ctx), attacker, fighter("d", 1000, nil), Defences{}, paced(&swing), 0, fixedRng(t, rolls...)).Damage
	}
	plain := landed(keen)
	keen.Power, keen.Handling = map[string]bool{"strength": true}, 10
	strong := landed(keen, 0.5, 0.5)
	if plain["piercing"] <= 0 || !near(strong["piercing"], plain["piercing"]*math.Sqrt(10)) || !near(strong["slashing"], plain["slashing"]*math.Sqrt(10)) {
		t.Errorf("a critical hit does %v without power and %v with twenty levels of it, want both types stretched by %v", plain, strong, math.Sqrt(10))
	}
}
