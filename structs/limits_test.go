package structs

import (
	"math"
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
