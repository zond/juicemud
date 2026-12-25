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
	// Damage is the damage per damage type of a perfect, unopposed blow,
	// before anything a critical hit adds.
	Damage map[string]float64
	// CriticalShare is the share of the force that must be left for the
	// hit to be critical. 0 means the attack is never critical.
	CriticalShare float64
	// CriticalDamage is what a critical hit adds per damage type, scaled
	// by its severity. A perfect blow does Damage plus all of this, and no
	// hit does more, at any skill level.
	CriticalDamage map[string]float64
	// Penetration is how many levels the attack takes off armour's
	// protection, per damage type.
	Penetration map[string]float64
	// Effort is rolled with every use of the attack, normally the attacker's
	// stamina against how heavy the weapon is. A lost roll lowers the attack
	// by the levels it was lost by; a won roll changes nothing. No
	// challenge means the attack takes no effort.
	Effort Challenge
	// Distance is how far away, in metres, the attack works best.
	Distance float64
	// Speed is rolled after each attack to pick the time to the next one,
	// between MaxInterval (worst) and MinInterval (best).
	Speed       Challenge
	MinInterval SkillDuration
	MaxInterval SkillDuration
}

// Defence is one way a defender takes force out of an attack.
type Defence struct {
	// Skills are rolled together. If empty the defence cannot be used. The
	// exception is dodge, which is then rolled at Bonus alone.
	Skills map[string]bool
	// Bonus is added to the level of the roll: the size and shape of the
	// body for dodge, how well the item suits the job for parry and block.
	Bonus float64
	// Recovery is how long after its skills were last used the defence is
	// at full strength again. Sooner than that the roll is lower, so a slow
	// weapon parries badly against a fast one or against two opponents.
	// The recharge time of a skill counts instead if it is longer.
	Recovery SkillDuration
	// Effort is rolled with every use of the defence, like Attack.Effort.
	Effort Challenge
}

// strain rolls an effort challenge and returns the levels, zero or less,
// that it costs the roll it belongs to.
func strain(ctx Context, effort Challenge, who *Object, targetID string, rng *rand.Rand) float64 {
	return math.Min(0, effort.Check(ctx, who, targetID, rng))
}

// Defences are what a defender has against one attack.
type Defences struct {
	Parry Defence
	Dodge Defence
	Block Defence
	// Armour is the layers worn on each body part, outermost first.
	Armour map[string][]Armour
}

// Armour is one layer of protection on a body part.
type Armour struct {
	// Protection is a level per damage type. The layer takes as much force
	// from a blow as a defence roll at that level takes on average, every
	// time: armour does not roll. A type without a level is not protected
	// against.
	Protection map[string]float64
	// Use is the wearer's skill against how awkward the armour is, rolled
	// for each blow that reaches the layer. No challenge means the armour
	// protects at its written levels for anyone.
	Use Challenge
	// UsePenalty is how many levels the worst use roll takes off the
	// protection. A perfect roll takes off none.
	UsePenalty float64
}

// stops returns the force the layer takes from a blow of one damage type,
// given the quality of the wearer's use roll and the attack's penetration.
func (a Armour) stops(damageType string, quality, penetration float64) float64 {
	level, protects := a.Protection[damageType]
	if !protects {
		return 0
	}
	return math.Pow(10, (level-a.UsePenalty*(1-quality)-penetration)/10) / 2
}

// DefencePenalty is taken off the level of every defence roll. Stopping a
// blow is harder than striking one. Without it a defender with several
// defences is almost never hit: simulated even fights with parry, dodge and
// block lasted minutes, where real sword fights last well under one.
const DefencePenalty = 3

// What an attack loses, in levels per metre, when it is made from further
// away or closer than its best distance. Too far costs more: a dagger half
// a metre short cannot reach, while a sword half a metre too close is only
// clumsy. That gives the longer weapon its edge until the shorter gets in.
const (
	TooFarPenalty   = 10
	TooClosePenalty = 4
)

// The phases that wear down an attack, in the order they are tried.
const (
	ParryPhase = "parry"
	DodgePhase = "dodge"
	BlockPhase = "block"
	// ArmourPhase is the name armour has in an AttackResult. All layers on
	// the part that was hit count as one.
	ArmourPhase = "armour"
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
	// Part is the body part the attack landed on or was stopped by the
	// armour of. It is empty if a defence stopped the attack or the
	// defender cannot be hurt.
	Part string
	// Damage is what the defender took, per damage type.
	Damage map[string]float64
	// Severed is whether the attack cut Part off.
	Severed bool
	// Severity says how critical the hit was: 0 for an ordinary hit, up to
	// 1 for a blow that nothing touched.
	Severity float64
	// Bleeding is the health per second the wound it opened drains at
	// first. 0 if it opened none.
	Bleeding float64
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

// Footing is how a fighter contests the distance to an opponent.
type Footing struct {
	// Skills are rolled together. If empty the fighter does not contest.
	Skills map[string]bool
	// Distance is how far away, in metres, the fighter wants the opponent.
	Distance float64
}

// Approach is the struggle over distance before an attack. It returns the
// new distance between the two.
//
// When both already have the distance they want, nothing is rolled, so two
// fighters who want the same distance never spend effort on it. If the
// defender does not contest, the attacker gets the distance they want.
// Otherwise both roll, and the better roll moves the distance towards what
// that fighter wants: not at all on an even result, all the way on a far
// better one. The defender can win, so attacking more often does not give
// control of the distance.
// Caller must hold write access to both objects. rng must not be nil.
func Approach(ctx Context, attacker, defender *Object, mine, theirs Footing, distance float64, rng *rand.Rand) float64 {
	if len(theirs.Skills) == 0 {
		return mine.Distance
	}
	if distance == mine.Distance && distance == theirs.Distance {
		return distance
	}
	myLevel, theirLevel := attacker.EffectiveSkills(ctx, mine.Skills), defender.EffectiveSkills(ctx, theirs.Skills)
	myRoll := attacker.Roll(ctx, mine.Skills, defender.Unsafe.ID, myLevel, theirLevel, rng)
	theirRoll := defender.Roll(ctx, theirs.Skills, attacker.Unsafe.ID, theirLevel, myLevel, rng)
	margin := (myRoll - theirRoll) / (myRoll + theirRoll)
	if margin < 0 {
		return distance + (theirs.Distance-distance)*-margin
	}
	return distance + (mine.Distance-distance)*margin
}

// distancePenalty is the levels an attack loses when made from distance.
func (a *Attack) distancePenalty(distance float64) float64 {
	if distance > a.Distance {
		return (distance - a.Distance) * TooFarPenalty
	}
	return (a.Distance - distance) * TooClosePenalty
}

// land takes what is left of the force through the armour on the part that
// was hit, and applies the damage that gets through.
//
// The force is split by damage type here, in proportion to the written
// damage, because armour protects against each type by its own amount: a
// flaming sword against mail loses most of its slashing and little of its
// fire.
func (a *Attack) land(ctx Context, attacker, defender *Object, cfg BodyConfig, layers []Armour, awake bool, left float64, result *AttackResult, rng *rand.Rand) {
	written := 0.0
	for _, amount := range a.Damage {
		written += amount
	}
	if written <= 0 {
		return
	}
	forces := make(map[string]float64, len(a.Damage))
	for damageType, amount := range a.Damage {
		forces[damageType] = left * amount / written
	}
	for _, layer := range layers {
		// Using armour well is turning to meet the blow with it, which
		// nobody does unconscious.
		quality := 0.0
		if !layer.Use.HasChallenge() {
			quality = 1
		} else if awake {
			quality = Quality(layer.Use.Check(ctx, defender, attacker.Unsafe.ID, rng))
		}
		for damageType, force := range forces {
			forces[damageType] = math.Max(0, force-layer.stops(damageType, quality, a.Penetration[damageType]))
		}
	}
	through := 0.0
	for _, force := range forces {
		through += force
	}
	if len(layers) > 0 {
		result.Removed[ArmourPhase] = left - through
	}
	if through <= 0 {
		result.StoppedBy = ArmourPhase
		return
	}

	result.Severity = a.severity(through / result.Force)
	landed := make(map[string]float64, len(a.Damage))
	for damageType, force := range forces {
		landed[damageType] = written * force / result.Force
	}
	if result.Severity > 0 {
		for damageType, amount := range a.CriticalDamage {
			landed[damageType] += amount * result.Severity
		}
	}
	result.Damage, result.Severed = defender.takeHit(ctx, cfg, result.Part, landed)
	if !defender.Dead() {
		result.Bleeding = defender.openWound(ctx, cfg, result.Part, landed, result.Severed, rng)
	}
}

// severity is how critical a hit is that kept the given share of its force:
// how far above the attack's critical share it came, from 0 to 1.
func (a *Attack) severity(share float64) float64 {
	if a.CriticalShare <= 0 || share <= a.CriticalShare {
		return 0
	}
	return (share - a.CriticalShare) / (1 - a.CriticalShare)
}

// Resolve works out one attack and applies its damage to the defender. The
// force of the attack is worn down by parry, dodge and block in turn, and
// what is left decides the share of the written damage that lands, on a
// body part picked by hit weight. The hit may cut the part off and open a
// wound, and a clean enough hit is critical: it does extra damage. Armour on
// the part takes its share of the force first, and may stop the attack.
// A defender without a body type or health takes no damage. An unconscious
// defender has only its dodge bonus and its armour, worn badly.
// distance is how far apart the two are, see Approach; away from the
// attack's best distance the attack is weaker.
// It knows nothing about queues or clocks beyond ctx.Now(), so a server and
// a simulation can both call it.
// Caller must hold write access to both objects. rng must not be nil.
func (a *Attack) Resolve(ctx Context, attacker, defender *Object, defences Defences, distance float64, rng *rand.Rand) AttackResult {
	defender.SettleBody(ctx)
	awake := !defender.Unconscious(ctx)
	if !awake {
		defences = Defences{Dodge: Defence{Bonus: defences.Dodge.Bonus}, Armour: defences.Armour}
	}
	type phase struct {
		name string
		Defence
	}
	var phases []phase
	if len(defences.Parry.Skills) > 0 {
		phases = append(phases, phase{ParryPhase, defences.Parry})
	}
	// A body that cannot dodge still gets its bonus: a crate is small or large.
	phases = append(phases, phase{DodgePhase, defences.Dodge})
	if len(defences.Block.Skills) > 0 {
		phases = append(phases, phase{BlockPhase, defences.Block})
	}
	level := func(p phase) float64 {
		return p.Bonus - DefencePenalty + strain(ctx, p.Effort, defender, attacker.Unsafe.ID, rng) + defender.effectiveSkills(ctx, p.Skills, p.Recovery)
	}

	// EffectiveSkills applies forgetting each time it is called, so every
	// call must be followed by a Roll of the same skills, which resets the
	// clock. That is why later phases are levelled only when reached. The
	// first phase is always reached, and its level is what the attacker
	// learns against.
	attackLevel := attacker.EffectiveSkills(ctx, a.Skills) - a.distancePenalty(distance) + strain(ctx, a.Effort, attacker, defender.Unsafe.ID, rng)
	firstLevel := level(phases[0])
	result := AttackResult{
		Force:   attacker.Roll(ctx, a.Skills, defender.Unsafe.ID, attackLevel, firstLevel, rng),
		Removed: map[string]float64{},
	}

	left := result.Force
	for i, phase := range phases {
		phaseLevel := firstLevel
		if i > 0 {
			phaseLevel = level(phase)
		}
		removed := math.Min(left, defender.roll(ctx, phase.Skills, attacker.Unsafe.ID, phaseLevel, attackLevel, phase.Recovery, rng))
		result.Removed[phase.name] = removed
		left -= removed
		if left == 0 {
			result.StoppedBy = phase.name
			break
		}
	}

	if cfg, ok := defender.bodyConfig(ctx); ok && left > 0 {
		if result.Part = defender.hitPart(cfg, rng); result.Part != "" {
			a.land(ctx, attacker, defender, cfg, defences.Armour[result.Part], awake, left, &result, rng)
		}
	}

	result.Next = a.Interval(ctx, attacker, defender.Unsafe.ID, rng)
	return result
}
