package structs

import (
	"iter"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"time"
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

// upward walks from a part to the root: the part, what it is attached
// to, and so on. A part the body type does not have is given too, and
// ends the walk. It is capped so a body type with a loop in it cannot
// hang the server.
func (cfg BodyConfig) upward(partID string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for range len(cfg.Parts) + 1 {
			part, found := cfg.Parts[partID]
			if partID == "" || !yield(partID) || !found {
				return
			}
			partID = part.Parent
		}
	}
}

// Under reports whether a part is the given part or attached below it.
func (cfg BodyConfig) Under(partID, topID string) bool {
	for id := range cfg.upward(partID) {
		if id == topID {
			return true
		}
	}
	return false
}

// severed reports whether a part is gone: cut off itself, or attached to
// something that was. Only the part that was cut carries a mark, so a part
// added to a body type later is gone too if it sits below a cut.
func (o *Object) severed(cfg BodyConfig, partID string) bool {
	for cutID, state := range o.Unsafe.BodyParts {
		if state.Severed && cfg.Under(partID, cutID) {
			return true
		}
	}
	return false
}

// Dead reports whether the object had health and has lost all of it.
func (o *Object) Dead() bool {
	return o.Unsafe.MaxHealth > 0 && o.Unsafe.Health <= 0
}

// Mobile reports whether the object can move under its own power: it
// has a body, is alive and awake, and has some of its speed left, see
// Object.Slowed.
// One that is not mobile stays where it is in a fight, see Plane.Move,
// and cannot leave it.
func (o *Object) Mobile(ctx Context) bool {
	return o.going(ctx) > 0
}

// going is the share of its speed the object can move with right now:
// what Object.Slowed leaves it, and none for one that is not Mobile.
func (o *Object) going(ctx Context) float64 {
	if _, ok := o.bodyConfig(ctx); !ok || o.Dead() || o.Unconscious(ctx) {
		return 0
	}
	left, _ := o.Slowed(ctx)
	return left
}

// stirs is when the first part of the body that is of no use now has
// some use again by healing, see SettleBody, and no time if none will:
// a body that cannot move, or has passed out, can do neither before.
// Whoever waits for it looks again then. It goes by the body as it was
// last settled, and is a little late rather than early, so that the
// body has healed that far when it is settled at that time.
func (o *Object) stirs(ctx Context) time.Time {
	cfg, ok := o.bodyConfig(ctx)
	if !ok || o.Dead() || o.Unsafe.HealRate <= 0 || o.Unsafe.SettledAt == 0 {
		return time.Time{}
	}
	first := math.Inf(1)
	for partID, state := range o.Unsafe.BodyParts {
		part, found := cfg.Parts[partID]
		if !found || state.Severed || part.HealthFraction <= 0 {
			continue
		}
		if left, full := o.partHealth(partID, part); left <= 0 {
			// Damage is stored in 32 bits, and settling rounds twice, by
			// up to half a step of it each time: healing of less than
			// that is lost, see healParts. Two steps past full is the
			// least that is sure to leave the part some use, and to be
			// stored at all: one who wakes at less would wake for ever.
			step := float64(math.Nextafter32(state.Damage, math.MaxFloat32)) - float64(state.Damage)
			first = min(first, (float64(state.Damage)-full+2*step)/(float64(o.Unsafe.HealRate)*part.HealthFraction))
		}
	}
	if math.IsInf(first, 1) {
		return time.Time{}
	}
	return Timestamp(o.Unsafe.SettledAt).Time().Add(time.Duration(first*float64(time.Second)) + time.Millisecond)
}

// bleedsOut is when the wounds of the body will have drained the last of
// its health, see SettleBody, and no time if they close first. Whoever
// waits for it looks again then. It goes by the body as it was last
// settled, and is a little late rather than early, so that a body
// settled at that time is found dead. It is never before now: a body
// that was last settled long ago may be dead already, and is then
// looked at at once.
func (o *Object) bleedsOut(ctx Context) time.Time {
	from := o.Unsafe.SettledAt
	if _, ok := o.bodyConfig(ctx); !ok || o.Dead() || from == 0 {
		return time.Time{}
	}
	closed := from
	for _, wound := range o.Unsafe.Wounds {
		closed = max(closed, wound.ClosesAt)
	}
	_, after, lived := o.ebb(from, closed)
	if lived {
		return time.Time{}
	}
	if at := Timestamp(from).Time().Add(after + time.Millisecond); at.After(ctx.Now()) {
		return at
	}
	return ctx.Now()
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
		if !cfg.vital(partID) {
			continue
		}
		if left, _ := o.partHealth(partID, part); left <= 0 {
			return true
		}
	}
	return false
}

// vital reports whether the body cannot do without the part. The root always
// is: everything else hangs on it.
func (cfg BodyConfig) vital(partID string) bool {
	part := cfg.Parts[partID]
	return part.Vital || part.Parent == ""
}

// hitPart picks the part a hit lands on, by hit weight, among the parts the
// body still has. shifts moves the weight of a part by a number of levels,
// up or down; ten levels is ten times. It returns "" if no part can be hit.
func (o *Object) hitPart(cfg BodyConfig, shifts map[string]float64, rng *rand.Rand) string {
	// Sorted so the same random number always picks the same part: map
	// order is random.
	var targets []string
	weights := map[string]float64{}
	total := 0.0
	for _, partID := range slices.Sorted(maps.Keys(cfg.Parts)) {
		if weight := cfg.Parts[partID].HitWeight * math.Pow(10, shifts[partID]/10); weight > 0 && !o.severed(cfg, partID) {
			targets = append(targets, partID)
			weights[partID] = weight
			total += weight
		}
	}
	roll, last := rng.Float64()*total, ""
	for _, partID := range targets {
		if last = partID; roll < weights[partID] {
			break
		}
		roll -= weights[partID]
	}
	return last
}

// takeHit applies one hit, with all its damage types together, to a part and
// to the body. It returns the damage done per type and whether the hit cut
// the part off.
//
// The part can go below zero, down to minus its full health, so that a
// mangled part takes longer to heal than one that was only just disabled.
// The body loses no more than the part does: a blow that would kill does
// not kill by landing on a hand. What the part cannot take does no damage
// and counts only towards cutting it off.
func (o *Object) takeHit(ctx Context, cfg BodyConfig, partID string, damage map[string]float64) (done map[string]float64, cut bool) {
	part := cfg.Parts[partID]
	mult := part.DamageMult
	if mult == 0 {
		mult = 1
	}
	// cutting is the damage weighted by how well each type severs.
	total, cutting := 0.0, 0.0
	for damageType, amount := range damage {
		total += amount * mult
		kind, _ := ctx.ServerConfig().GetDamageType(damageType)
		cutting += amount * mult * kind.SeverMult
	}
	if total <= 0 {
		return nil, false
	}
	left, full := o.partHealth(partID, part)
	state := o.Unsafe.BodyParts[partID]

	if taken := math.Min(total, left+full); taken > 0 {
		done = make(map[string]float64, len(damage))
		for damageType, amount := range damage {
			done[damageType] = amount * mult * taken / total
		}
		o.Unsafe.Health = float32(math.Max(0, float64(o.Unsafe.Health)-taken))
		state.Damage += float32(taken)
	}

	// The overkill is what went beyond the health the part had: all of the
	// hit if it was already disabled. Scaling it by cutting/total applies
	// the average sever multiplier of the hit.
	overkill := total - math.Max(0, left)
	if part.Parent != "" && overkill*cutting/total > full {
		state.Severed, cut = true, true
		if o.lost(cfg, partID) {
			o.Unsafe.Health = 0
		}
	}

	if o.Unsafe.BodyParts == nil {
		o.Unsafe.BodyParts = map[string]BodyPartState{}
	}
	o.Unsafe.BodyParts[partID] = state
	return done, cut
}

// lost reports whether cutting a part off takes a vital part with it: the
// part itself or anything attached below it.
func (o *Object) lost(cfg BodyConfig, cutID string) bool {
	for partID := range cfg.Parts {
		if cfg.vital(partID) && cfg.Under(partID, cutID) {
			return true
		}
	}
	return false
}

// bleedRate is the health per second all open wounds drain at a moment.
func (o *Object) bleedRate(at uint64) float64 {
	total := 0.0
	for _, wound := range o.Unsafe.Wounds {
		if at < wound.ClosesAt {
			total += float64(wound.Rate) * float64(wound.ClosesAt-at) / float64(wound.ClosesAt-wound.OpenedAt)
		}
	}
	return total
}

// SettleBody brings health, part damage and wounds up to the current game
// time. Bleeding and healing are not ticked: they are worked out here, so
// callers must settle a body before they read or change it. The dead
// lose and gain no health, so one brought back does not pay for the time
// it was dead. Their wounds go on closing.
func (o *Object) SettleBody(ctx Context) {
	from, now := o.Unsafe.SettledAt, Stamp(ctx.Now()).Uint64()
	cfg, ok := o.bodyConfig(ctx)
	if !ok || from == 0 || now <= from {
		return
	}
	o.Unsafe.SettledAt = now
	if o.Dead() {
		return
	}
	if !o.drain(from, now) {
		o.Unsafe.Health = 0
		return
	}
	o.Unsafe.Wounds = slices.DeleteFunc(o.Unsafe.Wounds, func(w Wound) bool { return w.ClosesAt <= now })
	o.healParts(cfg, float64(o.Unsafe.HealRate)*time.Duration(now-from).Seconds())
	if o.unhurt() {
		o.Unsafe.HealRate, o.Unsafe.SettledAt = 0, 0
	}
}

// drain applies bleeding and healing to body health over a stretch of time,
// and reports whether the body lived through it.
func (o *Object) drain(from, to uint64) bool {
	health, _, lived := o.ebb(from, to)
	if lived {
		o.Unsafe.Health = float32(health)
	}
	return lived
}

// ebb works out what bleeding and healing do to body health over a
// stretch of time: the health at the end of it, or for a body that does
// not live through it, after how long the health was gone.
//
// Wounds only slow down, so the net change per second only rises: health
// falls, turns once, and climbs. It is lowest at the turn, which may lie
// between two moments anyone looked, so the end value alone cannot tell
// whether the body bled out on the way.
func (o *Object) ebb(from, to uint64) (left float64, gone time.Duration, lived bool) {
	ends := []uint64{to}
	for _, wound := range o.Unsafe.Wounds {
		if wound.ClosesAt > from && wound.ClosesAt < to {
			ends = append(ends, wound.ClosesAt)
		}
	}
	slices.Sort(ends)

	health, heal := float64(o.Unsafe.Health), float64(o.Unsafe.HealRate)
	passed := time.Duration(0)
	for _, end := range ends {
		stretch := time.Duration(end - from)
		seconds := stretch.Seconds()
		before, after := heal-o.bleedRate(from), heal-o.bleedRate(end)
		lowest, next := health, health+(before+after)/2*seconds
		switch {
		case after <= 0:
			lowest = next
		case before < 0:
			lowest = health + before*seconds*(-before/(after-before))/2
		}
		if lowest <= 0 {
			return 0, passed + emptied(health, before, after, stretch), false
		}
		health, from, passed = math.Min(next, float64(o.Unsafe.MaxHealth)), end, passed+stretch
	}
	return health, 0, true
}

// emptied is how far into a stretch health is gone, when it changes by
// before a second at first and by after a second at the end, evenly in
// between, and is known to be gone within the stretch.
func emptied(health, before, after float64, stretch time.Duration) time.Duration {
	// health + before*s + bend*s*s is 0 first at the smaller root. Where
	// rounding leaves none, it is at the turn.
	bend := (after - before) / (2 * stretch.Seconds())
	first := -health / before
	if bend > 0 {
		first = (-before - math.Sqrt(max(0, before*before-4*bend*health))) / (2 * bend)
	}
	return max(0, min(stretch, time.Duration(first*float64(time.Second))))
}

// healParts gives health back to every hurt part still on the body, each in
// proportion to its size, and forgets the parts that are whole again. It
// also forgets those the body type no longer has and the hurt of those
// below a cut: nothing would ever heal them. A cut stays written down.
func (o *Object) healParts(cfg BodyConfig, bodyHealed float64) {
	for partID, state := range o.Unsafe.BodyParts {
		if _, found := cfg.Parts[partID]; !found || !state.Severed && o.severed(cfg, partID) {
			delete(o.Unsafe.BodyParts, partID)
			continue
		}
		if state.Severed {
			continue
		}
		state.Damage -= float32(bodyHealed * cfg.Parts[partID].HealthFraction)
		if state.Damage > 0 {
			o.Unsafe.BodyParts[partID] = state
		} else {
			delete(o.Unsafe.BodyParts, partID)
		}
	}
}

// unhurt reports whether nothing on the body is left to heal or bleed.
func (o *Object) unhurt() bool {
	for _, state := range o.Unsafe.BodyParts {
		if !state.Severed {
			return false
		}
	}
	return len(o.Unsafe.Wounds) == 0 && o.Unsafe.Health >= o.Unsafe.MaxHealth
}

// openWound follows a hit that landed on a part: it rolls the body's healing
// for a new healing rate, and opens the wound the hit made, if any. It
// returns the health per second the new wound drains at first.
//
// A severed part bleeds from its stump, the parent, and the wounds on what
// was lost are closed.
func (o *Object) openWound(ctx Context, cfg BodyConfig, partID string, damage map[string]float64, cut bool, rng *rand.Rand) float64 {
	now := Stamp(ctx.Now()).Uint64()
	o.Unsafe.SettledAt = now
	quality := cfg.Healing.quality(ctx, o, o.Unsafe.ID, rng)
	o.Unsafe.HealRate = 0
	if cfg.Healing.HasChallenge() && cfg.HealTime > 0 {
		o.Unsafe.HealRate = float32(float64(o.Unsafe.MaxHealth) / float64(cfg.HealTime) * 2 * quality)
	}

	amount := 0.0
	for damageType, dealt := range damage {
		kind, _ := ctx.ServerConfig().GetDamageType(damageType)
		amount += dealt * kind.BleedingMult
	}
	if cut {
		o.Unsafe.Wounds = slices.DeleteFunc(o.Unsafe.Wounds, func(w Wound) bool { return cfg.Under(w.Part, partID) })
		partID = cfg.Parts[partID].Parent
	}
	rate := amount * cfg.BleedFactor * cfg.Parts[partID].BleedMult
	closes := now + uint64((cfg.WoundDuration * SkillDuration(2*(1-quality))).Nanoseconds())
	if rate <= 0 || rate < cfg.LightBleed || closes <= now {
		return 0
	}
	o.Unsafe.Wounds = append(o.Unsafe.Wounds, Wound{Part: partID, Rate: float32(rate), OpenedAt: now, ClosesAt: closes})
	return rate
}
