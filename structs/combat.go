package structs

import (
	"maps"
	"math"
	"math/rand/v2"
	"slices"
)

// bodyConfig returns the object's body type. ok is false for an object that
// cannot be hurt: one without a body type or without health to lose.
func (o *Object) bodyConfig(ctx Context) (cfg BodyConfig, ok bool) {
	if o.Unsafe.MaxHealth <= 0 {
		return BodyConfig{}, false
	}
	return ctx.ServerConfig().GetBodyConfig(o.Unsafe.BodyConfigID)
}

// partHealth returns what a part has left and what it has when unhurt.
func (o *Object) partHealth(partID string, part BodyPartConfig) (left, full float64) {
	full = part.HealthFraction * float64(o.Unsafe.MaxHealth)
	return full - float64(o.Unsafe.BodyParts[partID].Damage), full
}

// Dead reports whether the object had health and has lost all of it.
func (o *Object) Dead() bool {
	return o.Unsafe.MaxHealth > 0 && o.Unsafe.Health <= 0
}

// Unconscious reports whether the object is alive with a vital part, or its
// root part, disabled. It is read from health, so nothing has to be kept in
// step with it.
func (o *Object) Unconscious(ctx Context) bool {
	cfg, ok := o.bodyConfig(ctx)
	if !ok || o.Dead() {
		return false
	}
	for partID, part := range cfg.Parts {
		if !part.Vital && part.Parent != "" {
			continue
		}
		if left, _ := o.partHealth(partID, part); left <= 0 {
			return true
		}
	}
	return false
}

// hitPart picks the part a hit lands on, by hit weight. It returns "" if no
// part can be hit.
func (cfg BodyConfig) hitPart(rng *rand.Rand) string {
	total := 0.0
	for _, part := range cfg.Parts {
		total += part.HitWeight
	}
	// Sorted so the same random number always picks the same part: map
	// order is random.
	roll, last := rng.Float64()*total, ""
	for _, partID := range slices.Sorted(maps.Keys(cfg.Parts)) {
		weight := cfg.Parts[partID].HitWeight
		if weight <= 0 {
			continue
		}
		if last = partID; roll < weight {
			break
		}
		roll -= weight
	}
	return last
}

// takeHit applies one hit, with all its damage types together, to a part and
// to the body, and returns the damage done per type.
//
// The part can go below zero, down to minus its full health, so that a
// mangled part takes longer to heal than one that was only just disabled.
// The body loses no more than the part does: a blow that would kill does
// not kill by landing on a hand. What the part cannot take is lost.
func (o *Object) takeHit(partID string, part BodyPartConfig, damage map[string]float64) map[string]float64 {
	mult := part.DamageMult
	if mult == 0 {
		mult = 1
	}
	total := 0.0
	for _, amount := range damage {
		total += amount * mult
	}
	left, full := o.partHealth(partID, part)
	taken := math.Min(total, left+full)
	if taken <= 0 {
		return nil
	}

	done := make(map[string]float64, len(damage))
	for damageType, amount := range damage {
		done[damageType] = amount * mult * taken / total
	}
	o.Unsafe.Health = float32(math.Max(0, float64(o.Unsafe.Health)-taken))
	state := o.Unsafe.BodyParts[partID]
	state.Damage += float32(taken)
	if o.Unsafe.BodyParts == nil {
		o.Unsafe.BodyParts = map[string]BodyPartState{}
	}
	o.Unsafe.BodyParts[partID] = state
	return done
}
