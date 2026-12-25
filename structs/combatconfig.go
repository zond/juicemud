package structs

// BodyPartConfig defines the properties of a body part in a BodyConfig.
type BodyPartConfig struct {
	// Parent is the part this one is attached to. Exactly one part, the
	// root, has none.
	Parent string

	// HealthFraction is the part's full health as a share of the object's
	// MaxHealth. The shares need not add up to 1: body health and part
	// health are separate pools.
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

	// SeverThreshold is the multiplier for severing check.
	// Severing occurs when: (overkill * damageType.SeverMult) > (partMaxHealth * SeverThreshold)
	// Higher = harder to sever. 0 = cannot be severed.
	SeverThreshold float64

	// CanBleed determines if wounds to this part cause bleeding.
	CanBleed bool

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
}

// DamageTypeConfig defines properties of a damage type.
type DamageTypeConfig struct {
	// SeverMult is the multiplier for severing checks.
	// 0 = cannot sever (e.g., poison), higher = easier to sever.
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
			Parts: map[string]BodyPartConfig{
				"head": {
					Parent:         "torso",
					HealthFraction: 0.20,
					HitWeight:      0.09,
					Vital:          true,
					SeverThreshold: 1.5,
					CanBleed:       true,
					CanWield:       false,
					CanWear:        true,
				},
				"torso": {
					HealthFraction: 0.50,
					HitWeight:      0.36,
					Vital:          true,
					SeverThreshold: 0, // Cannot sever torso
					CanBleed:       true,
					CanWield:       false,
					CanWear:        true,
				},
				"leftArm": {
					Parent:         "torso",
					HealthFraction: 0.20,
					HitWeight:      0.07,
					Vital:          false,
					SeverThreshold: 1.0,
					CanBleed:       true,
					CanWield:       false,
					CanWear:        true,
				},
				"rightArm": {
					Parent:         "torso",
					HealthFraction: 0.20,
					HitWeight:      0.07,
					Vital:          false,
					SeverThreshold: 1.0,
					CanBleed:       true,
					CanWield:       false,
					CanWear:        true,
				},
				"leftHand": {
					Parent:         "leftArm",
					HealthFraction: 0.10,
					HitWeight:      0.02,
					Vital:          false,
					SeverThreshold: 0.8,
					CanBleed:       true,
					CanWield:       true,
					CanWear:        true,
				},
				"rightHand": {
					Parent:         "rightArm",
					HealthFraction: 0.10,
					HitWeight:      0.02,
					Vital:          false,
					SeverThreshold: 0.8,
					CanBleed:       true,
					CanWield:       true,
					CanWear:        true,
				},
				"leftLeg": {
					Parent:         "torso",
					HealthFraction: 0.30,
					HitWeight:      0.14,
					Vital:          false,
					SeverThreshold: 1.0,
					CanBleed:       true,
					CanWield:       false,
					CanWear:        true,
				},
				"rightLeg": {
					Parent:         "torso",
					HealthFraction: 0.30,
					HitWeight:      0.14,
					Vital:          false,
					SeverThreshold: 1.0,
					CanBleed:       true,
					CanWield:       false,
					CanWear:        true,
				},
				"leftFoot": {
					Parent:         "leftLeg",
					HealthFraction: 0.10,
					HitWeight:      0.04,
					Vital:          false,
					SeverThreshold: 0.8,
					CanBleed:       true,
					CanWield:       false,
					CanWear:        true,
				},
				"rightFoot": {
					Parent:         "rightLeg",
					HealthFraction: 0.10,
					HitWeight:      0.04,
					Vital:          false,
					SeverThreshold: 0.8,
					CanBleed:       true,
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
		"slashing":    {SeverMult: 1.0, BleedingMult: 1.0},
		"piercing":    {SeverMult: 0.5, BleedingMult: 1.2},
		"bludgeoning": {SeverMult: 0.2, BleedingMult: 0.5},
		"fire":        {SeverMult: 0.8, BleedingMult: 0}, // Burns, cauterizes
		"cold":        {SeverMult: 0.4, BleedingMult: 0}, // Frostbite, shatter
		"electric":    {SeverMult: 0, BleedingMult: 0.3}, // Shock
	}
}
