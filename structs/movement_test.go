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
	// At the edge it is footwork. The one who backs away wants 7 m
	// more, and wins half of a stride of 2 m.
	f.move(after, mine, theirs, 0.25, 0.75)
	if got := f.distance(after + time.Minute); !near(got, 4) {
		t.Errorf("when the one backing away won at the edge they ended at %v m, want 4", got)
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

// A body moves by the use its feet still give, whatever skills the
// server rolls speed with, and stands still when they give none.
func TestHurtFeetTakeTheirShareOfAPersonsSpeed(t *testing.T) {
	for _, skill := range []string{"running", "sprinting"} {
		ctx := kitContext()
		speed := DefaultSpeed()
		speed.Skills = map[string]bool{skill: true}
		ctx.ServerConfig().SetSpeed(speed)
		for _, c := range []struct {
			name  string
			parts map[string]BodyPartState
			left  float64
		}{
			{"whole", nil, 1},
			{"with a useless hand", map[string]BodyPartState{"leftHand": {Damage: 10}}, 1},
			{"with a foot at half health", map[string]BodyPartState{"leftFoot": {Damage: 5}}, 0.75},
			{"with a useless foot", map[string]BodyPartState{"leftFoot": {Damage: 10}}, 0.5},
			{"with a leg cut off", map[string]BodyPartState{"rightLeg": {Severed: true}}, 0.5},
			{"with a useless foot and the other at half health", map[string]BodyPartState{"leftFoot": {Damage: 10}, "rightFoot": {Damage: 5}}, 0.25},
			{"with both feet useless", map[string]BodyPartState{"leftFoot": {Damage: 10}, "rightFoot": {Damage: 10}}, 0},
		} {
			who := human()
			who.Unsafe.Skills[skill] = Skill{Name: skill, Practical: 10, Theoretical: 10}
			who.Unsafe.BodyParts = c.parts
			if got, want := who.Speed(ctx, "d", Requirement{}, fixedRng(t, 0.5, 0.5)), speed.Pace*c.left; !near(got, want) {
				t.Errorf("%s a person goes by %s at %v m/s, want %v", c.name, skill, got, want)
			}
			if got, _ := who.Slowed(ctx); !near(got, c.left) {
				t.Errorf("%s a person has %v of their speed left, want %v", c.name, got, c.left)
			}
			if got := who.Mobile(ctx); got != (c.left > 0) {
				t.Errorf("%s a person can move: %v, with %v of their speed left", c.name, got, c.left)
			}
		}
	}
}

// horse is a body on four legs that needs so many of them to move.
func horse(ctx Context, needs float64, lost ...string) *Object {
	leg := BodyPartConfig{Parent: "body", HealthFraction: 0.2, HitWeight: 1, Carries: true}
	ctx.ServerConfig().SetBodyConfig("horse", BodyConfig{NeedsCarrying: needs, Parts: map[string]BodyPartConfig{
		"body": {HealthFraction: 1, HitWeight: 1}, "a": leg, "b": leg, "c": leg, "d": leg,
	}})
	who := fighter("horse", 100, map[string]float32{"footwork": 20})
	who.Unsafe.BodyConfigID, who.Unsafe.BodyParts = "horse", map[string]BodyPartState{}
	for _, part := range lost {
		who.Unsafe.BodyParts[part] = BodyPartState{Severed: true}
	}
	return who
}

// A body type says how many of the parts that carry it it needs before
// it moves at all, and moves by what they give beyond that. The skills
// that need moving about go by the same share.
func TestABodyMovesByWhatItsLegsGiveBeyondWhatItNeeds(t *testing.T) {
	ctx := kitContext()
	for _, c := range []struct {
		name  string
		needs float64
		lost  []string
		left  float64
	}{
		{"a whole horse that needs two legs", 2, nil, 1},
		{"a horse that needs two legs, on three", 2, []string{"a"}, 0.5},
		{"a horse that needs two legs, on two", 2, []string{"a", "b"}, 0},
		{"a horse that needs two legs, on one", 2, []string{"a", "b", "c"}, 0},
		{"a horse that needs none, on three", 0, []string{"a"}, 0.75},
		{"a horse that needs none, on one", 0, []string{"a", "b", "c"}, 0.25},
		// Below 0 is read as 0.
		{"a horse that needs less than none, on three", -2, []string{"a"}, 0.75},
	} {
		who := horse(ctx, c.needs, c.lost...)
		if got, _ := who.Slowed(ctx); !near(got, c.left) {
			t.Errorf("%s has %v of its speed left, want %v", c.name, got, c.left)
		}
		if got := who.Mobile(ctx); got != (c.left > 0) {
			t.Errorf("%s can move: %v, with %v of its speed left", c.name, got, c.left)
		}
		if got, want := level(ctx, who, "footwork"), 20-6*(1-c.left); !near(got, want) {
			t.Errorf("%s has footwork at %v, want %v", c.name, got, want)
		}
	}
	// One that needs all it has, or more, never moves, and has nothing
	// to be lame in: like a crate.
	for _, needs := range []float64{4, 5} {
		who := horse(ctx, needs)
		if left, _ := who.Slowed(ctx); left != 0 || who.Mobile(ctx) || !near(level(ctx, who, "footwork"), 20) {
			t.Errorf("a whole horse that needs %v legs has %v of its speed left, can move: %v, and footwork at %v; want none, no and 20", needs, left, who.Mobile(ctx), level(ctx, who, "footwork"))
		}
	}
	// A wounded leg counts for the share of its use it still gives.
	who := horse(ctx, 2)
	who.Unsafe.BodyParts["a"] = BodyPartState{Damage: 10}
	if got, _ := who.Slowed(ctx); !near(got, 0.75) {
		t.Errorf("a horse that needs two legs, with one at half health, has %v of its speed left, want 0.75", got)
	}
}

// What hurt legs leave of a body's speed and what an effect leaves of it
// are one product.
func TestHurtLegsAndEffectsThatSlowTakeTheirSharesOffEachOther(t *testing.T) {
	ctx := kitContext()
	ctx.ServerConfig().SetEffect("mud", EffectConfig{Slows: 0.5})
	who := human()
	who.Unsafe.BodyParts = map[string]BodyPartState{"leftFoot": {Damage: 10}}
	who.Unsafe.Effects = map[string]Effect{"mud": {ConfigID: "mud", Strength: 1}}
	if got, _ := who.Slowed(ctx); !near(got, 0.25) {
		t.Errorf("on one foot and in mud that halves speed, %v of it is left, want 0.25", got)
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
	_, defences := human().Kit(ctx, held, nil, map[string]string{"leftHand": "foe"}, nil)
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

// What hurt legs leave of the speed comes out the same every time,
// whatever order the legs are read in: whoever moves the object
// compares what it gets with what it got.
func TestWhatHurtLegsLeaveOfTheSpeedIsTheSameEveryTime(t *testing.T) {
	ctx := kitContext()
	who := horse(ctx, 0.3)
	// Wounds with no short binary form, so that their sum has a last
	// digit to lose.
	for part, damage := range map[string]float32{"a": 0.1, "b": 0.7, "c": 3.3, "d": 11.9} {
		who.Unsafe.BodyParts[part] = BodyPartState{Damage: damage}
	}
	first, _ := who.Slowed(ctx)
	for range 200 {
		if got, _ := who.Slowed(ctx); got != first {
			t.Fatalf("the horse has %v of its speed left and then %v with the same legs hurt", first, got)
		}
	}
}

// An object without a body has no legs to lose, and an effect of no
// strength slows nothing: its end is no time to look at.
func TestWhatSlowsNothingLeavesAllTheSpeedAndNoTimeToLookAt(t *testing.T) {
	now := time.Unix(1000, 0)
	config := testConfig()
	config.SetEffect("mud", EffectConfig{Slows: 0.5})
	ctx := newTestContext(config, now)
	bodiless := fighter("x", 100, nil)
	bodiless.Unsafe.BodyConfigID = ""
	if left, until := bodiless.Slowed(ctx); left != 1 || !until.IsZero() {
		t.Errorf("an object without a body has %v of its speed left until %v, want all of it and no time", left, until)
	}
	who := human()
	who.Unsafe.Effects = map[string]Effect{"mud": {ConfigID: "mud", ExpiresAt: Stamp(now.Add(time.Minute)).Uint64()}}
	if left, until := who.Slowed(ctx); left != 1 || !until.IsZero() {
		t.Errorf("under an effect of no strength %v of the speed is left until %v, want all of it and no time", left, until)
	}
	who.Unsafe.Effects["mud"] = Effect{ConfigID: "mud", ExpiresAt: Stamp(now.Add(time.Minute)).Uint64(), Strength: 0.5}
	if left, until := who.Slowed(ctx); !near(left, 0.75) || !until.Equal(now.Add(time.Minute)) {
		t.Errorf("under the effect at half strength %v of the speed is left until %v, want 0.75 and a minute on", left, until)
	}
}
