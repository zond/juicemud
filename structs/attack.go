package structs

import (
	"cmp"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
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
	// Weapon is the item the attack is made with, or the part a natural
	// weapon is on. Callers must not attack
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
	// a two-handed sword in one hand, and to hurt legs.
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
	// Resolve. An attack that is Thrown is a missile too, whatever this
	// says.
	Missile bool
	// MovePenalty is the levels the attack loses for each metre the
	// attacker has moved since their last attack: a bow shoots badly on
	// the move. Moved is those metres, which a Fight counts.
	MovePenalty float64
	Moved       float64
	// Power is the skills rolled against Handling when a blow gets
	// through, for the weight behind it: the damage is as written for an
	// even roll, more for a better one and less for a worse, see
	// CombatRules.PowerStretch. Without any nothing is rolled, and the
	// damage is as written.
	Power map[string]bool
	// Speed is the skills rolled against Handling when a blow begins, for
	// the time it takes to land: Pace for an even roll, less for a
	// better one and more for a worse, see CombatRules.Stretch. Without
	// any the roll counts as even.
	Speed map[string]bool
	// Pace is the time one use takes on an even roll. Kit overwrites it
	// with the pace of the weapon, see WeaponConfig.Pace. An attack with
	// none is made again at once.
	Pace SkillDuration
	// Hold makes the attack one that holds instead of hurting, see Hold.
	Hold Hold
	// Thrown says the weapon itself is what flies, as a net, bolas or a
	// javelin, and not something that leaves it, as the arrow of a bow.
	// The engine does not keep
	// what is in a hand, see Object.Kit: when a blow with such an attack
	// has been resolved, whether it fell short, was stopped or landed,
	// the caller must take the item out of the hand it was in.
	Thrown bool
}

// missile says the attack flies: something leaves the weapon, or the
// weapon the hand.
func (a *Attack) missile() bool {
	return a.Missile || a.Thrown
}

// Hold is what an attack does that holds whoever it lands on instead of
// hurting them: a net, bolas, a grip. Such an attack is not parried or
// blocked and armour does nothing against it. It is dodged, and warded
// off with the skills it names. Nothing is aimed or protected, and none
// of its written damage is done. One that takes hold at a strength
// above the attack's CriticalShare also hurts, as a joint lock does: it
// does the attack's CriticalDamage by how far above, as a critical hit
// does, to a part picked by hit weight and whatever armour is on it.
//
// A hand or an item that holds somebody can hold on or let go. Taking
// hold again while the hold lasts is holding on: the hold is then as
// strong as the stronger of the two and lasts as long as the longer,
// and one that fails leaves it as it was. Any other attack made with
// it on the one it holds lets go first, see Gear.LetGo: nobody punches
// with the hand they hold with. A hold of another effect type is
// another attack, so a hand or an item has one hold on somebody at
// most.
type Hold struct {
	// Effect names the effect type the defender gets, see
	// ServerConfig.GetEffect. Without one the attack does not hold. With
	// one that is not known the attack is still one that holds, and
	// never takes hold.
	Effect string
	// Time is how long the effect lasts. A hold for no time never takes
	// hold.
	Time SkillDuration
	// Ward is the skills the defender wards the hold off with: a parry
	// made with the body instead of a weapon. It is rolled where the
	// parry would be and counts as one, so it opens the holder as a
	// parry does. It recovers as its skills recharge, and no weapon in
	// the hand and no hurt hand makes it better or worse. Effort lowers
	// it like every defence. Without any the hold can only be dodged,
	// as a thrown net.
	Ward map[string]bool
	// Holder names the effect type the attacker gets for as long and as
	// strongly as the defender gets Effect: one who holds somebody has
	// their hands full with it. What it takes off their defences, see
	// EffectConfig.Defence, does not count against the one they hold.
	// Without one, or with one that is not known, holding costs the
	// holder nothing. Nor does it for a missile or what is thrown,
	// whatever is named here: a net in the air holds by itself.
	Holder string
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
	// Gear is the item the defence is made with, or the part a natural
	// weapon is on. A block wears it by the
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
	return r.at(r.Challenge.quality(ctx, who, targetID, rng))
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
	return s.Challenge.quality(ctx, who, targetID, rng)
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
	challenge := f.Challenge
	challenge.Level += float32(f.Strength + harder)
	quality := challenge.quality(ctx, who, targetID, rng)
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

// Gear is what a fighter fights with and how much its condition matters:
// an item, whose condition is its body health, or the body part a
// natural weapon is on. The zero Gear is neither, such as a dodge.
type Gear struct {
	// Item is the object in use.
	Item *Object `json:",omitempty"`
	// Part is the body part a natural weapon is on. That part is what
	// holds it, and stands in for the item it does not have.
	Part string `json:",omitempty"`
	// ConditionPenalty is how many levels a roll made with the item loses
	// when its condition is all gone, and in proportion before that.
	ConditionPenalty float64
}

// Broken reports whether the item has lost all its condition. A broken item
// cannot attack, parry, block or protect.
func (g Gear) Broken() bool {
	return g.Item != nil && g.Item.Dead()
}

// penalty is how many levels a defence the holder makes with the gear
// loses: to its condition, and to having just been parried, see
// CombatRules.Opening.
func (g Gear) penalty(ctx Context, holder *Object) float64 {
	on, mark := g.opened(holder)
	if on == nil {
		return 0
	}
	return on.opening(ctx, mark) + g.worn()
}

// opened is where an opening of the gear is marked: on the item, or for a
// natural weapon on its holder, under the part it is on. Gear that is
// neither has no opening of its own.
func (g Gear) opened(holder *Object) (on *Object, mark string) {
	switch {
	case g.Item != nil:
		return g.Item, Opened
	case g.Part != "":
		return holder, Opened + "/" + g.Part
	}
	return nil, ""
}

// worn is how many levels a roll made with the item loses to its
// condition.
func (g Gear) worn() float64 {
	if g.Item == nil || g.Item.Unsafe.MaxHealth <= 0 {
		return 0
	}
	return g.ConditionPenalty * float64(1-g.Item.Unsafe.Health/g.Item.Unsafe.MaxHealth)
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
	// Side is how far round the defender the blow comes from, in radians
	// from straight in front of them, and 0 for one who faces no way.
	// From the side or behind it is harder to parry, dodge and block,
	// see CombatRules.BehindPenalty. A Fight sets it for each blow, see
	// Side.
	Side float64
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
func (a Armour) stops(damageType string, quality, penetration float64) float64 {
	level, protects := a.Protection[damageType]
	if !protects {
		return 0
	}
	return math.Pow(10, (level-a.Use.at(quality)-a.worn()-penetration)/10) / 2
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
	// phase that was skipped or never reached has no entry. What the
	// warding off of a hold took, see Hold.Ward, is under ParryPhase.
	Removed map[string]float64
	// StoppedBy is the phase that left nothing of the force, or empty if the
	// attack got through.
	StoppedBy string
	// Part is the body part the attack landed on or was stopped by the
	// armour of. It is empty if a defence stopped the attack or the
	// defender cannot be hurt, and for a hold that only holds.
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
	// Held is the strength of the hold the attack took on the defender,
	// see Hold: the share of its force that was left. The defender may
	// be held more firmly than that by an earlier one. 0 if it took none,
	// which is also so when the hold is for no time or names an effect
	// type nobody knows.
	Held float64
	// OutOfReach is whether the blow fell short: the target was too far
	// away when it landed. Then nothing else is set.
	OutOfReach bool
}

// Quality squeezes a score in levels, as returned by Challenge.Check, into a
// number from 0 to 1. An even result gives 0.5 and ten levels better gives
// about 0.91. It is the winning side's share of the two rolls, so it needs no
// tuning constant.
func Quality(score float64) float64 {
	return 1 / (1 + math.Pow(10, -score/10))
}

// Blow is an attack that has begun and not yet landed, see Attack.Begin.
// A Fight keeps it until the blow lands and hands it to Attack.Resolve,
// see Swing.
type Blow struct {
	// Took is the time from the start of the blow until it lands.
	Took time.Duration
	// Handicap is what the attack's handicaps cost it, in levels, as
	// rolled when it began: it is a clumsier blow all the way.
	Handicap float64
	// Effort is what the attacker's tiredness costs the blow, in levels,
	// as rolled when it began.
	Effort float64
}

// Begin starts a blow: it rolls the attack's handicaps and speed skills,
// and returns how long the blow takes to land. What the handicaps cost
// makes it longer. An attack without speed skills and with no such cost
// takes its pace: the pace itself for an even roll. The rolls are one
// action, so that a skill named by a handicap and by the speed is used
// once. A blow begun in the instant the last one with the weapon landed
// is begun in the action of that landing: a skill named for the attack
// and for its speed would otherwise be spent when the next blow begins.
//
// The blow is the attacker's work from now until it lands, and is paid
// for here. A skill remembers only the end of the work it has paid for,
// see Action.work, so all work is said ahead: paid for when it landed,
// a blow would be written off by any move made while it was on its way.
//
// A blow is begun when the weapon is free and the target in reach, see
// Attack.Reaches: nobody swings at someone they cannot touch. It lands
// when its time is up, wherever the target is by then, see
// Attack.Resolve, unless it is given up, which a Fight does: a blow of
// one who passes out, flees, takes another weapon or target, or can no
// longer attack with the part or the weapon.
// Caller must hold write access to the attacker. rng must not be nil.
func (a *Attack) Begin(act *Action, attacker *Object, targetID string, rng *rand.Rand) Blow {
	blow := Blow{Handicap: a.handicap(act, attacker, targetID, rng)}
	score := 0.0
	if speed := (Challenge{Skills: a.Speed, Level: float32(a.Handling)}); speed.HasChallenge() {
		score = speed.check(act, attacker, targetID, rng)
	}
	blow.Took = time.Duration(float64(a.Pace.Duration()) / stretch(score-blow.Handicap-a.Penalty, act.ServerConfig().GetCombatRules().Stretch))
	blow.Effort = a.Effort.cost(act, attacker, targetID, rng)
	act.work(attacker, a.Effort.Challenge.Skills, blow.Took, a.Overwork)
	return blow
}

// Footing is how the object contests distance when it wants an opponent at
// distance, with the footwork skills and the stride of its body type. An
// object without a body, or whose body has no footwork, has no skills to
// roll.
func (o *Object) Footing(ctx Context, distance float64) Footing {
	cfg, _ := o.bodyConfig(ctx)
	return Footing{Skills: cfg.Footwork, Distance: distance, Stride: cfg.Stride}
}

// Retreating is how the object contests distance while it gets out of a
// fight, from an opponent now at distance whose weapon has the given
// reach, see Attack.Reach. It wants the opponent margin metres beyond
// the reach. Inside the reach it wants a stride beyond it at the
// least: getting away takes footwork there, see Plane.Move, and a win
// is then a share of a whole stride however small the margin. Out of
// the reach the object turns and runs. Clear of the opponent, see
// Clear, it wants them no nearer than they are. The margin is how much
// room whoever runs the fight wants between the two before the object
// is free to go, see Fighter.Margin. The reach is 0 for an opponent who
// aims no weapon in the hand at the object, or flees too: they hold
// nobody. Which way it goes from several a Fight says, see Escape. It
// does not say whether the object can move, see Object.Mobile: one
// that cannot does not get away.
func (o *Object) Retreating(ctx Context, distance, reach, margin float64) Footing {
	footing := o.Footing(ctx, distance)
	footing.Reach, footing.Flees = reach, true
	alike(distance, &footing)
	if !Clear(distance, reach, margin) {
		room := margin
		if footing.pressed(distance) {
			room = max(margin, footing.stride())
		}
		footing.Distance = Within(reach+room, distance)
	}
	return footing
}

// Footing is how a fighter contests the distance to an opponent.
type Footing struct {
	// Skills are rolled together when footwork decides. A fighter
	// without any rolls at level 0, as for any skill they lack.
	Skills map[string]bool
	// Distance is how far away, in metres, the fighter wants the opponent.
	Distance float64
	// Stride is how many metres the fighter can win in one footwork
	// struggle, see BodyConfig.Stride. With none it is DefaultStride.
	Stride float64
	// Effort is rolled when the fighter struggles or moves, and its cost
	// comes off their roll. A Fight sets it to the effort of the
	// fighter's kit, see Defences.Effort.
	Effort Requirement
	// Reach is how far the opponent's weapon reaches, see Attack.Reach,
	// and 0 if they have none to hand. Inside it the fighter is pressed,
	// see Plane.Move. A Fight sets it.
	Reach float64
	// Flees says the fighter is getting out of the fight. One who flees
	// does not attack, so their own weapon is in nobody's way.
	Flees bool
	// Turn is how far round the opponent the fighter wants to get, in
	// radians anticlockwise from where they are, and 0 if the opponent
	// is all they move for. One who flees and wants to be further off
	// goes that far round from straight away from the opponent, in
	// reach and out of it, unless they lose a footwork struggle: then
	// they give ground straight back. Their turn must be no more than
	// a quarter either way, as Escape gives it: further round leads
	// back towards the opponent. Any other walks round the opponent to
	// there. See Plane.Move. A Fight sets it, see Flank and Escape.
	Turn float64
}

// DefaultStride is the Footing.Stride, in metres, of a fighter who names
// none: a person's.
const DefaultStride = 2.0

// stride is the Footing.Stride the fighter has, named or not.
func (f Footing) stride() float64 {
	return cmp.Or(f.Stride, DefaultStride)
}

// pressed says the fighter is inside the reach of the opponent's weapon
// at distance.
func (f Footing) pressed(distance float64) bool {
	return f.Reach > 0 && distance <= f.Reach
}

// beyond is the nearest distance that is out of a reach: at the edge
// of a reach one is still in it, so it is the first distance that is
// not taken for the edge, see Within.
func beyond(reach float64) float64 {
	return reach + 2*hair
}

// edge is the distance at which movement must be looked at again for
// the reach, with the opponent now at distance. One who flees turns to
// run as they get out of the reach, see Turned, so from inside it is
// looked at beyond the reach.
func (f Footing) edge(distance float64) float64 {
	if f.Flees && f.pressed(distance) {
		return beyond(f.Reach)
	}
	return f.Reach
}

// Turned says one who flees has turned their back to run, with the
// opponent at distance: they do once the opponent's weapon no longer
// reaches them. CombatRules.BackingPace then does not slow them.
func (f Footing) Turned(distance float64) bool {
	return f.Flees && !f.pressed(distance)
}

// Clear says one who flees is free to go as far as one opponent is
// concerned, who is now at distance and whose weapon has the given
// reach: out of the reach and margin metres beyond, see
// Object.Retreating. An opponent with no reach holds nobody, as one who
// only shoots: the fighter is clear of them anywhere. A Fight asks it of
// everyone who aims at the fighter, see Fight.Holding, and has them run
// from one they are not clear of.
func Clear(distance, reach, margin float64) bool {
	return reach <= 0 || distance > Within(reach, distance) && distance >= Within(reach+margin, distance)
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
// roll cannot know. Hurt legs and effects that slow the object take
// their share off it, see Object.Slowed. It does not say whether the
// object can move at all, see Object.Mobile.
// Caller must hold write access to the object. rng must not be nil.
func (o *Object) Speed(ctx Context, targetID string, effort Requirement, rng *rand.Rand) float64 {
	left, _ := o.Slowed(ctx)
	speed := ctx.ServerConfig().GetSpeed()
	score := -effort.cost(ctx, o, targetID, rng)
	if speed.HasChallenge() {
		score += speed.check(ctx, o, targetID, rng)
	}
	return cmp.Or(speed.Pace, DefaultSpeed().Pace) * stretch(score, ctx.ServerConfig().GetCombatRules().Stretch) * left
}

// Slowed is the share of its speed the object has left right now: 1
// for one that nothing slows, and 0 for one that cannot move, who is
// not Mobile. The parts that carry its body leave it the share of
// their use that they still give, see BodyConfig.NeedsCarrying, so a
// body type with no such part has no speed. Each effect type that
// slows takes its share off what is left, see EffectConfig.Slows. An
// object without a body has no legs to lose.
// until is the first time an effect that slows it ends, and no time if
// none does: whoever moves the object looks at it again then, see
// Plane.Slow.
// What the parts give changes by degrees as they heal, so whoever keeps
// the share does not compare it with what it is later to find a change:
// a change that happens at once is found by asking before and after
// what makes it.
func (o *Object) Slowed(ctx Context) (left float64, until time.Time) {
	left = 1
	if cfg, ok := o.bodyConfig(ctx); ok {
		left, _ = o.carried(cfg)
	}
	if len(o.Unsafe.Effects) == 0 {
		return left, time.Time{}
	}
	strongest := o.strongest(ctx, "")
	// In sorted order: the last digit of a product depends on the
	// order, and a caller compares what it gets with what it got.
	for _, configID := range slices.Sorted(maps.Keys(strongest)) {
		cfg, _ := ctx.ServerConfig().GetEffect(configID)
		left *= 1 - max(0, min(1, cfg.Slows*strongest[configID]))
	}
	now, first := Stamp(ctx.Now()).Uint64(), uint64(0)
	for _, effect := range o.Unsafe.Effects {
		cfg, _ := ctx.ServerConfig().GetEffect(effect.ConfigID)
		if effect.over(now) || cfg.Slows <= 0 || effect.Strength <= 0 || effect.ExpiresAt == 0 {
			continue
		}
		if first == 0 || effect.ExpiresAt < first {
			first = effect.ExpiresAt
		}
	}
	if first != 0 {
		until = Timestamp(first).Time()
	}
	return left, until
}

// strongest is the strength of each effect type that is on the object
// right now. With the ID of an object in against, the effects that
// spare that object are left out, see Effect.Spares.
// Effects of one type do not add up, whoever put them there: one held
// by two is held as fast as the firmer of them holds, and when that one
// lets go, as fast as the other. No strength is read as above 1,
// however it was stored: everything that goes by the strength of an
// effect reads it here.
func (o *Object) strongest(ctx Context, against string) map[string]float64 {
	if len(o.Unsafe.Effects) == 0 {
		return nil
	}
	now := Stamp(ctx.Now()).Uint64()
	result := map[string]float64{}
	for _, effect := range o.Unsafe.Effects {
		if effect.ConfigID != "" && !effect.over(now) && (against == "" || effect.Spares != against) {
			result[effect.ConfigID] = max(result[effect.ConfigID], min(1, float64(effect.Strength)))
		}
	}
	return result
}

// hampered is how many levels the effects on the object take off
// something: levels says how many an effect type takes, by its name
// and what it is, see EffectConfig.Attack and EffectConfig.Defence.
// The effects that spare the object with the ID in against are left
// out. Effect types add up.
func (o *Object) hampered(ctx Context, against string, levels func(string, EffectConfig) float64) float64 {
	lost := 0.0
	strongest := o.strongest(ctx, against)
	// In sorted order, so that the same effects always cost the same
	// to the last digit.
	for _, configID := range slices.Sorted(maps.Keys(strongest)) {
		cfg, _ := ctx.ServerConfig().GetEffect(configID)
		lost += max(0, levels(configID, cfg)) * strongest[configID]
	}
	return lost
}

// forget removes the effects on the object that have run out by now.
// It is done whenever its skills are read and whenever a hold is put on
// it, so that what never rolls a skill does not gather every hold that
// was ever on it.
func (o *Object) forget(now uint64) {
	if len(o.Unsafe.Effects) == 0 {
		return
	}
	maps.DeleteFunc(o.Unsafe.Effects, func(_ string, effect Effect) bool { return effect.over(now) })
}

// hair is how far apart, in metres, two distances can be and still be
// the same: a thousandth of a millimetre.
const hair = 1e-6

// Within is limit, or distance if the two are within a hair of each
// other. The rules ask whether a fighter is exactly where they want to
// be, or just inside a reach, and a distance that was measured is never
// exact: what lies between two places on a Plane is a rounding error off.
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
// Within. Moving takes fighters from the distance they are at to the
// ones they want and to the edges of reaches, and those are compared
// with each other too, so all of them have to agree and not only each
// with the distance. The distance is kept as it is, and of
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
// its damage is multiplied by. What the weapon loses in too few hands and
// on hurt legs comes off the roll, as it does off every roll made with the
// weapon.
func (a *Attack) power(ctx Context, attacker *Object, targetID string, rng *rand.Rand) float64 {
	if len(a.Power) == 0 {
		return 1
	}
	challenge := Challenge{Skills: a.Power, Level: float32(a.Handling)}
	return stretch(challenge.check(ctx, attacker, targetID, rng)-a.Penalty, ctx.ServerConfig().GetCombatRules().PowerStretch)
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
// around it takes footwork: Footing.Reach is set from this.
func (a *Attack) Reach(ctx Context) float64 {
	if a.missile() {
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
		if awake || !layer.Use.Challenge.HasChallenge() {
			quality = layer.Use.Challenge.quality(ctx, defender, attacker.Unsafe.ID, rng)
		}
		stopped := make(map[string]float64, len(forces))
		for damageType, force := range forces {
			forces[damageType] = math.Max(0, force-layer.stops(damageType, quality, a.Penetration[damageType]))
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
// how far above the attack's critical share it came, from 0 to 1. A
// critical share of 1 or more is never reached, and no hit is more
// critical than 1: the sums of a blow's force can round to a hair above
// all of it.
func (a *Attack) severity(share float64) float64 {
	if a.CriticalShare <= 0 || a.CriticalShare >= 1 || share <= a.CriticalShare {
		return 0
	}
	return min(1, (share-a.CriticalShare)/(1-a.CriticalShare))
}

// Resolve works out one attack and applies its damage to the defender. The
// force of the attack is worn down by parry, dodge and block in turn, and
// what is left decides the share of the written damage that lands, on a
// body part picked by hit weight. The hit may cut the part off and open a
// wound, and a clean enough hit is critical: it does extra damage. Armour on
// the part takes its share of the force first, and may stop the attack.
// A defender without a body type or health takes no damage. A defender who
// is unconscious, or dead by the time the blow lands, has only its dodge
// bonus and its armour, worn badly. Items named
// as Gear lose condition, and a broken one does nothing.
// An attack that holds, see Hold, is worn down by the warding off it
// names and by dodge only, and what is left of its force is how
// strongly it holds the defender. Nothing is hit and nothing damaged
// unless it holds firmly enough to hurt.
// blow is the blow that lands now, as Attack.Begin started it. The
// attacker paid for it there. Warding it off is as much work for the
// defender, said from now on like all work, see Attack.Begin.
// distance is how far apart the two are now, see Plane.Distance. Away
// from the attack's best distance the attack is weaker. If the defender
// has got beyond its reach since the blow began, it falls short: the
// attacker has swung all the same, so their attack skills are rolled,
// and the defender rolls nothing.
// The whole of it is one action, see Act: a skill that several of its
// rolls name is used once by each fighter.
// It knows nothing about queues or clocks beyond ctx.Now(), so a server and
// a simulation can both call it.
// Caller must hold write access to both objects. rng must not be nil.
func (a *Attack) Resolve(act *Action, attacker, defender *Object, defences Defences, blow Blow, distance float64, rng *rand.Rand) AttackResult {
	rules := act.ServerConfig().GetCombatRules()
	holds := a.Hold.Effect != ""
	// The hand that strikes has let go to do it, and so has one that
	// takes another kind of hold.
	a.Weapon.release(attacker, defender, a.Hold.Effect)
	if !a.Reaches(act, distance) {
		return a.short(act, attacker, defender, rules, rng)
	}
	// A missile presses nobody, and the time of the blow is the
	// shooter's own to reload: warding it off is the work of a moment,
	// no more than the second of a roll that says nothing.
	warding := blow.Took
	if a.missile() {
		warding = min(warding, time.Second)
	}
	defender.SettleBody(act)
	cfg, hasBody := defender.bodyConfig(act)
	aim := a.Aim.on(defender, cfg)
	defences.Protect = defences.Protect.on(defender, cfg)
	if holds {
		// A hold is not aimed, and warded off where a blow is parried,
		// see Hold.
		aim, defences.Protect = Focus{}, Focus{}
		defences.Parry, defences.Block = Defence{Skills: a.Hold.Ward}, Defence{}
	}
	// One who bled to death before the blow landed, which settling the
	// body has just found, stops no more of it than one who is out.
	awake := !defender.Unconscious(act) && !defender.Dead()
	if !awake {
		defences = Defences{Dodge: Defence{Bonus: defences.Dodge.Bonus}, Armour: defences.Armour}
	}
	phases := defences.phases()
	g := a.guarded(act, attacker, defender, defences, rules)

	// Later phases are levelled only when reached: a level that is not
	// rolled would forget the skill without using it. The first phase is
	// always reached, and its level is what the attack skills learn
	// against, unless an earlier roll of the attacker named them.
	attackLevel := attacker.EffectiveSkills(act, a.Skills) - a.distancePenalty(rules, distance) - a.MovePenalty*a.Moved - a.Penalty - a.Weapon.worn() - blow.Handicap - blow.Effort -
		attacker.hampered(act, "", func(_ string, cfg EffectConfig) float64 { return cfg.Attack }) +
		a.Stance.attack(act, attacker, defender.Unsafe.ID, rng)
	aimed, aimCost := aim.roll(act, attacker, defender.Unsafe.ID, a.Handling+a.Penalty, rng)
	attackLevel -= aimCost
	// A stance that changes none of the defences the defender has is
	// not rolled for the blow.
	if slices.ContainsFunc(phases, func(p phase) bool { return defences.Stance.defence(p.name) != 0 }) {
		g.guard = defences.Stance.hold(act, defender, attacker.Unsafe.ID, rng)
	}
	var protected float64
	protected, g.protectCost = defences.Protect.roll(act, defender, attacker.Unsafe.ID, 0, rng)
	g.tired = defences.Effort.cost(act, defender, attacker.Unsafe.ID, rng)
	shifts := map[string]float64{}
	aim.shifts(shifts, aimed)
	defences.Protect.shifts(shifts, -protected)
	firstLevel := g.level(phases[0])
	result := AttackResult{
		Force:   attacker.Roll(act, a.Skills, defender.Unsafe.ID, attackLevel, firstLevel, rng),
		Removed: map[string]float64{},
	}
	left := g.ward(phases, firstLevel, attackLevel, &result, rng)

	switch {
	case left <= 0:
	case holds:
		result.Held = a.hold(act, attacker, defender, left/result.Force)
		if hasBody {
			a.lock(act, attacker, defender, cfg, &result, rng)
		}
	case hasBody:
		if result.Part = defender.hitPart(cfg, shifts, rng); result.Part != "" {
			a.land(act, attacker, defender, cfg, defences.Armour[result.Part], awake, left, &result, rng)
		}
	}

	// Defences in too few hands are more work, by as much of the time
	// again as they say. Which of them the blow got to is known only now.
	act.work(defender, defences.Effort.Challenge.Skills, warding, g.overworked)
	if result.StoppedBy == ParryPhase {
		a.parried(act, attacker, blow)
	}
	return result
}

// short is the result of a blow that falls short. Nothing comes of the
// roll: it is made for the use and the training, as by a blow at their
// equal, who defends at the defence penalty. Their equal is at the
// level they have in practice, whatever lowers or raises their roll
// right now.
func (a *Attack) short(act *Action, attacker, defender *Object, rules CombatRules, rng *rand.Rand) AttackResult {
	// It is read first: reading the level to roll at stores what has
	// been forgotten, and reading it after would forget twice.
	equal := attacker.known(act, a.Skills) - rules.DefencePenalty
	attacker.Roll(act, a.Skills, defender.Unsafe.ID, attacker.EffectiveSkills(act, a.Skills), equal, rng)
	return AttackResult{OutOfReach: true}
}

// parried opens the attacker, whose blow was parried: it knocks the
// weapon they hold out of line, for as long as the blow took to make.
// A missile has left their hands.
func (a *Attack) parried(act *Action, attacker *Object, blow Blow) {
	if a.missile() {
		return
	}
	until := Stamp(act.Now().Add(blow.Took)).Uint64()
	attacker.open(Opened, until)
	if on, mark := a.Weapon.opened(attacker); on != nil {
		on.open(mark, until)
	}
}

// phase is one of the defences a blow has to get past, by its name in
// an AttackResult.
type phase struct {
	name string
	Defence
}

// phases are the defences that are tried against a blow, in their
// order: those the defender has and that are not broken.
func (d Defences) phases() []phase {
	var phases []phase
	if len(d.Parry.Skills) > 0 && !d.Parry.Broken() {
		phases = append(phases, phase{ParryPhase, d.Parry})
	}
	// A body that cannot dodge still gets its bonus: a crate is small or large.
	phases = append(phases, phase{DodgePhase, d.Dodge})
	if len(d.Block.Skills) > 0 && !d.Block.Broken() {
		phases = append(phases, phase{BlockPhase, d.Block})
	}
	return phases
}

// guarding is how a defender stands against one blow: what the level of
// each of their defences is worked out from.
type guarding struct {
	attack             *Attack
	act                *Action
	attacker, defender *Object
	defences           Defences
	rules              CombatRules
	// guard is what the defender's stance roll gave, protectCost what
	// protecting parts costs them and tired what their effort does.
	// The defender's rolls are made after the attacker's, so these are
	// set then, and a level is asked only after that. Defending against
	// one blow is one effort, however many defences it takes.
	guard, protectCost, tired float64
	// behind is what the side the blow comes from takes, and hampered
	// what the effects on the defender do.
	behind, hampered float64
	// overworked adds up the extra work of the defences that were
	// levelled, see Defence.Overwork.
	overworked float64
}

// guarded is how the defender stands against the attack, before any
// roll of theirs.
func (a *Attack) guarded(act *Action, attacker, defender *Object, defences Defences, rules CombatRules) *guarding {
	return &guarding{
		attack: a, act: act, attacker: attacker, defender: defender, defences: defences, rules: rules,
		guard:  0.5,
		behind: rules.BehindPenalty * (1 - math.Cos(defences.Side)) / 2,
		hampered: defender.hampered(act, attacker.Unsafe.ID, func(effect string, cfg EffectConfig) float64 {
			// A hold does not make itself easier to take again: if it
			// did, holds of a type would feed themselves.
			if a.Hold.Effect != "" && effect == a.Hold.Effect {
				return 0
			}
			return cfg.Defence
		}),
	}
}

// level is the level a defence is rolled at against the blow. It is
// asked once for each defence the blow reaches, and only then: it adds
// the defence to what the defender is overworked by, and reading the
// skills forgets them as a use does, so roll must follow.
func (g *guarding) level(p phase) float64 {
	g.overworked += p.Overwork
	fixed := p.Bonus + modifier(g.defences.Stance.defence(p.name), g.guard) - g.protectCost - g.rules.DefencePenalty - g.attack.DefencePenalty[p.name] - p.worn()
	// Everything that makes the defender do less against the blow
	// takes from what they do, and together no more than their skill
	// gives: what stops a blow without them, the size of the body and
	// the shape of what they hold, is as good as it was. So a body
	// that does nothing to stop the blow loses nothing. What has
	// lowered the skill itself, as hurt legs do, is counted with
	// the rest. Recovering from the last parry is not among them:
	// a weapon that is elsewhere stops nothing by its shape either.
	skill, modified := g.defender.modifiedSkills(g.act, p.Skills, p.Recovery)
	lowered := max(0, -modified)
	whole := skill + lowered
	// What is held has an opening of its own, and a defence made
	// with the body has the fighter's, see Opened.
	open := g.defender.opening(g.act, Opened)
	if on, mark := p.opened(g.defender); on != nil {
		open = on.opening(g.act, mark)
	}
	return fixed + whole - min(g.hampered+g.behind+open+g.tired+lowered, max(0, whole))
}

// ward has the defences wear down the force of a blow in turn, writes
// what each removed to the result, and returns the force that is left.
// The first is rolled at firstLevel, which the attack was rolled
// against.
func (g *guarding) ward(phases []phase, firstLevel, attackLevel float64, result *AttackResult, rng *rand.Rand) float64 {
	left := result.Force
	for i, p := range phases {
		level := firstLevel
		if i > 0 {
			level = g.level(p)
		}
		removed := math.Min(left, g.defender.roll(g.act, p.Skills, g.attacker.Unsafe.ID, level, attackLevel, p.Recovery, rng))
		result.Removed[p.name] = removed
		if p.name == BlockPhase {
			p.wear(g.act, scaled(g.attack.Damage, removed/result.Force), rng)
		}
		left -= removed
		if left == 0 {
			result.StoppedBy = p.name
			break
		}
	}
	return left
}

// hold puts the attack's hold on the defender at a strength, and
// returns the strength it took at: 0 for a hold that lasts no time or
// names an effect type nobody knows. Each weapon of each holder has a
// hold of its own on the defender, see Gear.grip, and taking hold again
// while that one lasts is holding on, see Hold. What the holds of
// several do together is for Object.strongest.
func (a *Attack) hold(ctx Context, attacker, defender *Object, strength float64) float64 {
	if _, known := ctx.ServerConfig().GetEffect(a.Hold.Effect); !known || a.Hold.Time <= 0 {
		return 0
	}
	defender.forget(Stamp(ctx.Now()).Uint64())
	id := a.Weapon.grip(a.Hold.Effect, attacker)
	effect := Effect{ConfigID: a.Hold.Effect, ExpiresAt: Stamp(ctx.Now().Add(a.Hold.Time.Duration())).Uint64()}
	took := max(0, min(1, strength))
	if before, held := defender.Unsafe.Effects[id]; held && before.ConfigID == effect.ConfigID {
		strength = max(took, float64(before.Strength))
		if before.ExpiresAt == 0 || before.ExpiresAt > effect.ExpiresAt {
			effect.ExpiresAt = before.ExpiresAt
		}
	}
	defender.affect(id, effect, strength)
	// What an earlier hold of the hand did to the holder does not
	// outlast it, if this one names nothing.
	holding := a.Weapon.holding(defender)
	if _, known := ctx.ServerConfig().GetEffect(a.Hold.Holder); known && !a.missile() {
		attacker.affect(holding, Effect{ConfigID: a.Hold.Holder, ExpiresAt: effect.ExpiresAt, Spares: defender.Unsafe.ID}, strength)
	} else {
		delete(attacker.Unsafe.Effects, holding)
	}
	return took
}

// lock does the damage of a hold that took firmly enough to hurt, see
// Hold: the attack's critical damage by how far the strength of the
// hold is above its critical share. Armour is not asked, and the weapon
// is not worn.
func (a *Attack) lock(ctx Context, attacker, defender *Object, cfg BodyConfig, result *AttackResult, rng *rand.Rand) {
	severity := a.severity(result.Held)
	if severity <= 0 || len(a.CriticalDamage) == 0 {
		return
	}
	if result.Part = defender.hitPart(cfg, nil, rng); result.Part == "" {
		return
	}
	result.Severity = severity
	landed := scaled(a.CriticalDamage, severity*a.power(ctx, attacker, defender.Unsafe.ID, rng))
	result.Damage, result.Severed = defender.takeHit(ctx, cfg, result.Part, landed)
	if !defender.Dead() {
		result.Bleeding = defender.openWound(ctx, cfg, result.Part, landed, result.Severed, rng)
	}
}

// escapeID makes a name safe as one part of the ID of an effect, whose
// parts have slashes between them.
var escapeID = strings.NewReplacer("%", "%25", "/", "%2F")

// hand is what the gear is called in the ID of an effect: the item, or
// for a natural weapon the part.
func (g Gear) hand() string {
	if g.Item != nil {
		return escapeID.Replace(g.Item.Unsafe.ID)
	}
	return escapeID.Replace(g.Part)
}

// grip is the ID of the hold of an effect type that a holder has on
// somebody with the gear: the type, the holder and the gear.
func (g Gear) grip(effect string, holder *Object) string {
	return effect + "/" + escapeID.Replace(holder.Unsafe.ID) + "/" + g.hand()
}

// holding is the ID of the effect on one who holds held with the gear,
// see Hold.Holder. There is one, whatever its type: a hand or an item
// has one hold on somebody at most. It has one part more than the ID
// of a hold, so that it is never taken for a hold on the holder by
// the one they hold.
func (g Gear) holding(held *Object) string {
	return Holding + "/" + g.hand() + "/on/" + escapeID.Replace(held.Unsafe.ID)
}

// LetGo ends the hold the holder has on held with the gear, of
// whatever effect type. Attack.Resolve does it for the one attacked.
// A Fight does it when the hand turns to somebody else or attacks no
// longer: it is aimed at nobody, it is lost, or its holder passes out,
// flees, dies or leaves the fight. It also does it when the one held
// is out of the fight, and when the two are further apart than the
// attack that holds reaches, see Attack.Reaches. A hold is kept under
// the item, or under the part for a bare hand, and the Fight reads
// which that is from what the hand holds now: whoever has a hand pick
// something up or put down what it held does it first. Until it is
// done, what holding did to the holder stays, see Hold.Holder. Caller
// must hold write access to both.
func (g Gear) LetGo(holder, held *Object) {
	g.release(holder, held, "")
}

// holds says the holder has a hold on held with the gear, of whatever
// effect type.
func (g Gear) holds(holder, held *Object) bool {
	for id, effect := range held.Unsafe.Effects {
		if effect.ConfigID != "" && id == g.grip(effect.ConfigID, holder) {
			return true
		}
	}
	return false
}

// release ends the holds the holder has on held with the gear, but for
// one of the effect type to keep, and with the last of them what
// holding it did to the holder, see Hold.Holder.
func (g Gear) release(holder, held *Object, keep string) {
	kept := false
	maps.DeleteFunc(held.Unsafe.Effects, func(id string, effect Effect) bool {
		if effect.ConfigID == "" || id != g.grip(effect.ConfigID, holder) {
			return false
		}
		kept = kept || effect.ConfigID == keep
		return effect.ConfigID != keep
	})
	if !kept {
		delete(holder.Unsafe.Effects, g.holding(held))
	}
}

// Opened is the ID of the effect on a fighter whose blow was parried, and
// on the weapon they struck with. A natural weapon is marked on the
// fighter, under Opened, a slash and its part. It has no effect type: it
// only marks the time, and CombatRules.Opening says what it costs.
const Opened = "opened"

// over says the effect has run out by now.
func (e Effect) over(now uint64) bool {
	return e.ExpiresAt != 0 && e.ExpiresAt <= now
}

// affect puts an effect on the object under id at a strength, in place
// of whatever was there under that id. The strength it gets is what was
// asked for, kept between nothing and all of what its type does.
// Everything in the engine that puts an effect on an object does it
// here, so that none is stored stronger than that.
func (o *Object) affect(id string, effect Effect, strength float64) {
	effect.Strength = float32(max(0, min(1, strength)))
	if o.Unsafe.Effects == nil {
		o.Unsafe.Effects = map[string]Effect{}
	}
	o.Unsafe.Effects[id] = effect
}

// open sets a mark on the object as open until the given time. A mark
// already there that lasts longer is kept: openings do not add up.
func (o *Object) open(mark string, until uint64) {
	if o.Unsafe.Effects[mark].ExpiresAt < until {
		o.affect(mark, Effect{ExpiresAt: until}, 1)
	}
}

// opening is how many levels the object loses to the parry a mark is of.
func (o *Object) opening(ctx Context, mark string) float64 {
	if o.Unsafe.Effects[mark].ExpiresAt <= Stamp(ctx.Now()).Uint64() {
		return 0
	}
	return ctx.ServerConfig().GetCombatRules().Opening
}
