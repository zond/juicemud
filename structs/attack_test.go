package structs

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

// fixedSource makes a rand.Rand return chosen Float64 values, in order.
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

func fighter(id string, health float32, skills map[string]float32) *Object {
	o := &Object{Unsafe: &ObjectDO{ID: id, Health: health, MaxHealth: health, Skills: map[string]Skill{}}}
	for name, level := range skills {
		o.Unsafe.Skills[name] = Skill{Name: name, Practical: level, Theoretical: level}
	}
	return o
}

var (
	testSword = &Attack{
		Skills:      map[string]bool{"sword": true},
		Damage:      map[string]float64{"slashing": 20},
		MinInterval: 2,
		MaxInterval: 4,
	}
	testDodge = Dodge{Skills: map[string]bool{"dodge": true}}
)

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
	ctx := newTestContext(NewServerConfig(), now)
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	defender := fighter("d", 100, map[string]float32{"dodge": 10})

	// Level 20 rolls up to 100, level 10 up to 10: force 50, dodge 5.
	got := testSword.Resolve(ctx, attacker, defender, testDodge, fixedRng(t, 0.5, 0.5))

	if !near(got.Force, 50) || !near(got.Dodged, 5) || got.Stopped {
		t.Fatalf("got force %v, dodged %v, stopped %v; want 50, 5, false", got.Force, got.Dodged, got.Stopped)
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
	ctx := newTestContext(NewServerConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 10})
	defender := fighter("d", 100, map[string]float32{"dodge": 10})

	got := testSword.Resolve(ctx, attacker, defender, testDodge, fixedRng(t, 0.3, 0.6))

	if !got.Stopped || len(got.Damage) != 0 {
		t.Errorf("got stopped %v, damage %v; want stopped with no damage", got.Stopped, got.Damage)
	}
	if got.Dodged != got.Force {
		t.Errorf("dodge removed %v of a force of %v; it cannot remove more than there is", got.Dodged, got.Force)
	}
	if defender.Unsafe.Health != 100 {
		t.Errorf("got health %v, want 100", defender.Unsafe.Health)
	}
}

func TestResolveNeverExceedsWrittenDamage(t *testing.T) {
	ctx := newTestContext(NewServerConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 200})
	defender := fighter("d", 100, map[string]float32{"dodge": 0})

	got := testSword.Resolve(ctx, attacker, defender, testDodge, fixedRng(t, 0.999, 0))

	if got.Damage["slashing"] > 20 {
		t.Errorf("got damage %v, more than the written 20", got.Damage)
	}
	if !near(got.Damage["slashing"], 20) {
		t.Errorf("got damage %v, want nearly all of 20", got.Damage)
	}
}

func TestResolveSplitsMixedDamageEvenly(t *testing.T) {
	ctx := newTestContext(NewServerConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 10})
	defender := fighter("d", 100, map[string]float32{"dodge": 10})
	flaming := &Attack{
		Skills: map[string]bool{"sword": true},
		Damage: map[string]float64{"slashing": 10, "fire": 4},
	}

	got := flaming.Resolve(ctx, attacker, defender, testDodge, fixedRng(t, 0.8, 0.4))

	if !near(got.Damage["slashing"], 5) || !near(got.Damage["fire"], 2) {
		t.Errorf("got damage %v, want half of each type", got.Damage)
	}
	if !near(float64(defender.Unsafe.Health), 93) {
		t.Errorf("got health %v, want 93", defender.Unsafe.Health)
	}
}

func TestResolveHealthStopsAtZero(t *testing.T) {
	ctx := newTestContext(NewServerConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	defender := fighter("d", 5, map[string]float32{"dodge": 0})

	testSword.Resolve(ctx, attacker, defender, testDodge, fixedRng(t, 0.9, 0))

	if defender.Unsafe.Health != 0 {
		t.Errorf("got health %v, want 0", defender.Unsafe.Health)
	}
}

func TestResolveTargetThatCannotDodgeUsesBonusAlone(t *testing.T) {
	ctx := newTestContext(NewServerConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"sword": 10})
	crate := fighter("crate", 100, nil)

	// A bonus of 10 rolls up to 10, like a skill at level 10 would.
	got := testSword.Resolve(ctx, attacker, crate, Dodge{Bonus: 10}, fixedRng(t, 0.8, 0.2))

	if !near(got.Force, 8) || !near(got.Dodged, 2) {
		t.Errorf("got force %v, dodged %v; want 8, 2", got.Force, got.Dodged)
	}
	if len(crate.Unsafe.Skills) != 0 {
		t.Errorf("the crate got skills: %v", crate.Unsafe.Skills)
	}
}

func TestIntervalWithoutSpeedChallengeIsMidRange(t *testing.T) {
	ctx := newTestContext(NewServerConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, nil)

	if got := testSword.Interval(ctx, attacker, "d", fixedRng(t)); got != 3*time.Second {
		t.Errorf("got %v, want 3s", got)
	}
}

func TestIntervalFollowsSpeedRoll(t *testing.T) {
	quick := &Attack{
		Speed:       Challenge{Skills: map[string]bool{"speed": true}, Level: 10},
		MinInterval: 2,
		MaxInterval: 4,
	}
	interval := func(level float32, yours, challenge float64) time.Duration {
		ctx := newTestContext(NewServerConfig(), time.Unix(1000, 0))
		attacker := fighter("a", 100, map[string]float32{"speed": level})
		return quick.Interval(ctx, attacker, "d", fixedRng(t, yours, challenge))
	}

	if got := interval(10, 0.5, 0.5); got != 3*time.Second {
		t.Errorf("even roll: got %v, want 3s", got)
	}
	fast, slow := interval(30, 0.5, 0.5), interval(0, 0.5, 0.5)
	if !(fast < 3*time.Second && fast >= 2*time.Second) {
		t.Errorf("skilled: got %v, want between 2s and 3s", fast)
	}
	if !(slow > 3*time.Second && slow <= 4*time.Second) {
		t.Errorf("unskilled: got %v, want between 3s and 4s", slow)
	}
}
