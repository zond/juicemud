package structs

import (
	"math"
	"reflect"
	"testing"
	"time"
)

// worked is a fighter whose stamina was last used at start, which left
// half of it, and the stamina they have left after work in an action at
// that long after it.
func worked(t *testing.T, after time.Duration, work func(act *Action, o *Object)) (left, found float64) {
	t.Helper()
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	start := time.Unix(1000, 0)
	o := fighter("a", 100, map[string]float32{"stamina": 10})
	testEffort.cost(newTestContext(config, start), o, "d", fixedRng(t, 0.5, 0.5))
	ctx := newTestContext(config, start.Add(after))
	skill := o.Unsafe.Skills["stamina"]
	found = skill.rechargeCoeff(ctx, 0)
	work(Act(ctx), o)
	return float64(o.Unsafe.Skills["stamina"].LastBase), found
}

// Work covers a stretch of time, and a skill pays for the part of it that
// it has not paid for already: a second of it is one use. The skill was
// last used 3 s before the action.
func TestWorkIsTheStretchNotPaidForAlready(t *testing.T) {
	const s = time.Second
	roll := func(act *Action, o *Object) { testEffort.cost(act, o, "d", fixedRng(t, 0.5, 0.5)) }
	work := func(lasting time.Duration, overwork float64) func(act *Action, o *Object) {
		return func(act *Action, o *Object) { act.work(o, testEffort.Challenge.Skills, lasting, overwork) }
	}
	for name, c := range map[string]struct {
		work []func(act *Action, o *Object)
		uses float64
	}{
		"a roll alone is one use":             {[]func(*Action, *Object){roll}, 1},
		"a stretch ahead":                     {[]func(*Action, *Object){roll, work(2*s, 0)}, 2},
		"stated before the roll":              {[]func(*Action, *Object){work(2*s, 0), roll}, 2},
		"the same seconds are paid once":      {[]func(*Action, *Object){work(s, 0), roll, work(2*s, 0), work(s, 0)}, 2},
		"a stretch of no time is no work":     {[]func(*Action, *Object){roll, work(0, 0)}, 0},
		"overwork adds its share of the time": {[]func(*Action, *Object){roll, work(2*s, 1.5)}, 5},
		"also of time that is paid already":   {[]func(*Action, *Object){roll, work(2*s, 0), work(2*s, 1)}, 4},
		"and for each piece of work":          {[]func(*Action, *Object){roll, work(2*s, 0), work(2*s, 1), work(s, 0.5)}, 4.5},
	} {
		left, found := worked(t, 3*s, func(act *Action, o *Object) {
			for _, work := range c.work {
				work(act, o)
			}
		})
		if want := found * math.Pow(0.5, c.uses); !near(left, want) {
			t.Errorf("%s: %v of the stamina is left, want the %v of %v uses", name, left, want, c.uses)
		}
	}

	// Work without a roll leaves the skill as it was.
	if left, _ := worked(t, 3*s, work(2*s, 0)); left != 0.5 {
		t.Errorf("work without a roll left %v of the stamina, want the 0.5 from before", left)
	}
}

// Work that is paid for ahead has not ended: until it has, the skill does
// not come back, more work in that time is paid for already, and another
// roll does not bring the end closer.
func TestWorkPaidAheadLastsUntilItsEnd(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 10, Reuse: 0.5})
	start := time.Unix(1000, 0)
	o := fighter("a", 100, map[string]float32{"stamina": 10})
	at := func(after time.Duration, work func(act *Action)) (left, found float64) {
		ctx := newTestContext(config, start.Add(after))
		skill := o.Unsafe.Skills["stamina"]
		found = skill.rechargeCoeff(ctx, 0)
		act := Act(ctx)
		testEffort.cost(act, o, "d", fixedRng(t, 0.5, 0.5))
		work(act)
		return float64(o.Unsafe.Skills["stamina"].LastBase), found
	}
	at(0, func(act *Action) { act.work(o, testEffort.Challenge.Skills, 4*time.Second, 0) })
	if got, want := o.Unsafe.Skills["stamina"].LastUsedAt, Stamp(start.Add(4*time.Second)).Uint64(); got != want {
		t.Fatalf("work for 4 s was last used at %v, want its end at %v", got, want)
	}
	// 2 s in, nothing has come back, and a stretch inside the 4 s is paid.
	left, found := at(2*time.Second, func(act *Action) { act.work(o, testEffort.Challenge.Skills, time.Second, 0) })
	if !near(found, 1.0/16) || !near(left, found) {
		t.Errorf("2 s into work of 4 s the stamina was at %v and then %v, want 1/16 for both", found, left)
	}
	// A plain roll in that time says nothing of its time, so it is one
	// use, and leaves the end.
	if left, found := at(3*time.Second, func(*Action) {}); !near(left, found/2) {
		t.Errorf("a plain roll 3 s in left %v of %v, want half: it says nothing of its time", left, found)
	}
	if got, want := o.Unsafe.Skills["stamina"].LastUsedAt, Stamp(start.Add(4*time.Second)).Uint64(); got != want {
		t.Errorf("a roll 3 s into work of 4 s moved its end to %v, want %v", got, want)
	}
	// It comes back from the end of the work, not from the last roll.
	skill := o.Unsafe.Skills["stamina"]
	base := float64(skill.LastBase)
	if got, want := skill.rechargeCoeff(newTestContext(config, start.Add(9*time.Second)), 0), base+(1-base)*0.25; !near(got, want) {
		t.Errorf("5 s after the end of the work the stamina is at %v, want %v", got, want)
	}
}

// A skill that was never used has paid for nothing: it pays for the whole
// stretch.
func TestASkillNeverUsedPaysForTheWholeStretch(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	o := fighter("a", 100, map[string]float32{"stamina": 10})
	act := Act(newTestContext(config, time.Unix(1000, 0)))
	testEffort.cost(act, o, "d", fixedRng(t, 0.5, 0.5))
	act.work(o, testEffort.Challenge.Skills, 3*time.Second, 0)
	if got := o.Unsafe.Skills["stamina"].LastBase; got != 0.125 {
		t.Errorf("3 s of work left %v of a fresh skill, want 0.125", got)
	}
}

// Work stated before the roll does not stand in for it: the skill is
// still forgotten when it is rolled.
func TestWorkBeforeTheRollLeavesForgettingToTheRoll(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5, Forget: 3600})
	start := time.Unix(1000, 0)
	practical := func(early bool) float32 {
		o := fighter("a", 100, map[string]float32{"stamina": 10})
		testEffort.cost(newTestContext(config, start), o, "d", fixedRng(t, 0.5, 0.5))
		act := Act(newTestContext(config, start.Add(10000*time.Second)))
		if early {
			act.work(o, testEffort.Challenge.Skills, time.Second, 0)
		}
		testEffort.cost(act, o, "d", fixedRng(t, 0.5, 0.5))
		return o.Unsafe.Skills["stamina"].Practical
	}
	if rolled, early := practical(false), practical(true); rolled >= 10 || early != rolled {
		t.Errorf("the skill is at %v after a roll and %v after work and a roll, want the same, forgotten", rolled, early)
	}
}

// A skill without a recharge time of its own is used once, however long
// the work.
func TestWorkLeavesASkillWithoutRechargeAtOneUse(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Reuse: 0.5})
	for _, limit := range []time.Duration{0, time.Second / 4, 3 * time.Second} {
		o := fighter("a", 100, map[string]float32{"stamina": 10})
		act := Act(newTestContext(config, time.Unix(1000, 0)))
		testEffort.cost(act, o, "d", fixedRng(t, 0.5, 0.5))
		act.work(o, testEffort.Challenge.Skills, limit, 0)
		if got := o.Unsafe.Skills["stamina"].LastBase; got != 0.5 {
			t.Errorf("a skill without recharge has %v left after %v of work, want the 0.5 of one use", got, limit)
		}
	}
}

// exchange is two fighters with stamina that tires, and the stamina each
// has left after blows of the first on the second at those times.
type exchange struct {
	t                  *testing.T
	config             *ServerConfig
	attacker, defender *Object
	attack             Attack
	defences           Defences
	// began is the last blow, as it began.
	began Blow
}

func newExchange(t *testing.T) *exchange {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	attack := *testSword
	attack.Effort = testEffort
	return &exchange{
		t: t, config: config, attack: attack,
		attacker: fighter("a", 100, map[string]float32{"sword": 30, "stamina": 30}),
		defender: fighter("d", 1000, map[string]float32{"stamina": 30}),
		defences: Defences{Effort: testEffort},
	}
}

// blow is one blow that begins that long after the start and lands when
// its time is up, and the share of their stamina it left each of what it
// found: the attacker when it began, the defender when it landed.
func (e *exchange) blow(at time.Duration) (attacker, defender float64, result AttackResult) {
	e.t.Helper()
	// What a fighter has when the work begins is what is left of what
	// they have paid for ahead, or what has come back since.
	found := func(ctx Context, o *Object) float64 {
		skill := o.Unsafe.Skills["stamina"]
		return skill.rechargeCoeff(ctx, 0)
	}
	begins := newTestContext(e.config, time.Unix(1000, 0).Add(at))
	a := found(begins, e.attacker)
	e.began = e.attack.Begin(Act(begins), e.attacker, e.defender.Unsafe.ID, fixedRng(e.t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5))
	paid := e.attacker.Unsafe.Skills["stamina"]
	lands := newTestContext(e.config, time.Unix(1000, 0).Add(at+e.began.Took))
	d := found(lands, e.defender)
	result = e.attack.Resolve(Act(lands), e.attacker, e.defender, e.defences, e.began, 0, fixedRng(e.t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5))
	if got := e.attacker.Unsafe.Skills["stamina"]; got != paid {
		e.t.Errorf("landing the blow changed the attacker's stamina from %+v to %+v: it was paid for when it began", paid, got)
	}
	return float64(paid.LastBase) / a, float64(e.defender.Unsafe.Skills["stamina"].LastBase) / d, result
}

// uses is how many uses of a skill with a reuse of a half leave that share.
func uses(share float64) float64 {
	return -math.Log2(share)
}

// A blow is the work of both for the time it takes to land: the
// attacker's from when it begins, the defender's from when it lands. Each
// pays for the part of that they have not paid for.
func TestABlowIsWorkForTheTimeItTook(t *testing.T) {
	e := newExchange(t)
	// The first blow of rested fighters is the work of the 2 s it takes.
	if a, d, _ := e.blow(0); !near(uses(a), 2) || !near(uses(d), 2) {
		t.Errorf("a first blow was %v uses for the attacker and %v for the defender, want 2 for both", uses(a), uses(d))
	}
	// One that begins a second after the first did is one second of
	// work more, for each.
	if a, d, _ := e.blow(time.Second); !near(uses(a), 1) || !near(uses(d), 1) {
		t.Errorf("a blow a second later was %v uses for the attacker and %v for the defender, want 1 for both", uses(a), uses(d))
	}
	// Another blow in the same instant is no more work.
	if a, d, _ := e.blow(time.Second); !near(uses(a), 0) || !near(uses(d), 0) {
		t.Errorf("another blow in the same instant was %v uses for the attacker and %v for the defender, want none", uses(a), uses(d))
	}
	// After a rest, a blow is not the work of the rest.
	if a, d, _ := e.blow(time.Minute); !near(uses(a), 2) || !near(uses(d), 2) {
		t.Errorf("a blow after a rest was %v uses for the attacker and %v for the defender, want the 2 of the blow", uses(a), uses(d))
	}
}

// What slows the attacker down makes the blow take longer, and a rested
// fighter pays for all of it.
func TestASlowedBlowCanBeMoreWork(t *testing.T) {
	e := newExchange(t)
	e.attack.Handicaps = []Requirement{{Challenge: Challenge{Skills: map[string]bool{"juggling": true}, Level: 30}, Penalty: 10}}
	a, d, _ := e.blow(0)
	if e.began.Took <= 2*time.Second {
		t.Fatalf("a handicapped blow took %v, want longer than the pace of 2s", e.began.Took)
	}
	if want := e.began.Took.Seconds(); !near(uses(a), want) || !near(uses(d), want) {
		t.Errorf("a blow that took %v was %v uses for the attacker and %v for the defender, want %v for both", e.began.Took, uses(a), uses(d), want)
	}
}

// A weapon in too few hands adds that share of the time of the blow to
// the work: for the one who strikes with it, and for the one who wards
// off with it, counting each
// parry or block the blow gets to. It is as much work to stop a blow
// outright.
func TestTooFewHandsAreMoreWork(t *testing.T) {
	e := newExchange(t)
	e.attack.Overwork = 0.5
	if a, _, _ := e.blow(0); !near(uses(a), 3) {
		t.Errorf("a blow of 2 s in half a hand too few was %v uses, want 3", uses(a))
	}

	for parry, want := range map[float32]struct {
		stopped string
		uses    float64
	}{100: {ParryPhase, 4}, 0: {"", 8}} {
		e := newExchange(t)
		e.defender.Unsafe.Skills["parry"] = Skill{Name: "parry", Practical: parry, Theoretical: parry}
		e.defences.Parry = Defence{Skills: map[string]bool{"parry": true}, Overwork: 1}
		e.defences.Block = Defence{Skills: map[string]bool{"block": true}, Overwork: 2}
		_, d, result := e.blow(0)
		if result.StoppedBy != want.stopped || !near(uses(d), want.uses) {
			t.Errorf("warding off a blow of 2 s stopped by %q was %v uses, want one stopped by %q and %v", result.StoppedBy, uses(d), want.stopped, want.uses)
		}
	}
}

// moved is how many uses of the attacker's stamina it is to walk from 3 m
// to 1 m, which takes a quarter of a second, starting that long after the
// start, and to make a blow of 2 s that begins at the other time.
func (e *exchange) moved(walk, begin time.Duration) float64 {
	e.t.Helper()
	at := func(after time.Duration) *Action {
		return Act(newTestContext(e.config, time.Unix(1000, 0).Add(after)))
	}
	first := at(min(walk, begin))
	skill := e.attacker.Unsafe.Skills["stamina"]
	found := skill.rechargeCoeff(first, 0)
	move := func() {
		apart(3).Move(at(walk), e.attacker, e.defender, Footing{Distance: 1, Effort: testEffort}, nil, fixedRng(e.t, 0.5, 0.5))
	}
	strike := func() {
		e.began = e.attack.Begin(at(begin), e.attacker, e.defender.Unsafe.ID, fixedRng(e.t, 0.5, 0.5))
	}
	if walk < begin {
		move()
		strike()
	} else {
		strike()
		move()
	}
	e.attack.Resolve(at(begin+e.began.Took), e.attacker, e.defender, e.defences, e.began, 0, fixedRng(e.t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5))
	return uses(float64(e.attacker.Unsafe.Skills["stamina"].LastBase) / found)
}

// A move before a blow began is work on top of the blow, and a move in
// the time of the blow is not.
func TestAMoveIsPaidOnceWithTheBlows(t *testing.T) {
	if got := newExchange(t).moved(0, 250*ms); !near(got, 2.25) {
		t.Errorf("a move of 0.25 s and then a blow of 2 s were %v uses, want 2.25", got)
	}
	if got := newExchange(t).moved(0, 0); !near(got, 2) {
		t.Errorf("a move as a blow of 2 s began were %v uses with the blow, want 2", got)
	}
}

// A move later in the time of a blow does not make the blow less work:
// the time of the blow before the move is work too. Only the part of the
// move after the blow has landed is work on top.
func TestAMoveLaterInABlowIsPaidOnceWithIt(t *testing.T) {
	for walk, want := range map[time.Duration]float64{time.Second: 2, 1750 * ms: 2, 1900 * ms: 2.15} {
		if got := newExchange(t).moved(walk, 0); !near(got, want) {
			t.Errorf("a move %v into a blow of 2 s were %v uses with the blow, want %v", walk, got, want)
		}
	}
}

// Moving is work for the time the movement is worked out for, as far as
// it is not paid for, for both who move.
func TestMovingIsWorkForTheTimeItIsWorkedOutFor(t *testing.T) {
	step := DefaultCombatRules().Step.Duration()
	f := face(t, 50)
	f.config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	for _, o := range []*Object{f.a, f.d} {
		o.Unsafe.Skills["stamina"] = Skill{Name: "stamina", Practical: 100, Theoretical: 100}
	}
	mine, theirs := wanting(1), wanting(100)
	mine.Effort, theirs.Effort, theirs.Flees = testEffort, testEffort, true
	// Rested, each pays for the step they will run for.
	f.move(0, mine, theirs, 0.5, 0.5, 0.5, 0.5)
	for _, o := range []*Object{f.a, f.d} {
		if got, want := float64(o.Unsafe.Skills["stamina"].LastBase), math.Pow(0.5, step.Seconds()); !near(got, want) {
			t.Errorf("a step of running left %v %v, want %v", o.Unsafe.ID, got, want)
		}
	}
	// Half a second later they are set moving anew, for a step from
	// then. Each pays the half second that adds.
	before := f.a.Unsafe.Skills["stamina"]
	later := f.ctx(500 * ms)
	found := before.rechargeCoeff(later, 0)
	f.move(500*ms, mine, theirs, 0.5, 0.5, 0.5, 0.5)
	if got, want := float64(f.a.Unsafe.Skills["stamina"].LastBase), found*math.Sqrt(0.5); !near(got, want) {
		t.Errorf("half a second later the closer has %v, want %v", got, want)
	}

	// One who gets where they want before the step is up pays for the
	// time that takes: the quarter of a second from 3 m to 1 m.
	f = face(t, 3)
	f.config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	f.a.Unsafe.Skills["stamina"] = Skill{Name: "stamina", Practical: 100, Theoretical: 100}
	f.move(0, Footing{Distance: 1, Effort: testEffort}, Footing{}, 0.5, 0.5)
	if got, want := float64(f.a.Unsafe.Skills["stamina"].LastBase), math.Pow(0.5, 0.25); !near(got, want) {
		t.Errorf("a walk of a quarter of a second left %v, want %v", got, want)
	}
}

// Standing at the distance both want is no work: nothing is rolled, and
// no skill is touched.
func TestStandingStillIsNoWork(t *testing.T) {
	f := face(t, 1)
	for _, o := range []*Object{f.a, f.d} {
		o.Unsafe.Skills["stamina"] = Skill{Name: "stamina", Practical: 10, Theoretical: 10}
	}
	at := pressedWanting(1)
	at.Effort = testEffort
	f.move(0, at, at)
	f.move(0, Footing{Distance: 1, Effort: testEffort}, Footing{})
	for _, o := range []*Object{f.a, f.d} {
		if got := o.Unsafe.Skills["stamina"]; got.LastUsedAt != 0 || got.LastBase != 0 {
			t.Errorf("standing still used the stamina of %v: %+v", o.Unsafe.ID, got)
		}
	}
}

// A roll for work of no time is still the skill's last use.
func TestARollForNoWorkIsStillTheLastUse(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	o := fighter("a", 100, map[string]float32{"stamina": 10})
	testEffort.cost(newTestContext(config, time.Unix(1000, 0)), o, "d", fixedRng(t, 0.5, 0.5))
	now := time.Unix(1003, 0)
	act := Act(newTestContext(config, now))
	testEffort.cost(act, o, "d", fixedRng(t, 0.5, 0.5))
	act.work(o, testEffort.Challenge.Skills, 0, 0)
	if got := o.Unsafe.Skills["stamina"].LastUsedAt; got != Stamp(now).Uint64() {
		t.Errorf("the skill was last used at %v, want now at %v", got, Stamp(now).Uint64())
	}
}

// Work that is paid for ahead is not time away from a skill: it is not
// forgotten backwards.
func TestWorkPaidAheadDoesNotUnforget(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5, Forget: 60})
	o := fighter("a", 100, map[string]float32{"stamina": 10})
	for i := range 100 {
		act := Act(newTestContext(config, time.Unix(1000+int64(i), 0)))
		testEffort.cost(act, o, "d", fixedRng(t, 0.5, 0.5))
		act.work(o, testEffort.Challenge.Skills, 50*time.Second, 0)
	}
	if got := o.Unsafe.Skills["stamina"].Practical; got > 10.0001 {
		t.Errorf("stamina of 10 is at %v after work paid ahead, want no more than it was", got)
	}
}

// A blow that falls short was swung all the same: it is the attacker's
// work, paid for when it began, and their attack roll, and nothing to
// the defender.
func TestABlowThatFallsShortIsTheAttackersWorkOnly(t *testing.T) {
	e := newExchange(t)
	e.attack.Outer = 1
	e.defender.Unsafe.Skills["dodge"] = Skill{Name: "dodge", Practical: 10, Theoretical: 10}
	e.defences.Dodge = testDodge.Dodge
	now := time.Unix(1000, 0)
	began := begun(t, newTestContext(e.config, now), &e.attack, e.attacker, 0.5, 0.5)
	paid := e.attacker.Unsafe.Skills["stamina"]
	if !near(float64(paid.LastBase), 0.25) {
		t.Errorf("beginning a blow of 2 s left the attacker %v of their stamina, want 0.25", paid.LastBase)
	}
	// The one roll is the attack: one more would fail the test.
	got := e.attack.Resolve(Act(newTestContext(e.config, now.Add(began.Took))), e.attacker, e.defender, e.defences, began, 5, fixedRng(t, 0.5))
	if !reflect.DeepEqual(got, AttackResult{OutOfReach: true}) {
		t.Fatalf("an attack from 5 m gave %+v, want only that it was out of reach", got)
	}
	if got := e.attacker.Unsafe.Skills["stamina"]; got != paid {
		t.Errorf("a blow that fell short changed the attacker's stamina from %+v to %+v as it landed", paid, got)
	}
	if e.attacker.Unsafe.Skills["sword"].LastUsedAt == 0 {
		t.Errorf("a blow that fell short did not use the attack skill")
	}
	for _, skill := range []string{"stamina", "dodge"} {
		if e.defender.Unsafe.Skills[skill].LastUsedAt != 0 {
			t.Errorf("a blow that fell short used the defender's %s", skill)
		}
	}
	if e.defender.Unsafe.Health != 1000 {
		t.Errorf("a blow that fell short hurt the defender")
	}
}

// A blow that falls short trains the same however clumsy it is: its
// roll hits nothing, and it is up against nobody.
func TestABlowThatFallsShortTrainsTheSameHoweverClumsy(t *testing.T) {
	level := func(began Blow, grip float64) float32 {
		config := testConfig()
		ctx := newTestContext(config, time.Unix(1000, 0))
		short := *testSword
		short.Outer, short.Penalty = 1, grip
		attacker := fighter("a", 100, nil)
		attacker.Unsafe.Learning = true
		attacker.Unsafe.Skills["sword"] = Skill{Name: "sword", Practical: 10, Theoretical: 20}
		short.Resolve(Act(ctx), attacker, fighter("d", 100, nil), Defences{}, began, 5, fixedRng(t, 0.5))
		return attacker.Unsafe.Skills["sword"].Practical
	}
	plain := level(Blow{Took: 2 * time.Second}, 0)
	if plain <= 10 {
		t.Errorf("a blow that fell short left the skill at %v, want it trained", plain)
	}
	for name, clumsy := range map[string]float32{
		"a handicap":     level(Blow{Took: 2 * time.Second, Handicap: 8}, 0),
		"an effort cost": level(Blow{Took: 2 * time.Second, Effort: 8}, 0),
		"a grip penalty": level(Blow{Took: 2 * time.Second}, 8),
	} {
		if clumsy != plain {
			t.Errorf("a blow with %s of 8 that fell short trained the skill to %v, want the %v of a plain one", name, clumsy, plain)
		}
	}
}

// A blow that falls short is up against nobody. It trains as one at an
// equal would, who defends at the defence penalty.
func TestABlowThatFallsShortTrainsAsOneAtAnEqual(t *testing.T) {
	grown := func(distance float64) float32 {
		ctx := newTestContext(testConfig(), time.Unix(1000, 0))
		short := *testSword
		short.Outer = 1
		attacker := fighter("a", 100, map[string]float32{"sword": 10})
		attacker.Unsafe.Learning = true
		defender := fighter("d", 1000, map[string]float32{"dodge": 10})
		short.Resolve(Act(ctx), attacker, defender, testDodge, Blow{Took: 2 * time.Second}, distance, fixedRng(t, 0.5, 0.5, 0, 0, 0, 0, 0, 0))
		return attacker.Unsafe.Skills["sword"].Theoretical - 10
	}
	reached, short := grown(0), grown(5)
	if short <= 0 {
		t.Fatalf("a blow that fell short taught nothing")
	}
	if math.Abs(float64(short-reached)) > float64(reached)*1e-4 {
		t.Errorf("a blow that fell short taught %v, want the %v of one that reached an equal", short, reached)
	}
	// With a grip penalty too: the equal it is measured against is not
	// clumsier for it.
	clumsy := func(distance float64) float32 {
		ctx := newTestContext(testConfig(), time.Unix(1000, 0))
		short := *testSword
		short.Outer, short.Penalty = 1, 8
		attacker := fighter("a", 100, map[string]float32{"sword": 10})
		attacker.Unsafe.Learning = true
		defender := fighter("d", 1000, map[string]float32{"dodge": 10})
		short.Resolve(Act(ctx), attacker, defender, testDodge, Blow{Took: 2 * time.Second}, distance, fixedRng(t, 0.5, 0.5, 0, 0, 0, 0, 0, 0))
		return attacker.Unsafe.Skills["sword"].Theoretical - 10
	}
	if got, want := clumsy(5), clumsy(0); math.Abs(float64(got-want)) > float64(want)*1e-4 {
		t.Errorf("a blow in a bad grip that fell short taught %v, want the %v of one that reached an equal", got, want)
	}
}

// A struggle over the distance that keeps the two in reach of each other
// is work for each of them for the step it is rolled for, whoever wins
// and however soon the winner has moved.
func TestAStruggleIsWorkForTheStep(t *testing.T) {
	step := DefaultCombatRules().Step.Duration()
	for _, rolls := range [][]float64{{0.5, 0.5}, {0.75, 0.25}, {0.25, 0.75}} {
		f := face(t, 2)
		f.config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
		for _, o := range []*Object{f.a, f.d} {
			o.Unsafe.Skills["stamina"] = Skill{Name: "stamina", Practical: 100, Theoretical: 100}
		}
		// Each is inside the reach of the other, so footwork decides.
		mine, theirs := pressedWanting(1), pressedWanting(2.5)
		mine.Effort, theirs.Effort = testEffort, testEffort
		f.move(0, mine, theirs, append([]float64{0.5, 0.5, 0.5, 0.5}, rolls...)...)
		for _, o := range []*Object{f.a, f.d} {
			skill := o.Unsafe.Skills["stamina"]
			if got, want := float64(skill.LastBase), math.Pow(0.5, step.Seconds()); !near(got, want) {
				t.Errorf("rolls %v: a struggle left %v %v, want %v", rolls, o.Unsafe.ID, got, want)
			}
			// It is paid for ahead, to the end of the step.
			if got, want := skill.LastUsedAt, Stamp(then.Add(step)).Uint64(); got != want {
				t.Errorf("rolls %v: %v's struggle is paid until %v, want the end of the step at %v", rolls, o.Unsafe.ID, got, want)
			}
		}
	}
}

// A missile presses nobody, and its time is the shooter's own: warding
// it off is at most a second of work, and none on top of work the
// defender did in that second.
func TestWardingOffAMissileIsAtMostASecondOfWork(t *testing.T) {
	e := newExchange(t)
	e.attack.Missile = true
	if a, d, _ := e.blow(0); !near(uses(a), 2) || !near(uses(d), 1) {
		t.Errorf("a missile was %v uses for the shooter and %v for the target, want 2 and 1", uses(a), uses(d))
	}
	if _, d, _ := e.blow(500 * time.Millisecond); !near(uses(d), 0.5) {
		t.Errorf("a missile that lands half a second after the last was %v uses for the target, want 0.5", uses(d))
	}
	if _, d, _ := e.blow(time.Minute); !near(uses(d), 1) {
		t.Errorf("a missile after a rest was %v uses for the target, want 1", uses(d))
	}

	// A weapon that is thrown is a missile, whatever else it says.
	thrown := newExchange(t)
	thrown.attack.Thrown = true
	if a, d, _ := thrown.blow(0); !near(uses(a), 2) || !near(uses(d), 1) {
		t.Errorf("a thrown weapon was %v uses for the thrower and %v for the target, want 2 and 1", uses(a), uses(d))
	}

	// A slower missile is no more work to ward off, and a quicker one
	// than a second is less.
	for pace, want := range map[float32]float64{5: 1, 0.5: 0.5} {
		e := newExchange(t)
		e.attack.Missile, e.attack.Pace = true, SkillDuration(pace)
		if a, d, _ := e.blow(0); !near(uses(a), float64(pace)) || !near(uses(d), want) {
			t.Errorf("a missile with a pace of %v s was %v uses for the shooter and %v for the target, want %v and %v", pace, uses(a), uses(d), pace, want)
		}
	}

	// A defence in too few hands adds that second once more.
	e = newExchange(t)
	e.attack.Missile = true
	e.defences.Parry = Defence{Skills: map[string]bool{"parry": true}, Overwork: 1}
	if _, d, _ := e.blow(0); !near(uses(d), 2) {
		t.Errorf("a missile warded off in a hand too few was %v uses, want 2", uses(d))
	}
}

// The extra work of too few hands is by the time of the blow, whatever
// else the fighter did in those seconds.
func TestOverworkDoesNotDependOnWhatCameBefore(t *testing.T) {
	e := newExchange(t)
	e.attack.Overwork = 1
	e.blow(0)
	if a, _, _ := e.blow(100 * time.Millisecond); !near(uses(a), 2.1) {
		t.Errorf("a blow of 2 s in a hand too few, 0.1 s after the last work, was %v uses, want 2.1", uses(a))
	}
}

// A short piece of work between two long ones writes nothing off: an
// arrow that lands while a blow is warded off is paid for with the blow.
func TestWorkBetweenTwoBlowsIsPaidWithThem(t *testing.T) {
	e := newExchange(t)
	arrow := newExchange(t)
	arrow.attack.Missile = true
	arrow.defender = e.defender
	total := 0.0
	// The blows land at 2, 4 and 6 s, and an arrow a second after each.
	for _, at := range []time.Duration{0, 2 * time.Second, 4 * time.Second} {
		_, d, _ := e.blow(at)
		total += uses(d)
		_, d, _ = arrow.blow(at + time.Second)
		total += uses(d)
	}
	if !near(total, 6) {
		t.Errorf("warding off three blows of 2 s with an arrow in the middle of each was %v uses, want 6", total)
	}
}

// A slow blow and then a quick one are each paid for the time they took.
func TestASlowBlowThenAQuickOneAreBothPaid(t *testing.T) {
	e := newExchange(t)
	e.attack.Pace = 3
	a, _, _ := e.blow(0)
	e.attack.Pace = 1
	b, _, _ := e.blow(3 * time.Second)
	if !near(uses(a), 3) || !near(uses(b), 1) {
		t.Errorf("a blow of 3 s and then one of 1 s were %v and %v uses, want 3 and 1", uses(a), uses(b))
	}
}

// Moving on is no rest: one whose movement is worked out again when its
// time is up is as tired as one who used the skill this instant.
func TestMovingOnIsNoRest(t *testing.T) {
	step := DefaultCombatRules().Step.Duration()
	run := func(mine, theirs Footing, rolls ...float64) *facing {
		f := face(t, 100)
		f.config.SetSkillConfig("stamina", SkillConfig{Recharge: 10, Reuse: 0.5})
		for _, o := range []*Object{f.a, f.d} {
			o.Unsafe.Skills["stamina"] = Skill{Name: "stamina"}
		}
		mine.Effort, theirs.Effort = testEffort, testEffort
		f.move(0, mine, theirs, rolls...)
		f.move(step, mine, theirs, rolls...)
		return f
	}
	want := math.Pow(0.5, 2*step.Seconds())
	f := run(Footing{Distance: 1}, Footing{}, 0.5, 0.5)
	if got := float64(f.a.Unsafe.Skills["stamina"].LastBase); !near(got, want) {
		t.Errorf("two steps of walking left %v of the stamina, want the %v of no rest between them", got, want)
	}
	f = run(pressedWanting(1), pressedWanting(200), 0.5, 0.5, 0.5, 0.5, 0.5, 0.5)
	for _, who := range []*Object{f.a, f.d} {
		if got := float64(who.Unsafe.Skills["stamina"].LastBase); !near(got, want) {
			t.Errorf("two steps of struggling left %v %v of the stamina, want %v", who.Unsafe.ID, got, want)
		}
	}
}

// The effort of a blow is rolled when it begins, and finds the attacker
// as rested as they are then. Warding it off is rolled when it lands, and
// the time the blow was on its way is rest for a defender who did nothing
// in it. The work of each is then no rest. Both used their stamina 5 s
// before the blow began, and it takes 10 s to come back.
func TestABlowIsRolledForAsRestedAsWhenItBeginsAndWardedOffAsWhenItLands(t *testing.T) {
	e := newExchange(t)
	e.config.SetSkillConfig("stamina", SkillConfig{Recharge: 10, Reuse: 0.5})
	now := time.Unix(1000, 0)
	for pace, want := range map[float32]struct{ attacker, defender float64 }{
		// After 5 s of rest the attacker is at 0.5 + 0.5/4, and after
		// 7 s the defender is at 0.5 + 0.5*0.49. 2 s of work leave a
		// quarter.
		2: {0.625 / 4, (0.5 + 0.5*0.49) / 4},
		// After 13 s the defender is rested.
		8: {0.625 / 256, 1.0 / 256},
	} {
		for _, who := range []*Object{e.attacker, e.defender} {
			who.Unsafe.Skills["stamina"] = Skill{Name: "stamina", Practical: 30, Theoretical: 30, LastBase: 0.5, LastUsedAt: Stamp(now.Add(-5 * time.Second)).Uint64()}
		}
		e.attack.Pace = SkillDuration(pace)
		e.blow(0)
		if got := float64(e.attacker.Unsafe.Skills["stamina"].LastBase); !near(got, want.attacker) {
			t.Errorf("a blow that took %v s left the attacker %v of their stamina, want %v", pace, got, want.attacker)
		}
		if got := float64(e.defender.Unsafe.Skills["stamina"].LastBase); !near(got, want.defender) {
			t.Errorf("a blow that took %v s left the defender %v of their stamina, want %v", pace, got, want.defender)
		}
	}
}

// A blow that took no time, such as an arrow that was on the string, is
// no work for anybody.
func TestABlowThatTookNoTimeTiresNobody(t *testing.T) {
	e := newExchange(t)
	e.attack.Pace = 0
	if a, d, _ := e.blow(0); !near(uses(a), 0) || !near(uses(d), 0) {
		t.Errorf("a blow that took no time was %v uses for the attacker and %v for the defender, want none", uses(a), uses(d))
	}
}

// A struggle that ends early, because the winner has got out of the
// reach of both, is work until then and no longer, for both.
func TestAStruggleThatEndsEarlyIsWorkUntilItEnds(t *testing.T) {
	step := DefaultCombatRules().Step.Duration()
	f := face(t, 1.5)
	f.config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	for _, o := range []*Object{f.a, f.d} {
		o.Unsafe.Skills["stamina"] = Skill{Name: "stamina", Practical: 100, Theoretical: 100}
	}
	mine, theirs := wanting(5), wanting(0.5)
	mine.Reach, theirs.Reach = 2, 2
	mine.Effort, theirs.Effort = testEffort, testEffort
	look := f.move(0, mine, theirs, 0.5, 0.5, 0.5, 0.5, 0.75, 0.25)
	lasted := look.Sub(then)
	if lasted <= 0 || lasted >= step {
		t.Fatalf("the struggle lasted %v, want less than the step of %v", lasted, step)
	}
	for _, o := range []*Object{f.a, f.d} {
		skill := o.Unsafe.Skills["stamina"]
		if got, want := float64(skill.LastBase), math.Pow(0.5, lasted.Seconds()); !near(got, want) {
			t.Errorf("a struggle of %v left %v %v, want %v", lasted, o.Unsafe.ID, got, want)
		}
		if got, want := skill.LastUsedAt, Stamp(look).Uint64(); got != want {
			t.Errorf("%v's struggle is paid until %v, want until it ends at %v", o.Unsafe.ID, got, want)
		}
	}
}
