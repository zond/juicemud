package structs

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
	"time"
)

// Attack is one way of attacking.
type Attack struct {
	// Skills are rolled together for the force of the attack.
	Skills map[string]bool
	// Damage is the damage per damage type of an unopposed blow, before
	// anything a critical hit adds and before Power stretches it.
	Damage map[string]float64
	// CriticalShare is the share of the force that must be left for the
	// hit to be critical. 0 means the attack is never critical.
	CriticalShare float64
	// CriticalDamage is what a critical hit adds per damage type, scaled
	// by its severity. An unopposed blow does Damage plus all of this,
	// and only Power makes a hit do more.
	CriticalDamage map[string]float64
	// Penetration is how many levels the attack takes off armour's
	// protection, per damage type.
	Penetration map[string]float64
	// Weapon is the item the attack is made with. Callers must not attack
	// with a broken one. It is worn by the damage the attack deals, times
	// WearFactor.
	Weapon     Gear
	WearFactor float64
	// Handling is how hard the attack is to make well, as a level. It is
	// the level of the speed roll, the power roll and the aim roll, and
	// the mark a blow's force must pass to spare the weapon.
	Handling float64
	// Sparing is the most of the wear, from 0 to 1, that a clean blow can
	// avoid. A blow no stronger than an even roll at Handling wears the
	// weapon in full. A stronger one spares it part of Sparing, by more
	// the stronger it is. 0 means the weapon wears the same for everyone,
	// as a rifle barrel does.
	Sparing float64
	// Penalty is how many levels the attack roll, the speed roll, the
	// power roll and the aim roll lose to how the weapon is held, such as
	// a two-handed sword in one hand.
	Penalty float64
	// Stance is the stance the attacker fights in.
	Stance Stance
	// Aim is how the attack is aimed at chosen body parts. The weapon type
	// gives its Challenge and Cost, the attacker its Parts and Strength.
	// The challenge names the skills. Its level counts on top of Handling.
	Aim Focus
	// Handicaps are rolled with every use of the attack, for things that
	// make it harder, such as being one of several parts attacking at
	// once. What they cost comes off the attack roll and the speed roll.
	Handicaps []Requirement
	// Effort is filled in for whoever makes the attack, from their body and
	// everything they wield and wear. See BodyConfig.Effort. It is
	// rolled with every use of the attack, normally the attacker's
	// stamina against how much work fighting is for them. No challenge
	// means the attack takes no effort.
	Effort Requirement
	// Overwork is how much of the time the attack takes is added to its
	// work, for a weapon held in fewer parts than it wants: at 1 the
	// time of the blow is added once, see Action.work.
	Overwork float64
	// Distance is how far away, in metres, the attack works best.
	Distance float64
	// Outer is how much further away than Distance, in metres, the attack
	// can still be made from. From further off no blow is struck. Inner
	// is how much closer than Distance the attack loses as much as it
	// does at that far edge. It can still be made from closer than that:
	// a weapon that cannot touch is useless, one that is cramped is only
	// bad. 0 means the server's CombatRules value.
	Outer float64
	Inner float64
	// DefencePenalty is the levels this attack takes off the defender's
	// roll in a phase, by the name of the phase, on top of
	// CombatRules.DefencePenalty. An arrow is very hard to parry, and
	// hard to dodge or block.
	DefencePenalty map[string]float64 `json:",omitempty"`
	// Missile says the attack leaves the weapon. It is then not in the
	// way of someone walking into it, see Reach, a parry of it opens
	// nobody, and warding it off is at most a second of work, see
	// Resolve.
	Missile bool
	// MovePenalty is the levels the attack loses for each metre the
	// attacker has moved since their last attack: a bow shoots badly on
	// the move. Moved is those metres, set by whoever runs the fight.
	MovePenalty float64
	Moved       float64
	// Power is the skills rolled against Handling when a blow gets
	// through, for the weight behind it: the damage is as written for an
	// even roll, more for a better one and less for a worse, see
	// CombatRules.PowerStretch. Without any nothing is rolled, and the
	// damage is as written.
	Power map[string]bool
	// Speed is the skills rolled against Handling after each attack to
	// pick the time to the next one: Pace for an even roll, less for a
	// better one and more for a worse, see CombatRules.Stretch. Without
	// any the roll counts as even.
	Speed map[string]bool
	// Pace is the time one use takes on an even roll. Kit overwrites it
	// with the pace of the weapon, see WeaponConfig.Pace. An attack with
	// none is made again at once.
	Pace SkillDuration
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
	// at full strength again. Kit overwrites it for a parry or block with
	// a share of the pace of the weapon, see WeaponConfig.Pace. Sooner
	// than that the roll is lower, so a slow weapon parries badly against
	// a fast one or against two opponents.
	// The recharge time of a skill counts instead if it is longer.
	Recovery SkillDuration
	// Overwork is like Attack.Overwork: that much of the time of a blow
	// is added to the work of warding it off when this defence is used
	// for it.
	Overwork float64
	// Gear is the item the defence is made with. A block wears it by the
	// damage it stopped. A parry costs it nothing.
	Gear
}

// Requirement is a skill an action needs without being made better by it:
// stamina to swing a sword, the knack of using two weapons at once, being
// used to the weight of mail. Someone good enough pays nothing, and nobody
// gains from being better than that.
type Requirement struct {
	// Challenge is the skill against how much of it the action needs. No
	// challenge means the action needs nothing.
	Challenge Challenge
	// Penalty is how many levels the worst roll costs. An even roll or
	// better costs none.
	Penalty float64
}

// cost rolls the requirement and returns the levels it costs this time.
func (r Requirement) cost(ctx Context, who *Object, targetID string, rng *rand.Rand) float64 {
	if !r.Challenge.HasChallenge() {
		return 0
	}
	return r.at(Quality(r.Challenge.Check(ctx, who, targetID, rng)))
}

// at is what a roll of the given quality costs.
func (r Requirement) at(quality float64) float64 {
	return r.Penalty * clumsiness(quality)
}

// clumsiness is how far a roll's quality is below even, from 0 at an even
// roll or better to 1 at the worst. It is the mirror of mastery.
func clumsiness(quality float64) float64 {
	return math.Max(0, 1-2*quality)
}

// Stance is a way of standing in a fight that trades one thing for another.
// Its modifiers are in skill levels. How much of them the fighter gets
// depends on how well they hold the stance.
type Stance struct {
	Attack, Parry, Dodge, Block float64
	// Challenge is rolled once for every attack the fighter makes and
	// once for every attack made on them, if the stance changes the
	// attack or a defence they have. Without one the modifiers apply as written.
	Challenge Challenge
	// Time is how long, in seconds, the stance takes to get into on an
	// even roll of the challenge.
	Time SkillDuration
}

// hold rolls how well the fighter holds the stance this time.
func (s Stance) hold(ctx Context, who *Object, targetID string, rng *rand.Rand) float64 {
	if !s.Challenge.HasChallenge() {
		return 0.5
	}
	return Quality(s.Challenge.Check(ctx, who, targetID, rng))
}

// attack is the levels the stance changes an attack by this time. A stance
// that does not change attacks is not rolled for one.
func (s Stance) attack(ctx Context, who *Object, targetID string, rng *rand.Rand) float64 {
	if s.Attack == 0 {
		return 0
	}
	return modifier(s.Attack, s.hold(ctx, who, targetID, rng))
}

// modifier scales a stance modifier by how well the stance is held: a bonus
// by twice the quality and a penalty by twice the rest, so that a penalty
// never becomes a bonus.
func modifier(levels, quality float64) float64 {
	if levels > 0 {
		return levels * 2 * quality
	}
	return levels * 2 * (1 - quality)
}

// defence is the stance's modifier for a defence phase.
func (s Stance) defence(phase string) float64 {
	return map[string]float64{ParryPhase: s.Parry, DodgePhase: s.Dodge, BlockPhase: s.Block}[phase]
}

// TakeTime rolls how long the fighter needs to get into the stance: no
// time on a perfect roll, and twice Time on the worst.
// Caller must hold write access to the object. rng must not be nil.
func (s Stance) TakeTime(ctx Context, who *Object, rng *rand.Rand) time.Duration {
	return time.Duration(float64(s.Time.Duration()) * 2 * (1 - s.hold(ctx, who, who.Unsafe.ID, rng)))
}

// Focus is an effort to make hits land more often on some body parts
// (aiming) or less often (protecting), paid for in levels.
type Focus struct {
	// Parts are the body parts it is about.
	Parts map[string]bool
	// Strength is how hard the fighter tries, in levels. 0 is not at all.
	Strength float64
	// Challenge is rolled with every attack, at its level plus Strength,
	// and for an aim plus the attack's Handling: a
	// harder try is harder to pull off. Without one every roll is even.
	Challenge Challenge
	// Cost is how many levels an even roll costs for each level of
	// Strength. Without a cost the focus cannot be used: nothing written
	// must not mean aiming for free.
	Cost float64
}

// roll rolls the focus once, at a level raised by harder. shift is how many
// levels it moves the hit weight of its parts by, from nothing on the worst
// roll to twice Strength on a perfect one. cost is the levels it takes off the fighter's rolls,
// from twice Strength times Cost down to nothing.
func (f Focus) roll(ctx Context, who *Object, targetID string, harder float64, rng *rand.Rand) (shift, cost float64) {
	if f.Strength <= 0 || len(f.Parts) == 0 || f.Cost <= 0 {
		return 0, 0
	}
	quality := 0.5
	if f.Challenge.HasChallenge() {
		challenge := f.Challenge
		challenge.Level += float32(f.Strength + harder)
		quality = Quality(challenge.Check(ctx, who, targetID, rng))
	}
	return modifier(f.Strength, quality), -modifier(-f.Strength*f.Cost, quality)
}

// on is the focus narrowed to its parts that the body still has to hit.
// A focus that can change nothing costs nothing: one on a head that is not
// there, or on every part there is, has no parts left.
func (f Focus) on(o *Object, cfg BodyConfig) Focus {
	if f.Strength <= 0 {
		return f
	}
	parts := make(map[string]bool, len(f.Parts))
	others := false
	for name, part := range cfg.Parts {
		if part.HitWeight <= 0 || o.severed(cfg, name) {
			continue
		}
		if f.Parts[name] {
			parts[name] = true
		} else {
			others = true
		}
	}
	if !others {
		parts = nil
	}
	f.Parts = parts
	return f
}

// shifts adds the levels the focus moves hit weights by to into, for each
// of its parts.
func (f Focus) shifts(into map[string]float64, levels float64) {
	if levels == 0 {
		return
	}
	for part := range f.Parts {
		into[part] += levels
	}
}

// handicap is how many levels the attack loses to its handicaps this time.
func (a *Attack) handicap(ctx Context, attacker *Object, targetID string, rng *rand.Rand) float64 {
	lost := 0.0
	for _, handicap := range a.Handicaps {
		lost += handicap.cost(ctx, attacker, targetID, rng)
	}
	return lost
}

// Gear is an item used in a fight and how much its condition matters. An
// item's condition is its body health. The zero Gear is no item: a bare
// hand, or something that does not wear out.
type Gear struct {
	// Item is the object in use.
	Item *Object `json:",omitempty"`
	// ConditionPenalty is how many levels a roll made with the item loses
	// when its condition is all gone, and in proportion before that.
	ConditionPenalty float64
}

// Broken reports whether the item has lost all its condition. A broken item
// cannot attack, parry, block or protect.
func (g Gear) Broken() bool {
	return g.Item != nil && g.Item.Dead()
}

// penalty is how many levels a roll made with the item loses: to its
// condition, and to having just been parried, see CombatRules.Opening.
func (g Gear) penalty(ctx Context) float64 {
	if g.Item == nil {
		return 0
	}
	penalty := g.Item.opening(ctx)
	if g.Item.Unsafe.MaxHealth > 0 {
		penalty += g.ConditionPenalty * float64(1-g.Item.Unsafe.Health/g.Item.Unsafe.MaxHealth)
	}
	return penalty
}

// wear damages the item through the normal damage rule. An item without a
// body does not wear out.
func (g Gear) wear(ctx Context, damage map[string]float64, rng *rand.Rand) {
	if g.Item == nil {
		return
	}
	if cfg, ok := g.Item.bodyConfig(ctx); ok {
		if part := g.Item.hitPart(cfg, nil, rng); part != "" {
			g.Item.takeHit(ctx, cfg, part, damage)
		}
	}
}

// scaled returns the damage amounts times a factor.
func scaled(damage map[string]float64, factor float64) map[string]float64 {
	result := make(map[string]float64, len(damage))
	for damageType, amount := range damage {
		result[damageType] = amount * factor
	}
	return result
}

// Defences are what a defender has against one attack.
type Defences struct {
	Parry Defence
	Dodge Defence
	Block Defence
	// Effort is rolled once for each blow defended against, and its cost
	// comes off every defence roll against that blow. Like Attack.Effort
	// it comes from the body and everything wielded and worn.
	Effort Requirement
	// Stance is the stance the defender fights in.
	Stance Stance
	// Protect is how the defender keeps hits off chosen body parts. The
	// body type gives its Challenge and Cost, the defender its Parts and
	// Strength. Its cost comes off every defence roll.
	Protect Focus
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
	// for each blow that reaches the layer with something it protects
	// against. Its cost comes off the
	// protection. No challenge means the armour protects at its written
	// levels for anyone.
	Use Requirement
	// Deflection is the most of a blow, from 0 to 1, that the armour can
	// turn aside without being worn by it. A use roll better than even
	// deflects part of this, and only a perfect one all of it.
	Deflection float64
	// Load is how much work the armour is to fight in. See
	// BodyConfig.Effort. An item that covers several parts is counted
	// once.
	Load float64
	// Gear is the worn item. It is worn by the damage it stopped and did
	// not deflect.
	Gear
}

// covers reports whether the layer protects against any of the damage
// types the blow still has force in.
func (a Armour) covers(forces map[string]float64) bool {
	for damageType, force := range forces {
		if _, protects := a.Protection[damageType]; protects && force > 0 {
			return true
		}
	}
	return false
}

// stops returns the force the layer takes from a blow of one damage type,
// given the quality of the wearer's use roll and the attack's penetration.
//
// Protection is full from an even use roll, and deflection only starts
// there: a wearer first learns to be protected and then to spare the armour.
func (a Armour) stops(ctx Context, damageType string, quality, penetration float64) float64 {
	level, protects := a.Protection[damageType]
	if !protects {
		return 0
	}
	return math.Pow(10, (level-a.Use.at(quality)-a.penalty(ctx)-penetration)/10) / 2
}

// deflected is the share of a blow the layer turns aside at a use roll of
// the given quality.
func (a Armour) deflected(quality float64) float64 {
	return a.Deflection * mastery(quality)
}

// mastery is how far a roll's quality is above even, from 0 at an even roll
// or worse to 1 at a perfect one. It is what spares an item wear: a user
// first learns to make the item work and then to make it last.
func mastery(quality float64) float64 {
	return math.Max(0, 2*quality-1)
}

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
	// OutOfReach is whether the attacker was too far away to strike. Then
	// nothing but Next is set.
	OutOfReach bool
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

// Interval rolls the attack's handicaps and speed skills and returns the
// time until the attacker's next attack. What the handicaps cost makes it
// longer. An attack without speed skills and with no such cost takes its
// pace. The rolls are one action, so that a skill named by a handicap and
// by the speed is used once.
// Caller must hold write access to the attacker. rng must not be nil.
func (a *Attack) Interval(ctx *Action, attacker *Object, targetID string, rng *rand.Rand) time.Duration {
	return a.interval(ctx, attacker, targetID, a.handicap(ctx, attacker, targetID, rng), rng)
}

// interval is Interval for handicaps already rolled, at a cost in levels.
func (a *Attack) interval(ctx Context, attacker *Object, targetID string, cost float64, rng *rand.Rand) time.Duration {
	speed := Challenge{Skills: a.Speed, Level: float32(a.Handling)}
	return interval(ctx, attacker, targetID, speed, a.Pace, cost+a.Penalty, rng)
}

// interval rolls a speed challenge, lowered by a cost in levels, and
// returns the pace stretched by the result: the pace itself for an even
// roll. Without a challenge nothing is rolled and the roll counts as even.
func interval(ctx Context, who *Object, targetID string, speed Challenge, pace SkillDuration, cost float64, rng *rand.Rand) time.Duration {
	score := 0.0
	if speed.HasChallenge() {
		score = speed.Check(ctx, who, targetID, rng)
	}
	return time.Duration(float64(pace.Duration()) / stretch(score-cost, ctx.ServerConfig().GetCombatRules().Stretch))
}

// Retreat is how a body backs out of a fight: step by step, each settling
// the distance to everyone who is after it, see Approach.
type Retreat struct {
	// Skills are rolled together against a pursuer's footwork when it
	// comes to a struggle, inside the reach of their weapon. If empty
	// the body cannot back out.
	Skills map[string]bool
	// Stride is how many metres further away one step inside that reach
	// can take the body, if it wins the contest outright. Out of reach
	// it runs, see Retreating.
	Stride float64
	// Distance is how far away, in metres, everyone aiming at the body
	// must be before it can leave.
	Distance float64
	// Speed is rolled to time the next step: Pace for an even roll, see
	// CombatRules.Stretch.
	Speed Challenge
	Pace  SkillDuration
}

// Interval rolls the time until the next step back.
// Caller must hold write access to who. rng must not be nil.
func (r Retreat) Interval(ctx *Action, who *Object, rng *rand.Rand) time.Duration {
	return interval(ctx, who, who.Unsafe.ID, r.Speed, r.Pace, 0, rng)
}

// Footing is how the object contests distance when it wants an opponent at
// distance, with the footwork skills of its body type. An object without a
// body, or whose body has no footwork, does not contest.
func (o *Object) Footing(ctx Context, distance float64) Footing {
	cfg, _ := o.bodyConfig(ctx)
	return Footing{Skills: cfg.Footwork, Distance: distance}
}

// Clear says an opponent at distance is far enough away for the body to
// leave.
func (r Retreat) Clear(distance float64) bool {
	return distance >= Within(r.Distance, distance)
}

// Retreating is how the object contests distance while it gets out of a
// fight, from an opponent now at distance whose weapon has the given
// reach, see Attack.Reach, and whether its body can. Inside the reach it
// backs away, and wants the opponent one stride further off than they
// are. Out of reach it turns and runs for the distance at which it can
// leave, and never towards the opponent.
func (o *Object) Retreating(ctx Context, distance, reach float64) (Footing, bool) {
	cfg, _ := o.bodyConfig(ctx)
	footing := Footing{Skills: cfg.Retreat.Skills, Reach: reach}
	alike(distance, &footing)
	if footing.pressed(distance) {
		footing.Distance = distance + cfg.Retreat.Stride
	} else {
		footing.Distance, footing.Turned = max(distance, cfg.Retreat.Distance), true
	}
	return footing, len(cfg.Retreat.Skills) > 0
}

// Footing is how a fighter contests the distance to an opponent.
type Footing struct {
	// Skills are rolled together when footwork decides. A defender
	// without any does not move. An attacker without any still
	// struggles, at level 0.
	Skills map[string]bool
	// Distance is how far away, in metres, the fighter wants the opponent.
	Distance float64
	// Effort is rolled when the fighter struggles or moves, and its cost
	// comes off their roll. The caller sets it to the effort of the
	// fighter's kit, see Defences.Effort.
	Effort Requirement
	// Reach is how far the opponent's weapon reaches, see Attack.Reach,
	// and 0 if they have none to hand. Inside it the fighter is pressed,
	// see Approach. Whoever runs the fight sets it.
	Reach float64
	// Turned says the fighter has turned their back to run, so that
	// CombatRules.BackingPace does not slow them.
	Turned bool
	// Time is how long the fighter has had to move in, see Line.Had.
	// They get no further than their
	// speed takes them in that time, so with none they stay where they
	// are. Moving or struggling can be work for all of it, see
	// Approach, so whoever runs the fight sets it.
	Time time.Duration
}

// stride is how many metres the fighter covers in the time they have had.
// Their speed and effort are rolled only if they have had any, and it is
// then work for that time.
func (f Footing) stride(act *Action, who *Object, targetID string, rng *rand.Rand) float64 {
	if f.Time <= 0 {
		return 0
	}
	act.work(who, f.Effort.Challenge.Skills, -f.Time, 0, 0)
	return who.Speed(act, targetID, f.Effort, rng) * f.Time.Seconds()
}

// backing is the share of their stride the fighter covers when moving away
// from the opponent.
func (f Footing) backing(ctx Context) float64 {
	if f.Turned {
		return 1
	}
	return ctx.ServerConfig().GetCombatRules().BackingPace
}

// pressed says the fighter is inside the reach of the opponent's weapon
// at distance.
func (f Footing) pressed(distance float64) bool {
	return f.Reach > 0 && distance <= f.Reach
}

// walk is where a fighter who sets out from one distance for another gets
// in the time they have had. One who would get further stops there.
func (f Footing) walk(act *Action, who *Object, targetID string, from, to float64, rng *rand.Rand) float64 {
	if to == from {
		return from
	}
	stride := f.stride(act, who, targetID, rng)
	if to > from {
		stride *= f.backing(act)
	}
	if stride >= math.Abs(to-from) {
		return to
	}
	return from + math.Copysign(stride, to-from)
}

// Speed is how fast bodies move under their own power. It is one server
// setting, so that fights and whatever scripts make of travel and
// sprinting can share a roll.
type Speed struct {
	// Challenge is rolled to see how fast a mover is right now. Without
	// skills the roll counts as even.
	Challenge
	// Pace is the metres per second of an even roll. A better roll is
	// faster and a worse one slower, see CombatRules.Stretch. 0 means
	// the built-in pace, so that a server which stores only the skills
	// does not stop everybody.
	Pace float64
}

// DefaultSpeed returns the speed of a server that has set none.
func DefaultSpeed() Speed {
	return Speed{Challenge: Challenge{Skills: map[string]bool{"running": true}, Level: 10}, Pace: 5.3}
}

// Speed rolls how fast the object moves right now, in metres per second.
// effort is rolled too, and what it costs comes off the speed roll:
// hurrying is work. The caller says for how long, see Action.work: the
// roll cannot know. It says so before this roll, which then finds the
// object as rested as when the hurry began.
// Caller must hold write access to the object. rng must not be nil.
func (o *Object) Speed(ctx Context, targetID string, effort Requirement, rng *rand.Rand) float64 {
	speed := ctx.ServerConfig().GetSpeed()
	score := -effort.cost(ctx, o, targetID, rng)
	if speed.HasChallenge() {
		score += speed.Check(ctx, o, targetID, rng)
	}
	return cmp.Or(speed.Pace, DefaultSpeed().Pace) * stretch(score, ctx.ServerConfig().GetCombatRules().Stretch)
}

// hair is how far apart, in metres, two distances can be and still be
// the same: a thousandth of a millimetre.
const hair = 1e-6

// Within is limit, or distance if the two are within a hair of each
// other. The rules ask whether a fighter is exactly where they want to
// be, or just inside a reach, and a distance that was measured is never
// exact: the difference of two places on a Line is a rounding error off.
// Nobody steps a hair's breadth, so whatever compares a measured distance
// with a limit reads the limit through this first, and can then compare
// exactly.
func Within(limit, distance float64) float64 {
	if math.Abs(distance-limit) < hair {
		return distance
	}
	return limit
}

// alike makes the distance and the limits of the footings exactly the
// same number wherever two of them are within a hair of each other, see
// Within. Settling a distance takes the fighters from the distance they
// are at to the ones they want and to the edges of reaches, and compares
// those with each other on the way, so all of them have to agree and not
// only each with the distance. The distance is kept as it is, and of
// two limits the earlier. A Reach of 0 means no reach and is left alone.
func alike(distance float64, footings ...*Footing) {
	seen := []float64{distance}
	for _, footing := range footings {
		limits := []*float64{&footing.Distance, &footing.Reach}
		if footing.Reach == 0 {
			limits = limits[:1]
		}
		for _, limit := range limits {
			for _, other := range seen {
				*limit = Within(*limit, other)
			}
			seen = append(seen, *limit)
		}
	}
}

// Settled is how settling a distance ended.
type Settled struct {
	// Distance is the new distance between the two, in metres.
	Distance float64
	// Attacker and Defender are the metres each moved. A struggle over
	// footwork moves only its winner.
	Attacker float64
	Defender float64
	// Shift is how far the defender ended from where they stood, in
	// metres: away from the attacker, or towards them if it is negative.
	// With Distance it says where both ended, see Line. It can be less
	// than Defender: one who closes and then backs off has moved both
	// ways, and one who keeps up with a slower opponent has not gone
	// further than they did.
	Shift float64
}

// Approach settles the distance between two fighters before an attack.
//
// If the defender does not contest, the attacker goes where they want, as
// far as their speed takes them.
//
// When both already have the distance they want, or neither has had time
// to move, nothing is rolled and nobody moves.
//
// While the distance is further or nearer than both want, or if neither
// is pressed, see Footing.Reach, nothing is in anybody's way and both
// run: see run. If they stop agreeing inside a reach, or one runs up to
// the edge of a reach that the other backs away behind, footwork decides
// for the time they have left. One who catches up to the distance they
// want keeps it for the rest of their time: the quicker keeps up.
//
// Otherwise footwork decides. Both roll, and the better roll moves the
// distance towards what that fighter wants: not at all on an even result,
// all the way on a far better one, and no further than their speed takes
// them. Moving closer inside the reach of a weapon goes slower, by
// CombatRules.ClosingPace. The defender can win, so attacking more often
// does not give control of the distance.
//
// Moving and struggling are work: each fighter who does either rolls their
// effort, and what it costs comes off their roll. It tires them for the
// time they had, as far as they have not paid for it already, see
// Action.work.
//
// Each fighter has had Footing.Time to move in.
//
// A move is part of what it is made for: act is the action of the attack
// or the step back that the distance is settled for, and the same one
// goes to Resolve. A fighter is in one place, so of their attacks only
// the main one, see MainAttack, is worth settling a distance for: the
// others are made from where that left them.
// Caller must hold write access to both objects. rng must not be nil.
func Approach(act *Action, attacker, defender *Object, mine, theirs Footing, distance float64, rng *rand.Rand) Settled {
	alike(distance, &mine, &theirs)
	// Settling is no work of its own: moving and struggling are.
	act.work(attacker, mine.Effort.Challenge.Skills, 0, 0, 0)
	act.work(defender, theirs.Effort.Challenge.Skills, 0, 0, 0)
	if len(theirs.Skills) == 0 {
		to := mine.walk(act, attacker, defender.Unsafe.ID, distance, mine.Distance, rng)
		return Settled{Distance: to, Attacker: math.Abs(to - distance)}
	}
	// Nobody struggles over a distance that neither has time to change.
	untimed := mine.Time <= 0 && theirs.Time <= 0
	if untimed || distance == mine.Distance && distance == theirs.Distance {
		return Settled{Distance: distance}
	}
	// A weapon is only in the way of someone its holder wants to keep
	// off. While the two agree which way to go, they just go.
	agree := (mine.Distance-distance)*(theirs.Distance-distance) > 0
	var ran Settled
	if agree || !mine.pressed(distance) && !theirs.pressed(distance) {
		var left float64
		if mine.Distance <= theirs.Distance {
			ran, left = run(act, attacker, defender, mine, theirs, distance, rng)
		} else {
			ran, left = run(act, defender, attacker, theirs, mine, distance, rng)
			ran.Attacker, ran.Defender = ran.Defender, ran.Attacker
			// run gives the shift of the one who backs off, here the
			// attacker. The distance changed by both shifts.
			ran.Shift = ran.Distance - distance - ran.Shift
		}
		if left == 0 {
			return ran
		}
		// They ran until a reach was in the way of one of them. Footwork
		// decides what the rest of their time is good for.
		distance = ran.Distance
		mine.Time = time.Duration(float64(mine.Time) * left)
		theirs.Time = time.Duration(float64(theirs.Time) * left)
	}
	act.work(attacker, mine.Effort.Challenge.Skills, -mine.Time, 0, 0)
	act.work(defender, theirs.Effort.Challenge.Skills, -theirs.Time, 0, 0)
	myLevel := attacker.EffectiveSkills(act, mine.Skills) - mine.Effort.cost(act, attacker, defender.Unsafe.ID, rng)
	theirLevel := defender.EffectiveSkills(act, theirs.Skills) - theirs.Effort.cost(act, defender, attacker.Unsafe.ID, rng)
	myRoll := attacker.Roll(act, mine.Skills, defender.Unsafe.ID, myLevel, theirLevel, rng)
	theirRoll := defender.Roll(act, theirs.Skills, attacker.Unsafe.ID, theirLevel, myLevel, rng)
	margin := (myRoll - theirRoll) / (myRoll + theirRoll)
	// The effort of the struggle is paid above, so moving rolls none.
	mine.Effort, theirs.Effort = Requirement{}, Requirement{}
	if margin < 0 {
		to := theirs.gain(act, defender, attacker.Unsafe.ID, distance, -margin, rng)
		return Settled{Distance: to, Attacker: ran.Attacker, Defender: ran.Defender + math.Abs(to-distance), Shift: ran.Shift + to - distance}
	}
	to := mine.gain(act, attacker, defender.Unsafe.ID, distance, margin, rng)
	return Settled{Distance: to, Attacker: ran.Attacker + math.Abs(to-distance), Defender: ran.Defender, Shift: ran.Shift}
}

// gain is where the distance ends when the fighter has won a struggle
// over it by margin.
func (f Footing) gain(act *Action, who *Object, targetID string, distance, margin float64, rng *rand.Rand) float64 {
	if f.pressed(distance) && f.Distance < distance {
		margin *= act.ServerConfig().GetCombatRules().ClosingPace
	}
	return f.walk(act, who, targetID, distance, distance+(f.Distance-distance)*margin, rng)
}

// run settles the distance when nothing but speed decides it, between one
// who wants it no longer than the other does, here the attacker, and that
// other. While the distance is further or nearer than both want, both
// move to change it. Once it is between what the two want, the first
// closes and the other backs off, and the quicker gains on the slower. It
// never passes what either wants. Where they stop agreeing inside a
// weapon's reach they stop, and so does one who closes at the edge of
// the other's reach. The share of their time they have left is then
// returned too: getting further is for footwork. Otherwise both keep
// moving for all the time they have had, also when neither gains.
// Settled.Shift is that of the other, who backs off.
func run(act *Action, closer, backer *Object, closing, backing Footing, distance float64, rng *rand.Rand) (Settled, float64) {
	in := closing.stride(act, closer, backer.Unsafe.ID, rng)
	out := backing.stride(act, backer, closer.Unsafe.ID, rng)
	// While the two agree which way to go, agreed is how far the distance
	// is from where they stop agreeing, and the steps are how far each
	// would take it.
	stepIn, stepOut, agreed, meet := in, out, distance-backing.Distance, backing.Distance
	if distance < closing.Distance {
		stepIn, stepOut, agreed, meet = -in*closing.backing(act), -out*backing.backing(act), distance-closing.Distance, closing.Distance
	}
	// used is the share of their time the two have moved for.
	m, used := Settled{Distance: distance}, 0.0
	if together := stepIn + stepOut; agreed*together > 0 {
		used = min(1, agreed/together)
		m.Attacker, m.Defender, m.Shift = used*math.Abs(stepIn), used*math.Abs(stepOut), -used*stepOut
		if used == 1 {
			m.Distance -= together
			return m, 0
		}
		m.Distance, in, out = meet, in*(1-used), out*(1-used)
	}
	if m.Distance < closing.Distance || m.Distance > backing.Distance || closing.Distance == backing.Distance {
		return m, 0
	}
	if closing.pressed(m.Distance) || backing.pressed(m.Distance) {
		return m, 1 - used
	}
	out *= backing.backing(act)
	if gain := in - out; closing.Reach > closing.Distance && gain > m.Distance-closing.Reach {
		chased := (m.Distance - closing.Reach) / gain
		m.Attacker, m.Defender, m.Shift = m.Attacker+chased*in, m.Defender+chased*out, m.Shift+chased*out
		m.Distance = closing.Reach
		return m, (1 - used) * (1 - chased)
	}
	m.Attacker, m.Defender = m.Attacker+in, m.Defender+out
	// One who would get further than they want keeps their distance
	// instead, and so goes no further than the other lets them.
	m.Shift += min(out, backing.Distance-m.Distance+in)
	m.Distance = max(closing.Distance, min(backing.Distance, m.Distance+out-in))
	return m, 0
}

// offDistance is how wrong distance is for the attack: 0 at its best
// distance, 1 at the far edge of its reach and as far inside as Inner.
// A side with no band, on the attack or in the rules, is never wrong: a
// server that sets the rule to nothing has turned that side off.
func (a *Attack) offDistance(rules CombatRules, distance float64) float64 {
	off, band := distance-a.Distance, cmp.Or(a.Outer, rules.Outer)
	if off < 0 {
		off, band = -off, cmp.Or(a.Inner, rules.Inner)
	}
	if band <= 0 {
		return 0
	}
	return off / band
}

// power rolls the weight behind a blow that got through, and returns what
// its damage is multiplied by. What the weapon loses in too few hands
// comes off the roll, as it does off every roll made with the weapon.
func (a *Attack) power(ctx Context, attacker *Object, targetID string, rng *rand.Rand) float64 {
	if len(a.Power) == 0 {
		return 1
	}
	challenge := Challenge{Skills: a.Power, Level: float32(a.Handling)}
	return stretch(challenge.Check(ctx, attacker, targetID, rng)-a.Penalty, ctx.ServerConfig().GetCombatRules().PowerStretch)
}

// Range is the furthest distance, in metres, the attack can be made
// from. With no outer band, on the attack or in the rules, there is no
// such limit.
func (a *Attack) Range(ctx Context) float64 {
	outer := cmp.Or(a.Outer, ctx.ServerConfig().GetCombatRules().Outer)
	if outer <= 0 {
		return math.Inf(1)
	}
	return a.Distance + outer
}

// Reaches says the attack can be made from distance.
func (a *Attack) Reaches(ctx Context, distance float64) bool {
	return distance <= Within(a.Range(ctx), distance)
}

// Reach is how far away, in metres, the attack is in the way of someone
// who wants to get closer: its Range, and nowhere for a missile. Getting
// around it takes footwork: whoever runs the fight sets Footing.Reach
// from this.
func (a *Attack) Reach(ctx Context) float64 {
	if a.Missile {
		return 0
	}
	return a.Range(ctx)
}

// distancePenalty is the levels an attack loses when made from distance.
// It grows with the square of how wrong the distance is, so that a weapon
// has a band it works well in and falls off quickly outside it.
func (a *Attack) distancePenalty(rules CombatRules, distance float64) float64 {
	off := a.offDistance(rules, distance)
	return rules.EdgePenalty * off * off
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
	reached := false
	for _, layer := range layers {
		// A layer is a phase: one that is broken, or that can stop
		// nothing of what is left of the blow, is not rolled.
		if layer.Broken() || !layer.covers(forces) {
			continue
		}
		reached = true
		// Using armour well is turning to meet the blow with it, which
		// nobody does unconscious.
		quality := 0.0
		if !layer.Use.Challenge.HasChallenge() {
			quality = 0.5
		} else if awake {
			quality = Quality(layer.Use.Challenge.Check(ctx, defender, attacker.Unsafe.ID, rng))
		}
		stopped := make(map[string]float64, len(forces))
		for damageType, force := range forces {
			forces[damageType] = math.Max(0, force-layer.stops(ctx, damageType, quality, a.Penetration[damageType]))
			stopped[damageType] = written * (force - forces[damageType]) / result.Force * (1 - layer.deflected(quality))
		}
		layer.wear(ctx, stopped, rng)
	}
	through := 0.0
	for _, force := range forces {
		through += force
	}
	if reached {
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
	power := a.power(ctx, attacker, defender.Unsafe.ID, rng)
	for damageType := range landed {
		landed[damageType] *= power
	}
	result.Damage, result.Severed = defender.takeHit(ctx, cfg, result.Part, landed)
	if !defender.Dead() {
		result.Bleeding = defender.openWound(ctx, cfg, result.Part, landed, result.Severed, rng)
	}
	a.wearWeapon(ctx, result.Force, result.Damage, rng)
}

// wearWeapon wears the attack's weapon by the damage it dealt. A blow of
// more force than an even roll at the attack's handling level spares it.
// The level does not roll: like armour's protection it counts as its
// average, half of the most it could roll.
//
// force is the blow's before any defence, so everything that weakens the
// attack makes it harder on the weapon, the weapon's own bad condition
// included: a notched blade cuts less cleanly and wears faster.
func (a *Attack) wearWeapon(ctx Context, force float64, dealt map[string]float64, rng *rand.Rand) {
	if a.Weapon.Item == nil || a.WearFactor <= 0 {
		return
	}
	mark := math.Pow(10, a.Handling/10) / 2
	spared := a.Sparing * mastery(force/(force+mark))
	a.Weapon.wear(ctx, scaled(dealt, a.WearFactor*(1-spared)), rng)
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
// defender has only its dodge bonus and its armour, worn badly. Items named
// as Gear lose condition, and a broken one does nothing.
// distance is how far apart the two are, see Approach; away from the
// attack's best distance the attack is weaker, and beyond its reach it is
// not made: nothing is rolled, so that it uses and trains no skill of
// either fighter, and it comes due again after its pace.
// The whole of it is one action, see Act: a skill that several of its
// rolls name is used once by each fighter. act is the action the
// distance was settled in, if it was settled for this attack, see
// Approach.
// It knows nothing about queues or clocks beyond ctx.Now(), so a server and
// a simulation can both call it.
// Caller must hold write access to both objects. rng must not be nil.
func (a *Attack) Resolve(act *Action, attacker, defender *Object, defences Defences, distance float64, rng *rand.Rand) AttackResult {
	rules := act.ServerConfig().GetCombatRules()
	if !a.Reaches(act, distance) {
		return AttackResult{OutOfReach: true, Next: a.Pace.Duration()}
	}
	defender.SettleBody(act)
	cfg, hasBody := defender.bodyConfig(act)
	aim := a.Aim.on(defender, cfg)
	defences.Protect = defences.Protect.on(defender, cfg)
	awake := !defender.Unconscious(act)
	if !awake {
		defences = Defences{Dodge: Defence{Bonus: defences.Dodge.Bonus}, Armour: defences.Armour}
	}
	// The defender's stance is rolled after the attacker's rolls, so it is
	// set below and read by level only after that.
	guard, protectCost := 0.5, 0.0
	type phase struct {
		name string
		Defence
	}
	var phases []phase
	if len(defences.Parry.Skills) > 0 && !defences.Parry.Broken() {
		phases = append(phases, phase{ParryPhase, defences.Parry})
	}
	// A body that cannot dodge still gets its bonus: a crate is small or large.
	phases = append(phases, phase{DodgePhase, defences.Dodge})
	if len(defences.Block.Skills) > 0 && !defences.Block.Broken() {
		phases = append(phases, phase{BlockPhase, defences.Block})
	}
	// Defending against one blow is one effort, however many defences it
	// takes. It is set below, with the defender's other rolls.
	tired, overworked := 0.0, 0.0
	level := func(p phase) float64 {
		overworked += p.Overwork
		open := 0.0
		if p.name == DodgePhase && awake {
			open = defender.opening(act)
		}
		return p.Bonus + modifier(defences.Stance.defence(p.name), guard) - protectCost - rules.DefencePenalty - a.DefencePenalty[p.name] - p.penalty(act) - tired - open + defender.effectiveSkills(act, p.Skills, p.Recovery)
	}

	// Later phases are levelled only when reached: a level that is not
	// rolled would forget the skill without using it. The first phase is
	// always reached, and its level is what the attack skills learn
	// against, unless an earlier roll of the attacker named them.
	handicapped := a.handicap(act, attacker, defender.Unsafe.ID, rng)
	attackLevel := attacker.EffectiveSkills(act, a.Skills) - a.distancePenalty(rules, distance) - a.MovePenalty*a.Moved - a.Penalty - a.Weapon.penalty(act) - handicapped - a.Effort.cost(act, attacker, defender.Unsafe.ID, rng) +
		a.Stance.attack(act, attacker, defender.Unsafe.ID, rng)
	aimed, aimCost := aim.roll(act, attacker, defender.Unsafe.ID, a.Handling+a.Penalty, rng)
	attackLevel -= aimCost
	// A stance that changes none of the defences the defender has is
	// not rolled for the blow.
	if slices.ContainsFunc(phases, func(p phase) bool { return defences.Stance.defence(p.name) != 0 }) {
		guard = defences.Stance.hold(act, defender, attacker.Unsafe.ID, rng)
	}
	var protected float64
	protected, protectCost = defences.Protect.roll(act, defender, attacker.Unsafe.ID, 0, rng)
	tired = defences.Effort.cost(act, defender, attacker.Unsafe.ID, rng)
	shifts := map[string]float64{}
	aim.shifts(shifts, aimed)
	defences.Protect.shifts(shifts, -protected)
	firstLevel := level(phases[0])
	result := AttackResult{
		Force:   attacker.Roll(act, a.Skills, defender.Unsafe.ID, attackLevel, firstLevel, rng),
		Removed: map[string]float64{},
	}

	left := result.Force
	for i, phase := range phases {
		phaseLevel := firstLevel
		if i > 0 {
			phaseLevel = level(phase)
		}
		removed := math.Min(left, defender.roll(act, phase.Skills, attacker.Unsafe.ID, phaseLevel, attackLevel, phase.Recovery, rng))
		result.Removed[phase.name] = removed
		if phase.name == BlockPhase {
			phase.wear(act, scaled(a.Damage, removed/result.Force), rng)
		}
		left -= removed
		if left == 0 {
			result.StoppedBy = phase.name
			break
		}
	}

	if hasBody && left > 0 {
		if result.Part = defender.hitPart(cfg, shifts, rng); result.Part != "" {
			a.land(act, attacker, defender, cfg, defences.Armour[result.Part], awake, left, &result, rng)
		}
	}

	result.Next = a.interval(act, attacker, defender.Unsafe.ID, handicapped, rng)
	// The blow keeps both at work until the attacker can strike again.
	// A missile presses nobody, and the time is the shooter's own to
	// reload: warding it off is the work of a moment, no more than the
	// second of a roll that says nothing.
	warding := result.Next
	if a.Missile {
		warding = min(warding, time.Second)
	}
	act.work(attacker, a.Effort.Challenge.Skills, 0, result.Next, a.Overwork)
	act.work(defender, defences.Effort.Challenge.Skills, 0, warding, overworked)
	// A parry opens the attacker by knocking the weapon they hold out of
	// line. A missile has left their hands.
	if result.StoppedBy == ParryPhase && !a.Missile {
		until := Stamp(act.Now().Add(result.Next)).Uint64()
		attacker.open(until)
		if a.Weapon.Item != nil {
			a.Weapon.Item.open(until)
		}
	}
	return result
}

// Opened is the ID of the effect on a fighter whose blow was parried, and
// on the weapon they struck with. It has no effect type: it only marks
// the time, and CombatRules.Opening says what it costs.
const Opened = "opened"

// open marks the object as open until the given time. A mark already
// there that lasts longer is kept: openings do not add up.
func (o *Object) open(until uint64) {
	if o.Unsafe.Effects[Opened].ExpiresAt >= until {
		return
	}
	if o.Unsafe.Effects == nil {
		o.Unsafe.Effects = map[string]Effect{}
	}
	o.Unsafe.Effects[Opened] = Effect{ExpiresAt: until}
}

// opening is how many levels the object loses to having been parried.
func (o *Object) opening(ctx Context) float64 {
	if o.Unsafe.Effects[Opened].ExpiresAt <= Stamp(ctx.Now()).Uint64() {
		return 0
	}
	return ctx.ServerConfig().GetCombatRules().Opening
}
