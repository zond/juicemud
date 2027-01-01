// Command combatsim runs many fights without a server and reports how they
// ended. It is how the combat rules are checked: see the build list in
// docs/combat-system.md.
package main

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"hash/fnv"
	"io"
	"log"
	"maps"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/zond/juicemud/structs"
)

// A fight with no winner after this much game time is given up on.
const fightLimit = 30 * time.Minute

type simContext struct {
	context.Context
	now    time.Time
	start  time.Time
	config *structs.ServerConfig
}

func (c *simContext) Now() time.Time                      { return c.now }
func (c *simContext) ServerConfig() *structs.ServerConfig { return c.config }

// side describes one fighter in a scenario.
type side struct {
	Name   string
	Health float32
	// Body is the body type. Empty is the built-in humanoid.
	Body string
	// ArmourHealth is the full condition of the suit of armour, if any.
	ArmourHealth float32
	Skills       map[string]float32
	// Armour is the layers worn on each body part, all of one suit.
	Armour map[string][]structs.Armour
	// Holds is the weapon type in each hand, by body part. The fighter
	// fights with what they hold and with their free hands. A two-handed
	// type in two hands is one item held in both.
	Holds map[string]string
	// Uses names the attack a hand makes instead of the default of what
	// it holds or of its natural weapon, see structs.Object.Kit: a hand
	// that grabs.
	Uses map[string]string
	// EveryPart makes a side attack with every part that can.
	// Otherwise they attack with their most damaging weapon only.
	EveryPart bool
	// Spread makes each attacking part aim at its own opponent.
	Spread bool
	// Stance is the stance a side fights in. Empty is none.
	Stance string
	// Aim and Protect are the body parts a side aims at and
	// protects, and how hard, in levels.
	Aim, Protect                 []string
	AimStrength, ProtectStrength float32
	// Hurt is the damage each body part has taken before the fight.
	Hurt map[string]float32
	// Kites makes the side keep to its best distance even with an attack
	// that is spoilt by moving.
	Kites bool
	// Drawn makes the side's first attacks come at once: an arrow already
	// on the string.
	Drawn bool
	// FleeAt makes the side back out of the fight once their health is at
	// or below this share of full. 1 is from the start, 0 never.
	FleeAt float32
	// Spent is what is left, from 0 to 1, of skills used just before the
	// fight, by skill name. It is how a side arrives tired.
	Spent map[string]float32
}

// footing is what the fighter wants of the distance to an opponent now
// at distance: the best distance of its main attack, or to get further
// away if it flees. moves is whether it moves for the opponent at all.
func (f *fighter) footing(ctx *simContext, opponent *fighter, distance float64) (footing structs.Footing, moves bool) {
	footing.Reach = f.faces(ctx, opponent)
	if f.fleeing {
		footing, moves = f.object.Retreating(ctx, distance, footing.Reach, exit), true
	} else if attack, found := f.attacks[f.main]; found {
		reach := footing.Reach
		footing = f.object.Footing(ctx, attack.Distance)
		footing.Reach = reach
		// One whose attack is spoilt by moving stands still while the
		// target is in reach, and so lets the opponent pick the distance.
		// One who kites stands only until the target is nearer than the
		// attack's best distance, and then backs away.
		moves = attack.MovePenalty <= 0 || !attack.Reaches(ctx, distance) || f.Kites && distance < structs.Within(attack.Distance, distance)
	}
	footing.Effort = f.defences.Effort
	return footing, moves
}

// reach is how far the fighter's main attack reaches, 0 without one.
func (f *fighter) reach(ctx *simContext) float64 {
	if attack, armed := f.attacks[f.main]; armed {
		return attack.Reach(ctx)
	}
	return 0
}

// contests is the one opponent the fighter contests distance with: the
// target of its main attack.
func (f *fighter) contests() *fighter {
	return f.targets[f.main]
}

// ready works out whom the fighter attacks and with what right now. A blow
// with a part that no longer attacks, or attacks with something else, is
// given up.
func (f *fighter) ready(ctx *simContext, enemies []*fighter) {
	f.attacks = map[string]structs.Attack{}
	candidates := worthAttacking(ctx, enemies)
	awake := !f.object.Unconscious(ctx)
	// One who cannot move cannot flee, and fights on where they are
	// until they can again.
	f.flees = f.flees || f.object.Unsafe.Health <= f.FleeAt*f.Health
	f.fleeing = f.flees && f.object.Mobile(ctx)
	switch {
	case f.fleeing:
		f.kit(ctx, candidates)
	case awake && len(candidates) > 0:
		f.attacks = f.kit(ctx, candidates)
	}
	// A hand that no longer attacks has let go: its holder has passed
	// out or turned to run, or it is lost.
	for key := range f.targets {
		if _, attacks := f.attacks[key]; !attacks {
			f.letGo(key)
		}
	}
	f.main, _ = f.object.MainAttack(ctx, f.attacks)
	maps.DeleteFunc(f.blows, func(key string, begun blow) bool {
		attack, found := f.attacks[key]
		return !found || attack.Weapon.Item != begun.with
	})
}

// exit is the margin, in metres, the simulator asks for before one who
// flees is free to go, see structs.Object.Retreating. It stands in for
// the way to the exit of a room.
const exit = 20.0

// faces is how far the weapon of an opponent is in the fighter's way:
// their main attack, or for one who flees whatever is aimed at them.
func (f *fighter) faces(ctx *simContext, opponent *fighter) float64 {
	if f.fleeing {
		return opponent.holds(ctx, f)
	}
	return opponent.reach(ctx)
}

// holds is how far the fighter's attacks aimed at one who flees are in
// their way, 0 if none is.
func (f *fighter) holds(ctx *simContext, fleer *fighter) float64 {
	furthest := 0.0
	for key, attack := range f.attacks {
		if f.targets[key] == fleer {
			furthest = max(furthest, attack.Reach(ctx))
		}
	}
	return furthest
}

// worthAttacking is the enemies still on their feet, or all of them when
// none is.
func worthAttacking(ctx *simContext, enemies []*fighter) []*fighter {
	var standing []*fighter
	for _, enemy := range enemies {
		if !enemy.object.Unconscious(ctx) {
			standing = append(standing, enemy)
		}
	}
	if len(standing) == 0 {
		return enemies
	}
	return standing
}

// kit works out the fighter's attacks, aims them, and sets their defences.
func (f *fighter) kit(ctx *simContext, candidates []*fighter) map[string]structs.Attack {
	every, _ := f.object.Kit(ctx, f.held, f.worn, nil, f.Uses)
	keys := slices.Sorted(maps.Keys(every))
	if main, found := f.object.MainAttack(ctx, every); found && !f.EveryPart {
		// A blow under way is finished before the fighter changes hands:
		// a hurt hand can move the lead from one blow to the next.
		begun, under := f.blows[f.main]
		if attack, can := every[f.main]; under && can && attack.Weapon.Item == begun.with {
			main = f.main
		}
		keys = []string{main}
	}
	aims := map[string]string{}
	for n, key := range keys {
		aims[key] = f.aim(key, candidates, n).Name
	}
	var attacks map[string]structs.Attack
	attacks, f.defences = f.object.Kit(ctx, f.held, f.worn, aims, f.Uses)
	return attacks
}

// aim returns the target of an attack: the one it has while that one is
// worth attacking, or else a new one. The fighters of a team start on
// different opponents, and the nth attack of one who spreads goes for its
// own. A new target costs the attack its tempo, and a hand that turns to
// somebody else lets go of the one it held, see structs.Gear.LetGo.
func (f *fighter) aim(key string, candidates []*fighter, n int) *fighter {
	if slices.Contains(candidates, f.targets[key]) {
		return f.targets[key]
	}
	if !f.Spread {
		n = 0
	}
	f.letGo(key)
	f.targets[key] = candidates[(f.slot+n)%len(candidates)]
	delete(f.blows, key)
	return f.targets[key]
}

// letGo ends the hold a hand has on its target, see
// structs.Gear.LetGo.
func (f *fighter) letGo(key string) {
	old := f.targets[key]
	if old == nil {
		return
	}
	gear := structs.Gear{Item: f.held[key]}
	if gear.Item == nil {
		gear.Part = key
	}
	gear.LetGo(f.object, old.object)
}

// nextBlow returns the key and landing time of the fighter's earliest blow.
func (f *fighter) nextBlow() (key string, at time.Time, found bool) {
	for _, candidate := range slices.Sorted(maps.Keys(f.blows)) {
		if !found || f.blows[candidate].lands.Before(at) {
			key, at, found = candidate, f.blows[candidate].lands, true
		}
	}
	return key, at, found
}

type scenario struct {
	Name string
	A, B side
	// Allies is how many of A fight, and Abreast how many of B fight at
	// once. Zero is one.
	Allies, Abreast int
	// Mate, if set, is every second fighter of B: a team of two kinds,
	// as one who holds and one who strikes.
	Mate *side
	// Line is how many of B there are in all. A fresh one steps up when one
	// dies, while A keeps its wounds and tiredness. Zero is no more than
	// fight at once.
	Line         int
	SkillConfigs map[string]structs.SkillConfig
	// Start is how far apart, in metres, the two sides are when the fight
	// begins. Zero is CombatRules.Start.
	Start float64
	// NoOpening turns off CombatRules.Opening for the scenario.
	NoOpening bool
	// Effort is what fighting takes out of a person. See BodyConfig.Effort.
	Effort structs.Requirement
}

// blow is a blow on its way, and when it lands.
type blow struct {
	structs.Blow
	lands time.Time
	// with is the item the blow is made with, nil for a bare part.
	with *structs.Object
}

// wish is what decides how a fighter moves: whom they move for, and how.
type wish struct {
	partner *fighter
	// moves is whether the fighter moves for the partner. mobile is
	// whether they can: it is in the wish so that one who can move
	// again is set moving at once, and not when their time for it
	// comes.
	fleeing, moves, mobile bool
	// distance is the best distance of the main attack of one who does
	// not flee, and reach how far the partner's weapon reaches. One who
	// flees is always moving.
	distance, reach float64
}

// fighter is a side in one running fight.
type fighter struct {
	side
	object *structs.Object
	// items are what the fighter fights with, by what it is used as.
	items map[string]*structs.Object
	// held is the item in each hand, and worn the armour on each part.
	held map[string]*structs.Object
	worn map[string][]structs.Armour
	// defences is what the fighter defends with right now.
	defences structs.Defences
	// attacks is what the fighter can attack with right now, and blows
	// the blows they have begun, by the body part that attacks. drew are
	// the parts that have begun one.
	attacks map[string]structs.Attack
	blows   map[string]blow
	drew    map[string]bool
	// landed holds the action of each blow that landed in this instant,
	// for the next blow with that weapon to begin in, see Attack.Begin.
	landed map[string]*structs.Action
	// moved is how many metres the fighter has moved since their last
	// attack, up to where they were seen at.
	moved float64
	at    structs.Point
	// wish is what the fighter's movement was last worked out for, and
	// look when it must be worked out again, see structs.Plane.Move.
	// turned is whether they had turned to run then, see
	// structs.Footing.Turned. It is no part of the wish: Plane.Move
	// looks again when getting out of a reach or into one changes how a
	// fighter moves, and one who won their way out by footwork goes on
	// to where they won before they turn. Of those who move for each
	// other in a ring, see battle.steer, one may so read what another
	// did before this working out.
	wish   wish
	look   time.Time
	turned bool
	// keep is until when one who flees keeps the pursuer they run from,
	// see battle.partner: a step, see structs.CombatRules.Step, from
	// when their movement was last worked out for a new opponent, or
	// with the time before it up.
	keep time.Time
	// main is the part the fighter leads with, if they have an attack.
	main string
	// targets is whom each attack is aimed at.
	targets map[string]*fighter
	// team is 0 for A and 1 for B, and slot the fighter's number in it.
	team, slot int
	// flees is whether the fighter has made up their mind to get out of
	// the fight, which they do not change, and fleeing whether they are
	// backing out of it now: one who cannot move does not.
	flees, fleeing bool
}

func set(names []string) map[string]bool {
	result := map[string]bool{}
	for _, name := range names {
		result[name] = true
	}
	return result
}

func newFighter(s side, team, slot int) *fighter {
	if slot > 0 {
		s.Name = fmt.Sprintf("%s%d", s.Name, slot+1)
	}
	if s.Body == "" {
		s.Body = "humanoid"
	}
	o := &structs.Object{Unsafe: &structs.ObjectDO{
		ID:             s.Name,
		Health:         s.Health,
		MaxHealth:      s.Health,
		BodyConfigID:   s.Body,
		StanceConfigID: s.Stance,
		AimedParts:     set(s.Aim), AimStrength: s.AimStrength,
		ProtectedParts: set(s.Protect), ProtectStrength: s.ProtectStrength,
		Skills: map[string]structs.Skill{},
	}}
	for part, damage := range s.Hurt {
		if o.Unsafe.BodyParts == nil {
			o.Unsafe.BodyParts = map[string]structs.BodyPartState{}
		}
		o.Unsafe.BodyParts[part] = structs.BodyPartState{Damage: damage}
	}
	for name, level := range s.Skills {
		o.Unsafe.Skills[name] = structs.Skill{Name: name, Practical: level, Theoretical: level}
	}
	f := &fighter{side: s, object: o, team: team, slot: slot, blows: map[string]blow{}, drew: map[string]bool{}, landed: map[string]*structs.Action{}, targets: map[string]*fighter{}}
	f.equip()
	return f
}

// The numbers for the test gear are placeholders. Every item gives a roll
// made with it 10 levels less when its condition is gone.
const (
	weaponHealth = 10
	shieldHealth = 40
	// weaponWear is the share of the damage a weapon deals that it takes
	// itself, before a clean blow spares it any.
	weaponWear = 0.03
	// weaponSparing is the most of that wear a clean blow avoids.
	weaponSparing = 0.8
)

// equip gives the fighter their own weapon, shield and suit of armour to
// wear out, so that nothing is shared between fighters or fights.
func (f *fighter) equip() {
	f.items = map[string]*structs.Object{}
	item := func(name string, health float32) structs.Gear {
		f.items[name] = &structs.Object{Unsafe: &structs.ObjectDO{ID: f.Name + "'s " + name, Health: health, MaxHealth: health, BodyConfigID: "object"}}
		return structs.Gear{Item: f.items[name], ConditionPenalty: 10}
	}
	f.held = map[string]*structs.Object{}
	for _, part := range slices.Sorted(maps.Keys(f.Holds)) {
		kind, name, health := f.Holds[part], "weapon", float32(weaponHealth)
		if kind == "shield" {
			name, health = "shield", shieldHealth
		}
		// A second one-handed weapon is its own item. Only the first is
		// reported in the wear columns.
		if f.items[name] != nil && weaponTypes()[kind].Hands < 2 {
			name += " in the " + part
		}
		if f.items[name] == nil {
			item(name, health).Item.Unsafe.WeaponConfigID = kind
		}
		f.held[part] = f.items[name]
	}
	if len(f.Armour) == 0 {
		return
	}
	suit := item("armour", f.ArmourHealth)
	f.worn = make(map[string][]structs.Armour, len(f.Armour))
	for part, layers := range f.Armour {
		for _, layer := range layers {
			layer.Gear = suit
			f.worn[part] = append(f.worn[part], layer)
		}
	}
}

// wear is the share of its condition each of the fighter's items has lost.
func (f *fighter) wear() map[string]float64 {
	lost := map[string]float64{}
	for name, item := range f.items {
		lost[name] = float64(1 - item.Unsafe.Health/item.Unsafe.MaxHealth)
	}
	return lost
}

type outcome struct {
	Winner   string
	Duration time.Duration
	Attacks  int
	Landed   int
	// Beaten is how many of B died.
	Beaten int
	// BledOut is how many died of blood loss during the fight, and Wounds
	// how many wounds were opened.
	BledOut, Wounds int
	// Wear is the share of its condition each of A's items lost.
	Wear map[string]float64
	// Criticals is how many hits were critical.
	Criticals int
	// Escaped is whether the fight ended with a side getting away.
	Escaped bool
	// WinnerDies is whether every winner bled to death afterwards.
	WinnerDies bool
	// Helpless is whether the loser passed out before the blow that killed.
	Helpless bool
	// Severed counts the parts cut off, by body part.
	Severed map[string]int
	// StoppedBy counts the attacks each phase stopped, by phase name.
	StoppedBy map[string]int
}

// battle is one fight to the death between two teams.
type battle struct {
	sc  scenario
	ctx *simContext
	rng *rand.Rand
	out io.Writer
	// teams are those still alive, and enlisted how many each has had.
	teams    [2][]*fighter
	enlisted [2]int
	// escaped is how many of each team got away.
	escaped [2]int
	// plane is where the fighters stand.
	plane  structs.Plane
	result outcome
}

// muster sets up the server and the first fighters of a scenario.
func muster(sc scenario, rng *rand.Rand, out io.Writer) *battle {
	start := time.Unix(1_000_000_000, 0)
	ctx := &simContext{Context: context.Background(), now: start, start: start, config: structs.NewServerConfig()}
	for name, cfg := range sc.SkillConfigs {
		ctx.config.SetSkillConfig(name, cfg)
	}
	for name, body := range structs.DefaultBodyConfigs() {
		if name == "humanoid" {
			body.Effort = sc.Effort
		}
		ctx.config.SetBodyConfig(name, body)
	}
	person, _ := ctx.config.GetBodyConfig("humanoid")
	for name, change := range bodies() {
		ctx.config.SetBodyConfig(name, change(person))
	}
	for name, kind := range structs.DefaultDamageTypes() {
		ctx.config.SetDamageType(name, kind)
	}
	for _, weapons := range []map[string]structs.WeaponConfig{structs.DefaultWeaponConfigs(), weaponTypes()} {
		for name, weapon := range weapons {
			ctx.config.SetWeaponConfig(name, weapon)
		}
	}
	for name, stance := range stances() {
		ctx.config.SetStance(name, stance)
	}
	rules := structs.DefaultCombatRules()
	rules.Opening, rules.BehindPenalty = opening, behind
	if sc.NoOpening {
		rules.Opening = 0
	}
	ctx.config.SetCombatRules(rules)
	b := &battle{
		sc: sc, ctx: ctx, rng: rng, out: out,
		plane:  structs.Plane{},
		result: outcome{StoppedBy: map[string]int{}, Severed: map[string]int{}},
	}
	for team, count := range []int{max(sc.Allies, 1), max(sc.Abreast, 1)} {
		for range count {
			b.enlist(team).tire(start)
		}
	}
	return b
}

// fight runs one fight to the death and writes what happened to out.
func fight(sc scenario, rng *rand.Rand, out io.Writer) outcome {
	b := muster(sc, rng, out)
	first := b.teams[0][0]
	b.run()
	b.result.Wear = first.wear()
	return b.result
}

func (b *battle) side(team int) side {
	if team == 1 && b.sc.Mate != nil && b.enlisted[1]%2 == 1 {
		return *b.sc.Mate
	}
	return []side{b.sc.A, b.sc.B}[team]
}

// enlist adds a fresh fighter to a team.
func (b *battle) enlist(team int) *fighter {
	f := newFighter(b.side(team), team, b.enlisted[team])
	b.enlisted[team]++
	b.teams[team] = append(b.teams[team], f)
	return f
}

// tire makes the fighter arrive with the skills of their side spent.
func (f *fighter) tire(at time.Time) {
	for name, left := range f.Spent {
		skill := f.object.Unsafe.Skills[name]
		skill.LastBase, skill.LastUsedAt = left, structs.Stamp(at).Uint64()
		f.object.Unsafe.Skills[name] = skill
	}
}

// run plays the fight as a row of events: a blow lands, or somebody's
// movement needs looking at. Between two events everybody moves as the
// plane says, and nothing is looked at.
func (b *battle) run() {
	for !b.finished() {
		if !b.plan() {
			continue
		}
		at, attacker, key := b.next()
		if at.IsZero() || at.Sub(b.ctx.start) > fightLimit {
			b.result.Duration = fightLimit
			fmt.Fprintf(b.out, "no result after %v\n", fightLimit)
			return
		}
		b.ctx.now = at
		b.result.Duration = b.ctx.now.Sub(b.ctx.start)
		b.walked()
		if !b.bleed() && attacker != nil {
			b.strike(attacker, key)
		}
	}
}

// next returns the time of the next event, and whose blow lands then and
// with what, if it is a blow. A tie between blows is settled by the rng so
// no side is favoured. No time means nothing will happen any more.
func (b *battle) next() (time.Time, *fighter, string) {
	var tied []*fighter
	var keys []string
	var at time.Time
	for _, f := range slices.Concat(b.teams[0], b.teams[1]) {
		key, due, found := f.nextBlow()
		switch {
		case !found:
		case len(tied) == 0 || due.Before(at):
			tied, keys, at = []*fighter{f}, []string{key}, due
		case due.Equal(at):
			tied, keys = append(tied, f), append(keys, key)
		}
	}
	if look := b.horizon(); !look.IsZero() && (len(tied) == 0 || look.Before(at)) {
		return look, nil, ""
	}
	switch len(tied) {
	case 0:
		return at, nil, ""
	case 1:
		return at, tied[0], keys[0]
	}
	n := b.rng.IntN(len(tied))
	return at, tied[n], keys[n]
}

// bleed brings every body up to date and reports whether anyone bled to
// death.
func (b *battle) bleed() bool {
	died := false
	for _, f := range slices.Concat(b.teams[0], b.teams[1]) {
		f.object.SettleBody(b.ctx)
		if f.object.Dead() {
			died = true
			b.result.BledOut++
			fmt.Fprintf(b.out, "%7.1fs  %s has bled to death.\n", b.result.Duration.Seconds(), f.Name)
			b.bury(f)
		}
	}
	return died
}

// bury takes a dead fighter out of the fight. One of B is replaced while
// there are more in line.
func (b *battle) bury(dead *fighter) {
	for key := range dead.targets {
		dead.letGo(key)
	}
	delete(b.plane, dead.object.Unsafe.ID)
	b.teams[dead.team] = slices.DeleteFunc(b.teams[dead.team], func(f *fighter) bool { return f == dead })
	if dead.team == 0 {
		return
	}
	b.result.Beaten++
	if b.enlisted[1] < b.sc.Line {
		fmt.Fprintf(b.out, "%s steps up.\n", b.enlist(1).Name)
	}
}

// finished reports whether a team is gone, and if so records who won.
func (b *battle) finished() bool {
	if len(b.teams[0]) > 0 && len(b.teams[1]) > 0 {
		return false
	}
	winners := slices.Concat(b.teams[0], b.teams[1])
	if len(winners) == 0 {
		fmt.Fprintln(b.out, "Nobody is left.")
		return true
	}
	// A side that got away has not lost, and the other has not won.
	if b.result.Escaped = b.escaped[1-winners[0].team] > 0; b.result.Escaped {
		return true
	}
	b.result.Winner = b.side(winners[0].team).Name
	b.result.WinnerDies = true
	ended := b.ctx.now
	for _, winner := range winners {
		fmt.Fprintf(b.out, "%s wins with %.1f health left.\n", winner.Name, winner.object.Unsafe.Health)
		b.ctx.now = ended
		b.result.WinnerDies = bleedsOut(b.ctx, winner, b.out) && b.result.WinnerDies
	}
	return true
}

// apart is how far from another a fighter comes onto the plane: as far
// as the scenario says, or else CombatRules.Start.
func (b *battle) apart() float64 {
	return cmp.Or(b.sc.Start, b.ctx.config.GetCombatRules().Start)
}

// meet brings a fighter onto the plane when they pick a target. They
// come in facing the target. If the target is not there yet, they come
// in facing one of the target's team who is: the plane cannot know that
// a team stands together, so the scenario says so.
func (b *battle) meet(f, target *fighter) {
	other := target
	if _, found := b.plane[target.object.Unsafe.ID]; !found {
		for _, enemy := range b.teams[1-f.team] {
			if _, found := b.plane[enemy.object.Unsafe.ID]; found {
				other = enemy
				break
			}
		}
	}
	b.enter(f, other)
}

// enter puts a fighter who is not on the plane onto it, as far from an
// enemy as the scenario says, and a metre round the enemy for each of
// their team who is on it. So a team comes in side by side, and getting
// round an enemy takes time. An enemy who is not on the plane either is
// the first of the fight, and stands where the plane begins.
func (b *battle) enter(f, enemy *fighter) {
	if _, found := b.plane[f.object.Unsafe.ID]; found {
		return
	}
	if _, found := b.plane[enemy.object.Unsafe.ID]; !found {
		b.plane[enemy.object.Unsafe.ID] = structs.Place{}
	}
	mates := 0
	for _, mate := range b.teams[f.team] {
		if _, found := b.plane[mate.object.Unsafe.ID]; found {
			mates++
		}
	}
	apart, side := b.apart(), 1-2*float64(f.team)
	sin, cos := math.Sincos(float64(mates) / apart)
	f.at = b.plane.At(b.ctx, enemy.object.Unsafe.ID)
	f.at.X, f.at.Y = f.at.X+side*apart*cos, f.at.Y+apart*sin
	b.plane[f.object.Unsafe.ID] = structs.Place{At: f.at}
}

// distance is how far apart two enemies are. One who is not yet on the
// plane comes onto it.
func (b *battle) distance(x, y *fighter) float64 {
	b.enter(x, y)
	b.enter(y, x)
	return b.plane.Distance(b.ctx, x.object.Unsafe.ID, y.object.Unsafe.ID)
}

// walked adds how far everybody has moved since they were last seen to
// the metres they have moved since their last attack. Nobody turns
// between two events, so what lies between two places is the way gone.
func (b *battle) walked() {
	for _, f := range slices.Concat(b.teams[0], b.teams[1]) {
		if _, found := b.plane[f.object.Unsafe.ID]; found {
			at := b.plane.At(b.ctx, f.object.Unsafe.ID)
			f.moved, f.at = f.moved+math.Hypot(at.X-f.at.X, at.Y-f.at.Y), at
		}
	}
}

// pursuers are those awake who aim at a fleeing fighter, the nearest
// first: that is the one they run from.
func (b *battle) pursuers(f *fighter) []*fighter {
	var pursuers []*fighter
	for _, enemy := range b.teams[1-f.team] {
		for key := range enemy.attacks {
			if enemy.targets[key] == f {
				pursuers = append(pursuers, enemy)
				break
			}
		}
	}
	slices.SortStableFunc(pursuers, func(x, y *fighter) int {
		return cmp.Compare(structs.Within(b.distance(f, x), b.distance(f, y)), b.distance(f, y))
	})
	return pursuers
}

// holding lists the pursuers one who flees is not yet clear of, the
// nearest first.
func (b *battle) holding(f *fighter) []*fighter {
	return slices.DeleteFunc(b.pursuers(f), func(enemy *fighter) bool {
		return structs.Clear(b.distance(f, enemy), enemy.holds(b.ctx, f), exit)
	})
}

// partner is the one opponent a fighter moves for: the target of their
// main attack, or for one who flees the nearest pursuer they are not
// clear of. One who flees keeps the pursuer they run from until
// fighter.keep, while that one still holds them: between two pursuers
// who is nearest changes with every step back from either, and their
// movement would be worked out over and over in one instant.
func (b *battle) partner(f *fighter) *fighter {
	if !f.fleeing {
		return f.contests()
	}
	pursuers := b.holding(f)
	if b.ctx.now.Before(f.keep) && f.wish.fleeing && slices.Contains(pursuers, f.wish.partner) {
		return f.wish.partner
	}
	if len(pursuers) > 0 {
		return pursuers[0]
	}
	return nil
}

// array works out who fights whom, and lets one who flees and has
// everybody far enough away go. It reports whether somebody went: the
// rest must then be looked at again.
func (b *battle) array() bool {
	for team, fighters := range b.teams {
		for _, f := range fighters {
			f.ready(b.ctx, b.teams[1-team])
			if target := f.contests(); target != nil {
				b.meet(f, target)
			}
		}
	}
	for _, f := range slices.Concat(b.teams[0], b.teams[1]) {
		if !f.fleeing {
			continue
		}
		if len(b.holding(f)) == 0 {
			fmt.Fprintf(b.out, "%7.1fs  %s gets away with %.1f health left.\n", b.result.Duration.Seconds(), f.Name, f.object.Unsafe.Health)
			b.escaped[f.team]++
			delete(b.plane, f.object.Unsafe.ID)
			b.teams[f.team] = slices.DeleteFunc(b.teams[f.team], func(other *fighter) bool { return other == f })
			return true
		}
	}
	return false
}

// loosen has every hand let go of one it holds who is further off than
// its hold reaches, see structs.Gear.LetGo: nobody walks off with a
// grip on somebody who stays. What was thrown is in no hand. It is
// done when the fight is planned, so a hold ends at the first event
// after the two are out of reach and not as they get there.
func (b *battle) loosen() {
	for _, f := range slices.Concat(b.teams[0], b.teams[1]) {
		for key, attack := range f.attacks {
			target := f.targets[key]
			if attack.Hold.Effect == "" || attack.Missile || attack.Thrown || !slices.Contains(b.teams[target.team], target) {
				continue
			}
			if !attack.Reaches(b.ctx, b.distance(f, target)) {
				f.letGo(key)
			}
		}
	}
}

// plan brings the fight up to date after an event: who fights whom, how
// everybody moves, and which blows begin. It reports whether both teams
// are still there.
func (b *battle) plan() bool {
	for {
		if len(b.teams[0]) == 0 || len(b.teams[1]) == 0 {
			return false
		}
		b.loosen()
		if !b.array() {
			break
		}
	}
	b.steer()
	b.begin()
	return true
}

// steer works out anew the movement of everybody whose time for it has
// come, who wants something else than when it was last worked out, or
// whose partner's is worked out anew. Two who move for each other are
// worked out together.
func (b *battle) steer() {
	all := slices.Concat(b.teams[0], b.teams[1])
	wishes, footings, due := map[*fighter]wish{}, map[*fighter]structs.Footing{}, map[*fighter]bool{}
	var changed []*fighter
	for _, f := range all {
		if b.plane.Slow(b.ctx, f.object) {
			changed = append(changed, f)
		}
		w := wish{partner: b.partner(f), fleeing: f.fleeing, mobile: f.object.Mobile(b.ctx)}
		f.wish.mobile = f.wish.mobile && w.mobile
		if w.partner != nil {
			footing, moves := f.footing(b.ctx, w.partner, b.distance(f, w.partner))
			// Not the reach of the footing: that is the distance itself
			// when the two are a hair from the edge, see structs.alike.
			footings[f], w.moves, w.reach = footing, moves, f.faces(b.ctx, w.partner)
			if !f.fleeing {
				w.distance = f.attacks[f.main].Distance
			}
		}
		wishes[f] = w
		due[f] = w != f.wish || !f.look.IsZero() && !b.ctx.now.Before(f.look)
	}
	// One whose speed has changed, and those who move for them, are
	// worked out anew, unless footwork decided how they move: a blow
	// that lands sets no footwork rolling.
	for _, f := range changed {
		for _, g := range all {
			if (g == f || wishes[g].partner == f) && !b.plane.Contested(b.ctx, g.object.Unsafe.ID) {
				due[g] = true
			}
		}
	}
	for again := true; again; {
		again = false
		for _, f := range all {
			if partner := wishes[f].partner; !due[f] && partner != nil && due[partner] {
				due[f], again = true, true
			}
		}
	}
	mutual := func(f *fighter) bool {
		partner := wishes[f].partner
		return partner != nil && wishes[partner].partner == f && wishes[f].moves && wishes[partner].moves
	}
	// Pairs first, and then each after the one they move for, so that
	// everybody finds their partner moving as they will. Those who move
	// for each other in a ring have no such order, and are taken as
	// they come. One who stands waits for nobody.
	for _, paired := range []bool{true, false} {
		for waited := false; ; {
			progress, waiting := false, false
			for _, f := range all {
				if !due[f] || mutual(f) != paired {
					continue
				}
				if !paired && !waited && wishes[f].moves && due[wishes[f].partner] {
					waiting = true
					continue
				}
				progress = true
				b.move(f, wishes, footings, due, paired)
			}
			if !waiting {
				break
			}
			waited = !progress
		}
	}
}

// move works out anew the movement of one fighter, and of their partner
// with them if the two are a pair.
func (b *battle) move(f *fighter, wishes map[*fighter]wish, footings map[*fighter]structs.Footing, due map[*fighter]bool, paired bool) {
	w := wishes[f]
	moved := []*fighter{f}
	var theirs *structs.Footing
	if paired {
		footing := footings[w.partner]
		moved, theirs = append(moved, w.partner), &footing
	}
	for _, m := range moved {
		m.turned = wishes[m].partner != nil && footings[m].Turned(b.distance(m, wishes[m].partner))
	}
	look := time.Time{}
	if w.moves {
		mine := footings[f]
		mine.Turn = b.turn(f, wishes)
		if paired {
			theirs.Turn = b.turn(w.partner, wishes)
		}
		look = b.plane.Move(structs.Act(b.ctx), f.object, w.partner.object, mine, theirs, b.rng)
	} else {
		b.plane.Stand(b.ctx, f.object.Unsafe.ID)
	}
	for _, m := range moved {
		if wishes[m].partner != m.wish.partner || wishes[m].fleeing != m.wish.fleeing || !b.ctx.now.Before(m.keep) {
			m.keep = b.ctx.now.Add(b.ctx.config.GetCombatRules().Step.Duration())
		}
		due[m], m.wish, m.look = false, wishes[m], look
	}
}

// turn is the structs.Footing.Turn of a fighter who moves for a partner.
// One who flees goes the way that keeps them furthest from all who hold
// them. Any other spreads out around the partner with those of their
// team who fight the same one, unless the partner has turned to run:
// there is no getting round a runner, only after them. In front is the
// one the partner moves for, whoever that is, or else the first of the
// team. It is no part of the wish: who stands where changes all the
// time, and the movement of everybody would be worked out anew at
// every event.
func (b *battle) turn(f *fighter, wishes map[*fighter]wish) float64 {
	partner := wishes[f].partner
	ways := func(from *fighter, to []*fighter) []structs.Point {
		result := []structs.Point{}
		for _, other := range to {
			result = append(result, b.plane.Way(b.ctx, from.object.Unsafe.ID, other.object.Unsafe.ID))
		}
		return result
	}
	if f.fleeing {
		rest := slices.DeleteFunc(b.holding(f), func(holder *fighter) bool { return holder == partner })
		return structs.Escape(ways(f, []*fighter{partner})[0], ways(f, rest))
	}
	if partner.turned {
		return 0
	}
	var round []*fighter
	if faced := wishes[partner].partner; faced != nil {
		round = append(round, faced)
	}
	for _, mate := range b.teams[f.team] {
		if !mate.fleeing && wishes[mate].partner == partner && !slices.Contains(round, mate) {
			round = append(round, mate)
		}
	}
	own := slices.Index(round, f)
	around := ways(partner, round)
	return structs.Flank(around[0], around[own], slices.Delete(slices.Clone(around), own, own+1))
}

// begin starts every blow whose weapon is free and whose target is in
// reach.
func (b *battle) begin() {
	for _, f := range slices.Concat(b.teams[0], b.teams[1]) {
		for _, key := range slices.Sorted(maps.Keys(f.attacks)) {
			attack, target := f.attacks[key], f.targets[key]
			if _, busy := f.blows[key]; busy || !attack.Reaches(b.ctx, b.distance(f, target)) {
				continue
			}
			act := f.landed[key]
			if act == nil {
				act = structs.Act(b.ctx)
			}
			// An arrow already on the string was drawn before the fight:
			// its blow takes no time and no work.
			var begun structs.Blow
			if !f.Drawn || !b.ctx.now.Equal(b.ctx.start) || f.drew[key] {
				begun = attack.Begin(act, f.object, target.Name, b.rng)
			}
			f.blows[key], f.drew[key] = blow{Blow: begun, lands: b.ctx.now.Add(begun.Took), with: attack.Weapon.Item}, true
		}
		clear(f.landed)
	}
}

// horizon is when movement next needs looking at: when somebody's time
// for it comes, or when two who are moving come to a distance at which
// something changes. No time means never.
func (b *battle) horizon() time.Time {
	var at time.Time
	sooner := func(t time.Time) {
		if at.IsZero() || t.Before(at) {
			at = t
		}
	}
	when := func(f, other *fighter, distance float64) {
		if t, found := b.plane.When(b.ctx, f.object.Unsafe.ID, other.object.Unsafe.ID, distance); found {
			sooner(t)
		}
	}
	for _, f := range slices.Concat(b.teams[0], b.teams[1]) {
		if !f.look.IsZero() {
			sooner(f.look)
		}
		// One who flees picks whom to run from anew when the time they
		// keep a pursuer for is up.
		if f.fleeing && b.ctx.now.Before(f.keep) {
			sooner(f.keep)
		}
		if _, until := f.object.Slowed(b.ctx); !until.IsZero() {
			sooner(until)
		}
		for key, attack := range f.attacks {
			// A free weapon begins a blow when its target comes into
			// reach. One who stands to shoot does so from there, and one
			// who kites backs away from their best distance.
			if _, busy := f.blows[key]; !busy || attack.MovePenalty > 0 {
				when(f, f.targets[key], attack.Range(b.ctx))
			}
			if f.Kites && attack.MovePenalty > 0 {
				when(f, f.targets[key], attack.Distance)
			}
		}
	}
	return at
}

// strike lands one blow and writes what came of it.
func (b *battle) strike(attacker *fighter, key string) {
	defender := attacker.targets[key]

	wasOut := defender.object.Unconscious(b.ctx)
	act := structs.Act(b.ctx)
	distance := b.distance(attacker, defender)
	attack := attacker.attacks[key]
	attack.Moved = attacker.moved
	// What a fighter parries with depends on which of their weapons is
	// open at this moment, so it is worked out as the blow lands.
	_, defender.defences = defender.object.Kit(b.ctx, defender.held, defender.worn, nil, nil)
	id := defender.object.Unsafe.ID
	var front structs.Point
	if defender.turned {
		front = b.plane.Going(b.ctx, id)
	} else if faced := b.partner(defender); faced != nil {
		front = b.plane.Way(b.ctx, id, faced.object.Unsafe.ID)
	}
	defender.defences.Side = structs.Side(front, b.plane.Way(b.ctx, id, attacker.object.Unsafe.ID))
	r := attack.Resolve(act, attacker.object, defender.object, defender.defences, attacker.blows[key].Blow, distance, b.rng)
	delete(attacker.blows, key)
	attacker.landed[key] = act
	attacker.moved = 0
	if attack.Thrown {
		maps.DeleteFunc(attacker.held, func(_ string, item *structs.Object) bool { return item == attack.Weapon.Item })
	}
	if r.OutOfReach {
		fmt.Fprintf(b.out, "%7.1fs  %s's %s falls short of %s at %.2f m\n", b.result.Duration.Seconds(), attacker.Name, key, defender.Name, distance)
		return
	}
	b.result.Attacks++

	who := attacker.Name + "'s " + key
	fmt.Fprintf(b.out, "%7.1fs  %s attacks %s at %.2f m: force %.2f",
		b.result.Duration.Seconds(), who, defender.Name, distance, r.Force)
	for _, phase := range []string{structs.ParryPhase, structs.DodgePhase, structs.BlockPhase, structs.ArmourPhase} {
		if removed, found := r.Removed[phase]; found {
			fmt.Fprintf(b.out, ", %s -%.2f", phase, removed)
		}
	}
	if r.StoppedBy != "" {
		b.result.StoppedBy[r.StoppedBy]++
		fmt.Fprintf(b.out, " -> stopped by %s\n", r.StoppedBy)
		return
	}
	switch {
	case attack.Hold.Effect == "":
		b.land(defender, r)
	case r.Held <= 0:
		fmt.Fprintf(b.out, " -> takes no hold on %s\n", defender.Name)
		return
	case r.Part == "":
		b.result.Landed++
		fmt.Fprintf(b.out, " -> holds %s at %.2f\n", defender.Name, r.Held)
		return
	default:
		fmt.Fprintf(b.out, " -> holds %s at %.2f", defender.Name, r.Held)
		b.land(defender, r)
	}
	switch {
	case defender.object.Dead():
		b.result.Helpless = wasOut
		fmt.Fprintf(b.out, "%s dies.\n", defender.Name)
		b.bury(defender)
	case !wasOut && defender.object.Unconscious(b.ctx):
		fmt.Fprintf(b.out, "%s passes out.\n", defender.Name)
	}
}

// land counts and writes a blow that got through.
func (b *battle) land(defender *fighter, r structs.AttackResult) {
	b.result.Landed++
	total := 0.0
	for _, amount := range r.Damage {
		total += amount
	}
	fmt.Fprintf(b.out, " -> %.1f damage to the %s, %s at %.1f of %.0f",
		total, r.Part, defender.Name, defender.object.Unsafe.Health, defender.Health)
	if r.Severity > 0 {
		b.result.Criticals++
		fmt.Fprintf(b.out, ", critical %.2f", r.Severity)
	}
	if r.Bleeding > 0 {
		b.result.Wounds++
		fmt.Fprintf(b.out, ", bleeding %.2f/s", r.Bleeding)
	}
	fmt.Fprintln(b.out)
	if r.Severed {
		b.result.Severed[r.Part]++
		fmt.Fprintf(b.out, "%s's %s is cut off.\n", defender.Name, r.Part)
		defender.shed(b.ctx, r.Part)
	}
}

// shed drops what the fighter held in and wore on a part that was cut
// off and the parts below it, and lets go of whom it held. What another
// part still holds or wears stays, load and all.
func (f *fighter) shed(ctx *simContext, cut string) {
	cfg, _ := ctx.config.GetBodyConfig(f.Body)
	for key := range f.targets {
		if cfg.Under(key, cut) {
			f.letGo(key)
		}
	}
	maps.DeleteFunc(f.held, func(part string, _ *structs.Object) bool { return cfg.Under(part, cut) })
	maps.DeleteFunc(f.worn, func(part string, _ []structs.Armour) bool { return cfg.Under(part, cut) })
}

// bleedsOut follows a winner until their wounds have closed, and reports
// whether they died of them.
func bleedsOut(ctx *simContext, winner *fighter, out io.Writer) bool {
	left := winner.object.Unsafe.Health
	for len(winner.object.Unsafe.Wounds) > 0 && !winner.object.Dead() {
		ctx.now = ctx.now.Add(time.Second)
		winner.object.SettleBody(ctx)
	}
	if winner.object.Dead() {
		fmt.Fprintf(out, "%s bleeds to death afterwards.\n", winner.Name)
		return true
	}
	if lost := left - winner.object.Unsafe.Health; lost > 0.05 {
		fmt.Fprintf(out, "%s loses %.1f more before the wounds close.\n", winner.Name, lost)
	}
	return false
}

type summary struct {
	wins       map[string]int
	durations  []time.Duration
	attacks    int
	landed     int
	beaten     int
	helpless   int
	bledOut    int
	wounds     int
	criticals  int
	wear       map[string]float64
	winnerDies int
	escaped    int
	severed    map[string]int
	stoppedBy  map[string]int
}

func (s *summary) add(o outcome) {
	s.wins[o.Winner]++
	s.durations = append(s.durations, o.Duration)
	s.attacks += o.Attacks
	s.landed += o.Landed
	s.beaten += o.Beaten
	if o.Helpless {
		s.helpless++
	}
	if o.WinnerDies {
		s.winnerDies++
	}
	if o.Escaped {
		s.escaped++
	}
	s.bledOut += o.BledOut
	s.wounds += o.Wounds
	s.criticals += o.Criticals
	for name, lost := range o.Wear {
		s.wear[name] += lost
	}
	for part, n := range o.Severed {
		s.severed[part] += n
	}
	for phase, n := range o.StoppedBy {
		s.stoppedBy[phase] += n
	}
}

// limbsLost is the number of parts cut off other than heads.
func (s *summary) limbsLost() int {
	lost := 0
	for part, n := range s.severed {
		if part != "head" {
			lost += n
		}
	}
	return lost
}

func (s *summary) percentile(p float64) time.Duration {
	slices.Sort(s.durations)
	return s.durations[int(p*float64(len(s.durations)-1))].Round(time.Second)
}

// simulate fights a scenario the given number of times and adds up what
// happened. The first logged fights are written to out.
func simulate(sc scenario, fights int, seed uint64, out io.Writer, logged int) *summary {
	sum := &summary{wins: map[string]int{}, stoppedBy: map[string]int{}, severed: map[string]int{}, wear: map[string]float64{}}
	for n := range fights {
		if n == logged {
			out = io.Discard
		}
		fmt.Fprintf(out, "--- %s, fight %d ---\n", sc.Name, n+1)
		// One stream per fight, so a fight can be rerun alone from its numbers.
		sum.add(fight(sc, rand.New(rand.NewPCG(seed, uint64(n))), out))
	}
	return sum
}

func run(scenarios []scenario, only string, fights int, seed uint64, logDir string, loggedFights int) error {
	table := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "scenario\tA wins\tB wins\tno result\tB beaten\tkilled helpless\tbeheaded\tlimbs lost\tcriticals\twounds\tbled out\twinner dies\tescaped\tmedian time\t10%-90% time\tattacks/fight\tparried\tdodged\tblocked\tarmour\tlanded\tweapon wear\tshield wear\tarmour wear")
	for _, sc := range scenarios {
		if !strings.Contains(sc.Name, only) {
			continue
		}
		out := io.Discard
		if logDir != "" {
			f, err := os.Create(filepath.Join(logDir, strings.ReplaceAll(sc.Name, " ", "-")+".log"))
			if err != nil {
				return err
			}
			defer f.Close()
			out = f
		}
		// Seeded by name, so that each scenario has luck of its own and
		// keeps it when others are added or removed.
		named := fnv.New64a()
		named.Write([]byte(sc.Name))
		sum := simulate(sc, fights, seed+named.Sum64(), out, loggedFights)
		pct := func(n int) string { return fmt.Sprintf("%.1f%%", 100*float64(n)/float64(fights)) }
		of := func(n int) string { return fmt.Sprintf("%.0f%%", 100*float64(n)/float64(sum.attacks)) }
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%.1f\t%s\t%s\t%.2f\t%.2f\t%.1f\t%s\t%s\t%s\t%v\t%v-%v\t%.1f\t%s\t%s\t%s\t%s\t%s\t%.1f%%\t%.1f%%\t%.1f%%\n",
			sc.Name, pct(sum.wins[sc.A.Name]), pct(sum.wins[sc.B.Name]), pct(sum.wins[""]),
			float64(sum.beaten)/float64(fights), pct(sum.helpless),
			pct(sum.severed["head"]), float64(sum.limbsLost())/float64(fights),
			float64(sum.criticals)/float64(fights),
			float64(sum.wounds)/float64(fights), pct(sum.bledOut), pct(sum.winnerDies),
			pct(sum.escaped), sum.percentile(0.5), sum.percentile(0.1), sum.percentile(0.9),
			float64(sum.attacks)/float64(fights),
			of(sum.stoppedBy[structs.ParryPhase]), of(sum.stoppedBy[structs.DodgePhase]),
			of(sum.stoppedBy[structs.BlockPhase]), of(sum.stoppedBy[structs.ArmourPhase]), of(sum.landed),
			100*sum.wear["weapon"]/float64(fights), 100*sum.wear["shield"]/float64(fights), 100*sum.wear["armour"]/float64(fights))
	}
	return table.Flush()
}

func main() {
	fights := flag.Int("fights", 2000, "Fights to run per scenario.")
	seed := flag.Uint64("seed", 1, "Seed for the random numbers. The same seed gives the same fights.")
	logDir := flag.String("logs", "", "Directory to write fight logs to, one file per scenario. Empty writes none.")
	logged := flag.Int("logged", 5, "Fights per scenario to write to the log.")
	flag.Float64Var(&swordDamage, "damage", swordDamage, "Written damage of a sword or spear blow. The dagger does half.")
	flag.Float64Var(&swordCritical, "critical", swordCritical, "Damage the most severe critical hit adds for a sword or spear. The dagger adds half.")
	flag.Float64Var(&swordShare, "share", swordShare, "Share of its force a sword or spear blow must keep to be critical. The dagger needs a third less room above it.")
	flag.Float64Var(&beyond, "reach", beyond, "Metres beyond its best distance a test weapon other than the shield and the bow can strike from. 0 means the reach in the combat rules.")
	flag.Float64Var(&effortPenalty, "effort", effortPenalty, "Levels the worst effort roll costs an attack, a defence, footwork or speed.")
	flag.Float64Var(&aimCost, "aimcost", aimCost, "Levels an even aim roll takes off the attack, per level of aim strength. 0 means nobody can aim.")
	flag.Float64Var(&behind, "behind", behind, "Levels a fighter's parry, dodge and block lose to a blow from straight behind them.")
	flag.Float64Var(&opening, "opening", opening, "Levels a parried fighter loses off their dodge and off the parry and block of the parried weapon, for as long as the parried blow took.")
	only := flag.String("only", "", "Run only the scenarios with this in their name.")
	flag.Parse()

	if *logDir != "" {
		if err := os.MkdirAll(*logDir, 0o755); err != nil {
			log.Fatal(err)
		}
	}
	if err := run(scenarios(), *only, *fights, *seed, *logDir, *logged); err != nil {
		log.Fatal(err)
	}
}
