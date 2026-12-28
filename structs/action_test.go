package structs

import (
	"math"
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

func TestASkillIsUsedOncePerAction(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("sword", SkillConfig{Recharge: 600, Reuse: 0.5})
	ctx := newTestContext(config, time.Unix(1000, 0))
	check := Challenge{Skills: map[string]bool{"sword": true}, Level: 10}
	user := fighter("a", 100, map[string]float32{"sword": 10})
	user.Unsafe.Learning = true
	sword := func() Skill { return user.Unsafe.Skills["sword"] }

	// One use outside any action, so that the skill has something to
	// recharge from.
	check.Check(ctx, user, "d", fixedRng(t, 0.5, 0.5))
	once := sword()

	action := Act(ctx)
	for roll := range 3 {
		// Half of the skill is left for an immediate second use: 3 levels.
		// What the rolls teach moves the score a little.
		if got := check.Check(action, user, "d", fixedRng(t, 0.5, 0.5)); math.Abs(got+3) > 0.05 {
			t.Errorf("roll %d in the action scored %v, want about -3 each time", roll, got)
		}
	}
	twice := sword()
	if !near(float64(twice.LastBase), float64(once.LastBase)/2) {
		t.Errorf("after an action the skill has %v left, want half of the %v before it", twice.LastBase, once.LastBase)
	}

	// A second action of one roll trains the skill as much as the action
	// of three rolls did, measured from the same state.
	user.Unsafe.Skills["sword"] = once
	check.Check(Act(ctx), user, "d", fixedRng(t, 0.5, 0.5))
	if got := sword(); got.Theoretical != twice.Theoretical || got.Theoretical <= once.Theoretical {
		t.Errorf("one roll trained the skill to %v and three rolls in one action to %v, from %v: want the same growth", got.Theoretical, twice.Theoretical, once.Theoretical)
	}

	// The next action finds the skill used twice.
	if got := check.Check(Act(ctx), user, "d", fixedRng(t, 0.5, 0.5)); math.Abs(got+6) > 0.05 {
		t.Errorf("the next action scored %v, want about -6", got)
	}
}

func TestAnActionKeepsEachObjectsSkillsApart(t *testing.T) {
	ctx := Act(newTestContext(tiringConfig("sword"), time.Unix(1000, 0)))
	check := Challenge{Skills: map[string]bool{"sword": true}, Level: 10}
	for _, id := range []string{"a", "b"} {
		user := fighter(id, 100, map[string]float32{"sword": 10})
		check.Check(ctx, user, "d", fixedRng(t, 0.5, 0.5))
		if user.Unsafe.Skills["sword"].LastUsedAt == 0 {
			t.Errorf("%s used the skill in an action another had used it in, and the use was not recorded", id)
		}
	}
}

func TestAnActionInsideAnActionIsTheSameAction(t *testing.T) {
	ctx := Act(newTestContext(tiringConfig("sword"), time.Unix(1000, 0)))
	check := Challenge{Skills: map[string]bool{"sword": true}, Level: 10}
	user := fighter("a", 100, map[string]float32{"sword": 10})
	check.Check(ctx, user, "d", fixedRng(t, 0.5, 0.5))
	if got := check.Check(Act(ctx), user, "d", fixedRng(t, 0.5, 0.5)); !near(got, 0) {
		t.Errorf("a roll in an action begun inside the first scored %v, want the even 0 of the same action", got)
	}
}

func TestABlowIsOneAction(t *testing.T) {
	ctx := newTestContext(tiringConfig("sword", "speed", "strength"), time.Unix(1000, 0))
	swing := *testSword
	swing.Speed, swing.Power, swing.Handling = map[string]bool{"sword": true, "speed": true}, map[string]bool{"sword": true, "strength": true}, 10
	attacker := fighter("a", 100, map[string]float32{"sword": 10, "speed": 10, "strength": 10})

	// The sword skill is rolled for the force, the power and the timing
	// of one blow. The rolls are the attack's, a dodge that takes nothing
	// off, the part, the power roll and its challenge, and the speed roll
	// and its challenge.
	blow := func() AttackResult {
		return swing.Resolve(Act(ctx), attacker, fighter("d", 1000, nil), Defences{}, 0, fixedRng(t, 0.5, 0, 0, 0.5, 0.5, 0.5, 0.5))
	}
	first := blow()
	if !near(first.Force, 5) {
		t.Errorf("force %v, want 5", first.Force)
	}
	if !near(first.Damage["slashing"], 20) {
		t.Errorf("damage %v, want the written 20 of an even power roll", first.Damage["slashing"])
	}
	if first.Next != 2*time.Second {
		t.Errorf("next attack in %v, want the pace of 2s", first.Next)
	}

	// A second blow in the same instant is another action, and finds
	// the skills spent.
	second := blow()
	if second.Force > 0.01 || second.Next <= first.Next {
		t.Errorf("a second blow at once had force %v and the next in %v, want a spent skill: no force and a longer wait", second.Force, second.Next)
	}
}

func TestExtraEffortTiresInsideAnAction(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	ctx := newTestContext(config, time.Unix(1000, 0))
	left := func(times float64) float32 {
		attacker := fighter("a", 100, map[string]float32{"sword": 10, "stamina": 10})
		heavy := *testSword
		heavy.Effort, heavy.Overwork = testEffort, times
		heavy.Resolve(Act(ctx), attacker, fighter("d", 1000, nil), Defences{}, 0, fixedRng(t, 0.5, 0.5, 0.5, 0, 0))
		return attacker.Unsafe.Skills["stamina"].LastBase
	}
	if plain, worked := left(0), left(2); !near(float64(worked), float64(plain)/4) {
		t.Errorf("stamina has %v left after a blow and %v after one with two extra efforts, want a quarter", plain, worked)
	}
	if plain, worked := left(0), left(0.5); !near(float64(worked), float64(plain)*math.Sqrt(0.5)) {
		t.Errorf("stamina has %v left after a blow and %v after one with half an extra effort, want half a use less", plain, worked)
	}
}

func TestDefencesTireFromBlowToBlow(t *testing.T) {
	ctx := newTestContext(tiringConfig("dodge", "stamina"), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 10, "stamina": 10})
	defender := fighter("d", 1000, map[string]float32{"dodge": defended})
	tiring := *testSword
	tiring.Effort = testEffort

	// The first blow's dodge takes half the force of 5 off, and the
	// second, in the same instant, next to nothing. The rolls are the
	// effort and its challenge, the attack, the dodge and the part.
	first := tiring.Resolve(Act(ctx), attacker, defender, testDodge, 0, fixedRng(t, 0.5, 0.5, 0.5, 0.25, 0))
	second := tiring.Resolve(Act(ctx), attacker, defender, testDodge, 0, fixedRng(t, 0.5, 0.5, 0.5, 0.25, 0))
	if !near(first.Removed[DodgePhase], 2.5) || second.Removed[DodgePhase] > 0.01 {
		t.Errorf("the dodge took %v and then %v off, want 2.5 and then almost nothing", first.Removed[DodgePhase], second.Removed[DodgePhase])
	}
	// The attacker's effort tires too: even rolls cost nothing the first
	// time and the whole penalty the second.
	if !near(first.Force, 5) || second.Force > 0.5 {
		t.Errorf("the blows had force %v and then %v, want 5 and then far less from tiredness", first.Force, second.Force)
	}
}

func TestTheDefendersRollsAreOneAction(t *testing.T) {
	ctx := newTestContext(tiringConfig("guard"), time.Unix(1000, 0))
	guard := map[string]bool{"guard": true}
	defences := Defences{Parry: Defence{Skills: guard, Recovery: 2}, Dodge: Defence{Skills: guard}, Block: Defence{Skills: guard, Recovery: 2}}
	attacker := fighter("a", 100, map[string]float32{"sword": 10})
	defender := fighter("d", 1000, map[string]float32{"guard": defended})

	// One skill parries, dodges and blocks. Each takes a tenth of the
	// force of 5 off. The rolls are the attack, the three defences and
	// the part.
	got := testSword.Resolve(Act(ctx), attacker, defender, defences, 0, fixedRng(t, 0.5, 0.05, 0.05, 0.05, 0))
	for _, phase := range []string{ParryPhase, DodgePhase, BlockPhase} {
		if !near(got.Removed[phase], 0.5) {
			t.Errorf("the %s took %v off, want 0.5 from each defence", phase, got.Removed[phase])
		}
	}
}

func TestTheAttackersOtherRollsAreInTheAction(t *testing.T) {
	ctx := newTestContext(tiringConfig("sword"), time.Unix(1000, 0))
	sword := map[string]bool{"sword": true}
	attacker := fighter("a", 100, map[string]float32{"sword": 10})
	clumsy := *testSword
	clumsy.Handicaps = []Requirement{{Challenge: Challenge{Skills: sword, Level: 10}, Penalty: 20}}
	clumsy.Speed, clumsy.Handling = sword, 10

	// The handicap is rolled with the weapon skill before the attack
	// is. Even rolls cost nothing, so the force is the 5 of a rested
	// skill. The rolls are the handicap and its challenge, the attack,
	// the dodge, the part, and the speed roll and its challenge.
	got := clumsy.Resolve(Act(ctx), attacker, fighter("d", 1000, nil), Defences{}, 0, fixedRng(t, 0.5, 0.5, 0.5, 0, 0, 0.5, 0.5))
	if !near(got.Force, 5) || got.Next != 2*time.Second {
		t.Errorf("force %v and the next attack in %v, want 5 and the pace of 2s", got.Force, got.Next)
	}

	// Out of reach only the handicap and the speed are rolled, and they
	// are one action too.
	rested := fighter("b", 100, map[string]float32{"sword": 10})
	if got := clumsy.Resolve(Act(ctx), rested, fighter("d", 1000, nil), Defences{}, 100, fixedRng(t, 0.5, 0.5, 0.5, 0.5)); !got.OutOfReach || got.Next != 2*time.Second {
		t.Errorf("out of reach %v with the next attack in %v, want true and the pace of 2s", got.OutOfReach, got.Next)
	}
}

func TestASkillIsForgottenOncePerAction(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("sword", SkillConfig{Forget: 3600})
	start := time.Unix(1000, 0)
	rusty := func() *Object {
		o := fighter("a", 100, map[string]float32{"sword": 20})
		skill := o.Unsafe.Skills["sword"]
		skill.LastUsedAt = Stamp(start).Uint64()
		o.Unsafe.Skills["sword"] = skill
		return o
	}
	later := newTestContext(config, start.Add(time.Hour))
	sword := map[string]bool{"sword": true}

	once := rusty()
	once.EffectiveSkills(later, sword)
	twice := rusty()
	action := Act(later)
	twice.EffectiveSkills(action, sword)
	twice.EffectiveSkills(action, sword)

	want, got := once.Unsafe.Skills["sword"].Practical, twice.Unsafe.Skills["sword"].Practical
	if want >= 20 {
		t.Fatalf("the skill was not forgotten at all: %v", want)
	}
	if got != want {
		t.Errorf("levelled twice in an action the skill is at %v, want the %v of forgetting once", got, want)
	}
}

func TestTheMoveBeforeAnAttackCanJoinItsAction(t *testing.T) {
	nimble := Defences{Dodge: Defence{Skills: testFootwork}}
	footing := Footing{Skills: testFootwork, Time: ample, Distance: 1, Reach: inReach}
	// The defender struggles over the distance with footwork, and then
	// dodges with it: half the force of 5. The rolls are the two of the
	// struggle, the attack, the dodge and the part.
	dodged := func(ctx Context) float64 {
		attacker := fighter("a", 100, map[string]float32{"sword": 10, "footwork": 10})
		defender := fighter("d", 1000, map[string]float32{"footwork": defended})
		rng := fixedRng(t, 0.5, 0.5, 0.5, 0.25, 0)
		wants := footing
		wants.Distance = 2
		Approach(Act(ctx), attacker, defender, footing, wants, 1.5, rng)
		return testSword.Resolve(Act(ctx), attacker, defender, nimble, 0, rng).Removed[DodgePhase]
	}
	ctx := newTestContext(tiringConfig("footwork"), time.Unix(1000, 0))
	if got := dodged(Act(ctx)); !near(got, 2.5) {
		t.Errorf("in one action with the move, the dodge took %v off, want 2.5", got)
	}
	if got := dodged(ctx); got > 0.01 {
		t.Errorf("as an action of its own after the move, the dodge took %v off, want next to nothing from a spent skill", got)
	}
}

// Moving under load is work of its own: the effort of a move, or of a
// struggle over the distance, tires the fighter once more than the blow it
// is made for.
func TestMovingTiresOnItsOwnInsideAnAction(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	ctx := newTestContext(config, time.Unix(1000, 0))
	left := func(distance float64, theirs Footing, moving ...float64) float32 {
		attacker := fighter("a", 100, map[string]float32{"sword": 10, "stamina": 10})
		defender := fighter("d", 1000, nil)
		heavy := *testSword
		heavy.Effort = testEffort
		rng := fixedRng(t, append(moving, 0.5, 0.5, 0.5, 0, 0)...)
		act := Act(ctx)
		Approach(act, attacker, defender, Footing{Skills: testFootwork, Distance: 1, Time: ample, Effort: testEffort, Reach: inReach}, theirs, distance, rng)
		heavy.Resolve(act, attacker, defender, Defences{}, 0, rng)
		return attacker.Unsafe.Skills["stamina"].LastBase
	}
	still := float64(left(1, Footing{}))
	if moved := left(3, Footing{}, 0.5); !near(float64(moved), still/2) {
		t.Errorf("stamina has %v left after a blow and %v after a move and a blow, want half", still, moved)
	}
	contesting := Footing{Skills: testFootwork, Distance: 3, Time: ample, Reach: inReach}
	if struggled := left(2, contesting, 0.5, 0.75, 0.25); !near(float64(struggled), still/2) {
		t.Errorf("stamina has %v left after a blow and %v after a struggle and a blow, want half", still, struggled)
	}
}

// A skill that both the footwork and the effort name is still forgotten
// once by a struggle.
func TestAStruggleForgetsASharedSkillOnce(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Forget: 3600})
	start := time.Unix(1000, 0)
	later := newTestContext(config, start.Add(time.Hour))
	stamina := map[string]bool{"stamina": true}
	rusty := func() *Object {
		o := fighter("a", 100, map[string]float32{"stamina": 20})
		skill := o.Unsafe.Skills["stamina"]
		skill.LastUsedAt = Stamp(start).Uint64()
		o.Unsafe.Skills["stamina"] = skill
		return o
	}
	once := rusty()
	once.EffectiveSkills(later, stamina)
	want := once.Unsafe.Skills["stamina"].Practical

	effort := Requirement{Challenge: Challenge{Skills: stamina}, Penalty: 15}
	mine := Footing{Skills: stamina, Distance: 1, Time: ample, Effort: effort, Reach: inReach}
	theirs := Footing{Skills: testFootwork, Distance: 3, Time: ample, Reach: inReach}
	struggler := rusty()
	Approach(Act(later), struggler, fighter("d", 1000, nil), mine, theirs, 2, fixedRng(t, 0, 0, 0, 0))
	// Using the skill brings some of it back, so it ends above the level
	// of forgetting once. Forgotten twice it would be far below.
	if got := struggler.Unsafe.Skills["stamina"].Practical; got < want {
		t.Errorf("after a struggle the skill is at %v, want no less than the %v of forgetting once", got, want)
	}
}

// The skill a fighter moves with can be the one they strike with, and is
// then used once by a move and a blow.
func TestTheSpeedSkillIsInTheActionOfTheBlow(t *testing.T) {
	config := tiringConfig("sword")
	config.SetSpeed(Speed{Challenge: Challenge{Skills: map[string]bool{"sword": true}}, Pace: 8})
	ctx := newTestContext(config, time.Unix(1000, 0))
	force := func(blow func(*Action) *Action) float64 {
		attacker := fighter("a", 100, map[string]float32{"sword": 10})
		defender := fighter("d", 1000, nil)
		rng := fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5)
		move := Act(ctx)
		Approach(move, attacker, defender, Footing{Distance: 1, Time: ample}, Footing{}, 3, rng)
		return testSword.Resolve(blow(move), attacker, defender, Defences{}, 0, rng).Force
	}
	if got := force(func(move *Action) *Action { return move }); !near(got, 5) {
		t.Errorf("in one action with the move the blow has force %v, want 5", got)
	}
	if got := force(func(*Action) *Action { return Act(ctx) }); got > 0.01 {
		t.Errorf("as an action of its own after the move the blow has force %v, want next to nothing from a spent skill", got)
	}
}

// A fresh fighter who moves and strikes pays for neither effort, even with
// stamina that one use spends: both rolls see it as it was.
func TestTheMoveDoesNotSpendTheStaminaOfTheBlow(t *testing.T) {
	ctx := newTestContext(tiringConfig("stamina"), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 20, "stamina": 30})
	defender := fighter("d", 1000, nil)
	heavy := *testSword
	heavy.Effort = Requirement{Challenge: Challenge{Skills: map[string]bool{"stamina": true}, Level: 10}, Penalty: 10}
	rng := fixedRng(t, 0.5, 0.1, 0.5, 0.1, 0.5, 0, 0)
	act := Act(ctx)
	Approach(act, attacker, defender, Footing{Distance: 1, Time: ample, Effort: heavy.Effort}, Footing{}, 3, rng)
	if got := heavy.Resolve(act, attacker, defender, Defences{}, 0, rng).Force; !near(got, 50) {
		t.Errorf("after a move the blow has force %v, want the full 50", got)
	}
}

// A roll that states no charge shares the use of one that does: a skill
// named for the effort and for the attack is used once by a blow.
func TestAStatedChargeCountsTheUseOfTheAction(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("sword", SkillConfig{Recharge: 600, Reuse: 0.5})
	ctx := newTestContext(config, time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	heavy := *testSword
	heavy.Effort = Requirement{Challenge: Challenge{Skills: map[string]bool{"sword": true}}, Penalty: 10}
	heavy.Resolve(Act(ctx), attacker, fighter("d", 1000, nil), Defences{}, 0, fixedRng(t, 0.5, 0.5, 0.5, 0, 0))
	if got := attacker.Unsafe.Skills["sword"].LastBase; got != 1 {
		t.Errorf("the skill has %v left after one blow, want the 1 of one use", got)
	}
}

// A defender who struggles over the distance and then wards off the blow
// has done two pieces of work.
func TestADefenderWhoStrugglesAndDefendsTiresTwice(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	ctx := newTestContext(config, time.Unix(1000, 0))
	left := func(theirs Footing) float32 {
		attacker := fighter("a", 100, map[string]float32{"sword": 10, "footwork": 10})
		defender := fighter("d", 1000, map[string]float32{"footwork": 10, "dodge": 10, "stamina": 10})
		defences := Defences{Dodge: testDodge.Dodge, Effort: testEffort}
		mine := Footing{Skills: testFootwork, Distance: 1, Time: ample, Reach: inReach}
		rng := fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5)
		act := Act(ctx)
		Approach(act, attacker, defender, mine, theirs, 2, rng)
		testSword.Resolve(act, attacker, defender, defences, 0, rng)
		return defender.Unsafe.Skills["stamina"].LastBase
	}
	contesting := Footing{Skills: testFootwork, Distance: 3, Time: ample, Effort: testEffort, Reach: inReach}
	if stood, struggled := left(Footing{}), left(contesting); stood != 1 || struggled != 0.5 {
		t.Errorf("stamina has %v left after a defence and %v after a struggle and a defence, want 1 and 0.5", stood, struggled)
	}
}

// A roll that states no charge does not add to one that does, whichever
// comes first: a handicap that names stamina is rolled before the effort.
func TestAnUnstatedRollBeforeAChargeIsStillOneUse(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	ctx := newTestContext(config, time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 10, "stamina": 10})
	heavy := *testSword
	heavy.Effort = testEffort
	heavy.Handicaps = []Requirement{testEffort}
	heavy.Resolve(Act(ctx), attacker, fighter("d", 1000, nil), Defences{}, 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5))
	if got := attacker.Unsafe.Skills["stamina"].LastBase; got != 1 {
		t.Errorf("stamina has %v left after one blow, want the 1 of one use", got)
	}
}

// Charges below one use add up like any others.
func TestSmallChargesAddUp(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	ctx := newTestContext(config, time.Unix(1000, 0))
	o := fighter("a", 100, map[string]float32{"stamina": 10})
	act := Act(ctx)
	for _, charge := range []float64{0.5, 0.5, 0.5} {
		testEffort.cost(act, o, "d", charge, fixedRng(t, 0.5, 0.5))
	}
	if got := o.Unsafe.Skills["stamina"].LastBase; !near(float64(got), math.Sqrt(0.5)) {
		t.Errorf("stamina has %v left after three charges of a half, want the %v of one use and a half", got, math.Sqrt(0.5))
	}
}

// A skill without a recharge time has nothing to tire.
func TestAChargeLeavesASkillWithoutRechargeAlone(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	o := fighter("a", 100, map[string]float32{"stamina": 10})
	testEffort.cost(ctx, o, "d", 3, fixedRng(t, 0.5, 0.5))
	if got := o.Unsafe.Skills["stamina"].LastBase; got != 1 {
		t.Errorf("a skill without recharge has %v left after a charge of 3, want 1", got)
	}
}
