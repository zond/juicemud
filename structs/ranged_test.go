package structs

import (
	"math"
	"testing"
	"time"
)

func TestAttackCanBeHarderToDefendAgainstInOnePhase(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	defender := fighter("d", 100, map[string]float32{"parry": defended, "dodge": defended})
	defences := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}}, Dodge: testDodge.Dodge}
	arrow := *testSword
	arrow.DefencePenalty = map[string]float64{ParryPhase: 10}

	got := arrow.Resolve(Act(ctx), attacker, defender, defences, paced(&arrow), 0, fixedRng(t, 0.5, 0.5, 0.5, 0))

	if !near(got.Removed[ParryPhase], 0.5) || !near(got.Removed[DodgePhase], 5) {
		t.Errorf("got removed %v, want parry 0.5 (ten levels down) and dodge 5 (untouched)", got.Removed)
	}
}

func TestAttackIsWorseForEachMetreMoved(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	force := func(moved float64) float64 {
		shot := *testSword
		shot.MovePenalty, shot.Moved = 2, moved
		return shot.Resolve(Act(ctx), fighter("a", 100, map[string]float32{"sword": 20}), fighter("d", 100, nil), Defences{}, paced(&shot), 0, fixedRng(t, 0.5, 0, 0)).Force
	}
	if got := force(0); !near(got, 50) {
		t.Errorf("standing still: force %v, want 50", got)
	}
	// Five metres at 2 levels a metre is ten levels, a tenth of the roll.
	if got := force(5); !near(got, 5) {
		t.Errorf("after moving 5 m: force %v, want 5", got)
	}
	plain := *testSword
	plain.Moved = 5
	if got := plain.Resolve(Act(ctx), fighter("a", 100, map[string]float32{"sword": 20}), fighter("d", 100, nil), Defences{}, paced(&plain), 0, fixedRng(t, 0.5, 0, 0)).Force; !near(got, 50) {
		t.Errorf("an attack with no move penalty: force %v after moving, want 50", got)
	}
}

func TestSpeedIsThePaceStretchedByTheRoll(t *testing.T) {
	config := testConfig()
	ctx := newTestContext(config, time.Unix(1000, 0))

	// Without skills the roll counts as even: the pace.
	config.SetSpeed(Speed{Pace: 4})
	if got := fighter("a", 100, nil).Speed(ctx, "d", Requirement{}, fixedRng(t)); !near(got, 4) {
		t.Errorf("speed with no skills is %v, want 4", got)
	}

	// A speed stored without a pace gets the built-in one.
	config.SetSpeed(Speed{})
	if got, want := fighter("a", 100, nil).Speed(ctx, "d", Requirement{}, fixedRng(t)), DefaultSpeed().Pace; !near(got, want) {
		t.Errorf("speed with no pace is %v, want %v", got, want)
	}

	// Hurrying is work: the worst effort roll takes 15 levels off.
	config.SetSpeed(Speed{Pace: 4})
	if got, want := fighter("a", 100, map[string]float32{"stamina": 0}).Speed(ctx, "d", testEffort, fixedRng(t, 0, 0.5)), 4*math.Pow(10, -0.15); !near(got, want) {
		t.Errorf("speed when worn out is %v, want %v", got, want)
	}

	config.SetSpeed(Speed{Challenge: Challenge{Skills: map[string]bool{"speed": true}, Level: 10}, Pace: 6})
	// Each ten levels are worth the same share more, with no top.
	share := math.Pow(10, 0.1)
	for level, want := range map[float32]float64{0: 6 / share, 10: 6, 20: 6 * share, 40: 6 * share * share * share} {
		if got := fighter("a", 100, map[string]float32{"speed": level}).Speed(ctx, "d", Requirement{}, fixedRng(t, 0.5, 0.5)); !near(got, want) {
			t.Errorf("speed at level %v is %v, want %v", level, got, want)
		}
	}
}

func TestSpeedIsStoredWithTheServerConfig(t *testing.T) {
	config := NewServerConfig()
	if got := config.GetSpeed(); got.Pace != DefaultSpeed().Pace || !got.Skills["running"] {
		t.Fatalf("speed of a server that set none is %+v, want the default", got)
	}
	config.SetSpeed(Speed{Challenge: Challenge{Skills: map[string]bool{"legs": true}, Level: 5}, Pace: 3})
	data, err := config.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	loaded := NewServerConfig()
	if err := loaded.UnmarshalJSON(data); err != nil {
		t.Fatal(err)
	}
	if got := loaded.GetSpeed(); got.Pace != 3 || got.Level != 5 || !got.Skills["legs"] || len(got.Skills) != 1 {
		t.Errorf("speed read back as %+v", got)
	}
}

func TestOneLookGoesNoFurtherThanSpeedAllows(t *testing.T) {
	step := DefaultCombatRules().Step.Duration().Seconds()
	// walk is where one look leaves the two if nobody looks again, at a
	// speed of 4 m/s that rolls nothing.
	walk := func(mine, theirs Footing, from float64, rolls ...float64) float64 {
		f := face(t, from)
		f.config.SetSpeed(Speed{Pace: 4})
		f.move(0, mine, theirs, rolls...)
		return f.distance(time.Minute)
	}
	// Nobody in the way: one step of time at 4 m/s.
	if got, want := walk(wanting(1), Footing{}, 30), 30-4*step; !near(got, want) {
		t.Errorf("closing uncontested ended at %v, want %v", got, want)
	}
	// Backing away goes at the backing pace.
	if got, want := walk(wanting(30), Footing{}, 1), 1+4*step*DefaultCombatRules().BackingPace; !near(got, want) {
		t.Errorf("backing uncontested ended at %v, want %v", got, want)
	}
	// A won struggle that would close 40% of 29 m, by one whose stride
	// is longer than that, closes what the step allows: the winner at
	// 4 m/s, less the third of it that the loser gives ground at after
	// losing by a half.
	gain := 4 - 4.0/3
	closer := pressedWanting(1)
	closer.Stride = 100
	if got, want := walk(closer, pressedWanting(30), 30, 0.75, 0.25), 30-gain*step; !near(got, want) {
		t.Errorf("a won struggle ended at %v, want %v", got, want)
	}
	// So does one that the other wins.
	if got, want := walk(pressedWanting(30), closer, 30, 0.25, 0.75), 30-gain*step; !near(got, want) {
		t.Errorf("a struggle won by the other ended at %v, want %v", got, want)
	}
}
