package structs

import (
	"maps"
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

// fixedSource makes a rand.Rand return chosen Float64 values, in order. An
// attack that lands uses one more number than its rolls, to pick the part.
type fixedSource struct {
	t      *testing.T
	floats []float64
}

func (s *fixedSource) Uint64() uint64 {
	if len(s.floats) == 0 {
		s.t.Fatal("more random numbers were used than the test provided")
	}
	f := s.floats[0]
	s.floats = s.floats[1:]
	// rand.Rand.Float64 uses the low 53 bits.
	return uint64(f * (1 << 53))
}

func fixedRng(t *testing.T, floats ...float64) *rand.Rand {
	return rand.New(&fixedSource{t: t, floats: floats})
}

// testConfig is a server config with the built-in body and damage types.
// Its object body can move, unlike the built-in one: the fighters of most
// tests have that body, for its one part, and many of them move.
func testConfig() *ServerConfig {
	config := NewServerConfig()
	for name, body := range DefaultBodyConfigs() {
		if name == "object" {
			body.Parts = maps.Clone(body.Parts)
			for partID, part := range body.Parts {
				part.Carries = true
				body.Parts[partID] = part
			}
		}
		config.SetBodyConfig(name, body)
	}
	for name, kind := range DefaultDamageTypes() {
		config.SetDamageType(name, kind)
	}
	// No skills, so that moving rolls nothing and the tests can count rolls.
	config.SetSpeed(Speed{Pace: 8})
	return config
}

// inReach is the reach of a weapon that presses at any distance.
var inReach = math.Inf(1)

// paced is the blow of an attack that took its pace to land: what Begin
// gives when there is nothing to roll.
func paced(a *Attack) Blow {
	return Blow{Took: a.Pace.Duration()}
}

// begun is the blow of an attack as the attacker begins it in ctx, in an
// action of its own, with those rolls.
func begun(t *testing.T, ctx Context, a *Attack, attacker *Object, rolls ...float64) Blow {
	t.Helper()
	return a.Begin(Act(ctx), attacker, "d", fixedRng(t, rolls...))
}

func fighter(id string, health float32, skills map[string]float32) *Object {
	o := &Object{Unsafe: &ObjectDO{ID: id, Health: health, MaxHealth: health, BodyConfigID: "object", Skills: map[string]Skill{}}}
	for name, level := range skills {
		o.Unsafe.Skills[name] = Skill{Name: name, Practical: level, Theoretical: level}
	}
	return o
}

var (
	testSword = &Attack{
		Skills: map[string]bool{"sword": true},
		Damage: map[string]float64{"slashing": 20},
		Pace:   2,
	}
	testDodge = Defences{Dodge: Defence{Skills: map[string]bool{"dodge": true}}}
)

// defended is the skill level at which a defence rolls up to 10, under the
// default defence penalty of 3.
const defended = 13

func near(a, b float64) bool { return math.Abs(a-b) < 1e-4 }

func TestQuality(t *testing.T) {
	if got := Quality(0); got != 0.5 {
		t.Errorf("Quality(0) = %v, want 0.5", got)
	}
	if got := Quality(10); !near(got, 10.0/11) {
		t.Errorf("Quality(10) = %v, want 10/11", got)
	}
	if got := Quality(-10); !near(got, 1.0/11) {
		t.Errorf("Quality(-10) = %v, want 1/11", got)
	}
	if lo, hi := Quality(-1000), Quality(1000); lo < 0 || hi > 1 {
		t.Errorf("Quality left [0, 1]: %v, %v", lo, hi)
	}
}

func TestResolveDamageIsShareOfForceLeft(t *testing.T) {
	now := time.Unix(1000, 0)
	ctx := newTestContext(testConfig(), now)
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	defender := fighter("d", 100, map[string]float32{"dodge": defended})

	// Level 20 rolls up to 100, level 10 up to 10: force 50, dodge 5.
	got := testSword.Resolve(Act(ctx), attacker, defender, testDodge, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0))

	if !near(got.Force, 50) || !near(got.Removed[DodgePhase], 5) || got.StoppedBy != "" {
		t.Fatalf("got force %v, removed %v, stopped by %q; want 50, dodge 5, not stopped", got.Force, got.Removed, got.StoppedBy)
	}
	if !near(got.Damage["slashing"], 18) {
		t.Errorf("got damage %v, want 18 (90%% of 20)", got.Damage)
	}
	if !near(float64(defender.Unsafe.Health), 82) {
		t.Errorf("got health %v, want 82", defender.Unsafe.Health)
	}
	if attacker.Unsafe.Health != 100 {
		t.Errorf("attacker health changed to %v", attacker.Unsafe.Health)
	}
	for _, o := range []*Object{attacker, defender} {
		for name, skill := range o.Unsafe.Skills {
			if skill.LastUsedAt != Stamp(now).Uint64() {
				t.Errorf("skill %q of %q was not used by the attack", name, o.Unsafe.ID)
			}
		}
	}
}

func TestResolveStoppedByDodge(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 10})
	defender := fighter("d", 100, map[string]float32{"dodge": defended})

	got := testSword.Resolve(Act(ctx), attacker, defender, testDodge, paced(testSword), 0, fixedRng(t, 0.3, 0.6))

	if got.StoppedBy != DodgePhase || len(got.Damage) != 0 {
		t.Errorf("got stopped by %q, damage %v; want stopped by dodge with no damage", got.StoppedBy, got.Damage)
	}
	if got.Removed[DodgePhase] != got.Force {
		t.Errorf("dodge removed %v of a force of %v; it cannot remove more than there is", got.Removed[DodgePhase], got.Force)
	}
	if defender.Unsafe.Health != 100 {
		t.Errorf("got health %v, want 100", defender.Unsafe.Health)
	}
}

func TestResolveNeverExceedsWrittenDamage(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 200})
	defender := fighter("d", 100, map[string]float32{"dodge": 0})

	got := testSword.Resolve(Act(ctx), attacker, defender, testDodge, paced(testSword), 0, fixedRng(t, 0.999, 0, 0))

	if got.Damage["slashing"] > 20 {
		t.Errorf("got damage %v, more than the written 20", got.Damage)
	}
	if !near(got.Damage["slashing"], 20) {
		t.Errorf("got damage %v, want nearly all of 20", got.Damage)
	}
}

func TestResolveSplitsMixedDamageEvenly(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 10})
	defender := fighter("d", 100, map[string]float32{"dodge": defended})
	flaming := &Attack{
		Skills: map[string]bool{"sword": true},
		Damage: map[string]float64{"slashing": 10, "fire": 4},
	}

	got := flaming.Resolve(Act(ctx), attacker, defender, testDodge, paced(flaming), 0, fixedRng(t, 0.8, 0.4, 0))

	if !near(got.Damage["slashing"], 5) || !near(got.Damage["fire"], 2) {
		t.Errorf("got damage %v, want half of each type", got.Damage)
	}
	if !near(float64(defender.Unsafe.Health), 93) {
		t.Errorf("got health %v, want 93", defender.Unsafe.Health)
	}
}

func TestResolveHealthStopsAtZero(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	defender := fighter("d", 5, map[string]float32{"dodge": 0})

	testSword.Resolve(Act(ctx), attacker, defender, testDodge, paced(testSword), 0, fixedRng(t, 0.9, 0, 0))

	if defender.Unsafe.Health != 0 {
		t.Errorf("got health %v, want 0", defender.Unsafe.Health)
	}
}

func TestResolveTargetThatCannotDodgeUsesBonusAlone(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 10})
	crate := fighter("crate", 100, nil)

	// A bonus of 10 rolls up to 10, like a skill at level 10 would.
	got := testSword.Resolve(Act(ctx), attacker, crate, Defences{Dodge: Defence{Bonus: 10 + DefaultCombatRules().DefencePenalty}}, paced(testSword), 0, fixedRng(t, 0.8, 0.2, 0))

	if !near(got.Force, 8) || !near(got.Removed[DodgePhase], 2) {
		t.Errorf("got force %v, removed %v; want 8, dodge 2", got.Force, got.Removed)
	}
	if len(crate.Unsafe.Skills) != 0 {
		t.Errorf("the crate got skills: %v", crate.Unsafe.Skills)
	}
}

func TestABlowWithoutSpeedChallengeTakesThePace(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, nil)

	if got := testSword.Begin(Act(ctx), attacker, "d", fixedRng(t)).Took; got != 2*time.Second {
		t.Errorf("got %v, want 2s", got)
	}
}

func TestAHandicappedBlowTakesLonger(t *testing.T) {
	clumsy := *testSword
	clumsy.Handicaps = []Requirement{{Challenge: Challenge{Skills: map[string]bool{"multi wielding": true}}, Penalty: 20}}
	took := func(mine, theirs float64) time.Duration {
		ctx := newTestContext(testConfig(), time.Unix(1000, 0))
		return clumsy.Begin(Act(ctx), fighter("a", 100, nil), "d", fixedRng(t, mine, theirs)).Took
	}

	if got := took(0.5, 0.5); got != 2*time.Second {
		t.Errorf("an even handicap roll: got %v, want 2s, as without it", got)
	}
	// Half way to the worst roll costs 10 levels: a tenth of the stretch.
	want := time.Duration(float64(2*time.Second) * math.Pow(10, 0.1))
	if got := took(0.25, 0.75); (got - want).Abs() > time.Millisecond {
		t.Errorf("a bad handicap roll: got %v, want %v", got, want)
	}
}

func TestAPenaltyMakesABlowTakeLonger(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	awkward := *testSword
	awkward.Penalty = 10
	// Ten levels are a tenth of the stretch.
	want := time.Duration(float64(2*time.Second) * math.Pow(10, 0.1))
	if got := awkward.Begin(Act(ctx), fighter("a", 100, nil), "d", fixedRng(t)).Took; (got - want).Abs() > time.Millisecond {
		t.Errorf("a blow with a penalty of 10 takes %v, want %v", got, want)
	}
}

func TestResolveOutOfReachStrikesNoBlow(t *testing.T) {
	short := *testSword
	short.Outer = 1.5
	swing := func(distance float64) (AttackResult, *Object) {
		ctx := newTestContext(testConfig(), time.Unix(1000, 0))
		attacker := fighter("a", 100, map[string]float32{"sword": 20})
		defender := fighter("d", 100, map[string]float32{"parry": defended})
		defences := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}}}
		return short.Resolve(Act(ctx), attacker, defender, defences, paced(&short), distance, fixedRng(t, 0.5, 0.5, 0, 0)), defender
	}

	got, defender := swing(1.6)
	if !got.OutOfReach || got.Force != 0 {
		t.Errorf("from 1.6 m: %+v, want out of reach and no force", got)
	}
	if defender.Unsafe.Skills["parry"].LastUsedAt != 0 || defender.Unsafe.Health != 100 {
		t.Errorf("the defender parried or was hurt by a blow that was not struck")
	}
	if got, defender := swing(1.5); got.OutOfReach || defender.Unsafe.Skills["parry"].LastUsedAt == 0 {
		t.Errorf("from 1.5 m, at the end of its reach: %+v, want a blow that is parried", got)
	}

	// An attack that names no reach has the one in the combat rules.
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	plain := func(distance float64) bool {
		return testSword.Resolve(Act(ctx), fighter("a", 100, map[string]float32{"sword": 20}), fighter("d", 100, nil), Defences{}, paced(testSword), distance, fixedRng(t, 0.5, 0, 0)).OutOfReach
	}
	outer := DefaultCombatRules().Outer
	if plain(outer) || !plain(outer+0.1) {
		t.Errorf("an attack with no reach of its own did not reach exactly %v m", outer)
	}
}

func TestTheTimeOfABlowFollowsTheSpeedRoll(t *testing.T) {
	quick := &Attack{
		Speed:    map[string]bool{"speed": true},
		Handling: 10,
		Pace:     2,
	}
	took := func(level float32, yours, challenge float64) time.Duration {
		ctx := newTestContext(testConfig(), time.Unix(1000, 0))
		attacker := fighter("a", 100, map[string]float32{"speed": level})
		return quick.Begin(Act(ctx), attacker, "d", fixedRng(t, yours, challenge)).Took
	}

	if got := took(10, 0.5, 0.5); got != 2*time.Second {
		t.Errorf("even roll: got %v, want 2s", got)
	}
	// Each ten levels are worth the same share, with no top or bottom:
	// 26% at the built-in stretch of 100.
	share := math.Pow(10, 0.1)
	for level, want := range map[float32]float64{30: 2 / share / share, 20: 2 / share, 0: 2 * share, -10: 2 * share * share} {
		if got := took(level, 0.5, 0.5).Seconds(); !near(got, want) {
			t.Errorf("speed %v against handling 10: got %v s, want %v", level, got, want)
		}
	}
	// A server can make skill count for more, or not at all.
	stretched := func(stretch float64) time.Duration {
		config := testConfig()
		rules := DefaultCombatRules()
		rules.Stretch = stretch
		config.SetCombatRules(rules)
		ctx := newTestContext(config, time.Unix(1000, 0))
		return quick.Begin(Act(ctx), fighter("a", 100, map[string]float32{"speed": 20}), "d", fixedRng(t, 0.5, 0.5)).Took
	}
	if got := stretched(10).Seconds(); !near(got, 0.2) {
		t.Errorf("with a stretch of 10, ten levels better: got %v s, want 0.2", got)
	}
	if got := stretched(0); got != 2*time.Second {
		t.Errorf("with no stretch: got %v, want the pace of 2s", got)
	}
}

var testAllDefences = Defences{
	Parry: Defence{Skills: map[string]bool{"parry": true}},
	Dodge: Defence{Skills: map[string]bool{"dodge": true}},
	Block: Defence{Skills: map[string]bool{"block": true}},
}

func TestResolveEachPhaseWearsDownTheForce(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	defender := fighter("d", 100, map[string]float32{"parry": defended, "dodge": defended, "block": defended})

	// Force 50; parry, dodge and block take 2, 3 and 5, leaving 40 of 50.
	got := testSword.Resolve(Act(ctx), attacker, defender, testAllDefences, paced(testSword), 0, fixedRng(t, 0.5, 0.2, 0.3, 0.5, 0))

	if !near(got.Removed[ParryPhase], 2) || !near(got.Removed[DodgePhase], 3) || !near(got.Removed[BlockPhase], 5) {
		t.Errorf("got removed %v, want parry 2, dodge 3, block 5", got.Removed)
	}
	if got.StoppedBy != "" || !near(got.Damage["slashing"], 16) {
		t.Errorf("got stopped by %q, damage %v; want 16 (80%% of 20)", got.StoppedBy, got.Damage)
	}
}

func TestResolveStopsAtThePhaseThatLeavesNothing(t *testing.T) {
	now := time.Unix(1000, 0)
	ctx := newTestContext(testConfig(), now)
	attacker := fighter("a", 100, map[string]float32{"sword": 10})
	defender := fighter("d", 100, map[string]float32{"parry": defended, "dodge": defended, "block": defended})

	// Force 5; parry takes 3, dodge would take 4 but only 2 are left.
	// No number is provided for block: it must not roll.
	got := testSword.Resolve(Act(ctx), attacker, defender, testAllDefences, paced(testSword), 0, fixedRng(t, 0.5, 0.3, 0.4))

	if got.StoppedBy != DodgePhase {
		t.Fatalf("got stopped by %q, want dodge", got.StoppedBy)
	}
	if !near(got.Removed[ParryPhase], 3) || !near(got.Removed[DodgePhase], 2) {
		t.Errorf("got removed %v, want parry 3, dodge 2", got.Removed)
	}
	if _, rolled := got.Removed[BlockPhase]; rolled {
		t.Errorf("block took part after the attack was stopped: %v", got.Removed)
	}
	if used := defender.Unsafe.Skills["block"].LastUsedAt; used != 0 {
		t.Errorf("block skill was used at %v though the phase was never reached", used)
	}
	if used := defender.Unsafe.Skills["dodge"].LastUsedAt; used != Stamp(now).Uint64() {
		t.Errorf("dodge skill was not used")
	}
	if defender.Unsafe.Health != 100 {
		t.Errorf("got health %v, want 100", defender.Unsafe.Health)
	}
}

func TestResolveSkipsPhasesTheDefenderCannotUse(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 10})
	defender := fighter("d", 100, map[string]float32{"dodge": defended, "block": defended})
	defences := Defences{Dodge: testAllDefences.Dodge, Block: testAllDefences.Block}

	got := testSword.Resolve(Act(ctx), attacker, defender, defences, paced(testSword), 0, fixedRng(t, 0.9, 0.1, 0.2, 0))

	if _, rolled := got.Removed[ParryPhase]; rolled {
		t.Errorf("parried with nothing to parry with: %v", got.Removed)
	}
	if !near(got.Removed[DodgePhase], 1) || !near(got.Removed[BlockPhase], 2) {
		t.Errorf("got removed %v, want dodge 1, block 2", got.Removed)
	}
}

func TestResolveDefenceRollsBelowItsSkillLevel(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	defender := fighter("d", 100, map[string]float32{"dodge": 20})

	got := testSword.Resolve(Act(ctx), attacker, defender, testDodge, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0))

	if want := 0.5 * math.Pow(10, (20-DefaultCombatRules().DefencePenalty)/10.0); !near(got.Removed[DodgePhase], want) || got.StoppedBy != "" {
		t.Errorf("the same roll at the same level removed %v of %v; want %v, less than the attack", got.Removed[DodgePhase], got.Force, want)
	}
}

func TestResolveParryBonusRaisesTheParry(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	defender := fighter("d", 100, map[string]float32{"parry": defended, "dodge": defended})
	defences := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}, Bonus: -10}, Dodge: testDodge.Dodge}

	got := testSword.Resolve(Act(ctx), attacker, defender, defences, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.5, 0))

	if !near(got.Removed[ParryPhase], 0.5) || !near(got.Removed[DodgePhase], 5) {
		t.Errorf("got removed %v, want parry 0.5 (ten levels down) and dodge 5", got.Removed)
	}
}

var testDagger = &Attack{Skills: map[string]bool{"dagger": true}, Damage: map[string]float64{"piercing": 10}, Distance: 0.5}

func TestResolveIsWeakerAwayFromItsBestDistance(t *testing.T) {
	force := func(distance float64) float64 {
		ctx := newTestContext(testConfig(), time.Unix(1000, 0))
		attacker := fighter("a", 100, map[string]float32{"dagger": 20})
		return testDagger.Resolve(Act(ctx), attacker, fighter("d", 100, nil), Defences{}, paced(testDagger), distance, fixedRng(t, 0.5, 0.5, 0)).Force
	}

	if got := force(0.5); !near(got, 50) {
		t.Errorf("at the best distance: got force %v, want 50", got)
	}
	// Half a metre too far is the edge of its reach, and costs the edge
	// penalty of the combat rules.
	if got, want := force(1), 50/math.Pow(10, DefaultCombatRules().EdgePenalty/10); !near(got, want) {
		t.Errorf("at the edge of its reach: got force %v, want %v", got, want)
	}
	tooClose := force(0)
	if !(tooClose < 50 && tooClose > force(1)) {
		t.Errorf("half a metre too close gave force %v; want less than 50 but more than half a metre too far (%v)", tooClose, force(1))
	}
}

var testFootwork = map[string]bool{"footwork": true}

// approach is where two with footwork, each inside the other's reach as
// in a fight at arm's length, end up after one look at their movement.
func approach(t *testing.T, mine, theirs, distance float64, rolls ...float64) (float64, *Object, *Object) {
	t.Helper()
	f := face(t, distance)
	f.move(0, pressedWanting(mine), pressedWanting(theirs), rolls...)
	return f.distance(time.Minute), f.a, f.d
}

func TestApproachRollsNothingWhenBothHaveTheirDistance(t *testing.T) {
	got, attacker, defender := approach(t, 1.2, 1.2, 1.2)

	if got != 1.2 {
		t.Errorf("got distance %v, want 1.2", got)
	}
	if attacker.Unsafe.Skills["footwork"].LastUsedAt != 0 || defender.Unsafe.Skills["footwork"].LastUsedAt != 0 {
		t.Errorf("footwork was used though nobody wanted to move")
	}
}

func TestApproachUncontestedReachesWantedDistance(t *testing.T) {
	f := face(t, 3)
	f.move(0, wanting(0.5), Footing{})

	if got := f.distance(time.Minute); !near(got, 0.5) {
		t.Errorf("got distance %v, want 0.5", got)
	}
}

func TestApproachBetterRollMovesTheDistanceItsWay(t *testing.T) {
	// Rolls of 6 and 2 are a margin of a half, either way.
	// Closing goes at DefaultCombatRules().ClosingPace, backing off at full pace.
	if got, _, _ := approach(t, 0.5, 2.5, 1.5, 0.6, 0.2); !near(got, 1.5-0.5*DefaultCombatRules().ClosingPace) {
		t.Errorf("attacker rolled better: got distance %v, want %v (half way from 1.5 to 0.5, at the closing pace)", got, 1.5-0.5*DefaultCombatRules().ClosingPace)
	}
	if got, _, _ := approach(t, 0.5, 2.5, 1.5, 0.2, 0.6); !near(got, 2) {
		t.Errorf("defender rolled better: got distance %v, want 2 (half way from 1.5 to 2.5)", got)
	}
	if got, _, _ := approach(t, 0.5, 2.5, 1.5, 0.4, 0.4); !near(got, 1.5) {
		t.Errorf("even rolls: got distance %v, want 1.5", got)
	}
}

func TestApproachIsContestedWhenOnlyTheAttackerIsContent(t *testing.T) {
	got, attacker, _ := approach(t, 0.5, 2.5, 0.5, 0.2, 0.6)

	if !near(got, 1.5) {
		t.Errorf("got distance %v, want 1.5: the defender won and backs half way off", got)
	}
	if attacker.Unsafe.Skills["footwork"].LastUsedAt == 0 {
		t.Errorf("the attacker did not have to work to hold the distance")
	}
}

func TestResolveDefenceUsedAgainTooSoonIsWeaker(t *testing.T) {
	start := time.Unix(1000, 0)
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	defender := fighter("d", 100, map[string]float32{"parry": defended})
	parried := func(after time.Duration, recovery SkillDuration) float64 {
		ctx := newTestContext(testConfig(), start.Add(after))
		defences := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}, Recovery: recovery}}
		return testSword.Resolve(Act(ctx), attacker, defender, defences, paced(testSword), 0, fixedRng(t, 0.9, 0.5, 0, 0)).Removed[ParryPhase]
	}

	if got := parried(0, 2); !near(got, 5) {
		t.Errorf("first parry removed %v, want 5", got)
	}
	// Half the recovery time has passed: a quarter of the strength.
	if got := parried(time.Second, 2); !near(got, 1.25) {
		t.Errorf("parry after half its recovery removed %v, want 1.25", got)
	}
	if got := parried(2*time.Second, 0.5); !near(got, 5) {
		t.Errorf("a quick weapon's parry a second later removed %v, want 5", got)
	}
	if got := parried(2*time.Second, 0); !near(got, 5) {
		t.Errorf("parry without a recovery time removed %v, want 5", got)
	}
}

// The worst effort roll costs 15 levels, so one two thirds of the way down
// from even costs 10.
var testEffort = Requirement{Challenge: Challenge{Skills: map[string]bool{"stamina": true}}, Penalty: 15}

func TestALostEffortRollWeakensTheBlow(t *testing.T) {
	now := time.Unix(1000, 0)
	tiring := *testSword
	tiring.Effort = testEffort
	// The effort is rolled when the blow begins, and what it costs comes
	// off the attack when the blow lands.
	force := func(stamina, effort float64) (float64, *Object) {
		ctx := newTestContext(testConfig(), now)
		attacker := fighter("a", 100, map[string]float32{"sword": 20, "stamina": 0})
		began := begun(t, ctx, &tiring, attacker, stamina, effort)
		landed := newTestContext(testConfig(), now.Add(began.Took))
		return tiring.Resolve(Act(landed), attacker, fighter("d", 100, nil), Defences{}, began, 0, fixedRng(t, 0.5, 0, 0)).Force, attacker
	}

	// Stamina rolls a fifth of what the effort does: a quality of a
	// sixth, two thirds of the penalty, a tenth of the force.
	got, attacker := force(0.1, 0.5)
	if !near(got, 5) {
		t.Errorf("lost effort roll: got force %v, want 5", got)
	}
	// The blow is paid for when it begins, up to when it lands.
	if got, want := attacker.Unsafe.Skills["stamina"].LastUsedAt, Stamp(now.Add(2*time.Second)).Uint64(); got != want {
		t.Errorf("stamina is paid until %v, want until the blow lands at %v", got, want)
	}
	if got, _ := force(0.5, 0.1); !near(got, 50) {
		t.Errorf("won effort roll: got force %v, want 50, no more than without the roll", got)
	}
	if got, _ := force(0.5, 0.5); !near(got, 50) {
		t.Errorf("even effort roll: got force %v, want 50", got)
	}
	// However badly it is lost, it costs the 15 levels and no more.
	if got, _ := force(0, 0.5); !near(got, 50/math.Pow(10, 1.5)) {
		t.Errorf("worst effort roll: got force %v, want %v", got, 50/math.Pow(10, 1.5))
	}
}

// What the effort costs a blow is settled when it begins: getting tired
// or rested while it is on its way changes nothing, and landing it rolls
// no effort.
func TestTheEffortOfABlowIsWhatWasRolledWhenItBegan(t *testing.T) {
	now := time.Unix(1000, 0)
	tiring := *testSword
	tiring.Effort = testEffort
	for name, c := range map[string]struct {
		stamina       float64
		later         float32
		effort, force float64
	}{
		"begun rested, tired when it lands": {0.5, -100, 0, 50},
		"begun tired, rested when it lands": {0.1, 100, 10, 5},
	} {
		ctx := newTestContext(testConfig(), now)
		attacker := fighter("a", 100, map[string]float32{"sword": 20, "stamina": 0})
		began := begun(t, ctx, &tiring, attacker, c.stamina, 0.5)
		if !near(began.Effort, c.effort) {
			t.Errorf("%s: the blow began with an effort cost of %v, want %v", name, began.Effort, c.effort)
		}
		changed := Skill{Name: "stamina", Practical: c.later, Theoretical: c.later}
		attacker.Unsafe.Skills["stamina"] = changed
		// The rolls are the attack and the part: an effort roll would
		// take the attack's and change the force.
		landed := newTestContext(testConfig(), now.Add(began.Took))
		if got := tiring.Resolve(Act(landed), attacker, fighter("d", 100, nil), Defences{}, began, 0, fixedRng(t, 0.5, 0, 0)).Force; !near(got, c.force) {
			t.Errorf("%s: force %v, want %v", name, got, c.force)
		}
		if got := attacker.Unsafe.Skills["stamina"]; got != changed {
			t.Errorf("%s: landing the blow touched the attacker's stamina: %+v", name, got)
		}
	}
}

func TestResolveLostEffortRollWeakensTheDefence(t *testing.T) {
	parried := func(stamina, effort float64) float64 {
		ctx := newTestContext(testConfig(), time.Unix(1000, 0))
		attacker := fighter("a", 100, map[string]float32{"sword": 20})
		defender := fighter("d", 100, map[string]float32{"parry": defended, "stamina": 0})
		defences := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}}, Effort: testEffort}
		return testSword.Resolve(Act(ctx), attacker, defender, defences, paced(testSword), 0, fixedRng(t, stamina, effort, 0.9, 0.5, 0, 0)).Removed[ParryPhase]
	}

	if got := parried(0.1, 0.5); !near(got, 0.5) {
		t.Errorf("lost effort roll: parry removed %v, want 0.5 (a tenth of 5)", got)
	}
	if got := parried(0.5, 0.1); !near(got, 5) {
		t.Errorf("won effort roll: parry removed %v, want 5", got)
	}
}

func TestResolveDefendingAgainstOneBlowIsOneEffort(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("stamina", SkillConfig{Recharge: 600, Reuse: 0.5})
	ctx := newTestContext(config, time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	defender := fighter("d", 100, map[string]float32{"parry": defended, "dodge": defended, "stamina": 0})
	defences := Defences{
		Parry:  Defence{Skills: map[string]bool{"parry": true}},
		Dodge:  Defence{Skills: map[string]bool{"dodge": true}},
		Effort: testEffort,
	}

	// Stamina, effort, attack, parry, dodge. There is no second pair of
	// effort rolls for the dodge.
	got := testSword.Resolve(Act(ctx), attacker, defender, defences, paced(testSword), 0, fixedRng(t, 0.1, 0.5, 0.9, 0.5, 0.5, 0, 0))

	// The lost effort roll costs both defences 10 levels: each removes a
	// tenth of its 5.
	if !near(got.Removed[ParryPhase], 0.5) || !near(got.Removed[DodgePhase], 0.5) {
		t.Errorf("parry removed %v and dodge %v, want 0.5 each", got.Removed[ParryPhase], got.Removed[DodgePhase])
	}
	// Warding off is work once, for the 2 s the blow took.
	if base := defender.Unsafe.Skills["stamina"].LastBase; base != 0.25 {
		t.Errorf("stamina left at %v, want 0.25: the blow was not warded off once", base)
	}

	// A blow from out of reach is not defended against, and takes no
	// effort of the defender. The roll is the attacker's.
	far := *testSword
	far.Outer = 1
	rested := fighter("d", 100, map[string]float32{"parry": defended, "dodge": defended, "stamina": 0})
	far.Resolve(Act(ctx), attacker, rested, defences, paced(&far), 5, fixedRng(t, 0.5))
	if rested.Unsafe.Skills["stamina"].LastUsedAt != 0 {
		t.Errorf("a blow from out of reach used the defender's stamina")
	}
}

func TestHitPartFollowsHitWeight(t *testing.T) {
	body := BodyConfig{Parts: map[string]BodyPartConfig{
		"a":     {HitWeight: 1},
		"b":     {HitWeight: 3},
		"never": {},
	}}

	for roll, want := range map[float64]string{0: "a", 0.24: "a", 0.26: "b", 0.99: "b"} {
		if got := fighter("d", 100, nil).hitPart(body, nil, fixedRng(t, roll)); got != want {
			t.Errorf("roll %v landed on %q, want %q", roll, got, want)
		}
	}
	if got := fighter("d", 100, nil).hitPart(BodyConfig{Parts: map[string]BodyPartConfig{"never": {}}}, nil, fixedRng(t, 0.5)); got != "" {
		t.Errorf("a body with nothing to hit was hit on %q", got)
	}
}

// testBody has a sturdy root, a fragile vital head and an ordinary arm.
var testBody = BodyConfig{Parts: map[string]BodyPartConfig{
	"arm":   {Parent: "torso", HealthFraction: 0.2, HitWeight: 1},
	"head":  {Parent: "torso", HealthFraction: 0.1, HitWeight: 1, DamageMult: 2, Vital: true},
	"torso": {HealthFraction: 0.5, HitWeight: 2},
}}

// bodied returns a context that knows testBody and an unarmed, unskilled
// object with that body and 100 health. Slashing does not sever in it, so
// that tests of damage and passing out can land heavy blows.
func bodied(t *testing.T) (Context, *Object) {
	t.Helper()
	ctx, o := bodiedAs(t, testBody)
	ctx.ServerConfig().SetDamageType("slashing", DamageTypeConfig{})
	return ctx, o
}

func bodiedAs(t *testing.T, body BodyConfig) (Context, *Object) {
	t.Helper()
	config := testConfig()
	config.SetBodyConfig("test", body)
	o := fighter("d", 100, nil)
	o.Unsafe.BodyConfigID = "test"
	return newTestContext(config, time.Unix(1000, 0)), o
}

// strike lands a blow of 20 written damage on the part the roll picks:
// below 0.25 the arm, below 0.5 the head, otherwise the torso.
func strike(t *testing.T, ctx Context, defender *Object, part float64) AttackResult {
	t.Helper()
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	// Force 50, and an unskilled dodge takes nothing worth counting.
	return testSword.Resolve(Act(ctx), attacker, defender, Defences{}, paced(testSword), 0, fixedRng(t, 0.5, 0, part))
}

func TestResolveHurtsThePartAndTheBody(t *testing.T) {
	ctx, defender := bodied(t)

	got := strike(t, ctx, defender, 0.1)

	if got.Part != "arm" || !near(got.Damage["slashing"], 20) {
		t.Fatalf("got %v damage on %q, want 20 on the arm", got.Damage, got.Part)
	}
	if !near(float64(defender.Unsafe.Health), 80) {
		t.Errorf("got body health %v, want 80", defender.Unsafe.Health)
	}
	if left, full := defender.partHealth("arm", testBody.Parts["arm"]); !near(left, 0) || !near(full, 20) {
		t.Errorf("arm has %v of %v, want 0 of 20", left, full)
	}
	if len(defender.Unsafe.BodyParts) != 1 {
		t.Errorf("parts that were not hit got a record: %v", defender.Unsafe.BodyParts)
	}
	if defender.Unconscious(ctx) {
		t.Errorf("passed out from a disabled arm")
	}
}

func TestResolveDamageMultiplierOfThePart(t *testing.T) {
	ctx, defender := bodied(t)

	got := strike(t, ctx, defender, 0.3)

	// Doubled to 40, of which the head with 10 health can take 20.
	if got.Part != "head" || !near(got.Damage["slashing"], 20) {
		t.Errorf("got %v damage on %q, want 20 on the head", got.Damage, got.Part)
	}
}

func TestResolveBodyLosesNoMoreThanThePartCanTake(t *testing.T) {
	ctx, defender := bodied(t)

	strike(t, ctx, defender, 0.3)

	if !near(float64(defender.Unsafe.Health), 80) {
		t.Errorf("got body health %v, want 80: the head can go from 10 to -10", defender.Unsafe.Health)
	}
	if got := strike(t, ctx, defender, 0.3); len(got.Damage) != 0 || !near(float64(defender.Unsafe.Health), 80) {
		t.Errorf("a second blow to the ruined head did %v, body at %v; want nothing", got.Damage, defender.Unsafe.Health)
	}
}

func TestPartHealthStopsAtMinusItsFullHealth(t *testing.T) {
	ctx, defender := bodied(t)

	strike(t, ctx, defender, 0.3)

	// The head has 10 and took 40.
	if left, _ := defender.partHealth("head", testBody.Parts["head"]); !near(left, -10) {
		t.Errorf("head has %v, want -10", left)
	}
}

func TestUnconsciousWhenAVitalPartOrTheRootIsDisabled(t *testing.T) {
	ctx, defender := bodied(t)
	if defender.Unconscious(ctx) {
		t.Fatalf("unhurt and unconscious")
	}

	strike(t, ctx, defender, 0.3)
	if !defender.Unconscious(ctx) || defender.Dead() {
		t.Errorf("after a blow that disabled the head: unconscious %v, dead %v; want unconscious and alive", defender.Unconscious(ctx), defender.Dead())
	}

	ctx, defender = bodied(t)
	for range 3 {
		strike(t, ctx, defender, 0.9)
	}
	// The torso is not marked vital, but it is the root. It has 50 and took 60.
	if !defender.Unconscious(ctx) {
		t.Errorf("conscious with the root part disabled")
	}
}

func TestDeadIsNotUnconscious(t *testing.T) {
	ctx, defender := bodied(t)
	for range 5 {
		strike(t, ctx, defender, 0.9)
	}
	strike(t, ctx, defender, 0.1)

	if !defender.Dead() || defender.Unconscious(ctx) {
		t.Errorf("after 100 damage to the torso and 20 to the arm: dead %v, unconscious %v; want dead and not unconscious", defender.Dead(), defender.Unconscious(ctx))
	}
}

func TestResolveUnconsciousDefenderHasOnlyTheDodgeBonus(t *testing.T) {
	ctx, defender := bodied(t)
	defender.Unsafe.Skills = map[string]Skill{"parry": {Name: "parry", Practical: 30}, "dodge": {Name: "dodge", Practical: 30}}
	defences := Defences{
		Parry: Defence{Skills: map[string]bool{"parry": true}},
		Dodge: Defence{Skills: map[string]bool{"dodge": true}, Bonus: defended},
	}
	strike(t, ctx, defender, 0.3)
	// Being open costs a dodge that is made, and nobody makes one here.
	defender.open(Opened, math.MaxUint64)
	attacker := fighter("a", 100, map[string]float32{"sword": 20})

	got := testSword.Resolve(Act(ctx), attacker, defender, defences, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.9))

	if _, parried := got.Removed[ParryPhase]; parried {
		t.Errorf("parried while unconscious: %v", got.Removed)
	}
	if !near(got.Removed[DodgePhase], 5) {
		t.Errorf("dodge removed %v, want 5: the bonus alone, without the skill or the opening", got.Removed[DodgePhase])
	}
	if used := defender.Unsafe.Skills["dodge"].LastUsedAt; used != 0 {
		t.Errorf("dodge skill was used while unconscious")
	}
}

func TestResolveCannotHurtWhatHasNoBody(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	wall := fighter("wall", 100, nil)
	wall.Unsafe.BodyConfigID = ""

	got := testSword.Resolve(Act(ctx), attacker, wall, Defences{}, paced(testSword), 0, fixedRng(t, 0.5, 0))

	if got.Part != "" || len(got.Damage) != 0 || wall.Unsafe.Health != 100 {
		t.Errorf("got %v damage on %q, health %v; want none", got.Damage, got.Part, wall.Unsafe.Health)
	}
}

// severable is testBody with a hand on the arm. Hit rolls: below 0.2 the arm, 0.4 the hand, 0.6 the head,
// otherwise the torso.
var severable = BodyConfig{Parts: map[string]BodyPartConfig{
	"arm":   {Parent: "torso", HealthFraction: 0.2, HitWeight: 1},
	"hand":  {Parent: "arm", HealthFraction: 0.1, HitWeight: 1},
	"head":  {Parent: "torso", HealthFraction: 0.1, HitWeight: 1, Vital: true},
	"torso": {HealthFraction: 0.5, HitWeight: 2},
}}

// chop lands a blow of the given damage, of a type that severs at 0.5, on
// the part the roll picks. A body with a healing challenge needs the two
// numbers of its healing roll as well.
func chop(t *testing.T, ctx Context, defender *Object, damageType string, damage, part float64, healing ...float64) AttackResult {
	t.Helper()
	blade := &Attack{Skills: map[string]bool{"sword": true}, Damage: map[string]float64{damageType: damage}}
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	return blade.Resolve(Act(ctx), attacker, defender, Defences{}, paced(blade), 0, fixedRng(t, append([]float64{0.5, 0, part}, healing...)...))
}

func TestResolveSeversWhenOverkillExceedsThePartsHealth(t *testing.T) {
	ctx, defender := bodiedAs(t, severable)

	// The arm has 20. A blow of 59 is 39 over, which slashing halves to
	// 19.5: not enough.
	if got := chop(t, ctx, defender, "slashing", 59, 0.1); got.Severed {
		t.Fatalf("a blow of 59 cut off an unhurt arm with 20 health")
	}
	ctx, defender = bodiedAs(t, severable)
	got := chop(t, ctx, defender, "slashing", 61, 0.1)
	if got.Part != "arm" || !got.Severed {
		t.Fatalf("got part %q, severed %v; want the arm cut off by a blow of 61", got.Part, got.Severed)
	}
	if !near(float64(defender.Unsafe.Health), 60) {
		t.Errorf("got body health %v, want 60: the arm can take 40 and its loss costs nothing extra", defender.Unsafe.Health)
	}
	if defender.Dead() {
		t.Errorf("died of a lost arm")
	}
}

func TestResolveSeversADisabledPartMoreEasily(t *testing.T) {
	ctx, defender := bodiedAs(t, severable)
	chop(t, ctx, defender, "slashing", 20, 0.1)

	// All 41 is overkill now.
	if got := chop(t, ctx, defender, "slashing", 41, 0.1); !got.Severed {
		t.Errorf("a blow of 41 did not cut off a disabled arm with 20 health")
	}
}

func TestSeveringTakesWhatIsAttachedBelow(t *testing.T) {
	ctx, defender := bodiedAs(t, severable)
	chop(t, ctx, defender, "slashing", 61, 0.1)

	if !defender.severed(severable, "hand") || defender.severed(severable, "head") {
		t.Errorf("hand gone: %v, head gone: %v; want only the hand to go with the arm", defender.severed(severable, "hand"), defender.severed(severable, "head"))
	}
	if defender.Unsafe.BodyParts["hand"].Severed {
		t.Errorf("the hand was marked, though only the cut part should be")
	}
	// Head and torso are left, with weights 1 and 2.
	for roll, want := range map[float64]string{0: "head", 0.3: "head", 0.4: "torso", 0.99: "torso"} {
		if got := defender.hitPart(severable, nil, fixedRng(t, roll)); got != want {
			t.Errorf("roll %v landed on %q, want %q", roll, got, want)
		}
	}
}

func TestSeveringAVitalPartKills(t *testing.T) {
	ctx, defender := bodiedAs(t, severable)

	got := chop(t, ctx, defender, "slashing", 31, 0.5)

	if got.Part != "head" || !got.Severed || !defender.Dead() {
		t.Errorf("got part %q, severed %v, dead %v; want the head off and the body dead", got.Part, got.Severed, defender.Dead())
	}
}

func TestTheRootIsNeverSevered(t *testing.T) {
	ctx, defender := bodiedAs(t, severable)

	if got := chop(t, ctx, defender, "slashing", 1000, 0.9); got.Part != "torso" || got.Severed {
		t.Errorf("got part %q, severed %v; want the torso hit and still on", got.Part, got.Severed)
	}
}

func TestBluntDamageSeversLessReadily(t *testing.T) {
	ctx, defender := bodiedAs(t, severable)

	// The blow that cut the arm off with a blade: 41 over at 0.1 is 4.1.
	if got := chop(t, ctx, defender, "bludgeoning", 61, 0.1); got.Severed {
		t.Errorf("a club cut the arm off")
	}
}

// bleeder bleeds, and does not heal. Hit rolls: below 0.25 the arm, 0.5 the
// hand, otherwise the torso. A wound closes in 100 seconds.
func bleeder() BodyConfig {
	return BodyConfig{
		Parts: map[string]BodyPartConfig{
			"arm":   {Parent: "torso", HealthFraction: 0.2, HitWeight: 1, BleedMult: 1},
			"hand":  {Parent: "arm", HealthFraction: 0.1, HitWeight: 1, BleedMult: 2},
			"torso": {HealthFraction: 0.5, HitWeight: 2, BleedMult: 1},
		},
		BleedFactor:   0.01,
		LightBleed:    0.05,
		WoundDuration: 100,
	}
}

// healer is bleeder with a healing roll. An even roll heals 0.1 a second.
func healer() BodyConfig {
	body := bleeder()
	body.Healing = Challenge{Skills: map[string]bool{"healing": true}}
	body.HealTime = 1000
	return body
}

// later moves the clock of a test context to seconds after its start.
func later(ctx Context, seconds int64) {
	ctx.(*testContext).now = time.Unix(1000+seconds, 0)
}

func TestWoundDrainsLessAndLessUntilItCloses(t *testing.T) {
	ctx, defender := bodiedAs(t, bleeder())

	// Slashing bleeds at 1: 20 damage, times the factor of 0.01.
	if got := chop(t, ctx, defender, "slashing", 20, 0.9); !near(got.Bleeding, 0.2) {
		t.Fatalf("wound drains %v a second, want 0.2", got.Bleeding)
	}

	// A drain falling from 0.2 to nothing over 100 seconds takes 10 in all,
	// and three quarters of that in the first half.
	for _, step := range []struct {
		seconds int64
		want    float64
	}{{0, 80}, {50, 72.5}, {100, 70}, {500, 70}} {
		later(ctx, step.seconds)
		defender.SettleBody(ctx)
		if !near(float64(defender.Unsafe.Health), step.want) {
			t.Errorf("health after %v s is %v, want %v", step.seconds, defender.Unsafe.Health, step.want)
		}
	}
	if len(defender.Unsafe.Wounds) != 0 {
		t.Errorf("wound still open after it closed: %v", defender.Unsafe.Wounds)
	}
}

func TestSettlingInStepsOrAtOnceGivesTheSameHealth(t *testing.T) {
	ctx, stepped := bodiedAs(t, bleeder())
	chop(t, ctx, stepped, "slashing", 20, 0.9)
	chop(t, ctx, stepped, "slashing", 10, 0.3)
	_, once := bodiedAs(t, bleeder())
	chop(t, ctx, once, "slashing", 20, 0.9)
	chop(t, ctx, once, "slashing", 10, 0.3)

	for seconds := int64(1); seconds <= 70; seconds++ {
		later(ctx, seconds)
		stepped.SettleBody(ctx)
	}
	once.SettleBody(ctx)

	if math.Abs(float64(stepped.Unsafe.Health-once.Unsafe.Health)) > 1e-3 {
		t.Errorf("health %v settled every second, %v settled once", stepped.Unsafe.Health, once.Unsafe.Health)
	}
}

func TestSmallHitOpensNoWound(t *testing.T) {
	ctx, defender := bodiedAs(t, bleeder())

	// 4 damage would drain 0.04 a second, below the light rate of 0.05.
	if got := chop(t, ctx, defender, "slashing", 4, 0.9); got.Bleeding != 0 || len(defender.Unsafe.Wounds) != 0 {
		t.Errorf("a hit below the light rate opened a wound draining %v", got.Bleeding)
	}
	// The hand bleeds twice as fast.
	if got := chop(t, ctx, defender, "slashing", 4, 0.3); !near(got.Bleeding, 0.08) || defender.Unsafe.Wounds[0].Part != "hand" {
		t.Errorf("got a wound draining %v, want 0.08 on the hand: %v", got.Bleeding, defender.Unsafe.Wounds)
	}
}

func TestDamageTypeDecidesHowMuchAHitBleeds(t *testing.T) {
	ctx, defender := bodiedAs(t, bleeder())

	if got := chop(t, ctx, defender, "fire", 20, 0.9); got.Bleeding != 0 {
		t.Errorf("a burn opened a wound draining %v", got.Bleeding)
	}
	if got := chop(t, ctx, defender, "bludgeoning", 20, 0.9); !near(got.Bleeding, 0.1) {
		t.Errorf("a blunt blow of 20 drains %v, want 0.1", got.Bleeding)
	}
}

func TestBodyThatBledOutBetweenLooksIsDead(t *testing.T) {
	// Healing at 0.05 against a wound starting at 0.2: health falls for 75
	// seconds, by 5.625, and then climbs. Long after, the sums come out
	// well above zero, but only for a body that lived through the dip:
	// one that starts at 5.3 has 0.3 left when the wound has closed.
	for health, dies := range map[float32]bool{5.3: true, 6: false} {
		ctx, body := bodiedAs(t, healer())
		start := Stamp(ctx.Now()).Uint64()
		body.Unsafe.Health = health
		body.Unsafe.HealRate = 0.05
		body.Unsafe.SettledAt = start
		body.Unsafe.Wounds = []Wound{{Part: "torso", Rate: 0.2, OpenedAt: start, ClosesAt: start + uint64(100*time.Second)}}

		later(ctx, 1000)
		body.SettleBody(ctx)

		if body.Dead() != dies {
			t.Errorf("starting at %v health: dead %v, want %v", health, body.Dead(), dies)
		}
		if !dies && !near(float64(body.Unsafe.Health), 46) {
			t.Errorf("starting at 6 health: got %v, want 46", body.Unsafe.Health)
		}
	}
}

func TestHealingRollSetsHealingRateAndWoundTime(t *testing.T) {
	ctx, defender := bodiedAs(t, healer())

	// A healing roll of 0.75 against 0.25 is three quarters of the two:
	// one and a half times the even rate, and half the even wound time.
	chop(t, ctx, defender, "slashing", 20, 0.9, 0.75, 0.25)

	if !near(float64(defender.Unsafe.HealRate), 0.15) {
		t.Errorf("heals %v a second, want 0.15", defender.Unsafe.HealRate)
	}
	later(ctx, 50)
	defender.SettleBody(ctx)
	if len(defender.Unsafe.Wounds) != 0 {
		t.Errorf("wound still open after 50 s: %v", defender.Unsafe.Wounds)
	}
	// 80 after the blow, 5 bled, 7.5 healed.
	if math.Abs(float64(defender.Unsafe.Health)-82.5) > 1e-3 {
		t.Errorf("health after 50 s is %v, want 82.5", defender.Unsafe.Health)
	}
	// The torso is half the body, so it got half of what the body healed.
	if got := defender.Unsafe.BodyParts["torso"].Damage; math.Abs(float64(got)-16.25) > 1e-3 {
		t.Errorf("torso damage after 50 s is %v, want 16.25", got)
	}
}

func TestHealedBodyStoresNothing(t *testing.T) {
	ctx, defender := bodiedAs(t, healer())
	chop(t, ctx, defender, "slashing", 20, 0.9, 0.5, 0.5)

	later(ctx, 3600)
	defender.SettleBody(ctx)

	do := defender.Unsafe
	if do.Health != 100 || len(do.BodyParts) != 0 || len(do.Wounds) != 0 || do.HealRate != 0 || do.SettledAt != 0 {
		t.Errorf("healed body still stores health %v, parts %v, wounds %v, rate %v, settled %v",
			do.Health, do.BodyParts, do.Wounds, do.HealRate, do.SettledAt)
	}
}

func TestABlowFindsTheDefenderAsHealedAsTheyAreByThen(t *testing.T) {
	ctx, defender := bodiedAs(t, healer())
	chop(t, ctx, defender, "fire", 20, 0.9, 0.5, 0.5)

	// 80 left after the first blow, and 10 healed before the second.
	later(ctx, 100)
	chop(t, ctx, defender, "fire", 20, 0.9, 0.5, 0.5)

	if !near(float64(defender.Unsafe.Health), 70) {
		t.Errorf("health after the second blow is %v, want 70", defender.Unsafe.Health)
	}
}

func TestABodyWhoseRemainingPartsAreWholeStillHeals(t *testing.T) {
	ctx, defender := bodiedAs(t, healer())
	chop(t, ctx, defender, "slashing", 61, 0.1, 0.5, 0.5)

	// The first look comes when the wound has closed and no part is left
	// to heal, but the body has not got back what the arm cost it.
	later(ctx, 200)
	defender.SettleBody(ctx)
	if left := defender.Unsafe.Health; len(defender.Unsafe.Wounds) != 0 || left >= 100 {
		t.Fatalf("after 200 s: health %v and wounds %v, want less than 100 and none", left, defender.Unsafe.Wounds)
	}
	later(ctx, 3600)
	defender.SettleBody(ctx)

	if defender.Unsafe.Health != 100 {
		t.Errorf("health after an hour is %v, want 100", defender.Unsafe.Health)
	}
}

func TestBodyWithoutHealingRollDoesNotHeal(t *testing.T) {
	ctx, defender := bodiedAs(t, bleeder())
	chop(t, ctx, defender, "fire", 20, 0.9)

	later(ctx, 3600)
	defender.SettleBody(ctx)

	if defender.Unsafe.Health != 80 || !near(float64(defender.Unsafe.BodyParts["torso"].Damage), 20) {
		t.Errorf("got health %v and torso damage %v, want 80 and 20", defender.Unsafe.Health, defender.Unsafe.BodyParts["torso"].Damage)
	}
}

func TestSeveredPartBleedsFromTheStumpAndDoesNotHeal(t *testing.T) {
	ctx, defender := bodiedAs(t, healer())
	chop(t, ctx, defender, "slashing", 4, 0.3, 0.5, 0.5)

	got := chop(t, ctx, defender, "slashing", 61, 0.1, 0.5, 0.5)

	if !got.Severed || len(defender.Unsafe.Wounds) != 1 || defender.Unsafe.Wounds[0].Part != "torso" {
		t.Fatalf("severed %v, wounds %v; want the arm off and one wound, on the torso", got.Severed, defender.Unsafe.Wounds)
	}
	if !near(got.Bleeding, 0.61) {
		t.Errorf("stump drains %v, want 0.61", got.Bleeding)
	}

	later(ctx, 3600)
	defender.SettleBody(ctx)
	if arm := defender.Unsafe.BodyParts["arm"]; !arm.Severed || arm.Damage != 40 {
		t.Errorf("the lost arm is now %+v, want it severed with its 40 damage", arm)
	}
	if _, hurt := defender.Unsafe.BodyParts["hand"]; hurt {
		t.Errorf("the lost hand still has a record that heals")
	}
}

// clean lands a blow that keeps nine tenths of its force on the torso of a
// bleeder. The blade does 10 slashing and, when critical, up to 40 piercing
// more.
func clean(t *testing.T, criticalShare float64) (AttackResult, *Object) {
	t.Helper()
	ctx, defender := bodiedAs(t, bleeder())
	blade := &Attack{
		Skills:         map[string]bool{"sword": true},
		Damage:         map[string]float64{"slashing": 10},
		CriticalShare:  criticalShare,
		CriticalDamage: map[string]float64{"piercing": 40},
	}
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	// Force 50, of which the dodge bonus takes 5.
	dodge := Defences{Dodge: Defence{Bonus: defended}}
	return blade.Resolve(Act(ctx), attacker, defender, dodge, paced(blade), 0, fixedRng(t, 0.5, 0.5, 0.9)), defender
}

func TestCriticalHitAddsDamageBySeverity(t *testing.T) {
	got, defender := clean(t, 0.8)

	// 0.9 of the force is left, halfway from the mark of 0.8 to 1.
	if !near(got.Severity, 0.5) {
		t.Fatalf("severity %v, want 0.5", got.Severity)
	}
	if !near(got.Damage["slashing"], 9) || !near(got.Damage["piercing"], 20) {
		t.Errorf("got %v, want 9 slashing and half of the 40 critical piercing", got.Damage)
	}
	if !near(float64(defender.Unsafe.Health), 71) {
		t.Errorf("body health %v, want 71", defender.Unsafe.Health)
	}
}

func TestCriticalDamageBleedsLikeAnyDamage(t *testing.T) {
	got, _ := clean(t, 0.8)

	// 9 slashing bleeds at 1 and 20 piercing at 1.2, times the factor 0.01.
	if !near(got.Bleeding, 0.33) {
		t.Errorf("drains %v, want 0.33", got.Bleeding)
	}
}

func TestHitBelowTheCriticalShareIsOrdinary(t *testing.T) {
	for _, share := range []float64{0, 0.9, 0.95} {
		got, defender := clean(t, share)
		if got.Severity != 0 || len(got.Damage) != 1 || !near(float64(defender.Unsafe.Health), 91) {
			t.Errorf("critical share %v: severity %v, damage %v, health %v; want an ordinary hit of 9",
				share, got.Severity, got.Damage, defender.Unsafe.Health)
		}
	}
}

// armoured lands a sword blow of force 50 and 20 written slashing damage on
// the torso of a body wearing the given armour. use is the numbers of the
// wearer's use rolls, two per layer that has a use challenge.
func armoured(t *testing.T, blade *Attack, armour map[string][]Armour, use ...float64) (AttackResult, *Object) {
	t.Helper()
	ctx, defender := bodied(t)
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	rng := fixedRng(t, append([]float64{0.5, 0, 0.9}, use...)...)
	return blade.Resolve(Act(ctx), attacker, defender, Defences{Armour: armour}, paced(blade), 0, rng), defender
}

func plate(level float64) Armour {
	return Armour{Protection: map[string]float64{"slashing": level}}
}

func TestArmourTakesASetAmountOfForce(t *testing.T) {
	// Level 10 takes what a defence roll at level 10 takes on average: 5.
	got, defender := armoured(t, testSword, map[string][]Armour{"torso": {plate(10)}})

	if !near(got.Removed[ArmourPhase], 5) || !near(got.Damage["slashing"], 18) {
		t.Errorf("armour removed %v and %v landed, want 5 and 18", got.Removed[ArmourPhase], got.Damage)
	}
	if !near(float64(defender.Unsafe.Health), 82) {
		t.Errorf("body health %v, want 82", defender.Unsafe.Health)
	}
}

func TestArmourLayersAddUp(t *testing.T) {
	got, _ := armoured(t, testSword, map[string][]Armour{"torso": {plate(10), plate(10)}})

	if !near(got.Removed[ArmourPhase], 10) || !near(got.Damage["slashing"], 16) {
		t.Errorf("armour removed %v and %v landed, want 10 and 16", got.Removed[ArmourPhase], got.Damage)
	}
}

func TestArmourStopsAnAttack(t *testing.T) {
	got, defender := armoured(t, testSword, map[string][]Armour{"torso": {plate(30)}})

	if got.StoppedBy != ArmourPhase || got.Part != "torso" || len(got.Damage) != 0 || defender.Unsafe.Health != 100 {
		t.Errorf("stopped by %q on %q, damage %v, health %v; want stopped by the armour on the torso, unhurt",
			got.StoppedBy, got.Part, got.Damage, defender.Unsafe.Health)
	}
	if !near(got.Removed[ArmourPhase], 50) {
		t.Errorf("armour removed %v, want all 50", got.Removed[ArmourPhase])
	}
}

func TestArmourProtectsOnlyThePartItCoversAndTheTypesItNames(t *testing.T) {
	elsewhere, _ := armoured(t, testSword, map[string][]Armour{"arm": {plate(30)}})
	if _, found := elsewhere.Removed[ArmourPhase]; found || !near(elsewhere.Damage["slashing"], 20) {
		t.Errorf("armour on the arm changed a blow to the torso: %+v", elsewhere)
	}

	padding := Armour{Protection: map[string]float64{"bludgeoning": 30}}
	other, _ := armoured(t, testSword, map[string][]Armour{"torso": {padding}})
	if other.Removed[ArmourPhase] != 0 || !near(other.Damage["slashing"], 20) {
		t.Errorf("armour against blunt blows changed a slash: %+v", other)
	}
}

func TestArmourWornBadlyProtectsLess(t *testing.T) {
	awkward := plate(10)
	awkward.Use = Requirement{Challenge: Challenge{Skills: map[string]bool{"armour": true}}, Penalty: 10}
	worn := map[string][]Armour{"torso": {awkward}}

	// An even use roll or better protects in full. A roll of 0.25 against
	// 0.75 is halfway down to hopeless and loses half the penalty: level 5.
	for _, use := range []struct{ mine, theirs, want float64 }{
		{0.75, 0.25, 5},
		{0.5, 0.5, 5},
		{0.25, 0.75, math.Pow(10, 0.5) / 2},
	} {
		got, _ := armoured(t, testSword, worn, use.mine, use.theirs)
		if !near(got.Removed[ArmourPhase], use.want) {
			t.Errorf("use roll %v against %v: armour removed %v, want %v", use.mine, use.theirs, got.Removed[ArmourPhase], use.want)
		}
	}
}

func TestUnconsciousWearerGetsTheWholeUsePenalty(t *testing.T) {
	awkward := plate(10)
	awkward.Use = Requirement{Challenge: Challenge{Skills: map[string]bool{"armour": true}}, Penalty: 10}
	ctx, defender := bodied(t)
	strike(t, ctx, defender, 0.3)
	attacker := fighter("a", 100, map[string]float32{"sword": 20})

	got := testSword.Resolve(Act(ctx), attacker, defender, Defences{Armour: map[string][]Armour{"torso": {awkward}}}, paced(testSword), 0, fixedRng(t, 0.5, 0, 0.9))

	// Level 0 takes half a point, and no use roll is made.
	if !near(got.Removed[ArmourPhase], 0.5) {
		t.Errorf("armour removed %v, want 0.5", got.Removed[ArmourPhase])
	}
}

func TestArmourWithoutAUseChallengeProtectsInFull(t *testing.T) {
	simple := plate(10)
	simple.Use.Penalty = 10

	got, _ := armoured(t, testSword, map[string][]Armour{"torso": {simple}})

	if !near(got.Removed[ArmourPhase], 5) {
		t.Errorf("armour removed %v, want 5: nothing is rolled, so the penalty costs nothing", got.Removed[ArmourPhase])
	}
}

func TestPenetrationLowersProtection(t *testing.T) {
	pick := &Attack{Skills: testSword.Skills, Damage: testSword.Damage, Penetration: map[string]float64{"slashing": 10}}

	got, _ := armoured(t, pick, map[string][]Armour{"torso": {plate(10)}})

	if !near(got.Removed[ArmourPhase], 0.5) {
		t.Errorf("armour removed %v, want 0.5: level 10 less 10 of penetration", got.Removed[ArmourPhase])
	}
}

func TestArmourTakesEachDamageTypeByItsOwnLevel(t *testing.T) {
	flaming := &Attack{Skills: testSword.Skills, Damage: map[string]float64{"slashing": 10, "fire": 10}}

	// Each type carries half the force, 25. The armour takes all of the
	// slashing and none of the fire.
	got, _ := armoured(t, flaming, map[string][]Armour{"torso": {plate(30)}})

	if got.StoppedBy != "" || !near(got.Damage["fire"], 10) || !near(got.Damage["slashing"], 0) {
		t.Errorf("stopped by %q, damage %v; want 10 fire and no slashing", got.StoppedBy, got.Damage)
	}
	if !near(got.Removed[ArmourPhase], 25) {
		t.Errorf("armour removed %v, want 25", got.Removed[ArmourPhase])
	}
}

func TestArmourMakesAHitLessCritical(t *testing.T) {
	keen := &Attack{Skills: testSword.Skills, Damage: testSword.Damage, CriticalShare: 0.8}

	bare, _ := armoured(t, keen, nil)
	covered, _ := armoured(t, keen, map[string][]Armour{"torso": {plate(10)}})

	if !near(bare.Severity, 1) || !near(covered.Severity, 0.5) {
		t.Errorf("severity %v bare and %v through armour, want 1 and 0.5", bare.Severity, covered.Severity)
	}
}

// item returns something that wears out, with the given condition left of 10.
func item(left float32) *Object {
	o := fighter("item", 10, nil)
	o.Unsafe.Health = left
	return o
}

// blocked lands a sword blow of force 50 and 20 written damage on a
// defender who blocks at level 10 with the given shield, rolling 0.5.
func blocked(t *testing.T, shield Gear, rolls ...float64) AttackResult {
	t.Helper()
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	defender := fighter("d", 100, map[string]float32{"block": defended})
	defences := Defences{Block: Defence{Skills: map[string]bool{"block": true}, Gear: shield}}
	return testSword.Resolve(Act(ctx), attacker, defender, defences, paced(testSword), 0, fixedRng(t, rolls...))
}

func TestBlockWearsTheShieldByWhatItStopped(t *testing.T) {
	shield := item(10)

	// Attack, dodge, block, where the shield is hit, where the body is hit.
	got := blocked(t, Gear{Item: shield}, 0.5, 0, 0.5, 0, 0)

	// The block took 5 of 50, a tenth of the 20 written damage.
	if !near(got.Removed[BlockPhase], 5) || !near(float64(shield.Unsafe.Health), 8) {
		t.Errorf("block removed %v and the shield has %v left, want 5 and 8", got.Removed[BlockPhase], shield.Unsafe.Health)
	}
}

func TestWornShieldBlocksWorse(t *testing.T) {
	got := blocked(t, Gear{Item: item(5), ConditionPenalty: 10}, 0.5, 0, 0.5, 0, 0)

	// Half the condition gone is half the penalty: level 5.
	if want := math.Pow(10, 0.5) / 2; !near(got.Removed[BlockPhase], want) {
		t.Errorf("block removed %v, want %v", got.Removed[BlockPhase], want)
	}
}

func TestBrokenShieldCannotBlock(t *testing.T) {
	got := blocked(t, Gear{Item: item(0)}, 0.5, 0, 0)

	if _, found := got.Removed[BlockPhase]; found {
		t.Errorf("blocked with a broken shield: %v", got.Removed)
	}
}

func TestParryCostsTheWeaponNothing(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	defender := fighter("d", 100, map[string]float32{"parry": defended})
	blade := item(10)
	defences := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}, Gear: Gear{Item: blade}}}

	got := testSword.Resolve(Act(ctx), attacker, defender, defences, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0, 0))

	if !near(got.Removed[ParryPhase], 5) || blade.Unsafe.Health != 10 {
		t.Errorf("parry removed %v and the blade has %v left, want 5 and 10", got.Removed[ParryPhase], blade.Unsafe.Health)
	}
}

// swung lands a blow of force 50 and 20 written damage with a weapon, on
// the torso of an unarmoured body.
func swung(t *testing.T, change func(*Attack), rolls ...float64) AttackResult {
	t.Helper()
	blade := &Attack{Skills: testSword.Skills, Damage: testSword.Damage}
	change(blade)
	ctx, defender := bodied(t)
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	return blade.Resolve(Act(ctx), attacker, defender, Defences{}, paced(blade), 0, fixedRng(t, rolls...))
}

func TestWeaponWearsByTheDamageItDeals(t *testing.T) {
	blade := item(10)

	// Attack, dodge, where the body is hit, where the weapon is hit.
	swung(t, func(a *Attack) { a.Weapon, a.WearFactor = Gear{Item: blade}, 0.25 }, 0.5, 0, 0.9, 0)

	if !near(float64(blade.Unsafe.Health), 5) {
		t.Errorf("the blade has %v left, want 5: a quarter of the 20 it dealt", blade.Unsafe.Health)
	}
}

func TestCleanBlowSparesTheWeapon(t *testing.T) {
	// The blow has a force of 50, and a quarter of the 20 dealt is 5.
	for _, wear := range []struct {
		name              string
		handling, sparing float64
		want              float64
	}{
		{"a blow at the mark spares nothing", 20, 0.8, 5},
		{"a blow below the mark wears no more than in full", 30, 0.8, 5},
		// Three times the mark is a quality of 0.75.
		{"a blow at three times the mark spares half of the 0.8", 10 * math.Log10(100.0/3), 0.8, 7},
		{"a weapon that cannot be spared wears in full", 0, 0, 5},
	} {
		blade := item(10)
		swung(t, func(a *Attack) {
			a.Weapon, a.WearFactor = Gear{Item: blade}, 0.25
			a.Handling, a.Sparing = wear.handling, wear.sparing
		}, 0.5, 0, 0.9, 0)

		if !near(float64(blade.Unsafe.Health), wear.want) {
			t.Errorf("%s: the blade has %v left, want %v", wear.name, blade.Unsafe.Health, wear.want)
		}
	}
}

func TestWeaponIsSparedByTheForceOfTheBlowNotWhatGetsThrough(t *testing.T) {
	blade := item(10)
	ctx, defender := bodied(t)
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	// The blow's force of 50 is three times the mark: half the sparing.
	swing := &Attack{
		Skills: testSword.Skills, Damage: testSword.Damage,
		Weapon: Gear{Item: blade}, WearFactor: 0.25, Sparing: 0.8, Handling: 10 * math.Log10(100.0/3),
	}
	// A dodge at level 12 takes some of the force away.
	defences := Defences{Dodge: Defence{Bonus: 15}}

	got := swing.Resolve(Act(ctx), attacker, defender, defences, paced(swing), 0, fixedRng(t, 0.5, 0.5, 0.9, 0))

	dealt := sum(got.Damage)
	if dealt >= 20 || dealt <= 0 {
		t.Fatalf("the blow dealt %v, want some of the 20 dodged", dealt)
	}
	if want := 10 - dealt*0.25*0.6; !near(float64(blade.Unsafe.Health), want) {
		t.Errorf("the blade has %v left, want %v", blade.Unsafe.Health, want)
	}
}

func TestWornWeaponAttacksWorse(t *testing.T) {
	got := swung(t, func(a *Attack) { a.Weapon = Gear{Item: item(5), ConditionPenalty: 10} }, 0.5, 0, 0.9)

	// Sword at 20 less half the penalty: level 15.
	if want := math.Pow(10, 1.5) / 2; !near(got.Force, want) {
		t.Errorf("force %v, want %v", got.Force, want)
	}
}

func TestArmourIsWornByWhatItStopsAndDoesNotDeflect(t *testing.T) {
	for _, use := range []struct {
		name  string
		rolls []float64
		want  float32
	}{
		// The armour stops 5 of 50, a tenth of the 20 written damage.
		{"an even use roll deflects nothing", []float64{0.5, 0.5, 0}, 8},
		{"a use roll of 0.75 deflects half of the 0.8", []float64{0.75, 0.25, 0}, 8.8},
		{"a hopeless use roll stops less, so there is less to wear", []float64{0, 0.5, 0}, 9.8},
	} {
		suit := plate(10)
		suit.Use = Requirement{Challenge: Challenge{Skills: map[string]bool{"armour": true}}, Penalty: 10}
		suit.Deflection = 0.8
		suit.Gear = Gear{Item: item(10)}

		armoured(t, testSword, map[string][]Armour{"torso": {suit}}, use.rolls...)

		if !near(float64(suit.Item.Unsafe.Health), float64(use.want)) {
			t.Errorf("%s: armour has %v left, want %v", use.name, suit.Item.Unsafe.Health, use.want)
		}
	}
}

func TestArmourWithoutAUseRequirementIsWornAsByAnEvenRoll(t *testing.T) {
	suit := plate(10)
	suit.Deflection = 0.8
	suit.Gear = Gear{Item: item(10)}

	armoured(t, testSword, map[string][]Armour{"torso": {suit}}, 0)

	// It stops 5 of 50, a tenth of the 20 written damage, and deflects
	// none of it: nobody is rolling to spare it.
	if got := suit.Item.Unsafe.Health; !near(float64(got), 8) {
		t.Errorf("armour has %v left, want 8", got)
	}
}

func TestWornArmourProtectsLessAndBrokenArmourNotAtAll(t *testing.T) {
	worn := plate(10)
	worn.Gear = Gear{Item: item(5), ConditionPenalty: 10}
	got, _ := armoured(t, testSword, map[string][]Armour{"torso": {worn}}, 0)
	if want := math.Pow(10, 0.5) / 2; !near(got.Removed[ArmourPhase], want) {
		t.Errorf("worn armour removed %v, want %v", got.Removed[ArmourPhase], want)
	}

	broken := plate(10)
	broken.Gear = Gear{Item: item(0)}
	got, _ = armoured(t, testSword, map[string][]Armour{"torso": {broken}}, 0)
	if _, found := got.Removed[ArmourPhase]; found || !near(got.Damage["slashing"], 20) {
		t.Errorf("broken armour is in the record as %v and %v landed, want no armour phase and 20", got.Removed, got.Damage)
	}
}

func TestCombatRulesCanBeSet(t *testing.T) {
	config := testConfig()
	if got := config.GetCombatRules(); got != DefaultCombatRules() {
		t.Fatalf("rules of a server that set none are %+v, want the defaults", got)
	}
	parried := func() float64 {
		ctx := newTestContext(config, time.Unix(1000, 0))
		attacker := fighter("a", 100, map[string]float32{"sword": 20})
		defender := fighter("d", 100, map[string]float32{"parry": 10})
		defences := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}}}
		return testSword.Resolve(Act(ctx), attacker, defender, defences, paced(testSword), 0, fixedRng(t, 0.9, 0.5, 0, 0)).Removed[ParryPhase]
	}
	// A parry at 10: the defaults take 3 levels off it.
	if got, want := parried(), 0.5*math.Pow(10, 0.7); !near(got, want) {
		t.Errorf("default rules: parry removed %v, want %v", got, want)
	}

	rules := DefaultCombatRules()
	rules.DefencePenalty = 0
	config.SetCombatRules(rules)
	if got := parried(); !near(got, 5) {
		t.Errorf("no defence penalty: parry removed %v, want 5", got)
	}

	// The rules are stored with the rest of the server's settings.
	data, err := config.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	loaded := NewServerConfig()
	if err := loaded.UnmarshalJSON(data); err != nil {
		t.Fatal(err)
	}
	if got := loaded.GetCombatRules(); got != rules {
		t.Errorf("loaded rules are %+v, want %+v", got, rules)
	}

	// A server that stored one number keeps the defaults for the rest.
	partial := NewServerConfig()
	if err := partial.UnmarshalJSON([]byte(`{"CombatRules":{"DefencePenalty":4}}`)); err != nil {
		t.Fatal(err)
	}
	want := DefaultCombatRules()
	want.DefencePenalty = 4
	if got := partial.GetCombatRules(); got != want {
		t.Errorf("partly stored rules are %+v, want %+v", got, want)
	}
}

func TestDistancePenaltiesAndClosingPaceFollowTheRules(t *testing.T) {
	config := testConfig()
	config.SetCombatRules(CombatRules{EdgePenalty: 10, Outer: 0.5, Inner: 1, ClosingPace: 0.5, Step: 1.5})
	ctx := newTestContext(config, time.Unix(1000, 0))
	swing := *testSword
	swing.Distance = 1.2
	force := func(distance float64) float64 {
		attacker := fighter("a", 100, map[string]float32{"sword": 20})
		return swing.Resolve(Act(ctx), attacker, fighter("d", 100, nil), Defences{}, paced(&swing), distance, fixedRng(t, 0.5, 0, 0)).Force
	}
	// The sword is best at 1.2 m. Half a metre too far is the edge of its
	// reach and costs all 10 levels. Half a metre too close is half way
	// to its inner edge, and costs a quarter of them.
	if got := force(1.7); !near(got, 5) {
		t.Errorf("too far: force %v, want 5", got)
	}
	if got, want := force(0.7), 50/math.Pow(10, 0.25); !near(got, want) {
		t.Errorf("too close: force %v, want %v", got, want)
	}
	if got, want := force(1.45), 50/math.Pow(10, 0.25); !near(got, want) {
		t.Errorf("half way to the edge of its reach: force %v, want %v", got, want)
	}

	// An attack with a band of its own uses that. Inside its inner edge
	// it is weaker still, and is made all the same.
	swing.Inner, swing.Outer = 0.5, 1
	if got := force(0.7); !near(got, 5) {
		t.Errorf("at its own inner edge: force %v, want 5", got)
	}
	if got, want := force(1.7), 50/math.Pow(10, 0.25); !near(got, want) {
		t.Errorf("half way out its own reach: force %v, want %v", got, want)
	}
	if got, want := force(0.2), 50/math.Pow(10, 4); !near(got, want) {
		t.Errorf("twice as close as its inner edge: force %v, want %v", got, want)
	}

	// Rules with no bands turn the distance off for an attack that names
	// none, on either side.
	config.SetCombatRules(CombatRules{EdgePenalty: 10})
	swing.Inner, swing.Outer = 0, 0
	for _, distance := range []float64{0, 1.2, 50} {
		if got := force(distance); !near(got, 50) {
			t.Errorf("no bands, from %v m: force %v, want 50", distance, got)
		}
	}
	config.SetCombatRules(CombatRules{EdgePenalty: 10, Outer: 0.5, Inner: 1, ClosingPace: 0.5, Step: 1.5})

	// A won roll that would take a fighter half way closes a quarter.
	// That is for one inside the opponent's reach. One who is not goes
	// the whole half, when the opponent is inside theirs.
	for reach, want := range map[float64]float64{inReach: 1.25, 0: 1} {
		f := face(t, 1.5)
		f.config = config
		closing := pressedWanting(0.5)
		closing.Reach = reach
		f.move(0, closing, pressedWanting(2.5), 0.6, 0.2)
		if got := f.distance(time.Minute); !near(got, want) {
			t.Errorf("closing at half pace with a reach of %v in the way ended at %v, want %v", reach, got, want)
		}
	}
}

func TestApproachTakesEffort(t *testing.T) {
	// contest is a struggle from 1.5 m between one who wants 2.5 and
	// one who wants 0.5 and is pressed, both with no stamina to speak of.
	contest := func(mine, theirs Requirement, rolls ...float64) (float64, *facing) {
		f := face(t, 1.5)
		for _, o := range []*Object{f.a, f.d} {
			o.Unsafe.Skills["stamina"] = Skill{Name: "stamina"}
		}
		backing, closing := wanting(2.5), pressedWanting(0.5)
		backing.Effort, closing.Effort = mine, theirs
		f.move(0, backing, closing, rolls...)
		return f.distance(time.Minute), f
	}

	// Equal footwork rolls leave the distance where it is.
	if got, _ := contest(Requirement{}, Requirement{}, 0.5, 0.5); !near(got, 1.5) {
		t.Errorf("without effort: distance %v, want 1.5", got)
	}
	// The worst effort roll costs 15 levels of footwork, so the other wins
	// nearly outright and closes at the closing pace.
	got, f := contest(testEffort, Requirement{}, 0, 0.5, 0.5, 0.5)
	lead := (1 - math.Pow(10, -1.5)) / (1 + math.Pow(10, -1.5))
	if want := 1.5 - lead*DefaultCombatRules().ClosingPace; !near(got, want) {
		t.Errorf("worn out: distance %v, want %v", got, want)
	}
	if f.a.Unsafe.Skills["stamina"].LastUsedAt == 0 {
		t.Errorf("contesting the distance did not use stamina")
	}

	// The other tires in the same way: worn out, they lose the ground.
	if got, _ := contest(Requirement{}, testEffort, 0, 0.5, 0.5, 0.5); !near(got, 1.5+lead) {
		t.Errorf("worn out opponent: distance %v, want %v", got, 1.5+lead)
	}
	// Hurrying with nobody in the way is work too.
	f = face(t, 3)
	f.a.Unsafe.Skills["stamina"] = Skill{Name: "stamina"}
	f.move(0, Footing{Skills: testFootwork, Distance: 0.5, Effort: testEffort}, Footing{}, 0.5, 0.5)
	if f.a.Unsafe.Skills["stamina"].LastUsedAt == 0 {
		t.Errorf("hurrying up to a crate did not use stamina")
	}

	// Nobody tires when both already have the distance they want.
	f = face(t, 1.5)
	f.a.Unsafe.Skills["stamina"] = Skill{Name: "stamina"}
	same := Footing{Skills: testFootwork, Distance: 1.5, Effort: testEffort}
	f.move(0, same, same)
	if f.a.Unsafe.Skills["stamina"].LastUsedAt != 0 {
		t.Errorf("keeping a distance both want used stamina")
	}
}

func TestWeaponInTooFewHandsIsSlowerAndHarderToAim(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	swing := *testSword
	swing.Speed, swing.Handling = map[string]bool{"speed": true}, 10
	swing.Aim = Focus{Parts: map[string]bool{"head": true}, Strength: 5, Cost: 1, Challenge: Challenge{Skills: map[string]bool{"aim": true}}}
	attacker := func() *Object {
		return fighter("a", 100, map[string]float32{"sword": 20, "speed": 10, "aim": 15})
	}
	// Speed 10 against handling 10, and aim 15 against handling 10 plus
	// strength 5: equal rolls are even in both hands.
	if got := swing.Begin(Act(ctx), attacker(), "d", fixedRng(t, 0.5, 0.5)).Took; got != 2*time.Second {
		t.Errorf("in both hands the blow takes %v, want 2s", got)
	}
	even := swing.Resolve(Act(ctx), attacker(), headed("d", nil), Defences{}, paced(&swing), 0, fixedRng(t, 0.5, 0.5, 0.5, 0, 0, 0, 0, 0, 0, 0, 0, 0)).Force

	// Ten levels lost to the grip: a tenth of the stretch slower, and an aim
	// roll that costs more, on top of the ten the attack itself loses.
	swing.Penalty = 10
	if got, want := swing.Begin(Act(ctx), attacker(), "d", fixedRng(t, 0.5, 0.5)).Took, time.Duration(float64(2*time.Second)*math.Pow(10, 0.1)); (got - want).Abs() > time.Millisecond {
		t.Errorf("in one hand the blow takes %v, want %v", got, want)
	}
	clumsy := swing.Resolve(Act(ctx), attacker(), headed("d", nil), Defences{}, paced(&swing), 0, fixedRng(t, 0.5, 0.5, 0.5, 0, 0, 0, 0, 0, 0, 0, 0, 0)).Force
	if clumsy >= even/10 {
		t.Errorf("in one hand the aimed blow has force %v, want less than a tenth of %v: the aim costs more too", clumsy, even)
	}
}

func TestParriedBlowOpensTheAttackerAndTheirWeaponForAsLongAsItTook(t *testing.T) {
	now := time.Unix(1000, 0)
	ctx := newTestContext(testConfig(), now)
	skills := map[string]float32{"sword": 20, "parry": 20, "dodge": 20, "block": 20}
	parry := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}}}
	blade := func() Gear {
		return Gear{Item: &Object{Unsafe: &ObjectDO{ID: "blade", Health: 10, MaxHealth: 10}}}
	}
	swing := *testSword
	swing.Pace, swing.Weapon = 2, blade()
	opening := DefaultCombatRules().Opening

	// A parry that takes only part of the blow opens nothing.
	attacker := fighter("a", 100, skills)
	if r := swing.Resolve(Act(ctx), attacker, fighter("d", 100, skills), parry, paced(&swing), 0, fixedRng(t, 0.9, 0.1, 0.5, 0, 0, 0, 0, 0)); r.StoppedBy != "" {
		t.Fatalf("the weak parry stopped the blow")
	}
	if attacker.opening(ctx, Opened) != 0 || swing.Weapon.penalty(ctx, attacker) != 0 {
		t.Errorf("a blow that got through left its attacker open")
	}

	// One that stops it opens the attacker and the weapon, and nothing
	// else they hold, for as long as the blow took: 3 s here, which is
	// not the weapon's pace.
	took := 3 * time.Second
	r := swing.Resolve(Act(ctx), attacker, fighter("d", 100, skills), parry, Blow{Took: took}, 0, fixedRng(t, 0.1, 0.9))
	if r.StoppedBy != ParryPhase {
		t.Fatalf("stopped by %q, want the parry", r.StoppedBy)
	}
	other := blade()
	if got := swing.Weapon.penalty(ctx, attacker); got != opening {
		t.Errorf("rolls with the parried weapon lose %v levels, want %v", got, opening)
	}
	if got := other.penalty(ctx, attacker); got != 0 {
		t.Errorf("rolls with another item lose %v levels, want 0", got)
	}
	still := newTestContext(testConfig(), now.Add(took-time.Millisecond))
	if attacker.opening(still, Opened) == 0 || swing.Weapon.penalty(still, attacker) == 0 {
		t.Errorf("no longer open before the time of the blow is up")
	}
	due := newTestContext(testConfig(), now.Add(took))
	if attacker.opening(due, Opened) != 0 || swing.Weapon.penalty(due, attacker) != 0 {
		t.Errorf("still open when the time of the blow is up")
	}

	// The open fighter dodges worse by the opening, and parries with the
	// parried weapon worse by it. A dodge that stops a blow opens nobody.
	guard := Defences{Dodge: Defence{Skills: map[string]bool{"dodge": true}}}
	foe := fighter("d", 100, skills)
	fresh := testSword.Resolve(Act(ctx), foe, fighter("x", 100, skills), guard, paced(testSword), 0, fixedRng(t, 0.9, 0.5, 0, 0, 0)).Removed[DodgePhase]
	opened := testSword.Resolve(Act(ctx), foe, attacker, guard, paced(testSword), 0, fixedRng(t, 0.9, 0.5, 0, 0, 0)).Removed[DodgePhase]
	if want := fresh * math.Pow(10, -opening/10); !near(opened, want) {
		t.Errorf("the open fighter's dodge took %v, want %v", opened, want)
	}
	if foe.opening(ctx, Opened) != 0 {
		t.Errorf("a dodged blow left its attacker open")
	}
	withBlade := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}, Gear: swing.Weapon}}
	withOther := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}, Gear: other}}
	parried := func(who *Object, with Defences) float64 {
		return testSword.Resolve(Act(ctx), fighter("e", 100, skills), who, with, paced(testSword), 0, fixedRng(t, 0.9, 0.5, 0, 0, 0, 0)).Removed[ParryPhase]
	}
	steady := parried(fighter("y", 100, skills), withOther)
	if got, want := parried(fighter("y", 100, skills), withBlade), steady*math.Pow(10, -opening/10); !near(got, want) {
		t.Errorf("a parry with the parried weapon took %v, want %v", got, want)
	}
	if got := parried(attacker, withOther); !near(got, steady) {
		t.Errorf("the open fighter's parry with another item took %v, want %v as when not open", got, steady)
	}

	// A block that stops a blow opens nobody.
	blocked := fighter("b", 100, skills)
	shield := Defences{Block: Defence{Skills: map[string]bool{"block": true}}}
	if r := swing.Resolve(Act(ctx), blocked, fighter("d", 100, skills), shield, paced(&swing), 0, fixedRng(t, 0.1, 0, 0.9)); r.StoppedBy != BlockPhase {
		t.Fatalf("stopped by %q, want the block", r.StoppedBy)
	}
	if blocked.opening(ctx, Opened) != 0 {
		t.Errorf("a blocked blow left its attacker open")
	}

	// A shorter opening does not replace a longer one.
	attacker.open(Opened, Stamp(now.Add(time.Hour)).Uint64())
	attacker.open(Opened, Stamp(now.Add(time.Minute)).Uint64())
	if got := attacker.Unsafe.Effects[Opened].ExpiresAt; got != Stamp(now.Add(time.Hour)).Uint64() {
		t.Errorf("the opening ends at %v, want the later time kept", got)
	}
}

// The opening is in the fighter's guard: it lowers their dodge and the
// parry and block of the parried weapon for as long as the parried blow
// took, and never their own blows, whatever they begin meanwhile.
func TestTheOpeningLowersTheGuardAndNotTheFightersOwnBlows(t *testing.T) {
	now := time.Unix(1000, 0)
	config := testConfig()
	ctx := newTestContext(config, now)
	at := func(after time.Duration) Context { return newTestContext(config, now.Add(after)) }
	skills := map[string]float32{"sword": 20, "parry": 20, "dodge": 20, "block": 20}
	parry := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}}}
	item := func(id string) Gear {
		return Gear{Item: &Object{Unsafe: &ObjectDO{ID: id, Health: 10, MaxHealth: 10}}}
	}
	// parried has the attacker's blow with the attack, which took that
	// long, stopped by a parry now.
	parried := func(attacker *Object, with *Attack, took time.Duration) {
		t.Helper()
		if r := with.Resolve(Act(ctx), attacker, fighter("d", 100, skills), parry, Blow{Took: took}, 0, fixedRng(t, 0.1, 0.9)); r.StoppedBy != ParryPhase {
			t.Fatalf("stopped by %q, want the parry", r.StoppedBy)
		}
	}
	ends := func(o *Object) time.Duration {
		return Timestamp(o.Unsafe.Effects[Opened].ExpiresAt).Time().Sub(now)
	}
	force := func(ctx Context, who *Object, with *Attack, blow Blow) float64 {
		return with.Resolve(Act(ctx), who, fighter("d", 100, nil), Defences{}, blow, 0, fixedRng(t, 0.5, 0, 0, 0, 0, 0)).Force
	}
	fresh := *testSword
	fresh.Weapon = item("unparried")
	want := force(ctx, fighter("b", 100, skills), &fresh, paced(&fresh))

	// The next blow with the parried weapon, quicker or slower than the
	// parried one, leaves the opening as it was and is not lowered by it.
	for _, pace := range []SkillDuration{1, 5} {
		swing := *testSword
		swing.Weapon = item("blade")
		attacker := fighter("a", 100, skills)
		parried(attacker, &swing, 3*time.Second)
		swing.Pace = pace
		next := swing.Begin(Act(ctx), attacker, "d", fixedRng(t))
		if got := ends(attacker); got != 3*time.Second || ends(swing.Weapon.Item) != 3*time.Second {
			t.Errorf("after beginning a blow of %v the fighter is open for %v and the weapon for %v, want the 3 s of the parried blow", next.Took, got, ends(swing.Weapon.Item))
		}
		if got := force(at(next.Took), attacker, &swing, next); !near(got, want) {
			t.Errorf("a next blow of %v has force %v, want the %v of one by a fighter nobody parried", next.Took, got, want)
		}
	}
	// So is one that lands in the instant of the parry.
	swing := *testSword
	swing.Weapon = item("blade")
	attacker := fighter("a", 100, skills)
	parried(attacker, &swing, 3*time.Second)
	if attacker.opening(ctx, Opened) == 0 || swing.Weapon.penalty(ctx, attacker) == 0 {
		t.Fatalf("a parried fighter and weapon are not open")
	}
	if got := force(ctx, attacker, &swing, paced(&swing)); !near(got, want) {
		t.Errorf("a blow by an open fighter with the parried weapon has force %v, want %v", got, want)
	}

	// The parried weapon blocks worse until the time of the parried blow
	// is up, and as well as ever from then on.
	blocked := func(ctx Context, with Gear) float64 {
		shield := Defences{Block: Defence{Skills: map[string]bool{"block": true}, Gear: with}}
		return testSword.Resolve(Act(ctx), fighter("e", 100, skills), fighter("y", 100, skills), shield, paced(testSword), 0, fixedRng(t, 0.9, 0, 0.5, 0, 0, 0, 0)).Removed[BlockPhase]
	}
	steady := blocked(ctx, item("other"))
	opening := DefaultCombatRules().Opening
	if got, want := blocked(at(3*time.Second-time.Millisecond), swing.Weapon), steady*math.Pow(10, -opening/10); !near(got, want) {
		t.Errorf("a block with the parried weapon took %v, want %v", got, want)
	}
	if got := blocked(at(3*time.Second), swing.Weapon); !near(got, steady) {
		t.Errorf("a block with the parried weapon when the time is up took %v, want %v", got, steady)
	}

	// A punch after a parried sword changes nothing: the fist is not the
	// weapon that was knocked out of line.
	punch := *testSword
	punch.Pace = 1
	punch.Begin(Act(ctx), attacker, "d", fixedRng(t))
	if got := ends(attacker); got != 3*time.Second || ends(swing.Weapon.Item) != 3*time.Second {
		t.Errorf("after a punch the fighter is open for %v and the parried sword for %v, want 3 s for both", got, ends(swing.Weapon.Item))
	}

	// With two weapons parried, the fighter is open for the longer of the
	// two, and each weapon for its own time, also when both strike again.
	both := fighter("c", 100, skills)
	long, short := *testSword, *testSword
	long.Weapon, short.Weapon = item("sword"), item("dagger")
	parried(both, &long, 3*time.Second)
	parried(both, &short, time.Second)
	long.Begin(Act(ctx), both, "d", fixedRng(t))
	short.Begin(Act(ctx), both, "d", fixedRng(t))
	if got := ends(both); got != 3*time.Second || ends(long.Weapon.Item) != 3*time.Second || ends(short.Weapon.Item) != time.Second {
		t.Errorf("with a sword parried for 3 s and a dagger for 1 s the fighter is open for %v, the sword for %v and the dagger for %v", got, ends(long.Weapon.Item), ends(short.Weapon.Item))
	}
	if after := at(2 * time.Second); both.opening(after, Opened) == 0 || long.Weapon.penalty(after, both) == 0 || short.Weapon.penalty(after, both) != 0 {
		t.Errorf("2 s on, open: the fighter %v, the sword %v, the dagger %v; want the first two only", both.opening(after, Opened), long.Weapon.penalty(after, both), short.Weapon.penalty(after, both))
	}

	// A worn weapon still strikes worse, open or not.
	worn := *testSword
	worn.Weapon = Gear{Item: &Object{Unsafe: &ObjectDO{ID: "worn", Health: 5, MaxHealth: 10}}, ConditionPenalty: 6}
	if got, want := force(ctx, fighter("b", 100, skills), &worn, paced(&worn)), want*math.Pow(10, -0.3); !near(got, want) {
		t.Errorf("a blow with a weapon at half its condition has force %v, want %v: 3 levels less", got, want)
	}
}

// A corpse does not bleed and does not heal: the blow that kills opens
// no wound, and rolls nothing for one.
func TestTheBlowThatKillsOpensNoWound(t *testing.T) {
	ctx, defender := bodiedAs(t, healer())
	// No number is given for a healing roll.
	got := chop(t, ctx, defender, "slashing", 200, 0.9)
	if !defender.Dead() {
		t.Fatalf("a blow of 200 left a body of 100 alive")
	}
	if got.Bleeding != 0 || len(defender.Unsafe.Wounds) != 0 {
		t.Errorf("the blow that killed opened a wound draining %v: %v", got.Bleeding, defender.Unsafe.Wounds)
	}
}

// A defence made with a weapon is used with the weapon's recovery time:
// that is how much of the skill a hurried second parry finds, and how
// much it leaves.
func TestADefenceIsAUseWithTheRecoveryTimeOfItsWeapon(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("parry", SkillConfig{Reuse: 0.5})
	start := time.Unix(1000, 0)
	defender := fighter("d", 1000, map[string]float32{"parry": 10})
	guard := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}, Recovery: 2}}
	parry := func(after time.Duration) float32 {
		ctx := newTestContext(config, start.Add(after))
		testSword.Resolve(Act(ctx), fighter("a", 100, map[string]float32{"sword": 10}), defender, guard, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0, 0, 0, 0, 0, 0))
		return defender.Unsafe.Skills["parry"].LastBase
	}
	if got := parry(0); got != 0.5 {
		t.Fatalf("a first parry left %v of the skill, want 0.5", got)
	}
	// Half the recovery time later a quarter of the rest is back: 0.625,
	// and the parry leaves half of that.
	if got := parry(time.Second); !near(float64(got), 0.3125) {
		t.Errorf("a second parry after half the recovery time left %v, want 0.3125", got)
	}
}

func TestARecordForAPartTheBodyTypeLostIsForgotten(t *testing.T) {
	ctx, defender := bodiedAs(t, healer())
	chop(t, ctx, defender, "slashing", 20, 0.9, 0.5, 0.5)
	defender.Unsafe.BodyParts["tail"] = BodyPartState{Damage: 3}

	later(ctx, 3600)
	defender.SettleBody(ctx)

	if do := defender.Unsafe; len(do.BodyParts) != 0 || do.SettledAt != 0 {
		t.Errorf("a body healed but for a tail it does not have stores parts %v, settled %v", do.BodyParts, do.SettledAt)
	}
}
