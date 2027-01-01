package structs

import (
	"math"

	goccy "github.com/goccy/go-json"
)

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

	// Vital means the body passes out while the part is disabled, and
	// dies if it is cut off, alone or with a part above it. The root is
	// always vital.
	Vital bool

	// BleedMult scales how fast a wound on the part bleeds. 0 means the
	// part does not bleed.
	BleedMult float64

	// Impairs is how many levels each named skill changes by when the
	// part gives no use at all: disabled, severed, or below a part that
	// is. A wounded part gives a share of it. Several such parts add up.
	// On the root it does nothing: wounds to the root make the body pass
	// out instead.
	Impairs map[string]float64

	// CanHold is whether the part can hold things.
	CanHold bool

	// NaturalAttack names the weapon type the part attacks with when it
	// holds nothing. Empty means the bare part cannot attack.
	NaturalAttack string

	// Carries means the body moves on this part: a foot, a snake's
	// belly. A body loses its speed with the use of such parts, see
	// BodyConfig.NeedsCarrying, so a body type without any stays where
	// it is.
	Carries bool
}

// BodyConfig defines a body type (humanoid, quadruped, etc.).
type BodyConfig struct {
	// Parts maps body part ID to its configuration.
	// Example: "head", "torso", "leftArm", "rightArm", "leftLeg", "rightLeg"
	Parts map[string]BodyPartConfig

	// NeedsCarrying is how many of the parts that carry the body, see
	// BodyPartConfig.Carries, it needs the use of before it moves at
	// all. What they give beyond that is what it moves by: a horse that
	// needs 2 of its 4 legs keeps half its speed on three and stands
	// still on two. A hurt part counts for the share of its use it still
	// gives. 0 means any use moves the body, and below 0 is read as 0.
	// A body that needs as many as it has never moves, and so is never
	// lame either, see Lameness.
	NeedsCarrying float64 `json:",omitempty"`

	// Dodge is how the body gets out of the way of a blow: the skills, and
	// a bonus for its size and shape. A body without dodge skills cannot
	// dodge, but its bonus still makes it easier or harder to hit.
	Dodge Defence

	// Footwork is the skills rolled together to get to, or keep, a
	// distance in a fight. If empty the body rolls at level 0. A body
	// that cannot move at all has no part that carries it.
	Footwork map[string]bool

	// Stride is how many metres the body can win in one footwork
	// struggle, see Plane.Move. A body that names none has
	// DefaultStride.
	Stride float64

	// Effort is what fighting takes out of the body: normally its stamina
	// against a level for fighting with nothing wielded or worn. Gear
	// raises the level: the Load of everything wielded and worn is added
	// up, and a load of 1, as much work again as moving the bare body, is
	// 3 levels. A body without it never tires.
	Effort Requirement

	// MultiWield is rolled with every attack but the main one of a fighter
	// who attacks with more than one part: their skill against how hard this body finds
	// it. Easy for an octopus, hard for a person. Its penalty is for each
	// attack beyond the first: a weapon in two hands is one.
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

// EffectConfig is an effect type: what a temporary effect on an object
// does at full strength. An effect does as much of it as its strength
// says, see Effect.
type EffectConfig struct {
	// Skills is how many levels each named skill changes by while the
	// effect lasts.
	Skills map[string]float64
	// Slows is the share of its speed the object loses while the effect
	// lasts, see Object.Speed: at 1 it is held in place. It is taken
	// off the speed itself and not off a skill, so that it holds
	// whatever skills a server rolls for speed. What is taken is this
	// times the strength of the effect, and never more than all nor
	// less than nothing: above 1 the effect holds in place from a
	// strength of one over this, and below 0 is read as 0.
	Slows float64 `json:",omitempty"`
	// Attack is how many levels worse the object's own attacks are
	// while the effect lasts: one who is held or tangled cannot strike
	// properly, at the one who did it or at anybody else. Unlike
	// Skills it is a loss, and below 0 is read as 0.
	Attack float64 `json:",omitempty"`
	// Defence is how many levels worse the object parries, blocks and
	// dodges blows while the effect lasts, against everybody but the
	// one the effect spares, see Effect.Spares. A hold is warded off
	// and dodged as well as without it: one who is held is easier to
	// hit, not easier to take hold of. It is one of the things that
	// make a defender do less, which together never take more than
	// the skill of the defence gives, see Attack.Resolve: armour, and
	// what a body stops by its size alone, are as good as they were.
	// Unlike Skills it is a loss, and below 0 is read as 0.
	Defence float64 `json:",omitempty"`
}

// Held is the name of the built-in effect type for an attack that holds,
// see Hold, and Holding of the one for whoever does the holding, see
// Hold.Holder.
const (
	Held    = "held"
	Holding = "holding"
)

// builtinEffects are the built-in effect types, which a server has
// unless it sets its own of the same name, see ServerConfig.GetEffect.
// A hold of half strength or more holds fast: one so held stands where
// they are. It lowers no footwork: one who is held fast rolls none, and
// below that the speed lost is what the hold costs. One who holds
// defends worse against everybody else, by enough that holding one of
// several enemies is a risk and not a shelter, see step 62 in
// docs/combat-system.md. They are not slowed: a hold that is too far
// to reach is let go, see Gear.LetGo.
// It is looked in for every effect on every object, so it is made once,
// and must not be changed.
var builtinEffects = map[string]EffectConfig{
	Held:    {Slows: 2, Attack: 6, Defence: 9},
	Holding: {Defence: 6},
}

// DamageTypeConfig defines properties of a damage type.
type DamageTypeConfig struct {
	// SeverMult scales how much of a blow's overkill counts towards
	// cutting a part off. 0 means the damage type never severs.
	SeverMult float64

	// BleedingMult scales how fast a wound from this damage bleeds. 0
	// means it opens no wound: fire cauterizes.
	BleedingMult float64
}

// CombatRules are the numbers of the combat rules that belong to no body,
// weapon or skill.
type CombatRules struct {
	// DefencePenalty is taken off the level of every defence roll.
	// Stopping a blow is harder than striking one. Without it a defender
	// with several defences is almost never hit: simulated even fights
	// with parry, dodge and block lasted minutes, where real sword fights
	// last well under one.
	DefencePenalty float64

	// EdgePenalty is the levels an attack loses at the far edge of its
	// reach, and as far inside its best distance as its Inner. Half as
	// far off costs a quarter of it, twice as far four times.
	EdgePenalty float64
	// Outer and Inner are the Outer and Inner, in metres, of an attack
	// that names none. Inner is the wider: a blade at full stretch has
	// little behind it, while one held half a metre too close is only
	// clumsy. With 0 for a side, distance on that side costs such an
	// attack nothing and never stops it.
	Outer float64
	Inner float64

	// ClosingPace is how much of the way a won footwork roll takes a
	// fighter who is moving closer while pressed, see Footing.Reach,
	// next to one moving away. Closing then happens inside the reach of
	// the opponent's weapon, so the longer weapon is easier to keep at
	// its distance than to get inside of.
	ClosingPace float64

	// BackingPace is how fast a fighter moves away from an opponent, next
	// to moving towards them. Running backwards has been measured at
	// about 0.7 of running forwards.
	BackingPace float64

	// Opening is how many levels a fighter loses when their blow is
	// parried, for as long as that blow took to make: off their dodge,
	// and off the parry and block of the weapon, which is knocked out
	// of line. Their own blows are not lowered: it is their guard that
	// is open. Whatever else they hold is where it was.
	// A parry is a redirection, so this belongs to the parry alone.
	Opening float64

	// BehindPenalty is how many levels a fighter's parry, dodge and block
	// lose to a blow from straight behind them, see Defences.Side. It
	// grows smoothly from nothing in front: a blow from the side loses
	// them half of it. This is what makes it worth getting round
	// somebody, and what being surrounded costs.
	BehindPenalty float64

	// Recovery is the share of a weapon's pace after which its parry and
	// block are at full strength again: a weapon comes back to guard
	// sooner than it strikes again. With 0 they recover at once, unless
	// their skills have a recharge time of their own.
	Recovery float64

	// Stretch is how many levels better than even a roll has to be for
	// ten times the speed: of moving, and of a blow.
	// The same number of levels worse gives a tenth. So skill has no top
	// to reach, and each level is worth the same share more. 0 or less
	// means skill does not change speed. No roll changes a speed by more
	// than ten times, see stretch.
	Stretch float64

	// PowerStretch is the same for the damage of a blow, by the roll of
	// the attack's Power skills. It is smaller than Stretch: getting a
	// blow home counts for far more than the weight behind it, and at
	// 100 strength was hardly worth training.
	PowerStretch float64

	// Step is the longest that one working out of a fighter's movement
	// holds, see Plane.Move: a pace is rolled for no longer than this, and
	// footwork between the same two no more often, while they stay in
	// reach of each other.
	Step SkillDuration

	// Start is how far apart, in metres, two fighters are when a fight
	// begins, if whoever starts it knows no better. 0 starts them on
	// top of each other. The engine does not read it. It is here so
	// that every caller starts fights the same way.
	Start float64
}

// stretch is what a quantity that grows with skill is multiplied by for a
// roll with this score in levels, when so many levels are worth ten
// times: 1 for an even roll. It stays between a tenth and ten, so that a
// small number of levels, or a skill rolled again before it has recharged
// at all, cannot make a time zero or endless.
func stretch(score, levels float64) float64 {
	if levels <= 0 {
		return 1
	}
	return math.Pow(10, max(-1, min(1, score/levels)))
}

// UnmarshalJSON reads the rules over the built-in ones, so that a server
// which has stored only some of the numbers keeps the defaults for the rest.
func (r *CombatRules) UnmarshalJSON(data []byte) error {
	type plain CombatRules
	rules := plain(DefaultCombatRules())
	if err := goccy.Unmarshal(data, &rules); err != nil {
		return err
	}
	*r = CombatRules(rules)
	return nil
}

// DefaultCombatRules returns the combat rules of a server that has set none.
func DefaultCombatRules() CombatRules {
	return CombatRules{DefencePenalty: 3, EdgePenalty: 6, Outer: 0.5, Inner: 1.2, ClosingPace: 0.8, BackingPace: 0.7, Opening: 3, BehindPenalty: 3, Recovery: 2.0 / 3, Stretch: 100, PowerStretch: 40, Step: 1.5, Start: 3}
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
			Dodge:         Defence{Skills: map[string]bool{"dodge": true}},
			Footwork:      map[string]bool{"footwork": true},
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
					Carries:        true,
				},
				"rightFoot": {
					Parent:         "rightLeg",
					HealthFraction: 0.10,
					HitWeight:      0.04,
					Vital:          false,
					BleedMult:      1,
					Carries:        true,
				},
			},
		},
	}
}

// Lameness is what a body loses with the parts that carry it. It is one
// server setting and not a list on each such part, so that a wizard
// names the skills that need moving about in one place, whatever the
// bodies of the world stand on.
type Lameness struct {
	// Skills is how many levels each named skill loses when the parts
	// that carry the body leave it no speed, see Object.Slowed. Before
	// that the skills lose the share of their levels that the body has
	// lost of its speed to those parts. A body type that never moves,
	// with no such part or fewer than it needs, loses nothing. Speed is not a skill to list here: it goes by the
	// same share whatever skills it is rolled with.
	Skills map[string]float64
}

// DefaultLameness returns the lameness of a server that has set none. A
// useless foot of two halves a footwork or dodge roll.
func DefaultLameness() Lameness {
	return Lameness{Skills: map[string]float64{"footwork": 6, "dodge": 6}}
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
	// Penalty, Pace, Overwork, Effort, Stance and the parts and strength
	// of their Aim are overwritten for whoever uses the weapon.
	Attacks map[string]Attack

	// Default names the attack used when none is asked for.
	Default string

	// Hands is how many holding parts the weapon wants. 0 means 1.
	Hands int

	// Pace is how long one use of the weapon takes. Its attacks come one
	// pace apart on an even speed roll, and its parry and block are at
	// full strength again a share of the pace after their last use, see
	// CombatRules.Recovery.
	// One number for both, because the same weight and length make a
	// weapon slow to swing and slow to bring back.
	Pace SkillDuration

	// Load is how much work the weapon is to fight with. See
	// BodyConfig.Effort. A natural weapon has none.
	Load float64

	// HandPenalty is how many levels every roll with the weapon loses for
	// each holding part it wants and does not have. A natural weapon
	// wants the one part it is on, whatever Hands says.
	HandPenalty float64

	// Parry and Block are how the weapon does each. One without skills
	// cannot. Their Gear, Recovery and Overwork are overwritten for
	// whoever uses the weapon.
	Parry Defence
	Block Defence

	// LamePenalty is how many levels every roll with the weapon loses
	// when no part that carries the body works, and in proportion before
	// that, see Lameness. A weapon that is swung with the whole body has
	// more of it than one that is shot standing. An attack that also
	// names a movement skill loses by both.
	LamePenalty float64

	// ConditionPenalty is how many levels a roll with the weapon loses when
	// its condition is all gone, and in proportion before that. A natural
	// weapon has no condition.
	ConditionPenalty float64
}

// effortUnder is the effort requirement of a body fighting under a load: the
// sum of the Load of everything it wields and wears. A load of 1 is as much
// work again as moving the bare body, so it doubles the work and raises the
// level by 3. A load below 0 counts as none.
func (c BodyConfig) effortUnder(load float64) Requirement {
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
			Pace:        1.5,
			HandPenalty: 3,
			LamePenalty: 2.25,
			Parry:       Defence{Skills: map[string]bool{"parry": true}, Bonus: -5},
			Attacks: map[string]Attack{
				"punch": {
					Skills:   map[string]bool{"unarmed": true},
					Damage:   map[string]float64{"bludgeoning": 2},
					Distance: 0.5,
					Speed:    map[string]bool{"speed": true},
					Handling: 10,
					Aim:      Focus{Challenge: Challenge{Skills: map[string]bool{"aim": true}}, Cost: 0.1},
				},
				// A grip holds for a few seconds and is fought off by
				// wrestling too, which is as hard as knocking a punch
				// aside with a hand. Only one that is little opposed
				// wrenches something.
				"grab": {
					Skills:         map[string]bool{"wrestling": true},
					Hold:           Hold{Effect: Held, Time: 6, Ward: map[string]bool{"wrestling": true}, Holder: Holding},
					DefencePenalty: map[string]float64{ParryPhase: 5},
					CriticalShare:  0.8,
					CriticalDamage: map[string]float64{"bludgeoning": 8},
					Distance:       0.5,
					Speed:          map[string]bool{"speed": true},
					Handling:       10,
				},
			},
		},
	}
}
