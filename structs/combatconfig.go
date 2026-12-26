package structs

import "math"

// BodyPartConfig defines the properties of a body part in a BodyConfig.
type BodyPartConfig struct {
	// Parent is the part this one is attached to. Exactly one part, the
	// root, has none.
	Parent string

	// HealthFraction is the part's full health as a share of the object's
	// MaxHealth. The shares need not add up to 1: body health and part
	// health are separate pools. It is also how far beyond its health one
	// blow must go to cut the part off. The root is never cut off.
	HealthFraction float64

	// HitWeight determines how likely this part is to be hit, relative to
	// the other parts. 0 means it is never hit.
	HitWeight float64

	// DamageMult is applied to damage that lands on the part. 0 means 1,
	// so that a part without one is an ordinary part.
	DamageMult float64

	// Vital means the body passes out while the part is disabled. The root
	// is always vital.
	Vital bool

	// BleedMult scales how fast a wound on the part bleeds. 0 means the
	// part does not bleed.
	BleedMult float64

	// Impairs is how many levels each named skill changes by when the
	// part gives no use at all: disabled, severed, or below a part that
	// is. A wounded part gives a share of it. Several such parts add up.
	Impairs map[string]float64

	// CanHold is whether the part can hold things.
	CanHold bool

	// NaturalAttack names the weapon type the part attacks with when it
	// holds nothing. Empty means the bare part cannot attack.
	NaturalAttack string
}

// BodyConfig defines a body type (humanoid, quadruped, etc.).
type BodyConfig struct {
	// Parts maps body part ID to its configuration.
	// Example: "head", "torso", "leftArm", "rightArm", "leftLeg", "rightLeg"
	Parts map[string]BodyPartConfig

	// Footwork is the skills rolled together to get to, or keep, a
	// distance in a fight. If empty the body does not contest distance.
	Footwork map[string]bool

	// Retreat is how the body backs out of a fight.
	Retreat Retreat

	// Effort is what fighting takes out of the body: normally its stamina
	// against a level for fighting with nothing wielded or worn. Gear
	// raises the level. See EffortUnder. A body without it never tires.
	Effort Requirement

	// MultiWield is rolled with every attack but the main one of a fighter
	// who attacks with more than one part: their skill against how hard this body finds
	// it. Easy for an octopus, hard for a person. Its penalty is for each
	// attacking part beyond the first.
	MultiWield Requirement

	// MultiTarget is the same for a fighter whose parts are aimed at more
	// than one target, for each extra target.
	MultiTarget Requirement

	// Protect is how the body keeps hits off chosen parts: the challenge
	// and the cost. See Focus.
	Protect Focus

	// BleedFactor turns a hit's bleed amount, its damage times the bleeding
	// multipliers, into the health per second its wound drains at first.
	BleedFactor float64

	// LightBleed is the slowest drain, in health per second, that counts
	// as a wound. A hit that would start below it opens none.
	LightBleed float64

	// WoundDuration is how long a wound takes to close after an even
	// healing roll. A harder hit bleeds faster, not longer.
	WoundDuration SkillDuration

	// Healing is rolled each time the body is hurt. A better roll heals
	// faster and closes the new wound sooner. A body without it does not
	// heal, and its wounds close in WoundDuration.
	Healing Challenge

	// HealTime is how long an even healing roll takes to bring the body
	// from nothing to full health.
	HealTime SkillDuration
}

// EffectConfig is an effect type: what a temporary effect on an object does.
type EffectConfig struct {
	// Skills is how many levels each named skill changes by while the
	// effect lasts.
	Skills map[string]float64
}

// DamageTypeConfig defines properties of a damage type.
type DamageTypeConfig struct {
	// SeverMult scales how much of a blow's overkill counts towards
	// cutting a part off. 0 means the damage type never severs.
	SeverMult float64

	// BleedingMult is the multiplier for bleeding checks.
	// 0 = cannot cause bleeding (e.g., fire cauterizes), higher = more bleeding.
	BleedingMult float64
}

// DefaultBodyConfigs returns the built-in body configurations.
func DefaultBodyConfigs() map[string]BodyConfig {
	return map[string]BodyConfig{
		// object is for things: one part, so a hit always lands on it and
		// the thing is disabled exactly when it is destroyed.
		"object": {
			Parts: map[string]BodyPartConfig{
				"body": {HealthFraction: 1, HitWeight: 1},
			},
		},
		// Hit weights follow the size of each part, as its share of the
		// body's surface. Health fractions are how much a part can take
		// before it stops working, which has little to do with size: a
		// head is small and gives way sooner than a leg.
		"humanoid": {
			Footwork:      map[string]bool{"footwork": true},
			Retreat:       Retreat{Skills: map[string]bool{"footwork": true}, Stride: 2, Distance: 5, Pace: 1},
			MultiWield:    Requirement{Challenge: Challenge{Skills: map[string]bool{"multi wielding": true}, Level: 15}, Penalty: 8},
			MultiTarget:   Requirement{Challenge: Challenge{Skills: map[string]bool{"multi targeting": true}, Level: 15}, Penalty: 8},
			Protect:       Focus{Challenge: Challenge{Skills: map[string]bool{"protect": true}, Level: 10}, Cost: 0.03},
			BleedFactor:   0.01,
			LightBleed:    0.01,
			WoundDuration: 60,
			Healing:       Challenge{Skills: map[string]bool{"healing": true}},
			HealTime:      3600,
			Parts: map[string]BodyPartConfig{
				"head": {
					Parent:         "torso",
					HealthFraction: 0.20,
					HitWeight:      0.09,
					Vital:          true,
					BleedMult:      1,
				},
				"torso": {
					HealthFraction: 0.50,
					HitWeight:      0.36,
					Vital:          true,
					BleedMult:      1,
				},
				"leftArm": {
					Parent:         "torso",
					HealthFraction: 0.20,
					HitWeight:      0.07,
					Vital:          false,
					BleedMult:      1,
				},
				"rightArm": {
					Parent:         "torso",
					HealthFraction: 0.20,
					HitWeight:      0.07,
					Vital:          false,
					BleedMult:      1,
				},
				"leftHand": {
					Parent:         "leftArm",
					HealthFraction: 0.10,
					HitWeight:      0.02,
					Vital:          false,
					BleedMult:      1,
					CanHold:        true,
					NaturalAttack:  "fist",
				},
				"rightHand": {
					Parent:         "rightArm",
					HealthFraction: 0.10,
					HitWeight:      0.02,
					Vital:          false,
					BleedMult:      1,
					CanHold:        true,
					NaturalAttack:  "fist",
				},
				"leftLeg": {
					Parent:         "torso",
					HealthFraction: 0.30,
					HitWeight:      0.14,
					Vital:          false,
					BleedMult:      1,
				},
				"rightLeg": {
					Parent:         "torso",
					HealthFraction: 0.30,
					HitWeight:      0.14,
					Vital:          false,
					BleedMult:      1,
				},
				"leftFoot": {
					Parent:         "leftLeg",
					HealthFraction: 0.10,
					HitWeight:      0.04,
					Vital:          false,
					BleedMult:      1,
					Impairs:        map[string]float64{"footwork": -3},
				},
				"rightFoot": {
					Parent:         "rightLeg",
					HealthFraction: 0.10,
					HitWeight:      0.04,
					Vital:          false,
					BleedMult:      1,
					Impairs:        map[string]float64{"footwork": -3},
				},
			},
		},
	}
}

// DefaultDamageTypes returns the built-in damage type configurations.
func DefaultDamageTypes() map[string]DamageTypeConfig {
	return map[string]DamageTypeConfig{
		"slashing":    {SeverMult: 0.5, BleedingMult: 1.0},
		"piercing":    {SeverMult: 0.25, BleedingMult: 1.2},
		"bludgeoning": {SeverMult: 0.1, BleedingMult: 0.5},
		"fire":        {SeverMult: 0.4, BleedingMult: 0}, // Burns, cauterizes
		"cold":        {SeverMult: 0.2, BleedingMult: 0}, // Frostbite, shatter
		"electric":    {SeverMult: 0, BleedingMult: 0.3}, // Shock
	}
}

// WeaponConfig is a weapon type: what can be done with a kind of item, or
// with a bare body part.
type WeaponConfig struct {
	// Attacks are the ways to attack with it, by name. Their Weapon,
	// Penalty, Pace and Effort are overwritten for whoever uses the weapon.
	Attacks map[string]Attack

	// Default names the attack used when none is asked for.
	Default string

	// Hands is how many holding parts the weapon wants. 0 means 1.
	Hands int

	// Pace is how long one use of the weapon takes. Its attacks come
	// between one and two paces apart, by their speed roll, and its parry
	// and block are at full strength again one pace after their last use.
	// One number for both, because the same weight and length make a
	// weapon slow to swing and slow to bring back.
	Pace SkillDuration

	// Load is how much work the weapon is to fight with. See
	// BodyConfig.EffortUnder.
	Load float64

	// HandPenalty is how many levels every roll with the weapon loses for
	// each holding part it wants and does not have.
	HandPenalty float64

	// Parry and Block are how the weapon does each. One without skills
	// cannot. Their Gear and Recovery are overwritten for whoever uses the
	// weapon.
	Parry Defence
	Block Defence

	// ConditionPenalty is how many levels a roll with the weapon loses when
	// its condition is all gone, and in proportion before that.
	ConditionPenalty float64
}

// EffortUnder is the effort requirement of a body fighting under a load: the
// sum of the Load of everything it wields and wears. A load of 1 is as much
// work again as moving the bare body, so it doubles the work and raises the
// level by 3. A load below 0 counts as none.
func (c BodyConfig) EffortUnder(load float64) Requirement {
	effort := c.Effort
	if effort.Challenge.HasChallenge() {
		effort.Challenge.Level += float32(10 * math.Log10(1+max(0, load)))
	}
	return effort
}

// DefaultWeaponConfigs returns the built-in weapon types.
func DefaultWeaponConfigs() map[string]WeaponConfig {
	return map[string]WeaponConfig{
		"fist": {
			Default: "punch",
			// A hand can knock a blow aside, with difficulty. It cannot
			// take one.
			Pace:  1,
			Parry: Defence{Skills: map[string]bool{"parry": true}, Bonus: -5},
			Attacks: map[string]Attack{
				"punch": {
					Skills:   map[string]bool{"unarmed": true},
					Damage:   map[string]float64{"bludgeoning": 2},
					Distance: 0.5,
					Reach:    1,
					Speed:    Challenge{Skills: map[string]bool{"speed": true}, Level: 10},
				},
			},
		},
	}
}
