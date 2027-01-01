package structs

import (
	"math"
	"testing"
	"time"
)

// tangled is an effect type that takes six levels off the attacks of
// whoever it is on, and six off their defences against others.
const tangled = "tangled"

func tangledContext() *testContext {
	config := testConfig()
	config.SetEffect(tangled, EffectConfig{Attack: 6, Defence: 6})
	return newTestContext(config, time.Unix(1000, 0))
}

// rolled is what a roll of 0.5 gives at a level.
func rolled(level float64) float64 {
	return 0.5 * math.Pow(10, level/10)
}

// One who is held strikes worse by the strength of the hold, at the
// one who holds them as at anybody else.
func TestOneWhoIsHeldStrikesWorse(t *testing.T) {
	for _, by := range []string{"", "d", "somebody else"} {
		for _, strength := range []float32{0, 0.5, 1} {
			attacker := fighter("a", 100, map[string]float32{"sword": 20})
			attacker.Unsafe.Effects = map[string]Effect{"x": {ConfigID: tangled, Strength: strength, By: by}}
			got := testSword.Resolve(Act(tangledContext()), attacker, fighter("d", 100, nil), Defences{}, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5))
			if want := rolled(20 - 6*float64(strength)); !near(got.Force, want) {
				t.Errorf("held at %v by %q, the blow has a force of %v, want %v", strength, by, got.Force, want)
			}
		}
	}
}

// One who is held parries, blocks and dodges worse by the strength of
// the hold against everybody but the one who holds them.
func TestOneWhoIsHeldDefendsWorseAgainstOthers(t *testing.T) {
	defences := testDodge
	defences.Parry = Defence{Skills: map[string]bool{"parry": true}}
	defences.Block = Defence{Skills: map[string]bool{"block": true}}
	for by, lost := range map[string]float64{"a": 0, "b": 6, "": 6} {
		for _, strength := range []float32{0.5, 1} {
			defender := fighter("d", 100, map[string]float32{"parry": defended, "dodge": defended, "block": defended})
			defender.Unsafe.Effects = map[string]Effect{"x": {ConfigID: tangled, Strength: strength, By: by}}
			attacker := fighter("a", 100, map[string]float32{"sword": 20})
			got := testSword.Resolve(Act(tangledContext()), attacker, defender, defences, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5))
			want := rolled(10 - lost*float64(strength))
			for _, phase := range []string{ParryPhase, DodgePhase, BlockPhase} {
				if !near(got.Removed[phase], want) {
					t.Errorf("held at %v by %q and struck by a, the %s took %v, want %v", strength, by, phase, got.Removed[phase], want)
				}
			}
			if !near(got.Force, 50) {
				t.Errorf("held at %v by %q, the blow at them has a force of %v, want the 50 it has at anybody", strength, by, got.Force)
			}
		}
	}
}

// Of the holds of several, the strongest that is not the attacker's
// own counts against the attacker.
func TestTheHoldsOfOthersCountAgainstOneWhoAlsoHolds(t *testing.T) {
	for attackerID, strength := range map[string]float64{"a": 0.5, "b": 0.9, "c": 0.9} {
		defender := fighter("d", 100, map[string]float32{"dodge": defended})
		defender.Unsafe.Effects = map[string]Effect{
			"x": {ConfigID: tangled, Strength: 0.9, By: "a"},
			"y": {ConfigID: tangled, Strength: 0.5, By: "b"},
		}
		attacker := fighter(attackerID, 100, map[string]float32{"sword": 20})
		got := testSword.Resolve(Act(tangledContext()), attacker, defender, testDodge, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5))
		if want := rolled(10 - 6*strength); !near(got.Removed[DodgePhase], want) {
			t.Errorf("held at 0.9 by a and at 0.5 by b and struck by %s, the dodge took %v, want %v", attackerID, got.Removed[DodgePhase], want)
		}
	}
}

// What a body stops by its shape alone it stops as well when held, and
// an effect type that says less than nothing costs nothing.
func TestBeingHeldCostsOnlyWhatIsDoneAgainstABlow(t *testing.T) {
	strike := func(ctx *testContext, defences Defences, dodge float32, attackerHeld bool) AttackResult {
		t.Helper()
		defender := fighter("d", 100, map[string]float32{"dodge": dodge})
		defender.Unsafe.Effects = map[string]Effect{"x": {ConfigID: tangled, Strength: 1, By: "b"}}
		attacker := fighter("a", 100, map[string]float32{"sword": 20})
		if attackerHeld {
			attacker.Unsafe.Effects = map[string]Effect{"x": {ConfigID: tangled, Strength: 1}}
		}
		return testSword.Resolve(Act(ctx), attacker, defender, defences, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5))
	}
	if got := strike(tangledContext(), Defences{Dodge: Defence{Bonus: defended}}, defended, false); !near(got.Removed[DodgePhase], 5) {
		t.Errorf("a body that stops a blow by its shape alone took %v off it when held, want the 5 it takes when free", got.Removed[DodgePhase])
	}
	// A small body with little skill: the 6 levels take the 2 of the
	// skill and leave the 11 of the size.
	small := Defences{Dodge: Defence{Bonus: 11, Skills: map[string]bool{"dodge": true}}}
	if got := strike(tangledContext(), small, 2, false); !near(got.Removed[DodgePhase], rolled(8)) {
		t.Errorf("a small body with a dodge of 2 took %v off the blow when held, want the %v its size alone takes", got.Removed[DodgePhase], rolled(8))
	}
	ctx := tangledContext()
	ctx.config.SetEffect(tangled, EffectConfig{Attack: -6, Defence: -6})
	if got := strike(ctx, testDodge, defended, true); !near(got.Force, 50) || !near(got.Removed[DodgePhase], 5) {
		t.Errorf("under an effect type that says less than nothing the blow has a force of %v and the dodge took %v, want 50 and 5", got.Force, got.Removed[DodgePhase])
	}
}

// Effects of different types add up in what they take off attacks and
// defences.
func TestEffectTypesAddUpInWhatTheyCost(t *testing.T) {
	ctx := tangledContext()
	ctx.config.SetEffect("dazed", EffectConfig{Attack: 4, Defence: 2})
	both := map[string]Effect{"x": {ConfigID: tangled, Strength: 1}, "y": {ConfigID: "dazed", Strength: 0.5}}
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	attacker.Unsafe.Effects = both
	if got := testSword.Resolve(Act(ctx), attacker, fighter("d", 100, nil), Defences{}, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5)); !near(got.Force, rolled(12)) {
		t.Errorf("tangled and half dazed, the blow has a force of %v, want %v for 8 levels lost", got.Force, rolled(12))
	}
	defender := fighter("d", 100, map[string]float32{"dodge": defended})
	defender.Unsafe.Effects = both
	if got := testSword.Resolve(Act(ctx), fighter("a", 100, map[string]float32{"sword": 20}), defender, testDodge, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5)); !near(got.Removed[DodgePhase], rolled(3)) {
		t.Errorf("tangled and half dazed, the dodge took %v, want %v for 7 levels lost", got.Removed[DodgePhase], rolled(3))
	}
}

// A grip is in the hands of the one who made it, and what was thrown is
// in nobody's: one in a net is as easy to hit for the thrower as for
// anybody, and one in a grip is not for the one who grips.
func TestAGripHasAHolderAndANetHasNone(t *testing.T) {
	now := time.Unix(1000, 0)
	config := testConfig()
	config.SetEffect(Held, EffectConfig{Defence: 6})
	bare, flung := *testNet(), *testNet()
	bare.Missile = false
	flung.Missile, flung.Thrown = false, true
	for name, c := range map[string]struct {
		hold       *Attack
		by         string
		fromHolder float64
	}{
		"a grip": {&bare, "b", 5},
		"a net":  {testNet(), "", rolled(4)},
		// The weapon itself, thrown from the hand.
		"a thrown net": {&flung, "", rolled(4)},
	} {
		dodged := func(attackerID string) float64 {
			t.Helper()
			defender := fighter("d", 100, map[string]float32{"dodge": defended})
			// Held with something else than b then strikes with: the
			// hand that strikes lets go.
			c.hold.Weapon.Item = item(10)
			c.hold.Weapon.Item.Unsafe.ID = "net"
			c.hold.Resolve(Act(newTestContext(config, now)), fighter("b", 100, map[string]float32{"sword": 60}), defender, Defences{}, paced(c.hold), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5))
			if got := defender.Unsafe.Effects[heldBy("b")+"/net"]; got.By != c.by || !near(float64(got.Strength), 1) {
				t.Fatalf("%s by b is stored as %+v, want it at full strength by %q", name, got, c.by)
			}
			attacker := fighter(attackerID, 100, map[string]float32{"sword": 20})
			return testSword.Resolve(Act(newTestContext(config, now)), attacker, defender, testDodge, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5)).Removed[DodgePhase]
		}
		if other, holder := dodged("a"), dodged("b"); !near(other, rolled(4)) || !near(holder, c.fromHolder) {
			t.Errorf("one in %s of b dodges %v off the blow of another and %v off that of b; want %v and %v", name, other, holder, rolled(4), c.fromHolder)
		}
	}
}

// One who is held by another wards off and dodges a hold worse, and
// the holder's own next hold as well as ever.
func TestOneWhoIsHeldWardsOffAndDodgesTheHoldOfAnotherWorse(t *testing.T) {
	defences := testDodge
	for by, lost := range map[string]float64{"a": 0, "b": 6} {
		defender := fighter("d", 100, map[string]float32{"wrestling": defended, "dodge": defended})
		defender.Unsafe.Effects = map[string]Effect{"x": {ConfigID: tangled, Strength: 1, By: by}}
		hold := grip()
		got := hold.Resolve(Act(tangledContext()), thrower(), defender, defences, paced(hold), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5))
		if want := rolled(10 - lost); !near(got.Removed[ParryPhase], want) || !near(got.Removed[DodgePhase], want) {
			t.Errorf("held by %q and gripped by a, the ward took %v and the dodge %v, want %v each", by, got.Removed[ParryPhase], got.Removed[DodgePhase], want)
		}
	}
}

// One who is held takes hold of somebody worse, as they strike worse.
func TestOneWhoIsHeldHoldsWorse(t *testing.T) {
	holder := thrower()
	holder.Unsafe.Effects = map[string]Effect{"x": {ConfigID: tangled, Strength: 1, By: "d"}}
	hold := grip()
	if got := hold.Resolve(Act(tangledContext()), holder, fighter("d", 100, nil), Defences{}, paced(hold), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5)); !near(got.Force, rolled(14)) {
		t.Errorf("the grip of one who is held has a force of %v, want %v", got.Force, rolled(14))
	}
}

// What flies is as hard to stop for one who is held as a blow is.
func TestOneWhoIsHeldDefendsWorseAgainstAMissile(t *testing.T) {
	arrow := *testSword
	arrow.Missile = true
	defender := fighter("d", 100, map[string]float32{"dodge": defended})
	defender.Unsafe.Effects = map[string]Effect{"x": {ConfigID: tangled, Strength: 1, By: "b"}}
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	if got := arrow.Resolve(Act(tangledContext()), attacker, defender, testDodge, paced(&arrow), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5)); !near(got.Removed[DodgePhase], rolled(4)) {
		t.Errorf("held by b and shot at by a, the dodge took %v, want %v", got.Removed[DodgePhase], rolled(4))
	}
}

// The levels the effects on an object take off a skill come out the
// same every time, whatever order the effects are read in.
func TestTheSkillsUnderSeveralEffectsAreTheSameEveryTime(t *testing.T) {
	config := testConfig()
	effects := map[string]Effect{}
	for name, levels := range map[string]float64{"one": -0.1, "two": -0.2, "three": -0.3, "four": -0.7, "five": -1.1} {
		config.SetEffect(name, EffectConfig{Skills: map[string]float64{"sword": levels}})
		effects[name] = Effect{ConfigID: name, Strength: 1}
	}
	ctx := newTestContext(config, time.Unix(1000, 0))
	level := func() float64 {
		// With no skill of their own, so that nothing rounds the sum
		// of the effects away.
		who := fighter("a", 100, nil)
		who.Unsafe.Effects = effects
		return who.EffectiveSkills(ctx, map[string]bool{"sword": true})
	}
	first := level()
	for range 200 {
		if got := level(); got != first {
			t.Fatalf("the sword is at %v and then at %v under the same effects", first, got)
		}
	}
}

// The levels several effect types take off an attack come out the same
// every time, whatever order the effects are read in.
func TestTheAttackUnderSeveralEffectsIsTheSameEveryTime(t *testing.T) {
	config := testConfig()
	effects := map[string]Effect{}
	for name, levels := range map[string]float64{"one": 0.1, "two": 0.2, "three": 0.3, "four": 0.7, "five": 1.1} {
		config.SetEffect(name, EffectConfig{Attack: levels})
		effects[name] = Effect{ConfigID: name, Strength: 1}
	}
	ctx := newTestContext(config, time.Unix(1000, 0))
	force := func() float64 {
		// With no skill of their own, so that nothing rounds the sum of
		// the effects away.
		attacker := fighter("a", 100, nil)
		attacker.Unsafe.Effects = effects
		return testSword.Resolve(Act(ctx), attacker, fighter("d", 100, nil), Defences{}, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5)).Force
	}
	first := force()
	for range 200 {
		if got := force(); got != first {
			t.Fatalf("the blow has a force of %v and then of %v under the same effects", first, got)
		}
	}
}
