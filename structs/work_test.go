package structs

import (
	"math"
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

// Work is the time since the skill was last used, at most what the action
// took, and a second of it is one use.
func TestWorkIsTheTimeSinceTheSkillWasLastUsed(t *testing.T) {
	roll := func(act *Action, o *Object) { testEffort.cost(act, o, "d", fixedRng(t, 0.5, 0.5)) }
	work := func(limit time.Duration, overwork float64) func(act *Action, o *Object) {
		return func(act *Action, o *Object) { act.work(o, testEffort.Challenge.Skills, limit, overwork) }
	}
	for name, c := range map[string]struct {
		work []func(act *Action, o *Object)
		uses float64
	}{
		"a roll alone is one use":             {[]func(*Action, *Object){roll}, 1},
		"3 s since the last use":              {[]func(*Action, *Object){roll, work(10*time.Second, 0)}, 3},
		"no longer than the action took":      {[]func(*Action, *Object){roll, work(2*time.Second, 0)}, 2},
		"stated before the roll":              {[]func(*Action, *Object){work(2*time.Second, 0), roll}, 2},
		"the same seconds are paid once":      {[]func(*Action, *Object){work(time.Second, 0), roll, work(2*time.Second, 0), work(time.Second, 0)}, 2},
		"an action that took no time is none": {[]func(*Action, *Object){roll, work(0, 0)}, 0},
		"overwork adds its share of the time": {[]func(*Action, *Object){roll, work(2*time.Second, 1.5)}, 5},
		"of all the time, also what is paid":  {[]func(*Action, *Object){roll, work(10*time.Second, 1)}, 13},
		"and for each piece of work":          {[]func(*Action, *Object){roll, work(3*time.Second, 0), work(time.Second, 1), work(2*time.Second, 0.5)}, 5},
	} {
		left, found := worked(t, 3*time.Second, func(act *Action, o *Object) {
			for _, work := range c.work {
				work(act, o)
			}
		})
		if want := found * math.Pow(0.5, c.uses); !near(left, want) {
			t.Errorf("%s: %v of the stamina is left, want the %v of %v uses", name, left, want, c.uses)
		}
	}

	// Work without a roll leaves the skill as it was.
	if left, _ := worked(t, 3*time.Second, work(2*time.Second, 0)); left != 0.5 {
		t.Errorf("work without a roll left %v of the stamina, want the 0.5 from before", left)
	}
}

// A skill that was never used has worked for as long as the action took.
func TestWorkOfASkillNeverUsedIsTheTimeOfTheAction(t *testing.T) {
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

// blow is one blow at that long after the start, and the share of their
// stamina it left each of what it found.
func (e *exchange) blow(at time.Duration) (attacker, defender float64, result AttackResult) {
	e.t.Helper()
	ctx := newTestContext(e.config, time.Unix(1000, 0).Add(at))
	found := func(o *Object) float64 {
		skill := o.Unsafe.Skills["stamina"]
		return skill.rechargeCoeff(ctx, 0)
	}
	a, d := found(e.attacker), found(e.defender)
	result = e.attack.Resolve(Act(ctx), e.attacker, e.defender, e.defences, 0, fixedRng(e.t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5))
	return float64(e.attacker.Unsafe.Skills["stamina"].LastBase) / a, float64(e.defender.Unsafe.Skills["stamina"].LastBase) / d, result
}

// uses is how many uses of a skill with a reuse of a half leave that share.
func uses(share float64) float64 {
	return -math.Log2(share)
}

// Each of the two in a blow pays for the seconds since they last worked,
// once, and never for more than the blow took.
func TestABlowIsWorkForTheTimeSinceTheLast(t *testing.T) {
	e := newExchange(t)
	// The first blow of rested fighters is the work of the 2 s it takes.
	if a, d, _ := e.blow(0); !near(uses(a), 2) || !near(uses(d), 2) {
		t.Errorf("a first blow was %v uses for the attacker and %v for the defender, want 2 for both", uses(a), uses(d))
	}
	// A second after it, the next is one second of work.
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
	a, d, result := e.blow(0)
	if result.Next <= 2*time.Second {
		t.Fatalf("a handicapped blow took %v, want longer than the pace of 2s", result.Next)
	}
	if want := result.Next.Seconds(); !near(uses(a), want) || !near(uses(d), want) {
		t.Errorf("a blow that took %v was %v uses for the attacker and %v for the defender, want %v for both", result.Next, uses(a), uses(d), want)
	}
}

// A weapon in too few hands is that many times more work: for the one who
// strikes with it, and for the one who wards off with it, counting each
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

// A move and the blow it is made for are done in the same seconds.
func TestAMoveAndABlowAreTheSameSeconds(t *testing.T) {
	left := func(distance float64) float64 {
		e := newExchange(t)
		ctx := newTestContext(e.config, time.Unix(1000, 0))
		act := Act(ctx)
		rng := fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5)
		Approach(act, e.attacker, e.defender, Footing{Distance: 1, Time: time.Second, Effort: testEffort}, Footing{}, distance, rng)
		e.attack.Resolve(act, e.attacker, e.defender, e.defences, 0, rng)
		return float64(e.attacker.Unsafe.Skills["stamina"].LastBase)
	}
	if still, moved := left(1), left(3); still != 0.25 || moved != 0.25 {
		t.Errorf("stamina has %v left after a blow and %v after a move and a blow, want the 0.25 of 2 s for both", still, moved)
	}
}

// Moving with no blow is work for the time since the fighter last worked,
// at most the time they had, for both who move.
func TestMovingIsWorkForTheTimeTheFighterHad(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	a := fighter("a", 100, map[string]float32{"stamina": 100})
	d := fighter("d", 100, map[string]float32{"stamina": 100})
	settle := func(at, mine, theirs time.Duration) {
		Approach(Act(newTestContext(config, time.Unix(1000, 0).Add(at))), a, d,
			Footing{Skills: testFootwork, Distance: 1, Time: mine, Effort: testEffort},
			Footing{Skills: testFootwork, Distance: 100, Time: theirs, Effort: testEffort, Turned: true},
			50, fixedRng(t, 0.5, 0.5, 0.5, 0.5))
	}
	// Rested, each pays for the time they had.
	settle(0, time.Second, 2*time.Second)
	if got, want := a.Unsafe.Skills["stamina"].LastBase, float32(0.5); got != want {
		t.Errorf("a second of running left the closer %v, want %v", got, want)
	}
	if got, want := d.Unsafe.Skills["stamina"].LastBase, float32(0.25); got != want {
		t.Errorf("two seconds of running left the other %v, want %v", got, want)
	}
	// Half a second later, each pays half a second, whatever time they
	// are said to have had.
	before := a.Unsafe.Skills["stamina"]
	found := before.rechargeCoeff(newTestContext(config, time.Unix(1000, 0).Add(500*time.Millisecond)), 0)
	settle(500*time.Millisecond, 3*time.Second, 3*time.Second)
	if got, want := float64(a.Unsafe.Skills["stamina"].LastBase), found*math.Sqrt(0.5); !near(got, want) {
		t.Errorf("half a second later the closer has %v, want %v", got, want)
	}
}

// Standing at the distance both want is no work, however long it lasts.
func TestStandingStillIsNoWork(t *testing.T) {
	left, found := worked(t, 3*time.Second, func(act *Action, o *Object) {
		other := fighter("d", 100, map[string]float32{"stamina": 10})
		at := Footing{Skills: testFootwork, Distance: 1, Time: 3 * time.Second, Effort: testEffort}
		Approach(act, o, other, at, at, 1, fixedRng(t))
		Approach(act, other, o, at, at, 1, fixedRng(t))
		Approach(act, o, other, Footing{Distance: 1, Time: 3 * time.Second, Effort: testEffort}, Footing{}, 1, fixedRng(t))
		testEffort.cost(act, o, "d", fixedRng(t, 0.5, 0.5))
	})
	if !near(left, found) {
		t.Errorf("%v of the stamina is left after standing for 3 s, want all of the %v", left, found)
	}
}

// An attack that cannot reach is not made, and adds no work to what the
// action has said.
func TestAnAttackOutOfReachIsNoWork(t *testing.T) {
	e := newExchange(t)
	e.attack.Outer = 1
	act := Act(newTestContext(e.config, time.Unix(1000, 0)))
	for _, who := range []*Object{e.attacker, e.defender} {
		testEffort.cost(act, who, "x", fixedRng(t, 0.5, 0.5))
		act.work(who, testEffort.Challenge.Skills, time.Second, 0)
	}
	if got := e.attack.Resolve(act, e.attacker, e.defender, e.defences, 5, fixedRng(t)); !got.OutOfReach {
		t.Fatalf("an attack from 5 m reached: %+v", got)
	}
	for _, who := range []*Object{e.attacker, e.defender} {
		if got := who.Unsafe.Skills["stamina"].LastBase; got != 0.5 {
			t.Errorf("%v has %v of their stamina left after an attack out of reach, want the 0.5 from before it", who.Unsafe.ID, got)
		}
	}
}

// A struggle over the distance is work for each of the two, for the time
// each had for it, whoever wins.
func TestAStruggleIsWorkForTheTimeEachHad(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	a := fighter("a", 100, map[string]float32{"stamina": 100, "footwork": 10})
	d := fighter("d", 100, map[string]float32{"stamina": 100, "footwork": 10})
	// Each is inside the reach of the other, so footwork decides.
	Approach(Act(newTestContext(config, time.Unix(1000, 0))), a, d,
		Footing{Skills: testFootwork, Distance: 1, Reach: 3, Time: time.Second, Effort: testEffort},
		Footing{Skills: testFootwork, Distance: 2.5, Reach: 3, Time: 3 * time.Second, Effort: testEffort},
		2, fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5))
	if got := a.Unsafe.Skills["stamina"].LastBase; got != 0.5 {
		t.Errorf("a struggle of 1 s left one of them %v, want 0.5", got)
	}
	if got := d.Unsafe.Skills["stamina"].LastBase; got != 0.125 {
		t.Errorf("a struggle of 3 s left the other %v, want 0.125", got)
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
		t.Errorf("a missile half a second after the last was %v uses for the target, want 0.5", uses(d))
	}
	if _, d, _ := e.blow(time.Minute); !near(uses(d), 1) {
		t.Errorf("a missile after a rest was %v uses for the target, want 1", uses(d))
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
