package structs

import (
	"math"
	"testing"
	"time"
)

// tangled is an effect type that takes six levels off the attacks of
// whoever it is on, and six off their defences.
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

// One who is held strikes worse by the strength of the hold, at
// anybody, whoever the effect spares in defence.
func TestOneWhoIsHeldStrikesWorse(t *testing.T) {
	for _, by := range []string{"", "d", "somebody else"} {
		for _, strength := range []float32{0, 0.5, 1} {
			attacker := fighter("a", 100, map[string]float32{"sword": 20})
			attacker.Unsafe.Effects = map[string]Effect{"x": {ConfigID: tangled, Strength: strength, Spares: by}}
			got := testSword.Resolve(Act(tangledContext()), attacker, fighter("d", 100, nil), Defences{}, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5))
			if want := rolled(20 - 6*float64(strength)); !near(got.Force, want) {
				t.Errorf("held at %v by %q, the blow has a force of %v, want %v", strength, by, got.Force, want)
			}
		}
	}
}

// One under an effect parries, blocks and dodges worse by its strength
// against everybody but the one it spares.
func TestAnEffectLowersTheDefencesAgainstAllButTheOneItSpares(t *testing.T) {
	defences := testDodge
	defences.Parry = Defence{Skills: map[string]bool{"parry": true}}
	defences.Block = Defence{Skills: map[string]bool{"block": true}}
	for by, lost := range map[string]float64{"a": 0, "b": 6, "": 6} {
		for _, strength := range []float32{0.5, 1} {
			defender := fighter("d", 100, map[string]float32{"parry": defended, "dodge": defended, "block": defended})
			defender.Unsafe.Effects = map[string]Effect{"x": {ConfigID: tangled, Strength: strength, Spares: by}}
			attacker := fighter("a", 100, map[string]float32{"sword": 20})
			got := testSword.Resolve(Act(tangledContext()), attacker, defender, defences, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5))
			want := rolled(10 - lost*float64(strength))
			for _, phase := range []string{ParryPhase, DodgePhase, BlockPhase} {
				if !near(got.Removed[phase], want) {
					t.Errorf("under an effect at %v that spares %q and struck by a, the %s took %v, want %v", strength, by, phase, got.Removed[phase], want)
				}
			}
			if !near(got.Force, 50) {
				t.Errorf("under an effect at %v that spares %q, the blow at them has a force of %v, want the 50 it has at anybody", strength, by, got.Force)
			}
		}
	}
}

// Of several effects of a type, the strongest that does not spare the
// attacker counts against the attacker.
func TestTheStrongestEffectThatDoesNotSpareTheAttackerCounts(t *testing.T) {
	for attackerID, strength := range map[string]float64{"a": 0.5, "b": 0.9, "c": 0.9} {
		defender := fighter("d", 100, map[string]float32{"dodge": defended})
		defender.Unsafe.Effects = map[string]Effect{
			"x": {ConfigID: tangled, Strength: 0.9, Spares: "a"},
			"y": {ConfigID: tangled, Strength: 0.5, Spares: "b"},
		}
		attacker := fighter(attackerID, 100, map[string]float32{"sword": 20})
		got := testSword.Resolve(Act(tangledContext()), attacker, defender, testDodge, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5))
		if want := rolled(10 - 6*strength); !near(got.Removed[DodgePhase], want) {
			t.Errorf("under 0.9 that spares a and 0.5 that spares b and struck by %s, the dodge took %v, want %v", attackerID, got.Removed[DodgePhase], want)
		}
	}
}

// What a body stops by its shape alone it stops as well when held, and
// an effect type that says less than nothing costs nothing.
func TestBeingHeldCostsOnlyWhatIsDoneAgainstABlow(t *testing.T) {
	strike := func(ctx *testContext, defences Defences, dodge float32, attackerHeld bool) AttackResult {
		t.Helper()
		defender := fighter("d", 100, map[string]float32{"dodge": dodge})
		defender.Unsafe.Effects = map[string]Effect{"x": {ConfigID: tangled, Strength: 1, Spares: "b"}}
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

// One who is held is as easy to hit for the one who holds them as for
// anybody: the hold spares nobody.
func TestOneWhoIsHeldIsEasierToHitForTheHolderToo(t *testing.T) {
	now := time.Unix(1000, 0)
	config := testConfig()
	config.SetEffect(Held, EffectConfig{Defence: 6})
	bare := *testNet()
	bare.Missile = false
	for name, hold := range map[string]*Attack{"a grip": &bare, "a net": testNet()} {
		for _, attackerID := range []string{"a", "b"} {
			defender := fighter("d", 100, map[string]float32{"dodge": defended})
			// Held with something else than b then strikes with: the
			// hand that strikes lets go.
			hold.Weapon.Item = item(10)
			hold.Weapon.Item.Unsafe.ID = "net"
			hold.Resolve(Act(newTestContext(config, now)), fighter("b", 100, map[string]float32{"sword": 60}), defender, Defences{}, paced(hold), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5))
			if got := defender.Unsafe.Effects[heldBy("b")+"net"]; got.Spares != "" || !near(float64(got.Strength), 1) {
				t.Fatalf("%s by b is stored as %+v, want it at full strength and sparing nobody", name, got)
			}
			attacker := fighter(attackerID, 100, map[string]float32{"sword": 20})
			got := testSword.Resolve(Act(newTestContext(config, now)), attacker, defender, testDodge, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5))
			if !near(got.Removed[DodgePhase], rolled(4)) {
				t.Errorf("one in %s of b dodges %v off the blow of %s, want %v", name, got.Removed[DodgePhase], attackerID, rolled(4))
			}
		}
	}
}

// A hold does not make itself easier to take again: a hold of the
// effect type the defender is under is warded off and dodged as well
// as by one who is free, whoever tries. Under an effect of another
// type the defender does worse against it, as against a blow, unless
// the effect spares the one who tries.
func TestAHoldIsNoEasierOnOneUnderItsOwnEffectType(t *testing.T) {
	for name, c := range map[string]struct {
		effect, spares string
		want           float64
	}{
		"its own type":                            {tangled, "", 10},
		"its own type, sparing another":           {tangled, "b", 10},
		"another type":                            {"netted", "", 4},
		"another type, sparing another":           {"netted", "b", 4},
		"another type, sparing the one who tries": {"netted", "a", 10},
	} {
		ctx := tangledContext()
		ctx.config.SetEffect("netted", EffectConfig{Defence: 6})
		defender := fighter("d", 100, map[string]float32{"wrestling": defended, "dodge": defended})
		defender.Unsafe.Effects = map[string]Effect{"x": {ConfigID: c.effect, Strength: 1, Spares: c.spares}}
		hold := grip()
		hold.Hold.Effect = tangled
		got := hold.Resolve(Act(ctx), thrower(), defender, testDodge, paced(hold), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5))
		if want := rolled(c.want); !near(got.Removed[ParryPhase], want) || !near(got.Removed[DodgePhase], want) {
			t.Errorf("under an effect of %s and gripped by a, the ward took %v and the dodge %v, want %v each", name, got.Removed[ParryPhase], got.Removed[DodgePhase], want)
		}
	}
}

// One who is held takes hold of somebody worse, as they strike worse.
func TestOneWhoIsHeldHoldsWorse(t *testing.T) {
	holder := thrower()
	holder.Unsafe.Effects = map[string]Effect{"x": {ConfigID: tangled, Strength: 1, Spares: "d"}}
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
	defender.Unsafe.Effects = map[string]Effect{"x": {ConfigID: tangled, Strength: 1, Spares: "b"}}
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

// Everything that makes a defender do less against a blow takes from
// what they do, and together no more than their skill gives: what the
// body stops by its size is left. Each case is a small body, which
// stops 11 levels by its size, with a dodge of 2.
func TestWhatADefenderLosesIsNoMoreThanTheirSkillGives(t *testing.T) {
	config := testConfig()
	config.SetEffect(tangled, EffectConfig{Defence: 6})
	config.SetEffect("dizzy", EffectConfig{Skills: map[string]float64{"dodge": -6}})
	config.SetEffect("nimble", EffectConfig{Skills: map[string]float64{"dodge": 2}})
	for name, c := range map[string]struct {
		change func(*Object, *Defences)
		rolls  []float64
		want   float64
	}{
		"free":                 {func(*Object, *Defences) {}, nil, 10},
		"struck from behind":   {func(_ *Object, d *Defences) { d.Side = math.Pi }, nil, 8},
		"open":                 {func(o *Object, _ *Defences) { o.open(Opened, math.MaxUint64) }, nil, 8},
		"held":                 {func(o *Object, _ *Defences) { o.affect("x", Effect{ConfigID: tangled}, 1) }, nil, 8},
		"with a lowered skill": {func(o *Object, _ *Defences) { o.affect("x", Effect{ConfigID: "dizzy"}, 1) }, nil, 8},
		"with a raised skill":  {func(o *Object, _ *Defences) { o.affect("x", Effect{ConfigID: "nimble"}, 1) }, nil, 12},
		"with an open weapon": {func(_ *Object, d *Defences) {
			d.Dodge.Item = item(10)
			d.Dodge.Item.open(Opened, math.MaxUint64)
		}, nil, 8},
		// A bad effort roll, which costs up to 15 levels.
		"tired": {func(_ *Object, d *Defences) { d.Effort = testEffort }, []float64{0.01}, 8},
		// One level lost of the two.
		"held a sixth": {func(o *Object, _ *Defences) { o.affect("x", Effect{ConfigID: tangled}, 1.0/6) }, nil, 9},
		"all of it at once": {func(o *Object, d *Defences) {
			d.Side = math.Pi
			o.open(Opened, math.MaxUint64)
			o.affect("x", Effect{ConfigID: tangled}, 1)
			o.affect("y", Effect{ConfigID: "dizzy"}, 1)
		}, nil, 8},
	} {
		defender := fighter("d", 100, map[string]float32{"dodge": 2, "stamina": 0})
		defences := Defences{Dodge: Defence{Bonus: 11, Skills: map[string]bool{"dodge": true}}}
		c.change(defender, &defences)
		rolls := append(c.rolls, 0.5, 0.5, 0.5, 0.5)
		got := testSword.Resolve(Act(newTestContext(config, time.Unix(1000, 0))), fighter("a", 100, map[string]float32{"sword": 20}), defender, defences, paced(testSword), 0, fixedRng(t, rolls...))
		if !near(got.Removed[DodgePhase], rolled(c.want)) {
			t.Errorf("%s, the dodge took %v, want %v", name, got.Removed[DodgePhase], rolled(c.want))
		}
	}
}

// What a defender loses adds up: with skill enough, each thing takes
// its levels.
func TestWhatADefenderLosesAddsUp(t *testing.T) {
	defender := fighter("d", 100, map[string]float32{"dodge": 23})
	defender.open(Opened, math.MaxUint64)
	defender.affect("x", Effect{ConfigID: tangled}, 1)
	defences := testDodge
	defences.Side = math.Pi
	rules := DefaultCombatRules()
	want := rolled(20 - 6 - rules.BehindPenalty - rules.Opening)
	got := testSword.Resolve(Act(tangledContext()), fighter("a", 100, map[string]float32{"sword": 20}), defender, defences, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5))
	if !near(got.Removed[DodgePhase], want) {
		t.Errorf("held, open and struck from behind, a dodge of 23 took %v, want %v", got.Removed[DodgePhase], want)
	}
}

// A parry that is still recovering from the last one is not among what
// the skill's worth bounds: it stays as bad as it is, and being held
// makes it no worse.
func TestAParryThatRecoversIsNotLiftedToWhatItsWeaponStops(t *testing.T) {
	parried := func(held bool) float64 {
		ctx := tangledContext()
		defender := fighter("d", 100, map[string]float32{"parry": 13})
		defences := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}, Bonus: 10, Recovery: 100}}
		parry := func() float64 {
			return testSword.Resolve(Act(ctx), fighter("a", 100, map[string]float32{"sword": 20}), defender, defences, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5)).Removed[ParryPhase]
		}
		parry()
		if held {
			defender.affect("x", Effect{ConfigID: tangled}, 1)
		}
		return parry()
	}
	free, held := parried(false), parried(true)
	if free >= rolled(7) || held != free {
		t.Errorf("a second parry at once took %v free and %v held; want both the same and below the %v its weapon alone would stop", free, held, rolled(7))
	}
}

// Of the skills a defence is made with, one that is lowered counts by
// its share. It shows where the skills give nothing to take from: a
// parry made a quarter of a second after another, with a weapon that
// recovers in two, is rolled the same with one of its two skills
// lowered, and would be rolled higher if the lowered skill counted in
// full.
func TestALoweredSkillCountsByItsShareOfTheDefence(t *testing.T) {
	config := testConfig()
	config.SetEffect("dizzy", EffectConfig{Skills: map[string]float64{"balance": -6}})
	second := func(dizzy bool) float64 {
		ctx := newTestContext(config, time.Unix(1000, 0))
		defender := fighter("d", 100, map[string]float32{"parry": 13, "balance": 13})
		defences := Defences{Parry: Defence{Skills: map[string]bool{"parry": true, "balance": true}, Bonus: 10, Recovery: 2}}
		parry := func() float64 {
			return testSword.Resolve(Act(ctx), fighter("a", 100, map[string]float32{"sword": 20}), defender, defences, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5)).Removed[ParryPhase]
		}
		parry()
		ctx.now = ctx.now.Add(250 * time.Millisecond)
		if dizzy {
			defender.affect("x", Effect{ConfigID: "dizzy"}, 1)
		}
		return parry()
	}
	steady, dizzy := second(false), second(true)
	if steady < rolled(0) || steady >= rolled(7) || !near(dizzy, steady) {
		t.Errorf("a second parry soon after took %v steady and %v dizzy; want the same, below the %v its weapon alone would stop", steady, dizzy, rolled(7))
	}
}
