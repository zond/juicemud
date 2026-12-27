package structs

import (
	"math/rand/v2"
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

	got := arrow.Resolve(ctx, attacker, defender, defences, 0, fixedRng(t, 0.5, 0.5, 0.5, 0))

	if !near(got.Removed[ParryPhase], 0.5) || !near(got.Removed[DodgePhase], 5) {
		t.Errorf("got removed %v, want parry 0.5 (ten levels down) and dodge 5 (untouched)", got.Removed)
	}
}

func TestAttackIsWorseForEachMetreMoved(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	force := func(moved float64) float64 {
		shot := *testSword
		shot.MovePenalty, shot.Moved = 2, moved
		return shot.Resolve(ctx, fighter("a", 100, map[string]float32{"sword": 20}), fighter("d", 100, nil), Defences{}, 0, fixedRng(t, 0.5, 0, 0)).Force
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
	if got := plain.Resolve(ctx, fighter("a", 100, map[string]float32{"sword": 20}), fighter("d", 100, nil), Defences{}, 0, fixedRng(t, 0.5, 0, 0)).Force; !near(got, 50) {
		t.Errorf("an attack with no move penalty: force %v after moving, want 50", got)
	}
}

func TestSpeedIsRolledBetweenHalfAndFullPace(t *testing.T) {
	config := testConfig()
	ctx := newTestContext(config, time.Unix(1000, 0))

	// Without skills the roll counts as even: two thirds of the pace.
	config.SetSpeed(Speed{Pace: 6})
	if got := fighter("a", 100, nil).Speed(ctx, "d", Requirement{}, fixedRng(t)); !near(got, 4) {
		t.Errorf("speed with no skills is %v, want 4", got)
	}

	// A speed stored without a pace gets the built-in one.
	config.SetSpeed(Speed{})
	if got, want := fighter("a", 100, nil).Speed(ctx, "d", Requirement{}, fixedRng(t)), DefaultSpeed().Pace/1.5; !near(got, want) {
		t.Errorf("speed with no pace is %v, want %v", got, want)
	}

	// Hurrying is work: the worst effort roll takes 15 levels off.
	config.SetSpeed(Speed{Pace: 6})
	if got, want := fighter("a", 100, map[string]float32{"stamina": 0}).Speed(ctx, "d", testEffort, fixedRng(t, 0, 0.5)), 6/(2-Quality(-15)); !near(got, want) {
		t.Errorf("speed when worn out is %v, want %v", got, want)
	}

	config.SetSpeed(Speed{Challenge: Challenge{Skills: map[string]bool{"speed": true}, Level: 10}, Pace: 6})
	mean := func(level float32) float64 {
		rng, sum := rand.New(rand.NewPCG(1, 2)), 0.0
		for range 200 {
			got := fighter("a", 100, map[string]float32{"speed": level}).Speed(ctx, "d", Requirement{}, rng)
			if got < 3 || got > 6 {
				t.Fatalf("speed %v at level %v is outside 3 to 6", got, level)
			}
			sum += got
		}
		return sum / 200
	}
	if slow, quick := mean(0), mean(20); quick < slow+0.5 {
		t.Errorf("mean speed at level 20 is %v and at level 0 %v, want the first clearly higher", quick, slow)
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

func TestApproachGoesNoFurtherThanSpeedAllows(t *testing.T) {
	config := testConfig()
	config.SetSpeed(Speed{Pace: 6}) // 4 m/s on the even roll of no skills.
	ctx := newTestContext(config, time.Unix(1000, 0))
	walk := func(mine, theirs Footing, from float64, rolls ...float64) float64 {
		attacker := fighter("a", 100, map[string]float32{"footwork": 10})
		defender := fighter("d", 100, map[string]float32{"footwork": 10})
		return Approach(ctx, attacker, defender, mine, theirs, from, fixedRng(t, rolls...)).Distance
	}
	in := func(distance float64, d time.Duration) Footing {
		return Footing{Skills: testFootwork, Distance: distance, Time: d}
	}
	pressed := func(distance float64, d time.Duration) Footing {
		return Footing{Skills: testFootwork, Distance: distance, Time: d, Reach: inReach}
	}

	// With no time to move in, nobody moves, whoever wins.
	if got := walk(pressed(1, 0), pressed(30, 0), 20, 0.75, 0.25); got != 20 {
		t.Errorf("a won struggle with no time to move ended at %v, want 20", got)
	}
	if got := walk(in(1, 0), Footing{}, 20); got != 20 {
		t.Errorf("closing uncontested with no time to move ended at %v, want 20", got)
	}
	// Nobody in the way: two seconds at 4 m/s.
	if got := walk(in(1, 2*time.Second), Footing{}, 30); !near(got, 22) {
		t.Errorf("closing uncontested for 2 s ended at %v, want 22", got)
	}
	// With time enough the fighter stops where they want to be.
	if got := walk(in(1, time.Minute), Footing{}, 30); !near(got, 1) {
		t.Errorf("closing uncontested for a minute ended at %v, want 1", got)
	}
	// Backing away goes at the backing pace.
	if got, want := walk(in(30, 2*time.Second), Footing{}, 1), 1+8*DefaultCombatRules().BackingPace; !near(got, want) {
		t.Errorf("backing uncontested for 2 s ended at %v, want %v", got, want)
	}
	// A won struggle that would close half of 29 m closes what one second
	// allows.
	if got := walk(pressed(1, time.Second), pressed(30, time.Second), 30, 0.75, 0.25); !near(got, 26) {
		t.Errorf("a won struggle with 1 s to move ended at %v, want 26", got)
	}
	// The defender who wins is held to their own time.
	if got := walk(pressed(30, time.Second), pressed(1, time.Second), 30, 0.25, 0.75); !near(got, 26) {
		t.Errorf("a struggle won by the defender with 1 s to move ended at %v, want 26", got)
	}
}
