package structs

import (
	"math"
	"testing"
	"time"
)

func TestAttackIsInTheWayAsFarAsItReachesUnlessItIsAMissile(t *testing.T) {
	config := testConfig()
	ctx := newTestContext(config, time.Unix(1000, 0))
	blade := Attack{Distance: 1, Outer: 0.5}

	if got := blade.Reach(ctx); got != 1.5 {
		t.Errorf("a blade reaches %v m, want 1.5", got)
	}
	blade.Outer = 0
	if got, want := blade.Reach(ctx), 1+DefaultCombatRules().Outer; got != want {
		t.Errorf("a blade with the default band reaches %v m, want %v", got, want)
	}
	// With the band turned off the blade strikes from anywhere.
	config.SetCombatRules(CombatRules{})
	if got := blade.Reach(ctx); !math.IsInf(got, 1) {
		t.Errorf("a blade with no band reaches %v m, want no limit", got)
	}
	blade.Missile = true
	if got := blade.Reach(ctx); got != 0 {
		t.Errorf("a missile is in the way out to %v m, want 0", got)
	}
}

// run works out the movement of the two again each time it must be,
// that many times, with no rolls handed out: footwork fails the test.
// It returns how long after then the last of them ended.
func (f *facing) run(times int, mine, theirs Footing) time.Duration {
	f.t.Helper()
	after := time.Duration(0)
	for range times {
		look := f.move(after, mine, theirs)
		if look.IsZero() {
			break
		}
		after = look.Sub(then)
	}
	return after
}

func TestPressedIsInsideTheReach(t *testing.T) {
	mine := Footing{Skills: testFootwork, Distance: 0.5, Reach: 3}
	theirs := wanting(2.5)
	// Even rolls of footwork leave the distance alone. Speed would not.
	f := face(t, 2.5)
	f.move(0, mine, theirs, 0.5, 0.5)
	if got := f.distance(time.Second); got != 2.5 {
		t.Errorf("inside the reach, even footwork ended at %v m, want 2.5", got)
	}
	// From further off both want to be nearer, so nothing is in the way
	// and nothing is rolled until the other is where they want to be:
	// past the edge of the reach, which is looked at on the way. From
	// there on it is footwork: a roll of 0.75 against 0.25 wins half of
	// the 2 m left, and closing inside a reach gets 80% of that.
	for from, looks := range map[float64]int{3: 1, 10: 2} {
		f := face(t, from)
		after := f.run(looks, mine, theirs)
		if got := f.distance(after); !near(got, 2.5) {
			t.Fatalf("a run at a weapon from %v m ended at %v m, want 2.5", from, got)
		}
		f.move(after, mine, theirs, 0.75, 0.25)
		if got := f.distance(after + time.Second); !near(got, 1.7) {
			t.Errorf("the struggle after a run from %v m ended at %v m, want 1.7", from, got)
		}
	}
}

func TestAChaseIsARunUntilTheEdgeOfTheReach(t *testing.T) {
	// The one with the weapon wants 10 m and backs off at 5.6 m/s. The
	// closer runs at 8 and so gains 2.4 m/s: the 5 m to the edge of the
	// reach take 25/12 s, which is more than one step.
	mine := Footing{Skills: testFootwork, Distance: 0.5, Reach: 3}
	theirs := wanting(10)
	f := face(t, 8)
	f.move(0, mine, theirs)
	if got := f.distance(time.Second); !near(got, 5.6) {
		t.Errorf("a second of running at one who backs away ended at %v m, want 5.6", got)
	}
	after := f.run(2, mine, theirs)
	if want := 25 * time.Second / 12; (after-want).Abs() > time.Microsecond || !near(f.distance(after), 3) {
		t.Fatalf("the chase came to %v m after %v, want the edge at 3 m after %v", f.distance(after), after, want)
	}
	// At the edge it is footwork. The one who backs away wins half of
	// the 7 m more they want, and takes most of a step to get there
	// with the loser coming after.
	f.move(after, mine, theirs, 0.25, 0.75)
	if got := f.distance(after + time.Minute); !near(got, 6.5) {
		t.Errorf("when the one backing away won at the edge they ended at %v m, want 6.5", got)
	}

	// A reach shorter than the distance the closer wants is never in
	// their way: nothing is rolled all the way in, nor there.
	f = face(t, 8)
	after = f.run(10, Footing{Skills: testFootwork, Distance: 2, Reach: 1}, theirs)
	if got := f.distance(after); !near(got, 2) {
		t.Errorf("a closer who wants 2 m from a weapon that reaches 1 ended at %v m, want 2", got)
	}
	// One who chases at the same speed never gets to the edge.
	turned := wanting(10)
	turned.Flees = true
	f = face(t, 8)
	after = f.run(3, mine, turned)
	if got := f.distance(after); !near(got, 8) {
		t.Errorf("a chase at the same speed ended at %v m, want 8", got)
	}
}

func TestArrivingLeavesNoDistanceToWalkOff(t *testing.T) {
	for _, from := range []float64{0.1, 0.7, 1.3, 2.9, 17.3} {
		for _, to := range []float64{0.6, 1.2, 2.5, 15} {
			f := face(t, from)
			// More looks than the walk needs: the last ones must find
			// nothing to do.
			after := f.run(5, wanting(to), Footing{})
			if look := f.move(after, wanting(to), Footing{}); !look.IsZero() || along(t, f.plane["a"].Velocity) != 0 {
				t.Errorf("one who walked from %v to %v m sets out again: %+v", from, to, f.plane["a"])
			}
			if got := f.distance(after + time.Minute); !near(got, to) {
				t.Errorf("walking from %v to %v m ended at %v", from, to, got)
			}
		}
	}
}

func TestRunningTakesEffortOfBoth(t *testing.T) {
	mine := Footing{Skills: testFootwork, Distance: 1, Effort: testEffort}
	theirs := Footing{Skills: testFootwork, Distance: 15, Effort: testEffort, Flees: true}
	worn, fresh := 4*math.Pow(10, -0.15), 4.0
	// The closer rolls the worst effort and the other an even one, and
	// then the other way around.
	for name, c := range map[string]struct {
		rolls []float64
		want  float64
	}{
		"closer": {[]float64{0, 0.5, 0.5, 0.5}, 10 - worn + fresh},
		"runner": {[]float64{0.5, 0.5, 0, 0.5}, 10 - fresh + worn},
	} {
		f := face(t, 10)
		f.config.SetSpeed(Speed{Pace: 4})
		for _, o := range []*Object{f.a, f.d} {
			o.Unsafe.Skills["stamina"] = Skill{Name: "stamina"}
		}
		f.move(0, mine, theirs, c.rolls...)
		if got := f.distance(time.Second); !near(got, c.want) {
			t.Errorf("a worn out %s ended at %v m, want %v", name, got, c.want)
		}
		for _, who := range []*Object{f.a, f.d} {
			if who.Unsafe.Skills["stamina"].LastUsedAt == 0 {
				t.Errorf("running did not use the stamina of %v", who.Unsafe.ID)
			}
		}
	}
}

func TestUselessFeetSlowAPersonsRunning(t *testing.T) {
	ctx := kitContext()
	ctx.ServerConfig().SetSpeed(DefaultSpeed())
	pace := DefaultSpeed().Pace
	for _, c := range []struct {
		name  string
		parts map[string]BodyPartState
		lost  float64
	}{
		{"whole", nil, 0},
		{"with a foot at half health", map[string]BodyPartState{"leftFoot": {Damage: 5}}, 15},
		{"with a useless foot", map[string]BodyPartState{"leftFoot": {Damage: 10}}, 30},
		{"with a leg cut off", map[string]BodyPartState{"rightLeg": {Severed: true}}, 30},
	} {
		who := human()
		who.Unsafe.Skills["running"] = Skill{Name: "running", Practical: 10, Theoretical: 10}
		who.Unsafe.BodyParts = c.parts
		want := pace * math.Pow(10, -c.lost/ctx.ServerConfig().GetCombatRules().Stretch)
		if got := who.Speed(ctx, "d", Requirement{}, fixedRng(t, 0.5, 0.5)); !near(got, want) {
			t.Errorf("%s a person runs at %v m/s, want %v: %v levels off running", c.name, got, want, c.lost)
		}
	}
}

func TestStretchIsHeldToTenTimesAndCanBeTurnedOff(t *testing.T) {
	for _, tc := range []struct {
		stretch, score, want float64
	}{
		{100, 0, 1},
		{100, 100, 10},
		{100, -100, 0.1},
		// Beyond ten times nothing more happens, so that no time is zero
		// or endless.
		{1, 50, 10},
		{1, -50, 0.1},
		{100, -1e6, 0.1},
		{0, 50, 1},
		{-5, 50, 1},
	} {
		if got := stretch(tc.score, tc.stretch); !near(got, tc.want) {
			t.Errorf("stretch %v, score %v: times %v, want %v", tc.stretch, tc.score, got, tc.want)
		}
	}
}

func TestServerRulesSetHowMuchSkillChangesMovementAndRecovery(t *testing.T) {
	config := kitContext().ServerConfig()
	rules := DefaultCombatRules()
	rules.Stretch, rules.Recovery = 10, 0.5
	config.SetCombatRules(rules)
	config.SetSpeed(Speed{Challenge: Challenge{Skills: map[string]bool{"running": true}, Level: 10}, Pace: 4})
	ctx := newTestContext(config, time.Unix(1000, 0))

	// Five levels better with a stretch of 10: the square root of ten.
	if got, want := fighter("a", 100, map[string]float32{"running": 15}).Speed(ctx, "d", Requirement{}, fixedRng(t, 0.5, 0.5)), 4*math.Sqrt(10); !near(got, want) {
		t.Errorf("speed is %v, want %v", got, want)
	}
	shield, _ := config.GetWeaponConfig("shield")
	shield.Pace = 3
	config.SetWeaponConfig("shield", shield)
	held := map[string]*Object{"leftHand": weapon("shield", 10)}
	_, defences := human().Kit(ctx, held, nil, map[string]string{"leftHand": "foe"})
	if got := float64(defences.Parry.Recovery); !near(got, 1.5) {
		t.Errorf("parry recovers in %v, want half the shield's pace of 3", got)
	}
}

func TestBuiltInPacesAreForAnEvenRoll(t *testing.T) {
	if got := DefaultWeaponConfigs()["fist"].Pace; got != 1.5 {
		t.Errorf("the built-in fist has a pace of %v, want 1.5", got)
	}
	if got := DefaultCombatRules().Step; got != 1.5 {
		t.Errorf("footwork is rolled again after %v s, want 1.5", got)
	}
}
