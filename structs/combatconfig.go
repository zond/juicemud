package structs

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

	// CanWield determines if this part can hold weapons/items.
	CanWield bool

	// CanWear determines if this part can wear armor/clothing.
	CanWear bool
}

// BodyConfig defines a body type (humanoid, quadruped, etc.).
type BodyConfig struct {
	// Parts maps body part ID to its configuration.
	// Example: "head", "torso", "leftArm", "rightArm", "leftLeg", "rightLeg"
	Parts map[string]BodyPartConfig

	// BleedFactor turns a hit's bleed amount, its damage times the bleeding
	// multipliers, into the health per second its wound drains at first.
	BleedFactor float64

	// LightBleed is the slowest drain, in health per second, that counts
	// as a wound. A hit that would start below it opens none.
	LightBleed float64

	// CriticalBleed is the health per second the wound of the most severe
	// critical hit drains at first, whatever the damage dealt.
	CriticalBleed float64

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
			BleedFactor:   0.01,
			LightBleed:    0.01,
			CriticalBleed: 0.3,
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
					CanWield:       false,
					CanWear:        true,
				},
				"torso": {
					HealthFraction: 0.50,
					HitWeight:      0.36,
					Vital:          true,
					BleedMult:      1,
					CanWield:       false,
					CanWear:        true,
				},
				"leftArm": {
					Parent:         "torso",
					HealthFraction: 0.20,
					HitWeight:      0.07,
					Vital:          false,
					BleedMult:      1,
					CanWield:       false,
					CanWear:        true,
				},
				"rightArm": {
					Parent:         "torso",
					HealthFraction: 0.20,
					HitWeight:      0.07,
					Vital:          false,
					BleedMult:      1,
					CanWield:       false,
					CanWear:        true,
				},
				"leftHand": {
					Parent:         "leftArm",
					HealthFraction: 0.10,
					HitWeight:      0.02,
					Vital:          false,
					BleedMult:      1,
					CanWield:       true,
					CanWear:        true,
				},
				"rightHand": {
					Parent:         "rightArm",
					HealthFraction: 0.10,
					HitWeight:      0.02,
					Vital:          false,
					BleedMult:      1,
					CanWield:       true,
					CanWear:        true,
				},
				"leftLeg": {
					Parent:         "torso",
					HealthFraction: 0.30,
					HitWeight:      0.14,
					Vital:          false,
					BleedMult:      1,
					CanWield:       false,
					CanWear:        true,
				},
				"rightLeg": {
					Parent:         "torso",
					HealthFraction: 0.30,
					HitWeight:      0.14,
					Vital:          false,
					BleedMult:      1,
					CanWield:       false,
					CanWear:        true,
				},
				"leftFoot": {
					Parent:         "leftLeg",
					HealthFraction: 0.10,
					HitWeight:      0.04,
					Vital:          false,
					BleedMult:      1,
					CanWield:       false,
					CanWear:        true,
				},
				"rightFoot": {
					Parent:         "rightLeg",
					HealthFraction: 0.10,
					HitWeight:      0.04,
					Vital:          false,
					BleedMult:      1,
					CanWield:       false,
					CanWear:        true,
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
