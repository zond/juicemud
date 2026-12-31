package structs

import (
	"math"
	"testing"
	"time"
)

func TestSideIsHowFarRoundFromFrontABlowComes(t *testing.T) {
	at := func(turn float64) Point { return Point{X: 2}.turned(turn) }
	for name, c := range map[string]struct {
		front, from Point
		want        float64
	}{
		"from the one faced":                          {at(0), at(0), 0},
		"from further off the same way":               {Point{X: 1}, Point{X: 7}, 0},
		"from straight behind":                        {at(0), at(math.Pi), math.Pi},
		"from the left":                               {at(0), at(math.Pi / 2), math.Pi / 2},
		"from the right":                              {at(0), at(-math.Pi / 2), math.Pi / 2},
		"a little to the left":                        {at(1), at(1.3), 0.3},
		"a little to the right":                       {at(1), at(0.7), 0.3},
		"across the cut, anticlockwise":               {at(3), at(-3), 2*math.Pi - 6},
		"across the cut, clockwise":                   {at(-3), at(3), 2*math.Pi - 6},
		"behind one who faces down the cut":           {at(math.Pi), at(0), math.Pi},
		"nearly all the way round is nearly in front": {at(0.1), at(0.1 + 2*math.Pi - 0.2), 0.2},
		// With no way to tell there is no side: a bearing made up for
		// no way would put these a radian round.
		"at one who faces no way":            {Point{}, at(1), 0},
		"from where the fighter stands":      {at(1), Point{}, 0},
		"from there at one who faces no way": {Point{}, Point{}, 0},
	} {
		if got := Side(c.front, c.from); !near(got, c.want) {
			t.Errorf("%s: the side is %v, want %v", name, got, c.want)
		}
	}
}

// behindConfig is a test config with that behind penalty.
func behindConfig(penalty float64) *ServerConfig {
	config := testConfig()
	rules := DefaultCombatRules()
	rules.BehindPenalty = penalty
	config.SetCombatRules(rules)
	return config
}

// A blow from behind lowers parry, dodge and block alike, by the whole
// penalty, and one from the side by half of it.
func TestABlowFromBehindIsHarderToParryDodgeAndBlock(t *testing.T) {
	skills := map[string]float32{"sword": 20, "parry": 20, "dodge": 20, "block": 20}
	penalty := DefaultCombatRules().BehindPenalty
	if penalty <= 0 {
		t.Fatalf("the default behind penalty is %v, want one", penalty)
	}
	removed := func(config *ServerConfig, phase string, side float64) float64 {
		t.Helper()
		defences := Defences{Side: side}
		switch phase {
		case ParryPhase:
			defences.Parry = Defence{Skills: map[string]bool{"parry": true}}
		case DodgePhase:
			defences.Dodge = Defence{Skills: map[string]bool{"dodge": true}}
		case BlockPhase:
			defences.Block = Defence{Skills: map[string]bool{"block": true}}
		}
		ctx := newTestContext(config, time.Unix(1000, 0))
		// An unskilled dodge comes before the block and takes next to
		// nothing: the last numbers are for whichever rolls are left.
		rolls := []float64{0.9, 0.5, 0, 0, 0, 0}
		if phase == BlockPhase {
			rolls = []float64{0.9, 0, 0.5, 0, 0, 0}
		}
		r := testSword.Resolve(Act(ctx), fighter("a", 100, skills), fighter("d", 100, skills), defences, paced(testSword), 0, fixedRng(t, rolls...))
		if r.StoppedBy != "" || r.Removed[phase] <= 0 {
			t.Fatalf("%s: stopped by %q after taking %v, want part of the blow taken", phase, r.StoppedBy, r.Removed[phase])
		}
		return r.Removed[phase]
	}
	for _, phase := range []string{ParryPhase, DodgePhase, BlockPhase} {
		config := behindConfig(penalty)
		front := removed(config, phase, 0)
		if got, want := removed(config, phase, math.Pi), front*math.Pow(10, -penalty/10); !near(got, want) {
			t.Errorf("%s from behind took %v, want %v: %v levels less than the %v from in front", phase, got, want, penalty, front)
		}
		for _, side := range []float64{math.Pi / 2, -math.Pi / 2} {
			if got, want := removed(config, phase, side), front*math.Pow(10, -penalty/20); !near(got, want) {
				t.Errorf("%s from %v round took %v, want %v: half the penalty", phase, side, got, want)
			}
		}
		if got, want := removed(config, phase, math.Pi/3), front*math.Pow(10, -penalty/40); !near(got, want) {
			t.Errorf("%s from a sixth of a turn round took %v, want %v: a quarter of the penalty", phase, got, want)
		}
		// The side with twice the penalty is behind with the penalty.
		if got, want := removed(behindConfig(2*penalty), phase, math.Pi/2), removed(config, phase, math.Pi); !near(got, want) {
			t.Errorf("%s from the side at twice the penalty took %v, want %v as from behind", phase, got, want)
		}
		if got := removed(behindConfig(0), phase, math.Pi); got != front {
			t.Errorf("%s from behind with no penalty took %v, want %v as from in front", phase, got, front)
		}
	}
}

// One who is out does nothing a blow could get round: the bonus of their
// body is all they have, from anywhere.
func TestWhereABlowComesFromIsNothingToOneWhoIsOut(t *testing.T) {
	hit := func(side float64) AttackResult {
		ctx, defender := bodied(t)
		defender.Unsafe.Skills = map[string]Skill{"dodge": {Name: "dodge", Practical: 30}}
		strike(t, ctx, defender, 0.3)
		if !defender.Unconscious(ctx) {
			t.Fatalf("the defender is not out")
		}
		defences := Defences{Dodge: Defence{Skills: map[string]bool{"dodge": true}, Bonus: defended}, Side: side}
		return testSword.Resolve(Act(ctx), fighter("a", 100, map[string]float32{"sword": 20}), defender, defences, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.9))
	}
	front, behind := hit(0), hit(math.Pi)
	if !near(front.Removed[DodgePhase], 5) {
		t.Fatalf("the bonus took %v from in front, want 5", front.Removed[DodgePhase])
	}
	if behind.Removed[DodgePhase] != front.Removed[DodgePhase] || behind.Force != front.Force {
		t.Errorf("from behind one who is out: force %v with %v taken; from in front %v with %v; want the same", behind.Force, behind.Removed[DodgePhase], front.Force, front.Removed[DodgePhase])
	}
}

// What a defence from behind fails to take gets through to the body.
func TestABlowFromBehindLandsHarder(t *testing.T) {
	skills := map[string]float32{"sword": 20, "dodge": 20}
	left := func(side float64) float64 {
		ctx := newTestContext(testConfig(), time.Unix(1000, 0))
		defender := fighter("d", 100, skills)
		defences := Defences{Dodge: Defence{Skills: map[string]bool{"dodge": true}}, Side: side}
		testSword.Resolve(Act(ctx), fighter("a", 100, skills), defender, defences, paced(testSword), 0, fixedRng(t, 0.9, 0.5, 0, 0, 0))
		return float64(defender.Unsafe.Health)
	}
	if front, behind := left(0), left(math.Pi); behind >= front {
		t.Errorf("health left after a blow from behind %v, from in front %v; want less from behind", behind, front)
	}
}

// A body that does nothing to stop a blow is as hard to hit from
// anywhere: a dodge bonus with no skills to it is not lowered, though
// the defender is awake.
func TestWhereABlowComesFromIsNothingToABodyThatOnlyHasItsBonus(t *testing.T) {
	hit := func(dodge Defence, side float64) AttackResult {
		ctx := newTestContext(testConfig(), time.Unix(1000, 0))
		defender := fighter("d", 100, map[string]float32{"dodge": 20})
		return testSword.Resolve(Act(ctx), fighter("a", 100, map[string]float32{"sword": 20}), defender, Defences{Dodge: dodge, Side: side}, paced(testSword), 0, fixedRng(t, 0.9, 0.5, 0, 0, 0))
	}
	bare := Defence{Bonus: defended}
	front, behind := hit(bare, 0), hit(bare, math.Pi)
	if front.Removed[DodgePhase] <= 0 || front.StoppedBy != "" {
		t.Fatalf("the bonus took %v from in front and stopped the blow by %q, want part of it taken", front.Removed[DodgePhase], front.StoppedBy)
	}
	if behind.Removed[DodgePhase] != front.Removed[DodgePhase] || behind.Force != front.Force {
		t.Errorf("from behind a body with only its bonus: force %v with %v taken; from in front %v with %v; want the same", behind.Force, behind.Removed[DodgePhase], front.Force, front.Removed[DodgePhase])
	}
	skilled := Defence{Skills: map[string]bool{"dodge": true}}
	if front, behind := hit(skilled, 0), hit(skilled, math.Pi); behind.Removed[DodgePhase] >= front.Removed[DodgePhase] {
		t.Errorf("a dodge with a skill to it took %v from behind and %v from in front, want less from behind", behind.Removed[DodgePhase], front.Removed[DodgePhase])
	}
}

func TestGoingIsHowAFighterMovesNow(t *testing.T) {
	start := time.Unix(1000, 0)
	plane := Plane{
		"runs":   {Velocity: Point{3, -4}, Since: start, Until: start.Add(2 * time.Second)},
		"stands": {At: Point{1, 1}},
	}
	for name, c := range map[string]struct {
		id    string
		after time.Duration
		want  Point
	}{
		"as it begins":              {"runs", 0, Point{3, -4}},
		"on the way":                {"runs", time.Second, Point{3, -4}},
		"when the movement is over": {"runs", 2 * time.Second, Point{}},
		"long after":                {"runs", time.Minute, Point{}},
		"one who stands":            {"stands", time.Second, Point{}},
		"one who is not there":      {"nobody", time.Second, Point{}},
	} {
		if got := plane.Going(newTestContext(testConfig(), start.Add(c.after)), c.id); got != c.want {
			t.Errorf("%s: going %+v, want %+v", name, got, c.want)
		}
	}
}
