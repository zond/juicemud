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

func TestPressedIsInsideTheReach(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	// Even rolls of footwork leave the distance alone. Speed would not:
	// with no rolls handed out, a run fails the test if footwork is
	// rolled and moves the distance if it is not.
	settle := func(from float64, rolls ...float64) float64 {
		a := fighter("a", 100, map[string]float32{"footwork": 10})
		d := fighter("d", 100, map[string]float32{"footwork": 10})
		mine := Footing{Skills: testFootwork, Distance: 0.5, Time: ample, Reach: 3}
		theirs := Footing{Skills: testFootwork, Distance: 2.5, Time: ample}
		return Approach(Act(ctx), a, d, mine, theirs, from, fixedRng(t, rolls...)).Distance
	}
	if got := settle(2.5, 0.5, 0.5); got != 2.5 {
		t.Errorf("inside the reach, even footwork ended at %v m, want 2.5", got)
	}
	// From further off both want to be nearer, so nothing is in the way
	// until the weapon's holder is where they want to be. From there on
	// it is footwork: a roll of 0.75 against 0.25 wins half of the 2 m
	// left, and closing inside a reach gets 80% of that.
	for _, from := range []float64{3, 10} {
		if got := settle(from, 0.75, 0.25); !near(got, 1.7) {
			t.Errorf("a run at a weapon from %v m ended at %v m, want 1.7", from, got)
		}
	}
}

func TestFootworkDecidesTheTimeLeftAfterARun(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	// A sword that wants 1.2 m comes at a spear that wants 2.5 and
	// reaches 3, from 3 m. Both move at 8 m/s and close the half metre
	// they agree on in 31.25 ms.
	settle := func(each time.Duration, rolls ...float64) Settled {
		a := fighter("a", 100, map[string]float32{"footwork": 10})
		d := fighter("d", 100, map[string]float32{"footwork": 10})
		mine := Footing{Skills: testFootwork, Distance: 1.2, Time: each, Reach: 3}
		theirs := Footing{Skills: testFootwork, Distance: 2.5, Time: each}
		return Approach(Act(ctx), a, d, mine, theirs, 3, fixedRng(t, rolls...))
	}
	// A roll of 0.75 against 0.25 wins half the way, and closing inside
	// a reach gets 80% of that: 0.52 m further in.
	if got := settle(ample, 0.75, 0.25); !near(got.Distance, 1.98) || !near(got.Attacker, 0.77) || !near(got.Defender, 0.25) {
		t.Errorf("with time enough the sword won its way to %+v, want 1.98 m, having moved 0.77 and the spear 0.25", got)
	}
	// The spear has what it wants, and winning keeps it.
	if got := settle(ample, 0.25, 0.75).Distance; !near(got, 2.5) {
		t.Errorf("when the spear won they ended at %v m, want 2.5", got)
	}
	// With 50 ms each, 18.75 ms are left after the run: 0.15 m.
	if got := settle(50*time.Millisecond, 0.75, 0.25).Distance; !near(got, 2.35) {
		t.Errorf("with 18.75 ms left the sword won its way to %v m, want 2.35", got)
	}
	// With no time left nothing is rolled.
	if got := settle(31250 * time.Microsecond).Distance; !near(got, 2.5) {
		t.Errorf("with no time left they ended at %v m, want 2.5", got)
	}

	// The same with the sword defending: it wins the 0.15 m its time
	// left is good for, and each has also run 0.25 m.
	spear, sword := fighter("a", 100, map[string]float32{"footwork": 10}), fighter("d", 100, map[string]float32{"footwork": 10})
	mine := Footing{Skills: testFootwork, Distance: 2.5, Time: 50 * time.Millisecond}
	theirs := Footing{Skills: testFootwork, Distance: 1.2, Time: 50 * time.Millisecond, Reach: 3}
	got := Approach(Act(ctx), spear, sword, mine, theirs, 3, fixedRng(t, 0.25, 0.75))
	if !near(got.Distance, 2.35) || !near(got.Attacker, 0.25) || !near(got.Defender, 0.4) {
		t.Errorf("the defending sword won its way to %+v, want 2.35 m, having moved 0.4 and the spear 0.25", got)
	}

	// Two who are nearer than both want back off together, to where the
	// sword has its 1.2 m. The spear then wins half of the 1.3 m more
	// that it wants.
	theirs.Time, mine.Time = ample, ample
	if got := Approach(Act(ctx), spear, sword, mine, theirs, 0.5, fixedRng(t, 0.75, 0.25)).Distance; !near(got, 1.85) {
		t.Errorf("after backing off together the spear won its way to %v m, want 1.85", got)
	}
}

func TestRunningStopsAtTheReachOfOneWhoBacksAway(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	a := fighter("a", 100, nil)
	d := fighter("d", 100, nil)
	// The one with the weapon wants 10 m and backs off at 5.6 m/s. The
	// closer runs at 8 and so gains 2.4 m/s: the 5 m to the edge of the
	// reach take 25/12 s.
	chase := func(each time.Duration, rolls ...float64) Settled {
		mine := Footing{Skills: testFootwork, Distance: 0.5, Time: each, Reach: 3}
		theirs := Footing{Skills: testFootwork, Distance: 10, Time: each}
		return Approach(Act(ctx), a, d, mine, theirs, 8, fixedRng(t, rolls...))
	}
	if got := chase(time.Second).Distance; !near(got, 5.6) {
		t.Errorf("a second of running at one who backs away ended at %v m, want 5.6", got)
	}
	if got := chase(2 * time.Second).Distance; !near(got, 3.2) {
		t.Errorf("two seconds of running at one who backs away ended at %v m, want 3.2", got)
	}
	// With 3 s each, 11/12 s are left at the edge. A roll of 0.75
	// against 0.25 wins half the way in, and closing inside a reach gets
	// 80% of that: 1 m.
	if got := chase(3*time.Second, 0.75, 0.25); !near(got.Distance, 2) || !near(got.Attacker, 8*25.0/12+1) || !near(got.Defender, 5.6*25/12) {
		t.Errorf("with time to spare the closer won its way to %+v, want 2 m, having moved 17.67 and the other 11.67", got)
	}
	// The one who backs away wins half of the 7 m more they want.
	if got := chase(3*time.Second, 0.25, 0.75); !near(got.Distance, 6.5) || !near(got.Defender, 5.6*25/12+3.5) {
		t.Errorf("when the one backing away won they ended at %+v, want 6.5 m", got)
	}
	// With 0.1 s left at the edge the closer gets 0.8 of that metre.
	if got := chase(2183333333*time.Nanosecond, 0.75, 0.25).Distance; !near(got, 2.2) {
		t.Errorf("with 0.1 s to spare the closer won its way to %v m, want 2.2", got)
	}
	// From 26 m both first run in for a second, to the 10 m the one
	// with the weapon wants. The chase and the struggle follow.
	mine := Footing{Skills: testFootwork, Distance: 0.5, Time: 4016666667 * time.Nanosecond, Reach: 3}
	theirs := Footing{Skills: testFootwork, Distance: 10, Time: mine.Time}
	if got := Approach(Act(ctx), a, d, mine, theirs, 26, fixedRng(t, 0.75, 0.25)); !near(got.Distance, 2.2) || !near(got.Attacker, 8+8*35.0/12+0.8) || !near(got.Defender, 8+5.6*35/12) {
		t.Errorf("after running in, a chase and 0.1 s of footwork they ended at %+v, want 2.2 m, having moved 32.13 and 24.33", got)
	}
	// A reach shorter than the distance the closer wants is not in
	// their way.
	mine = Footing{Skills: testFootwork, Distance: 2, Time: ample, Reach: 1}
	theirs = Footing{Skills: testFootwork, Distance: 10, Time: ample}
	if got := Approach(Act(ctx), a, d, mine, theirs, 8, fixedRng(t)).Distance; !near(got, 2) {
		t.Errorf("a closer who wants 2 m from a weapon that reaches 1 ended at %v m, want 2", got)
	}
	// A slower closer never gets to the edge, and nothing is rolled.
	theirs = Footing{Skills: testFootwork, Distance: 10, Time: time.Second, Turned: true}
	mine = Footing{Skills: testFootwork, Distance: 0.5, Time: time.Second, Reach: 3}
	if got := Approach(Act(ctx), a, d, mine, theirs, 8, fixedRng(t)).Distance; !near(got, 8) {
		t.Errorf("a chase at the same speed ended at %v m, want 8", got)
	}
}

func TestArrivingLeavesNoRoundingErrorToWalkOff(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	for _, from := range []float64{0.1, 0.7, 1.3, 2.9, 17.3} {
		for _, to := range []float64{0.6, 1.2, 2.5, 15} {
			a := fighter("a", 100, nil)
			mine := Footing{Skills: testFootwork, Distance: to, Time: ample}
			if got := Approach(Act(ctx), a, fighter("crate", 100, nil), mine, Footing{}, from, fixedRng(t)).Distance; got != to {
				t.Errorf("walking from %v to %v m ended at %v", from, to, got)
			}
		}
	}
}

func TestRunningTakesEffortOfBoth(t *testing.T) {
	config := testConfig()
	config.SetSpeed(Speed{Pace: 4})
	ctx := newTestContext(config, time.Unix(1000, 0))
	a := fighter("a", 100, map[string]float32{"footwork": 10, "stamina": 0})
	d := fighter("d", 100, map[string]float32{"footwork": 10, "stamina": 0})
	mine := Footing{Skills: testFootwork, Distance: 1, Time: time.Second, Effort: testEffort}
	theirs := Footing{Skills: testFootwork, Distance: 15, Time: time.Second, Effort: testEffort, Turned: true}

	// The closer rolls the worst effort and the other an even one.
	worn, fresh := 4*math.Pow(10, -0.15), 4.0
	if got, want := Approach(Act(ctx), a, d, mine, theirs, 10, fixedRng(t, 0, 0.5, 0.5, 0.5)).Distance, 10-worn+fresh; !near(got, want) {
		t.Errorf("a worn out closer ended at %v m, want %v", got, want)
	}
	if got, want := Approach(Act(ctx), a, d, mine, theirs, 10, fixedRng(t, 0.5, 0.5, 0, 0.5)).Distance, 10-fresh+worn; !near(got, want) {
		t.Errorf("a worn out runner ended at %v m, want %v", got, want)
	}
	for _, who := range []*Object{a, d} {
		if who.Unsafe.Skills["stamina"].LastUsedAt == 0 {
			t.Errorf("running did not use the stamina of %v", who.Unsafe.ID)
		}
	}
}

func TestOneWhoHasHadNoTimeToMoveIsNotTiredByTheOthersMove(t *testing.T) {
	config := testConfig()
	config.SetSpeed(DefaultSpeed())
	skills := map[string]float32{"footwork": 10, "stamina": 10, "running": 10}
	a, d := fighter("a", 100, skills), fighter("d", 100, skills)
	mine := Footing{Skills: testFootwork, Distance: 1, Time: time.Second, Effort: testEffort}
	theirs := Footing{Skills: testFootwork, Distance: 100, Effort: testEffort}

	Approach(Act(newTestContext(config, time.Unix(1000, 0))), a, d, mine, theirs, 50, fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5))

	for _, skill := range []string{"stamina", "running"} {
		if a.Unsafe.Skills[skill].LastUsedAt == 0 || d.Unsafe.Skills[skill].LastUsedAt != 0 {
			t.Errorf("%s was used at %v by the one with time and at %v by the one without, want only the first to use it",
				skill, a.Unsafe.Skills[skill].LastUsedAt, d.Unsafe.Skills[skill].LastUsedAt)
		}
	}
}

func TestUselessFeetSlowAPersonsRunning(t *testing.T) {
	body := DefaultBodyConfigs()["humanoid"]
	for _, foot := range []string{"leftFoot", "rightFoot"} {
		if got := body.Parts[foot].Impairs; got["running"] != -3 || got["footwork"] != -3 {
			t.Errorf("a useless %v changes %v, want 3 levels off running and footwork", foot, got)
		}
	}
}

func TestSpeedDecidesTheDistanceWhenNobodyIsPressed(t *testing.T) {
	config := testConfig()
	config.SetSpeed(Speed{Pace: 4}) // No skills, so the roll counts as even.
	ctx := newTestContext(config, time.Unix(1000, 0))
	backing := DefaultCombatRules().BackingPace
	// No rolls are handed out: footwork must not be rolled.
	run := func(mine, theirs Footing, from float64) float64 {
		attacker := fighter("a", 100, map[string]float32{"footwork": 10})
		defender := fighter("d", 100, map[string]float32{"footwork": 30})
		return Approach(Act(ctx), attacker, defender, mine, theirs, from, fixedRng(t)).Distance
	}
	wants := func(distance float64, d time.Duration) Footing {
		return Footing{Skills: testFootwork, Distance: distance, Time: d}
	}
	second := time.Second
	turned := wants(15, second)
	turned.Turned = true

	for _, tc := range []struct {
		name         string
		mine, theirs Footing
		from, want   float64
	}{
		{"both closing", wants(1, second), wants(15, second), 30, 22},
		{"both closing, the defender wants less", wants(15, second), wants(1, second), 30, 22},
		{"a chase gains by the difference in speed", wants(1, second), wants(15, second), 10, 10 - 4 + 4*backing},
		{"one who has turned to run is not slowed", wants(1, second), turned, 10, 10},
		{"closing together, then a chase", wants(1, second), wants(15, second), 17, 15 - 3 + 3*backing},
		{"both backing", wants(15, second), wants(10, second), 1, 1 + 8*backing},
		{"a chase stops at what the closer wants", wants(1, time.Minute), wants(15, time.Minute), 10, 1},
		{"both stop where both want to be", wants(2, time.Minute), wants(2, time.Minute), 10, 2},
		{"no time, no movement", wants(1, 0), wants(15, 0), 10, 10},
		{"only one has had time", wants(1, second), wants(15, 0), 10, 6},
	} {
		if got := run(tc.mine, tc.theirs, tc.from); !near(got, tc.want) {
			t.Errorf("%s: ended at %v m, want %v", tc.name, got, tc.want)
		}
	}

	// A quicker backer gets away from a slower closer, as far as they want.
	slow := wants(1, second)
	slow.Time = second / 2
	if got := run(slow, turned, 10); !near(got, 12) {
		t.Errorf("the quicker runner ended at %v m, want 12", got)
	}
	if got := run(slow, turned, 14); !near(got, 15) {
		t.Errorf("the quicker runner ended at %v m, want the 15 they wanted", got)
	}
}

func TestFootworkDecidesWhenEitherIsPressed(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	for _, pressed := range [][2]bool{{true, false}, {false, true}, {true, true}} {
		attacker := fighter("a", 100, map[string]float32{"footwork": 10})
		defender := fighter("d", 100, map[string]float32{"footwork": 10})
		reach := map[bool]float64{true: inReach}
		mine := Footing{Skills: testFootwork, Distance: 2.5, Time: ample, Reach: reach[pressed[0]]}
		theirs := Footing{Skills: testFootwork, Distance: 0.5, Time: ample, Reach: reach[pressed[1]]}
		// Even rolls leave the distance alone. Speed alone would not: the
		// closer is quicker than one who backs.
		if got := Approach(Act(ctx), attacker, defender, mine, theirs, 1.5, fixedRng(t, 0.5, 0.5)).Distance; !near(got, 1.5) {
			t.Errorf("pressed %v: even footwork ended at %v m, want 1.5", pressed, got)
		}
	}
}

func TestSettlingTellsHowFarEachMoved(t *testing.T) {
	config := testConfig()
	config.SetSpeed(Speed{Pace: 4}) // No skills, so the roll counts as even.
	ctx := newTestContext(config, time.Unix(1000, 0))
	backing := DefaultCombatRules().BackingPace
	a := fighter("a", 100, map[string]float32{"footwork": 10})
	d := fighter("d", 100, map[string]float32{"footwork": 10})
	wants := func(distance float64, pressed bool) Footing {
		return Footing{Skills: testFootwork, Distance: distance, Time: time.Second, Reach: map[bool]float64{true: inReach}[pressed]}
	}

	// In a chase both move the whole time, though the distance changes
	// by the difference only.
	got := Approach(Act(ctx), a, d, wants(1, false), wants(15, false), 10, fixedRng(t))
	if !near(got.Attacker, 4) || !near(got.Defender, 4*backing) {
		t.Errorf("a chase moved the two %v and %v m, want 4 and %v", got.Attacker, got.Defender, 4*backing)
	}
	// The same with the one who backs attacking.
	got = Approach(Act(ctx), a, d, wants(15, false), wants(1, false), 10, fixedRng(t))
	if !near(got.Attacker, 4*backing) || !near(got.Defender, 4) {
		t.Errorf("a chase moved the two %v and %v m, want %v and 4", got.Attacker, got.Defender, 4*backing)
	}
	// Closing together, each stops where both stop wanting it.
	got = Approach(Act(ctx), a, d, wants(2, false), wants(2, false), 6, fixedRng(t))
	if !near(got.Attacker, 2) || !near(got.Defender, 2) {
		t.Errorf("closing 4 m together moved the two %v and %v m, want 2 each", got.Attacker, got.Defender)
	}
	// Closing together and then a chase: the metres of both parts count.
	got = Approach(Act(ctx), a, d, wants(1, false), wants(15, false), 17, fixedRng(t))
	if !near(got.Attacker, 4) || !near(got.Defender, 1+3*backing) {
		t.Errorf("closing and then a chase moved the two %v and %v m, want 4 and %v", got.Attacker, got.Defender, 1+3*backing)
	}
	// The winner of a struggle moved, the loser did not.
	got = Approach(Act(ctx), a, d, wants(3, true), wants(1, true), 1, fixedRng(t, 0.75, 0.25))
	if !near(got.Attacker, 1) || got.Defender != 0 {
		t.Errorf("a won struggle moved the two %v and %v m, want 1 and 0", got.Attacker, got.Defender)
	}
	got = Approach(Act(ctx), a, d, wants(1, false), wants(3, true), 1, fixedRng(t, 0.25, 0.75))
	if got.Attacker != 0 || !near(got.Defender, 1) {
		t.Errorf("a lost struggle moved the two %v and %v m, want 0 and 1", got.Attacker, got.Defender)
	}
	// Nobody in the way.
	got = Approach(Act(ctx), a, d, wants(1, false), Footing{}, 3, fixedRng(t))
	if !near(got.Attacker, 2) || got.Defender != 0 {
		t.Errorf("walking up moved the two %v and %v m, want 2 and 0", got.Attacker, got.Defender)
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
	if got := DefaultBodyConfigs()["humanoid"].Retreat.Pace; got != 1.5 {
		t.Errorf("a person steps back at a pace of %v, want 1.5", got)
	}
}
