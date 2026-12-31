package structs

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

// number says a value is neither infinite nor no number at all.
func number(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// A blow is on its way to one who bleeds to death before it lands.
// Nobody has looked at the body since, so Resolve is the first to find
// it dead: it stops no more of the blow than one who is out.
func TestOneFoundDeadAsTheBlowLandsDoesNotDefend(t *testing.T) {
	ctx, defender := bodiedAs(t, bleeder())
	ctx.ServerConfig().SetDamageType("slashing", DamageTypeConfig{})
	start := Stamp(ctx.Now()).Uint64()
	for _, name := range []string{"parry", "dodge"} {
		defender.Unsafe.Skills[name] = Skill{Name: name, Practical: 20, Theoretical: 20}
	}
	defender.Unsafe.Health = 0.1
	defender.Unsafe.SettledAt = start
	defender.Unsafe.Wounds = []Wound{{Part: "torso", Rate: 0.2, OpenedAt: start, ClosesAt: start + uint64(100*time.Second)}}
	later(ctx, 10)
	if defender.Dead() {
		t.Fatalf("the defender is known to be dead before the blow lands")
	}

	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	defences := Defences{
		Parry: Defence{Skills: map[string]bool{"parry": true}},
		Dodge: Defence{Skills: map[string]bool{"dodge": true}},
	}
	// A weak blow against the best of parries and dodges: alive, the
	// defender would turn all of it aside.
	r := testSword.Resolve(Act(ctx), attacker, defender, defences, paced(testSword), 0, fixedRng(t, 0.1, 0.9, 0.9, 0.9, 0.9, 0.9))

	if !defender.Dead() {
		t.Fatalf("the defender has %v health after ten seconds of bleeding, want dead", defender.Unsafe.Health)
	}
	if r.StoppedBy != "" {
		t.Errorf("the dead stopped the blow by %q", r.StoppedBy)
	}
	if got := r.Removed[ParryPhase]; got != 0 {
		t.Errorf("the dead parried %v of the blow", got)
	}
	// An unskilled dodge at the defence penalty takes at most 10^-0.3.
	if got := r.Removed[DodgePhase]; got > 0.51 {
		t.Errorf("the dead dodged %v of the blow, want no more than a body with no skill", got)
	}
	if attacker.opening(ctx, Opened) != 0 {
		t.Errorf("the dead left the attacker open")
	}
}

// Ten to the power of a tenth of a level is beyond a float from about
// level 3080, and two such rolls against each other are no number. So
// is the highest roll from level 2990 over the lowest there is.
func TestNoLevelIsTooHighToRoll(t *testing.T) {
	force := func(level float32) (float64, float64) {
		ctx := newTestContext(testConfig(), time.Unix(1000, 0))
		defender := fighter("d", 100, nil)
		r := testSword.Resolve(Act(ctx), fighter("a", 100, map[string]float32{"sword": level}), defender, Defences{}, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.5))
		return r.Force, float64(defender.Unsafe.Health)
	}
	if got, _ := force(20); got != 50 {
		t.Errorf("a roll of a half at level 20 is %v, want 50", got)
	}
	top, _ := force(MaxLevel)
	if !number(top) || top <= 0 {
		t.Fatalf("the force at level %v is %v, want a number", MaxLevel, top)
	}
	if below, _ := force(MaxLevel - 10); !near(top/below, 10) {
		t.Errorf("the force at level %v is %v times that ten levels lower, want 10", MaxLevel, top/below)
	}
	for _, level := range []float32{3100, 1e6} {
		got, health := force(level)
		if got != top {
			t.Errorf("the force at level %v is %v, want %v as at level %v", level, got, top, MaxLevel)
		}
		if !number(health) || health >= 100 {
			t.Errorf("a blow at level %v left an unskilled defender at %v health, want it hurt", level, health)
		}

		ctx := newTestContext(testConfig(), time.Unix(1000, 0))
		challenge := Challenge{Skills: map[string]bool{"sword": true}, Level: level}
		if score := challenge.Check(ctx, fighter("a", 100, map[string]float32{"sword": level}), "d", fixedRng(t, 0.5, 0.5)); !near(score, 0) {
			t.Errorf("even rolls at level %v against a challenge of %v score %v, want 0", level, level, score)
		}

		f := face(t, 0)
		for _, o := range []*Object{f.a, f.d} {
			o.Unsafe.Skills["footwork"] = Skill{Name: "footwork", Practical: level, Theoretical: level}
		}
		f.plane["a"], f.plane["d"] = Place{At: Point{X: 5}}, Place{At: Point{X: 3.5}}
		f.move(0, pressedWanting(0.5), pressedWanting(2.5), 0.6, 0.2)
		finite(t, f.plane)
		if a := f.plane["a"].Velocity; a.X >= 0 {
			t.Errorf("footwork at level %v: the winner goes %v, want closing", level, a)
		}
	}
}

func TestTheHighestRollOverTheLowestIsANumber(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	challenge := Challenge{Skills: map[string]bool{"sword": true}, Level: -90}
	score := challenge.Check(ctx, fighter("a", 100, map[string]float32{"sword": 1e6}), "d", fixedRng(t, 0.999, 0))
	if !number(score) || score <= 0 {
		t.Errorf("the best roll there is against the worst scores %v, want a number above 0", score)
	}
}

func TestTheMainAttackOfOneWithALevelTooHighToRollIsStillTheHeavier(t *testing.T) {
	skills := map[string]bool{"sword": true}
	attacks := map[string]Attack{
		"a": {Skills: skills, Damage: map[string]float64{"slashing": 1}},
		"b": {Skills: skills, Damage: map[string]float64{"slashing": 20}},
		"c": {Skills: skills},
	}
	strong := fighter("a", 100, map[string]float32{"sword": 1e6})
	if got, found := strong.MainAttack(kitContext(), attacks); got != "b" || !found {
		t.Errorf("got %q, %v, want the heavier b", got, found)
	}
	if _, found := strong.MainAttack(kitContext(), map[string]Attack{"c": attacks["c"]}); !found {
		t.Errorf("an attack that does no damage is no main attack at this level, want it found as at any other")
	}
}

// The sums of a blow's force over several damage types can round to a
// hair more than all of it getting through. With a critical share of 1
// that was a hit infinitely critical, and damage that was no number.
func TestACriticalShareOfAllTheForceIsNeverReached(t *testing.T) {
	config := testConfig()
	for _, name := range []string{"slashing", "piercing", "fire"} {
		config.SetDamageType(name, DamageTypeConfig{})
	}
	keen := &Attack{
		Skills:         testSword.Skills,
		Damage:         map[string]float64{"slashing": 7, "piercing": 3.3, "fire": 0.1},
		CriticalShare:  1,
		CriticalDamage: map[string]float64{"slashing": 10},
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for i := range 2000 {
		ctx := newTestContext(config, time.Unix(int64(1000+10*i), 0))
		attacker := fighter("a", 100, map[string]float32{"sword": 80})
		defender := fighter("d", 1e6, map[string]float32{"dodge": -200})
		got := keen.Resolve(Act(ctx), attacker, defender, testDodge, Blow{Took: 2 * time.Second}, 0, rng)
		if got.Severity != 0 {
			t.Fatalf("blow %d was critical by %v with a critical share of 1", i, got.Severity)
		}
		if !number(float64(defender.Unsafe.Health)) {
			t.Fatalf("blow %d left the defender at %v health", i, defender.Unsafe.Health)
		}
	}
}

// One who swings short learns against their equal: one as good as they
// have learnt to be. What lowers or raises their own roll for the
// moment does not make that equal better or worse.
func TestABlowThatFallsShortTrainsTheSameWhateverChangesTheRoll(t *testing.T) {
	grown := func(change float64) float32 {
		config := testConfig()
		config.SetEffect("mood", EffectConfig{Skills: map[string]float64{"sword": change}})
		ctx := newTestContext(config, time.Unix(1000, 0))
		short := *testSword
		short.Outer = 1
		attacker := fighter("a", 100, map[string]float32{"sword": 10})
		attacker.Unsafe.Learning = true
		attacker.Unsafe.Effects = map[string]Effect{"mood": {ConfigID: "mood", Strength: 1}}
		short.Resolve(Act(ctx), attacker, fighter("d", 100, nil), Defences{}, Blow{Took: 2 * time.Second}, 5, fixedRng(t, 0.5))
		return attacker.Unsafe.Skills["sword"].Theoretical - 10
	}
	plain := grown(0)
	if plain <= 0 {
		t.Fatalf("a blow that fell short taught nothing")
	}
	for _, change := range []float64{20, -20} {
		if got := grown(change); got != plain {
			t.Errorf("a blow that fell short with the skill changed by %v taught %v, want the %v of a plain one", change, got, plain)
		}
	}
}

// One who has not swung for long has forgotten some of what they could
// do. Their equal has forgotten as much, once and not twice: a blow
// that falls short teaches them what one that reaches an equal does.
func TestABlowThatFallsShortAfterALongRestTrainsAsOneAtAnEqual(t *testing.T) {
	grown := func(distance float64) float32 {
		config := testConfig()
		config.SetSkillConfig("sword", SkillConfig{Forget: Duration(100 * 24 * time.Hour)})
		now := time.Unix(1e9, 0)
		ctx := newTestContext(config, now)
		short := *testSword
		short.Outer = 1
		attacker := fighter("a", 100, nil)
		attacker.Unsafe.Learning = true
		attacker.Unsafe.Skills["sword"] = Skill{Name: "sword", Practical: 20, Theoretical: 20, LastUsedAt: Stamp(now.Add(-100 * 24 * time.Hour)).Uint64()}
		forgot := attacker.EffectiveSkills(ctx, short.Skills)
		attacker.Unsafe.Skills["sword"] = Skill{Name: "sword", Practical: 20, Theoretical: 20, LastUsedAt: Stamp(now.Add(-100 * 24 * time.Hour)).Uint64()}
		defender := fighter("d", 1000, map[string]float32{"dodge": float32(forgot)})
		short.Resolve(Act(ctx), attacker, defender, testDodge, Blow{Took: 2 * time.Second}, distance, fixedRng(t, 0.5, 0.5, 0, 0, 0, 0, 0, 0))
		return attacker.Unsafe.Skills["sword"].Theoretical - 20
	}
	reached, short := grown(0), grown(5)
	if short <= 0 {
		t.Fatalf("a blow that fell short taught nothing")
	}
	if math.Abs(float64(short-reached)) > float64(reached)*1e-3 {
		t.Errorf("a blow that fell short after a long rest taught %v, want the %v of one that reached an equal", short, reached)
	}
}

// The same rounding must not make a hit more critical than wholly so.
func TestNoHitIsMoreThanWhollyCritical(t *testing.T) {
	config := testConfig()
	for _, name := range []string{"slashing", "piercing", "fire"} {
		config.SetDamageType(name, DamageTypeConfig{})
	}
	keen := &Attack{
		Skills:         testSword.Skills,
		Damage:         map[string]float64{"slashing": 7, "piercing": 3.3, "fire": 0.1},
		CriticalShare:  0.5,
		CriticalDamage: map[string]float64{"slashing": 10},
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for i := range 2000 {
		ctx := newTestContext(config, time.Unix(int64(1000+10*i), 0))
		defender := fighter("d", 1e6, map[string]float32{"dodge": -200})
		got := keen.Resolve(Act(ctx), fighter("a", 100, map[string]float32{"sword": 80}), defender, testDodge, Blow{Took: 2 * time.Second}, 0, rng)
		if got.Severity > 1 {
			t.Fatalf("blow %d was critical by %v, want at most 1", i, got.Severity)
		}
	}
}
