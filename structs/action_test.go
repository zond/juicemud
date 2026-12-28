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
	// The sword's pace is 2 s, two thirds of a use.
	if plain := left(0); !near(float64(plain), math.Pow(0.5, 2.0/3)) {
		t.Errorf("stamina has %v left after a blow of 2 s, want the %v of two thirds of a use", plain, math.Pow(0.5, 2.0/3))
	}
	if worked := left(2); !near(float64(worked), 0.25) {
		t.Errorf("stamina has %v left after a blow that is three times the work, want the 0.25 of two uses", worked)
	}
	if worked := left(0.5); !near(float64(worked), 0.5) {
		t.Errorf("stamina has %v left after a blow that is half as much work again, want the 0.5 of one use", worked)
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

// Moving under load is work of its own: a move tires the fighter for the
// time they moved, and a struggle over the distance for the time they
// had for it, on top of the blow it is made for.
func TestMovingTiresOnItsOwnInsideAnAction(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	ctx := newTestContext(config, time.Unix(1000, 0))
	left := func(distance float64, mine, theirs Footing, moving ...float64) float64 {
		attacker := fighter("a", 100, map[string]float32{"sword": 10, "stamina": 10})
		defender := fighter("d", 1000, nil)
		heavy := *testSword
		heavy.Effort = testEffort
		rng := fixedRng(t, append(moving, 0.5, 0.5, 0.5, 0, 0)...)
		act := Act(ctx)
		mine.Skills, mine.Effort, mine.Reach = testFootwork, testEffort, inReach
		Approach(act, attacker, defender, mine, theirs, distance, rng)
		heavy.Resolve(act, attacker, defender, Defences{}, 0, rng)
		return float64(attacker.Unsafe.Skills["stamina"].LastBase)
	}
	still := left(1, Footing{Distance: 1, Time: ample}, Footing{})
	// 2 m at 8 m/s are a quarter of a second, a twelfth of a use.
	if moved := left(3, Footing{Distance: 1, Time: ample}, Footing{}, 0.5); !near(moved, still*math.Pow(0.5, 1.0/12)) {
		t.Errorf("stamina has %v left after a blow and %v after a move of 0.25 s and a blow, want a twelfth of a use less", still, moved)
	}
	// One who does not get there in a quarter of a second has moved
	// for all of it.
	if moved := left(30, Footing{Distance: 1, Time: 250 * time.Millisecond}, Footing{}, 0.5); !near(moved, still*math.Pow(0.5, 1.0/12)) {
		t.Errorf("stamina has %v left after a blow and %v after moving for all of 0.25 s and a blow, want a twelfth of a use less", still, moved)
	}
	// A struggle is work for the 1.5 s the fighter had for it, whoever
	// wins it.
	contesting := Footing{Skills: testFootwork, Distance: 3, Time: ample, Reach: inReach}
	for _, rolls := range [][]float64{{0.5, 0.75, 0.25}, {0.5, 0.25, 0.75}, {0.5, 0.5, 0.5}} {
		if struggled := left(2, Footing{Distance: 1, Time: 1500 * time.Millisecond}, contesting, rolls...); !near(struggled, still*math.Sqrt(0.5)) {
			t.Errorf("stamina has %v left after a blow and %v after a struggle of 1.5 s rolled %v and a blow, want half a use less", still, struggled, rolls[1:])
		}
	}
}

// The winner of a struggle paid their effort in it, and rolls none for
// the move it wins them.
func TestTheWinnerOfAStruggleRollsEffortOnce(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	for _, rolls := range [][]float64{{0.5, 0.5, 0.5, 0.5, 0.75, 0.25}, {0.5, 0.5, 0.5, 0.5, 0.25, 0.75}} {
		a := fighter("a", 100, map[string]float32{"footwork": 10, "stamina": 10})
		d := fighter("d", 100, map[string]float32{"footwork": 10, "stamina": 10})
		mine := Footing{Skills: testFootwork, Distance: 1, Time: time.Second, Effort: testEffort, Reach: inReach}
		theirs := Footing{Skills: testFootwork, Distance: 3, Time: time.Second, Effort: testEffort, Reach: inReach}
		// Two numbers for each effort and one for each footwork roll:
		// one more would fail the test.
		if got := Approach(Act(ctx), a, d, mine, theirs, 2, fixedRng(t, rolls...)); got.Distance == 2 {
			t.Errorf("rolls of %v moved nobody", rolls[4:])
		}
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
	if got := attacker.Unsafe.Skills["sword"].LastBase; !near(float64(got), math.Pow(0.5, 2.0/3)) {
		t.Errorf("the skill has %v left after one blow of 2 s, want the %v of two thirds of a use", got, math.Pow(0.5, 2.0/3))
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
		mine := Footing{Skills: testFootwork, Distance: 1, Time: 3 * time.Second, Reach: inReach}
		rng := fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5)
		act := Act(ctx)
		Approach(act, attacker, defender, mine, theirs, 2, rng)
		testSword.Resolve(act, attacker, defender, defences, 0, rng)
		return defender.Unsafe.Skills["stamina"].LastBase
	}
	// Warding off is work for the 2 s the blow took, two thirds of a
	// use, and the struggle for the 3 s the defender had for it.
	contesting := Footing{Skills: testFootwork, Distance: 3, Time: 3 * time.Second, Effort: testEffort, Reach: inReach}
	want := math.Pow(0.5, 2.0/3)
	if stood, struggled := float64(left(Footing{})), float64(left(contesting)); !near(stood, want) || !near(struggled, want/2) {
		t.Errorf("stamina has %v left after a defence and %v after a struggle and a defence, want %v and %v", stood, struggled, want, want/2)
	}
}

// A roll adds nothing to the charge stated for its skills: a handicap
// that names stamina is rolled before the effort, and the blow is still
// the work of the time it took.
func TestARollAddsNothingToAStatedCharge(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	ctx := newTestContext(config, time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 10, "stamina": 10})
	heavy := *testSword
	heavy.Effort = testEffort
	heavy.Handicaps = []Requirement{testEffort}
	heavy.Resolve(Act(ctx), attacker, fighter("d", 1000, nil), Defences{}, 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5))
	if got := attacker.Unsafe.Skills["stamina"].LastBase; !near(float64(got), math.Pow(0.5, 2.0/3)) {
		t.Errorf("stamina has %v left after one blow of 2 s, want the %v of two thirds of a use", got, math.Pow(0.5, 2.0/3))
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
		testEffort.cost(act, o, "d", fixedRng(t, 0.5, 0.5))
		act.charge(o, testEffort.Challenge.Skills, charge)
	}
	if got := o.Unsafe.Skills["stamina"].LastBase; !near(float64(got), math.Pow(0.5, 1.5)) {
		t.Errorf("stamina has %v left after three charges of a half, want the %v of one use and a half", got, math.Pow(0.5, 1.5))
	}
}

// A skill without a recharge time of its own is used once, whatever
// charge is stated.
func TestAChargeLeavesASkillWithoutRechargeAlone(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Reuse: 0.5})
	ctx := newTestContext(config, time.Unix(1000, 0))
	for _, charge := range []float64{0, 0.25, 3} {
		o := fighter("a", 100, map[string]float32{"stamina": 10})
		act := Act(ctx)
		testEffort.cost(act, o, "d", fixedRng(t, 0.5, 0.5))
		act.charge(o, testEffort.Challenge.Skills, charge)
		if got := o.Unsafe.Skills["stamina"].LastBase; got != 0.5 {
			t.Errorf("a skill without recharge has %v left after a charge of %v, want the 0.5 of one use", got, charge)
		}
	}
}

// Running tires each for the share of their time they ran, also when the
// run ends early at a reach and footwork takes over.
func TestRunningTiresForTheTimeRun(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	ctx := newTestContext(config, time.Unix(1000, 0))
	left := func(distance float64, mine, theirs Footing, rolls ...float64) (float64, float64) {
		a := fighter("a", 100, map[string]float32{"stamina": 100})
		d := fighter("d", 100, map[string]float32{"stamina": 100})
		mine.Effort, theirs.Effort = testEffort, testEffort
		Approach(Act(ctx), a, d, mine, theirs, distance, fixedRng(t, rolls...))
		return float64(a.Unsafe.Skills["stamina"].LastBase), float64(d.Unsafe.Skills["stamina"].LastBase)
	}
	// A chase for all of 1.5 s is half a use for both.
	mine := Footing{Skills: testFootwork, Distance: 1, Time: 1500 * time.Millisecond}
	theirs := Footing{Skills: testFootwork, Distance: 100, Time: 1500 * time.Millisecond, Turned: true}
	if a, d := left(50, mine, theirs, 0.5, 0.5, 0.5, 0.5); !near(a, math.Sqrt(0.5)) || !near(d, math.Sqrt(0.5)) {
		t.Errorf("after a chase of 1.5 s they have %v and %v left, want the %v of half a use", a, d, math.Sqrt(0.5))
	}
	// Two who both want 2 m close 12 m at 8 m/s each, and get there in 0.75 s of the 3 s
	// they have: a quarter of a use.
	mine = Footing{Skills: testFootwork, Distance: 2, Time: 3 * time.Second}
	theirs = Footing{Skills: testFootwork, Distance: 2, Time: 3 * time.Second}
	if a, d := left(14, mine, theirs, 0.5, 0.5, 0.5, 0.5); !near(a, math.Pow(0.5, 0.25)) || !near(d, math.Pow(0.5, 0.25)) {
		t.Errorf("after closing for 0.75 s they have %v and %v left, want the %v of a quarter of a use", a, d, math.Pow(0.5, 0.25))
	}
	// One of them has only half the time, runs half as far, and tires
	// half as much: they meet after a second.
	theirs.Time = 1500 * time.Millisecond
	if a, d := left(14, mine, theirs, 0.5, 0.5, 0.5, 0.5); !near(a, math.Pow(0.5, 1.0/3)) || !near(d, math.Pow(0.5, 1.0/6)) {
		t.Errorf("with 3 s and 1.5 s to close in they have %v and %v left, want %v and %v", a, d, math.Pow(0.5, 1.0/3), math.Pow(0.5, 1.0/6))
	}
}

// A charge may be stated apart from the roll, before it or after it, and
// a stated charge of nothing is no use at all.
func TestAChargeMayBeStatedApartFromTheRoll(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.25})
	ctx := newTestContext(config, time.Unix(1000, 0))
	left := func(work func(act *Action, o *Object)) float64 {
		o := fighter("a", 100, map[string]float32{"stamina": 10})
		work(Act(ctx), o)
		return float64(o.Unsafe.Skills["stamina"].LastBase)
	}
	roll := func(act *Action, o *Object) { testEffort.cost(act, o, "d", fixedRng(t, 0.5, 0.5)) }
	state := func(charge float64) func(act *Action, o *Object) {
		return func(act *Action, o *Object) { act.charge(o, testEffort.Challenge.Skills, charge) }
	}
	for name, c := range map[string]struct {
		work []func(act *Action, o *Object)
		want float64
	}{
		"a roll alone":                  {[]func(*Action, *Object){roll}, 0.25},
		"half a use after the roll":     {[]func(*Action, *Object){roll, state(0.5)}, 0.5},
		"half a use before the roll":    {[]func(*Action, *Object){state(0.5), roll}, 0.5},
		"two halves around the roll":    {[]func(*Action, *Object){state(0.5), roll, state(0.5)}, 0.25},
		"nothing stated after the roll": {[]func(*Action, *Object){roll, state(0)}, 1},
		"a charge and no roll":          {[]func(*Action, *Object){state(2)}, 0},
	} {
		got := left(func(act *Action, o *Object) {
			for _, work := range c.work {
				work(act, o)
			}
		})
		if !near(got, c.want) {
			t.Errorf("%s: stamina has %v left, want %v", name, got, c.want)
		}
	}
}

// With no time to a use, each piece of work is one use however long it
// takes.
func TestWithoutAUseTimeEachPieceOfWorkIsOneUse(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	rules := DefaultCombatRules()
	rules.UseTime = 0
	config.SetCombatRules(rules)
	ctx := newTestContext(config, time.Unix(1000, 0))
	left := func(distance float64, rolls ...float64) float32 {
		attacker := fighter("a", 100, map[string]float32{"sword": 10, "stamina": 10})
		defender := fighter("d", 1000, nil)
		heavy := *testSword
		heavy.Effort = testEffort
		rng := fixedRng(t, append(rolls, 0.5, 0.5, 0.5, 0, 0)...)
		act := Act(ctx)
		Approach(act, attacker, defender, Footing{Distance: 1, Time: ample, Effort: testEffort}, Footing{}, distance, rng)
		heavy.Resolve(act, attacker, defender, Defences{}, 0, rng)
		return attacker.Unsafe.Skills["stamina"].LastBase
	}
	if still, moved := left(1), left(3, 0.5); still != 0.5 || moved != 0.25 {
		t.Errorf("stamina has %v left after a blow and %v after a move and a blow, want 0.5 and 0.25", still, moved)
	}
}

// A skill is as spent right after a use as its reuse says, and comes back
// from there.
func TestASkillComesBackFromWhatAUseLeftOfIt(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.25})
	now := time.Unix(1000, 0)
	ctx := newTestContext(config, now)
	o := fighter("a", 100, map[string]float32{"stamina": 10})
	testEffort.cost(ctx, o, "d", fixedRng(t, 0.5, 0.5))
	skill := o.Unsafe.Skills["stamina"]
	if got := skill.rechargeCoeff(ctx, 0); !near(got, 0.25) {
		t.Errorf("right after a use %v of the skill is there, want 0.25", got)
	}
	if got := skill.rechargeCoeff(newTestContext(config, now.Add(600*time.Second)), 0); !near(got, 1) {
		t.Errorf("a recharge time after a use %v of the skill is there, want all of it", got)
	}
}

// A charge stated before the roll does not stand in for it: the skill is
// still forgotten when it is rolled, and one that is never rolled is
// left as it was.
func TestAChargeBeforeTheRollLeavesTheSkillToTheRoll(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5, Forget: 3600})
	start := time.Unix(1000, 0)
	practical := func(charged bool) float32 {
		o := fighter("a", 100, map[string]float32{"stamina": 10})
		testEffort.cost(newTestContext(config, start), o, "d", fixedRng(t, 0.5, 0.5))
		act := Act(newTestContext(config, start.Add(10000*time.Second)))
		if charged {
			act.charge(o, testEffort.Challenge.Skills, 1)
		}
		testEffort.cost(act, o, "d", fixedRng(t, 0.5, 0.5))
		return o.Unsafe.Skills["stamina"].Practical
	}
	if rolled, charged := practical(false), practical(true); rolled >= 10 || charged != rolled {
		t.Errorf("the skill is at %v after a roll and %v after a charge and a roll, want the same, forgotten", rolled, charged)
	}

	o := fighter("a", 100, map[string]float32{"stamina": 10})
	testEffort.cost(newTestContext(config, start), o, "d", fixedRng(t, 0.5, 0.5))
	before := o.Unsafe.Skills["stamina"]
	if before.LastBase != 0.5 {
		t.Fatalf("one use left %v, want 0.5", before.LastBase)
	}
	Act(newTestContext(config, start)).charge(o, testEffort.Challenge.Skills, 2)
	if got := o.Unsafe.Skills["stamina"]; got != before {
		t.Errorf("a charge without a roll left the skill as %+v, want %+v", got, before)
	}
}

// What a use leaves of a skill counts from what the use found, also when
// only the recovery time of the use tires the skill.
func TestAUseWithARecoveryTimeLeavesItsShare(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("parry", SkillConfig{Reuse: 0.5})
	start := time.Unix(1000, 0)
	o := fighter("d", 100, map[string]float32{"parry": 10})
	skills := map[string]bool{"parry": true}
	o.roll(newTestContext(config, start), skills, "a", 10, 0, 2, fixedRng(t, 0.5))
	if got := o.Unsafe.Skills["parry"].LastBase; got != 0.5 {
		t.Errorf("a first use left %v, want 0.5", got)
	}
	// Half the recovery time later a quarter of the rest is back:
	// 0.625, and the use leaves half of that.
	o.roll(newTestContext(config, start.Add(time.Second)), skills, "a", 10, 0, 2, fixedRng(t, 0.5))
	if got := o.Unsafe.Skills["parry"].LastBase; !near(float64(got), 0.3125) {
		t.Errorf("a second use after half the recovery time left %v, want 0.3125", got)
	}
}

// Each of two who struggle pays for the time they had themselves, and one
// who had none pays nothing.
func TestAStruggleTiresEachForTheirOwnTime(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	ctx := newTestContext(config, time.Unix(1000, 0))
	left := func(mine, theirs time.Duration) (float32, float32) {
		a := fighter("a", 100, map[string]float32{"footwork": 10, "stamina": 100})
		d := fighter("d", 100, map[string]float32{"footwork": 10, "stamina": 100})
		Approach(Act(ctx), a, d,
			Footing{Skills: testFootwork, Distance: 1, Time: mine, Effort: testEffort, Reach: inReach},
			Footing{Skills: testFootwork, Distance: 3, Time: theirs, Effort: testEffort, Reach: inReach},
			2, fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.75, 0.25))
		return a.Unsafe.Skills["stamina"].LastBase, d.Unsafe.Skills["stamina"].LastBase
	}
	if a, d := left(3*time.Second, 6*time.Second); a != 0.5 || d != 0.25 {
		t.Errorf("after 3 s and 6 s of struggle they have %v and %v left, want 0.5 and 0.25", a, d)
	}
	if a, d := left(3*time.Second, 0); a != 0.5 || d != 1 {
		t.Errorf("after 3 s and no time of struggle they have %v and %v left, want 0.5 and 1", a, d)
	}
}

// Settling a distance that nobody moves for is no work, whichever way it
// comes about: a skill the effort names, rolled for something else in
// the action, is then not tired.
func TestSettlingWithoutMovingIsNoWork(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	ctx := newTestContext(config, time.Unix(1000, 0))
	for name, theirs := range map[string]Footing{
		"against one who does not contest":      {},
		"when both have the distance they want": {Skills: testFootwork, Distance: 2, Time: time.Second, Effort: testEffort},
		"when neither has had time":             {Skills: testFootwork, Distance: 3, Effort: testEffort},
	} {
		a := fighter("a", 100, map[string]float32{"stamina": 10})
		d := fighter("d", 100, map[string]float32{"stamina": 10})
		mine := Footing{Skills: testFootwork, Distance: 2, Time: theirs.Time, Effort: testEffort}
		act := Act(ctx)
		Approach(act, a, d, mine, theirs, 2, fixedRng(t))
		testEffort.cost(act, a, "d", fixedRng(t, 0.5, 0.5))
		if got := a.Unsafe.Skills["stamina"].LastBase; got != 1 {
			t.Errorf("%s: stamina has %v left, want all of it", name, got)
		}
	}
}

// The use time is the seconds of work to a use.
func TestTheUseTimeSetsWhatWorkCosts(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	rules := DefaultCombatRules()
	rules.UseTime = 1
	config.SetCombatRules(rules)
	ctx := newTestContext(config, time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 10, "stamina": 10})
	heavy := *testSword
	heavy.Effort = testEffort
	heavy.Resolve(Act(ctx), attacker, fighter("d", 1000, nil), Defences{}, 0, fixedRng(t, 0.5, 0.5, 0.5, 0, 0))
	if got := attacker.Unsafe.Skills["stamina"].LastBase; got != 0.25 {
		t.Errorf("stamina has %v left after a blow of 2 s at 1 s to a use, want 0.25", got)
	}
}

// A blow is work for the time until the attacker can strike again, as
// rolled, and warding it off for as long. A slow blow tires both more.
func TestABlowIsWorkForTheTimeItTook(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	ctx := newTestContext(config, time.Unix(1000, 0))
	left := func(speed float32) (time.Duration, float64, float64) {
		attacker := fighter("a", 100, map[string]float32{"sword": 10, "speed": speed, "stamina": 10})
		defender := fighter("d", 1000, map[string]float32{"dodge": 10, "stamina": 10})
		timed := *testSword
		timed.Effort, timed.Speed, timed.Handling = testEffort, map[string]bool{"speed": true}, 10
		got := timed.Resolve(Act(ctx), attacker, defender, Defences{Dodge: testDodge.Dodge, Effort: testEffort}, 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5))
		return got.Next, float64(attacker.Unsafe.Skills["stamina"].LastBase), float64(defender.Unsafe.Skills["stamina"].LastBase)
	}
	for _, speed := range []float32{10, 0} {
		next, a, d := left(speed)
		want := math.Pow(0.5, next.Seconds()/3)
		if !near(a, want) || !near(d, want) {
			t.Errorf("after a blow that took %v the attacker has %v and the defender %v left, want %v for both", next, a, d, want)
		}
	}
	if quick, _, _ := left(10); quick != 2*time.Second {
		t.Errorf("an even speed roll took %v, want the pace of 2s", quick)
	}
	if slow, _, _ := left(0); slow <= 2*time.Second {
		t.Errorf("a speed roll 10 levels short took %v, want longer than the pace", slow)
	}
}

// An attack that cannot reach is not made, and adds no work to what the
// action has stated.
func TestAnAttackOutOfReachIsNoWork(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	ctx := newTestContext(config, time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 10, "stamina": 10})
	defender := fighter("d", 1000, map[string]float32{"dodge": 10, "stamina": 10})
	heavy := *testSword
	heavy.Effort, heavy.Outer = testEffort, 1
	act := Act(ctx)
	for _, who := range []*Object{attacker, defender} {
		testEffort.cost(act, who, "x", fixedRng(t, 0.5, 0.5))
		act.charge(who, testEffort.Challenge.Skills, 1)
	}
	if got := heavy.Resolve(act, attacker, defender, Defences{Dodge: testDodge.Dodge, Effort: testEffort}, 5, fixedRng(t)); !got.OutOfReach {
		t.Fatalf("an attack from 5 m reached: %+v", got)
	}
	for _, who := range []*Object{attacker, defender} {
		if got := who.Unsafe.Skills["stamina"].LastBase; got != 0.5 {
			t.Errorf("%v has %v of their stamina left after an attack out of reach, want the 0.5 from before it", who.Unsafe.ID, got)
		}
	}
}

// Warding off is the work of the blow's time once for the blow, and as
// much again for each missing hand of each parry or block the blow gets
// to. It is as much work when the blow is stopped outright.
func TestWardingOffIsMoreWorkForEachOverworkedDefenceReached(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	ctx := newTestContext(config, time.Unix(1000, 0))
	left := func(parry float32) (string, float64) {
		attacker := fighter("a", 100, map[string]float32{"sword": 30})
		defender := fighter("d", 1000, map[string]float32{"parry": parry, "block": 0, "stamina": 30})
		defences := Defences{
			Parry:  Defence{Skills: map[string]bool{"parry": true}, Overwork: 1},
			Block:  Defence{Skills: map[string]bool{"block": true}, Overwork: 2},
			Effort: testEffort,
		}
		got := testSword.Resolve(Act(ctx), attacker, defender, defences, 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5))
		return got.StoppedBy, float64(defender.Unsafe.Skills["stamina"].LastBase)
	}
	// The blow took 2 s, two thirds of a use.
	if stopped, got := left(100); stopped != ParryPhase || !near(got, math.Pow(0.5, 2.0/3*2)) {
		t.Errorf("a blow stopped by %q left %v, want a parry and the %v of twice the work", stopped, got, math.Pow(0.5, 2.0/3*2))
	}
	if stopped, got := left(0); stopped != "" || !near(got, math.Pow(0.5, 2.0/3*4)) {
		t.Errorf("a blow stopped by %q left %v, want it through the parry and the block and the %v of four times the work", stopped, got, math.Pow(0.5, 2.0/3*4))
	}
}

// What slows the attacker down makes the blow more work for both.
func TestASlowedBlowIsMoreWork(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	ctx := newTestContext(config, time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 30, "stamina": 30})
	defender := fighter("d", 1000, map[string]float32{"stamina": 30})
	clumsy := *testSword
	clumsy.Effort = testEffort
	clumsy.Handicaps = []Requirement{{Challenge: Challenge{Skills: map[string]bool{"juggling": true}, Level: 30}, Penalty: 10}}
	got := clumsy.Resolve(Act(ctx), attacker, defender, Defences{Effort: testEffort}, 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5))
	if got.Next <= 2*time.Second {
		t.Fatalf("a handicapped blow took %v, want longer than the pace of 2s", got.Next)
	}
	want := math.Pow(0.5, got.Next.Seconds()/3)
	for _, who := range []*Object{attacker, defender} {
		if left := float64(who.Unsafe.Skills["stamina"].LastBase); !near(left, want) {
			t.Errorf("%v has %v of their stamina left after a blow that took %v, want %v", who.Unsafe.ID, left, got.Next, want)
		}
	}
}

// With no use time, warding off a blow is one use like the blow, and
// warding off a missile is one use whatever the use time.
func TestWardingOffWithoutATimeIsOneUse(t *testing.T) {
	for name, c := range map[string]struct {
		useTime float64
		missile bool
	}{"no use time": {0, false}, "a missile": {3, true}} {
		config := testConfig()
		config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
		rules := DefaultCombatRules()
		rules.UseTime = c.useTime
		config.SetCombatRules(rules)
		ctx := newTestContext(config, time.Unix(1000, 0))
		attacker := fighter("a", 100, map[string]float32{"sword": 30})
		defender := fighter("d", 1000, map[string]float32{"stamina": 30})
		shot := *testSword
		shot.Missile = c.missile
		shot.Resolve(Act(ctx), attacker, defender, Defences{Effort: testEffort}, 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5))
		if got := defender.Unsafe.Skills["stamina"].LastBase; got != 0.5 {
			t.Errorf("%s: warding off left %v, want the 0.5 of one use", name, got)
		}
	}
}
