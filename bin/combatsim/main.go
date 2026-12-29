// Command combatsim runs many fights without a server and reports how they
// ended. It is how the combat rules are checked: see the build list in
// docs/combat-system.md.
package main

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"maps"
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

// stepBack is the key of the timer for a fleeing fighter's next step.
const stepBack = "step back"

// footing is how the fighter contests distance with an opponent now at
// distance: for the best distance of its main attack, or to get further
// away if it flees. since is how long the fighter has had to move in.
func (f *fighter) footing(ctx *simContext, opponent *fighter, distance float64, since time.Duration) structs.Footing {
	threat, armed := opponent.attacks[opponent.main]
	var footing structs.Footing
	if armed {
		footing.Reach = threat.Reach(ctx)
	}
	if f.fleeing {
		footing, _ = f.object.Retreating(ctx, distance, footing.Reach)
	} else if attack, found := f.attacks[f.main]; found {
		footing.Skills, footing.Distance = f.object.Footing(ctx, attack.Distance).Skills, attack.Distance
		// One whose attack is spoilt by moving stands still while the
		// target is in reach, and so lets the opponent pick the distance.
		// One who kites stands only until the target is nearer than the
		// attack's best distance, and then backs away.
		if attack.MovePenalty > 0 && attack.Reaches(ctx, distance) && !(f.Kites && distance < structs.Within(attack.Distance, distance)) {
			footing.Skills, footing.Distance, since = nil, distance, 0
		}
	}
	footing.Effort, footing.Time = f.defences.Effort, since
	return footing
}

// contesting is the fighter's footing against one opponent. A fighter
// contests the distance with the target of its main attack only, and one
// who flees with everybody.
func (f *fighter) contesting(ctx *simContext, opponent *fighter, distance float64, since time.Duration) structs.Footing {
	if f.fleeing || f.contests() == opponent {
		return f.footing(ctx, opponent, distance, since)
	}
	return structs.Footing{}
}

// contests is the one opponent the fighter contests distance with: the
// target of its main attack.
func (f *fighter) contests() *fighter {
	return f.targets[f.main]
}

// ready works out whom the fighter attacks and with what right now, and
// times the first use of every attack that is new or newly aimed.
func (f *fighter) ready(ctx *simContext, enemies []*fighter, rng *rand.Rand) {
	f.attacks = map[string]structs.Attack{}
	candidates := worthAttacking(ctx, enemies)
	awake := !f.object.Unconscious(ctx)
	f.fleeing = awake && (f.fleeing || f.object.Unsafe.Health <= f.FleeAt*f.Health)
	switch {
	case f.fleeing:
		f.kit(ctx, candidates)
	case awake && len(candidates) > 0:
		f.attacks = f.kit(ctx, candidates)
	}
	f.main, _ = f.object.MainAttack(ctx, f.attacks)
	maps.DeleteFunc(f.nexts, func(key string, _ time.Time) bool {
		_, found := f.attacks[key]
		return !found && !(key == stepBack && f.fleeing)
	})
	if _, timed := f.nexts[stepBack]; f.fleeing && !timed {
		f.nexts[stepBack] = ctx.now.Add(f.retreat(ctx).Interval(structs.Act(ctx), f.object, rng))
	}
	for _, key := range slices.Sorted(maps.Keys(f.attacks)) {
		if _, timed := f.nexts[key]; !timed {
			attack := f.attacks[key]
			f.nexts[key] = ctx.now.Add(attack.Interval(structs.Act(ctx), f.object, f.targets[key].Name, rng))
			if f.Drawn && ctx.now.Equal(ctx.start) {
				f.nexts[key] = ctx.now
			}
		}
	}
}

func (f *fighter) retreat(ctx *simContext) structs.Retreat {
	cfg, _ := ctx.config.GetBodyConfig(f.Body)
	return cfg.Retreat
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
	every, _ := f.object.Kit(ctx, f.held, f.worn, nil)
	keys := slices.Sorted(maps.Keys(every))
	if main, found := f.object.MainAttack(ctx, every); found && !f.EveryPart {
		keys = []string{main}
	}
	aims := map[string]string{}
	for n, key := range keys {
		aims[key] = f.aim(key, candidates, n).Name
	}
	var attacks map[string]structs.Attack
	attacks, f.defences = f.object.Kit(ctx, f.held, f.worn, aims)
	return attacks
}

// aim returns the target of an attack: the one it has while that one is
// worth attacking, or else a new one. The fighters of a team start on
// different opponents, and the nth attack of one who spreads goes for its
// own. A new target costs the attack its tempo.
func (f *fighter) aim(key string, candidates []*fighter, n int) *fighter {
	if slices.Contains(candidates, f.targets[key]) {
		return f.targets[key]
	}
	if !f.Spread {
		n = 0
	}
	f.targets[key] = candidates[(f.slot+n)%len(candidates)]
	delete(f.nexts, key)
	return f.targets[key]
}

// nextAttack returns the key and time of the fighter's earliest attack.
func (f *fighter) nextAttack() (key string, at time.Time, found bool) {
	for _, candidate := range slices.Sorted(maps.Keys(f.nexts)) {
		if !found || f.nexts[candidate].Before(at) {
			key, at, found = candidate, f.nexts[candidate], true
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
	// attacks is what the fighter can attack with right now, and nexts when
	// each is next due, by the body part that attacks.
	attacks map[string]structs.Attack
	nexts   map[string]time.Time
	// moved is how many metres the fighter has moved since their last
	// attack.
	moved float64
	// main is the part the fighter leads with, if they have an attack.
	main string
	// targets is whom each attack is aimed at.
	targets map[string]*fighter
	// team is 0 for A and 1 for B, and slot the fighter's number in it.
	team, slot int
	// fleeing is whether the fighter is backing out of the fight. One who
	// has started does not stop.
	fleeing bool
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
	f := &fighter{side: s, object: o, team: team, slot: slot, nexts: map[string]time.Time{}, targets: map[string]*fighter{}}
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
	sc    scenario
	ctx   *simContext
	rng   *rand.Rand
	out   io.Writer
	start time.Time
	// teams are those still alive, and enlisted how many each has had.
	teams    [2][]*fighter
	enlisted [2]int
	// escaped is how many of each team got away.
	escaped [2]int
	// line is where the fighters stand.
	line   structs.Line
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
		body.Protect.Cost = protectCost
		if name == "humanoid" {
			body.Effort = sc.Effort
		}
		for partID, part := range body.Parts {
			if _, found := part.Impairs["footwork"]; found {
				part.Impairs = map[string]float64{"footwork": -footLevels, "running": -footLevels}
				body.Parts[partID] = part
			}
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
	rules.Opening = opening
	if sc.NoOpening {
		rules.Opening = 0
	}
	ctx.config.SetCombatRules(rules)
	b := &battle{
		sc: sc, ctx: ctx, rng: rng, out: out, start: start,
		line:   structs.Line{},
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

func (b *battle) run() {
	for !b.finished() {
		attacker, key := b.next()
		if attacker == nil || attacker.nexts[key].Sub(b.start) > fightLimit {
			b.result.Duration = fightLimit
			fmt.Fprintf(b.out, "no result after %v\n", fightLimit)
			return
		}
		b.ctx.now = attacker.nexts[key]
		b.result.Duration = b.ctx.now.Sub(b.start)
		switch {
		case b.bleed():
		case key == stepBack:
			b.stepBack(attacker)
		default:
			b.strike(attacker, key)
		}
	}
}

// next returns whoever attacks next and with which of their attacks, or nil
// if nobody can attack. A tie is settled by the rng so no side is favoured.
func (b *battle) next() (*fighter, string) {
	var tied []*fighter
	var keys []string
	var at time.Time
	for team, fighters := range b.teams {
		for _, f := range fighters {
			f.ready(b.ctx, b.teams[1-team], b.rng)
			if target := f.contests(); target != nil {
				b.meet(f, target)
			}
			key, due, found := f.nextAttack()
			switch {
			case !found:
			case len(tied) == 0 || due.Before(at):
				tied, keys, at = []*fighter{f}, []string{key}, due
			case due.Equal(at):
				tied, keys = append(tied, f), append(keys, key)
			}
		}
	}
	switch len(tied) {
	case 0:
		return nil, ""
	case 1:
		return tied[0], keys[0]
	}
	n := b.rng.IntN(len(tied))
	return tied[n], keys[n]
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
	delete(b.line, dead.object.Unsafe.ID)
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

// apart is how far from another a fighter comes onto the line: as far as
// the scenario says, or else CombatRules.Start.
func (b *battle) apart() float64 {
	return cmp.Or(b.sc.Start, b.ctx.config.GetCombatRules().Start)
}

// meet brings a fighter onto the line when they pick a target, so that
// they have the time until their first blow to move in. They come in
// opposite the target. If the target is not there yet, they come in
// opposite one of the target's team who is: the line cannot know that a
// team stands together, so the scenario says so.
func (b *battle) meet(f, target *fighter) {
	other := target
	if _, found := b.line[target.object.Unsafe.ID]; !found {
		for _, enemy := range b.teams[1-f.team] {
			if _, found := b.line[enemy.object.Unsafe.ID]; found {
				other = enemy
				break
			}
		}
	}
	b.line.Join(b.ctx, f.object.Unsafe.ID, other.object.Unsafe.ID, b.apart())
}

// distance is how far apart two fighters are. One who is not yet on the
// line comes onto it.
func (b *battle) distance(x, y *fighter) float64 {
	b.line.Join(b.ctx, x.object.Unsafe.ID, y.object.Unsafe.ID, b.apart())
	b.line.Join(b.ctx, y.object.Unsafe.ID, x.object.Unsafe.ID, b.apart())
	return b.line.Distance(x.object.Unsafe.ID, y.object.Unsafe.ID)
}

// approach settles the distance between mover and other, and returns it.
// act is the action the move is part of: the attack or the step back it is
// made for.
func (b *battle) approach(act *structs.Action, mover, other *fighter) float64 {
	before := b.distance(mover, other)
	mine := mover.footing(b.ctx, other, before, b.line.Had(b.ctx, mover.object.Unsafe.ID, other.object.Unsafe.ID))
	theirs := other.contesting(b.ctx, mover, before, b.line.Had(b.ctx, other.object.Unsafe.ID, mover.object.Unsafe.ID))
	moved := b.line.Approach(act, mover.object, other.object, mine, theirs, b.rng)
	mover.moved += moved.Attacker
	other.moved += moved.Defender
	return moved.Distance
}

// stepBack is one step of a fleeing fighter away from everyone awake who
// aims at them, the nearest first: that is the one they run from. Once all
// of them are far enough away, the fighter is gone.
func (b *battle) stepBack(f *fighter) {
	retreat := f.retreat(b.ctx)
	act := structs.Act(b.ctx)
	var pursuers []*fighter
	for _, enemy := range b.teams[1-f.team] {
		if slices.Contains(slices.Collect(maps.Values(enemy.targets)), f) && len(enemy.attacks) > 0 {
			pursuers = append(pursuers, enemy)
		}
	}
	slices.SortStableFunc(pursuers, func(x, y *fighter) int {
		return cmp.Compare(structs.Within(b.distance(f, x), b.distance(f, y)), b.distance(f, y))
	})
	for _, enemy := range pursuers {
		if !retreat.Clear(b.distance(f, enemy)) {
			b.approach(act, f, enemy)
		}
	}
	// A step away from one can be a step towards another, so who is far
	// enough is asked when all have moved.
	clear := true
	fmt.Fprintf(b.out, "%7.1fs  %s backs away:", b.result.Duration.Seconds(), f.Name)
	for _, enemy := range pursuers {
		clear = clear && retreat.Clear(b.distance(f, enemy))
		fmt.Fprintf(b.out, " %.2f m from %s", b.distance(f, enemy), enemy.Name)
	}
	if !clear {
		fmt.Fprintln(b.out)
		f.nexts[stepBack] = b.ctx.now.Add(retreat.Interval(act, f.object, b.rng))
		return
	}
	fmt.Fprintf(b.out, " and gets away with %.1f health left.\n", f.object.Unsafe.Health)
	b.escaped[f.team]++
	delete(b.line, f.object.Unsafe.ID)
	b.teams[f.team] = slices.DeleteFunc(b.teams[f.team], func(other *fighter) bool { return other == f })
}

// strike makes one attack and writes what came of it. Only the main attack
// moves the fighter first: a body is in one place, and goes where the
// weapon it leads with wants to be.
func (b *battle) strike(attacker *fighter, key string) {
	defender := attacker.targets[key]

	wasOut := defender.object.Unconscious(b.ctx)
	act := structs.Act(b.ctx)
	distance := b.distance(attacker, defender)
	if key == attacker.main {
		distance = b.approach(act, attacker, defender)
	}
	attack := attacker.attacks[key]
	attack.Moved = attacker.moved
	r := attack.Resolve(act, attacker.object, defender.object, defender.defences, distance, b.rng)
	attacker.nexts[key] = b.ctx.now.Add(r.Next)
	if r.OutOfReach {
		fmt.Fprintf(b.out, "%7.1fs  %s cannot reach %s at %.2f m\n", b.result.Duration.Seconds(), attacker.Name, defender.Name, distance)
		return
	}
	attacker.moved = 0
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
	b.land(defender, r)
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
	}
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
	for i, sc := range scenarios {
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
		sum := simulate(sc, fights, seed+uint64(i), out, loggedFights)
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
	flag.Float64Var(&beyond, "reach", beyond, "Metres beyond its best distance a test weapon other than the shield can strike from. 0 means the reach in the combat rules.")
	flag.Float64Var(&effortPenalty, "effort", effortPenalty, "Levels the worst effort roll costs an attack or defence.")
	flag.Float64Var(&aimCost, "aimcost", aimCost, "Levels an even aim roll takes off the attack, per level of aim strength. 0 means nobody can aim.")
	flag.Float64Var(&protectCost, "protectcost", protectCost, "Levels an even protect roll takes off each defence, per level of protect strength. 0 means nobody can protect parts.")
	flag.Float64Var(&opening, "opening", opening, "Levels a parried fighter loses off their dodge and off rolls with the parried weapon, until their next attack.")
	flag.Float64Var(&footLevels, "foot", footLevels, "Levels of footwork and running a person loses for each foot that does not work.")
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
