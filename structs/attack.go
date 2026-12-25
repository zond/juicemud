package structs

import (
	"math"
	"math/rand/v2"
	"time"
)

// Attack is one way of attacking.
type Attack struct {
	// Skills are rolled together for the force of the attack.
	Skills map[string]bool
	// Damage is the damage per damage type of a perfect, unopposed blow.
	// No hit does more, at any skill level.
	Damage map[string]float64
	// Speed is rolled after each attack to pick the time to the next one,
	// between MaxInterval (worst) and MinInterval (best).
	Speed       Challenge
	MinInterval SkillDuration
	MaxInterval SkillDuration
}

// Dodge is how a body avoids attacks.
type Dodge struct {
	// Skills are rolled together. If empty the body cannot dodge, and only
	// Bonus stands between it and the attack.
	Skills map[string]bool
	// Bonus is added to the level of the dodge roll, for size and shape.
	Bonus float64
}

// AttackResult is the record of one attack.
type AttackResult struct {
	// Force is the attack roll.
	Force float64
	// Dodged is how much of the force the dodge removed.
	Dodged float64
	// Stopped is true if nothing of the force was left.
	Stopped bool
	// Damage is what the defender took, per damage type.
	Damage map[string]float64
	// Next is the time until the attacker's next attack.
	Next time.Duration
}

// Quality squeezes a score in levels, as returned by Challenge.Check, into a
// number from 0 to 1. An even result gives 0.5 and ten levels better gives
// about 0.91. It is the winning side's share of the two rolls, so it needs no
// tuning constant.
func Quality(score float64) float64 {
	return 1 / (1 + math.Pow(10, -score/10))
}

// Interval rolls the attack's speed challenge and returns the time until the
// attacker's next attack. An attack without a speed challenge is not rolled
// and gets the middle of its range.
// Caller must hold write access to the attacker. rng must not be nil.
func (a *Attack) Interval(ctx Context, attacker *Object, targetID string, rng *rand.Rand) time.Duration {
	quality := 0.5
	if a.Speed.HasChallenge() {
		quality = Quality(a.Speed.Check(ctx, attacker, targetID, rng))
	}
	slowest, fastest := a.MaxInterval.Duration(), a.MinInterval.Duration()
	return slowest - time.Duration(quality*float64(slowest-fastest))
}

// Resolve works out one attack and applies its damage to the defender's
// health. It knows nothing about queues or clocks beyond ctx.Now(), so a
// server and a simulation can both call it.
// Caller must hold write access to both objects. rng must not be nil.
func (a *Attack) Resolve(ctx Context, attacker, defender *Object, dodge Dodge, rng *rand.Rand) AttackResult {
	attackLevel := attacker.EffectiveSkills(ctx, a.Skills)
	dodgeLevel := dodge.Bonus + defender.EffectiveSkills(ctx, dodge.Skills)

	result := AttackResult{
		Force: attacker.Roll(ctx, a.Skills, defender.Unsafe.ID, attackLevel, dodgeLevel, rng),
	}
	// Rolling through the defender applies learning and tiring even when it
	// has no dodge skills, which is harmless: there are no skills to change.
	result.Dodged = math.Min(result.Force,
		defender.Roll(ctx, dodge.Skills, attacker.Unsafe.ID, dodgeLevel, attackLevel, rng))

	if result.Dodged == result.Force {
		result.Stopped = true
	} else {
		share := (result.Force - result.Dodged) / result.Force
		result.Damage = make(map[string]float64, len(a.Damage))
		total := 0.0
		for damageType, amount := range a.Damage {
			result.Damage[damageType] = amount * share
			total += amount * share
		}
		defender.Unsafe.Health = float32(math.Max(0, float64(defender.Unsafe.Health)-total))
	}

	result.Next = a.Interval(ctx, attacker, defender.Unsafe.ID, rng)
	return result
}
