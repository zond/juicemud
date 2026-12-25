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

// Defences are what a defender has against one attack.
type Defences struct {
	// Parry is the skills rolled to parry. Empty means nothing to parry with.
	Parry map[string]bool
	Dodge Dodge
	// Block is the skills rolled to block. Empty means nothing to block with.
	Block map[string]bool
}

// The phases that wear down an attack, in the order they are tried.
const (
	ParryPhase = "parry"
	DodgePhase = "dodge"
	BlockPhase = "block"
)

// AttackResult is the record of one attack.
type AttackResult struct {
	// Force is the attack roll.
	Force float64
	// Removed is how much of the force each phase took, by phase name. A
	// phase that was skipped or never reached has no entry.
	Removed map[string]float64
	// StoppedBy is the phase that left nothing of the force, or empty if the
	// attack got through.
	StoppedBy string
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
// health. The force of the attack is worn down by parry, dodge and block in
// turn, and what is left decides the share of the written damage that lands.
// It knows nothing about queues or clocks beyond ctx.Now(), so a server and
// a simulation can both call it.
// Caller must hold write access to both objects. rng must not be nil.
func (a *Attack) Resolve(ctx Context, attacker, defender *Object, defences Defences, rng *rand.Rand) AttackResult {
	type phase struct {
		name   string
		skills map[string]bool
		bonus  float64
	}
	var phases []phase
	if len(defences.Parry) > 0 {
		phases = append(phases, phase{name: ParryPhase, skills: defences.Parry})
	}
	// A body that cannot dodge still gets its bonus: a crate is small or large.
	phases = append(phases, phase{DodgePhase, defences.Dodge.Skills, defences.Dodge.Bonus})
	if len(defences.Block) > 0 {
		phases = append(phases, phase{name: BlockPhase, skills: defences.Block})
	}

	// EffectiveSkills applies forgetting each time it is called, so every
	// call must be followed by a Roll of the same skills, which resets the
	// clock. That is why later phases are levelled only when reached. The
	// first phase is always reached, and its level is what the attacker
	// learns against.
	attackLevel := attacker.EffectiveSkills(ctx, a.Skills)
	level := phases[0].bonus + defender.EffectiveSkills(ctx, phases[0].skills)
	result := AttackResult{
		Force:   attacker.Roll(ctx, a.Skills, defender.Unsafe.ID, attackLevel, level, rng),
		Removed: map[string]float64{},
	}

	left := result.Force
	for i, phase := range phases {
		if i > 0 {
			level = phase.bonus + defender.EffectiveSkills(ctx, phase.skills)
		}
		removed := math.Min(left, defender.Roll(ctx, phase.skills, attacker.Unsafe.ID, level, attackLevel, rng))
		result.Removed[phase.name] = removed
		left -= removed
		if left == 0 {
			result.StoppedBy = phase.name
			break
		}
	}

	if left > 0 {
		share := left / result.Force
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
