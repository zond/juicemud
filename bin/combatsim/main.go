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

// exit is the margin, in metres, the simulator asks for before one who
// flees is free to go, see structs.Fighter.Margin. It stands in for
// the way to the exit of a room.
const exit = 20.0

// worthAttacking is the enemies still on their feet, or all of them when
// none is.
func worthAttacking(ctx *simContext, enemies []*fighter) []*fighter {
	var standing []*fighter
	for _, enemy := range enemies {
		if !enemy.Object.Unconscious(ctx) {
			standing = append(standing, enemy)
		}
	}
	if len(standing) == 0 {
		return enemies
	}
	return standing
}

// order says what the fighter wants right now, for the fight to be
// worked out from: whether they flee, and whom they attack with what.
// One who has passed out wants what they wanted. blows are the blows
// they have under way.
func (f *fighter) order(ctx *simContext, enemies []*fighter, blows map[string]structs.Swing) {
	f.Flees = f.Flees || f.Object.Unsafe.Health <= f.FleeAt*f.Health
	candidates := worthAttacking(ctx, enemies)
	if f.Object.Unconscious(ctx) || len(candidates) == 0 {
		return
	}
	every, _ := f.Object.Kit(ctx, f.Held, f.Worn, nil, f.side.Uses)
	keys := slices.Sorted(maps.Keys(every))
	if main, found := f.Object.MainAttack(ctx, every); found && !f.EveryPart {
		// A blow under way is finished before the fighter changes hands:
		// a hurt hand can move the lead from one blow to the next.
		begun, under := blows[f.led]
		if attack, can := every[f.led]; under && can && begun.Of(attack) {
			main = f.led
		}
		keys, f.led = []string{main}, main
	}
	f.Aims = map[string]string{}
	for n, key := range keys {
		f.Aims[key] = f.aim(key, candidates, n).id()
	}
}

func (f *fighter) id() string {
	return f.Object.Unsafe.ID
}

// aim returns the target of an attack: the one it has while that one is
// worth attacking, or else a new one. The fighters of a team start on
// different opponents, and the nth attack of one who spreads goes for its
// own.
func (f *fighter) aim(key string, candidates []*fighter, n int) *fighter {
	if slices.Contains(candidates, f.targets[key]) {
		return f.targets[key]
	}
	if !f.Spread {
		n = 0
	}
	f.targets[key] = candidates[(f.slot+n)%len(candidates)]
	return f.targets[key]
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

// fighter is a side in one running fight: what the scenario says of
// them, and what the fight is told of them.
type fighter struct {
	side
	*structs.Fighter
	// Member is what the fight remembers of them. Only the tests use it.
	*structs.Member
	// items are what the fighter fights with, by what it is used as.
	items map[string]*structs.Object
	// targets is whom each attack was last aimed at, and led the part
	// one who attacks with their best weapon alone last did so with.
	targets map[string]*fighter
	led     string
	// team is 0 for A and 1 for B, and slot the fighter's number in it.
	team, slot int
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
	f := &fighter{side: s, team: team, slot: slot, targets: map[string]*fighter{},
		Fighter: &structs.Fighter{Object: o, Uses: s.Uses, Kites: s.Kites, Drawn: s.Drawn, Margin: exit}}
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
	f.Held = map[string]*structs.Object{}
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
		f.Held[part] = f.items[name]
	}
	if len(f.Armour) == 0 {
		return
	}
	suit := item("armour", f.ArmourHealth)
	f.Worn = make(map[string][]structs.Armour, len(f.Armour))
	for part, layers := range f.Armour {
		for _, layer := range layers {
			layer.Gear = suit
			f.Worn[part] = append(f.Worn[part], layer)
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

// battle is one fight to the death between two teams. The engine runs
// the fight, see structs.Fight. The battle says who is in it, where
// they come in and what they want, and writes down what happens.
type battle struct {
	sc    scenario
	ctx   *simContext
	rng   *rand.Rand
	out   io.Writer
	fight *structs.Fight
	// teams are those still in the fight, and enlisted how many each has
	// had. of finds the fighter the fight tells of by ID, and cast is
	// what the fight is told of each.
	teams    [2][]*fighter
	enlisted [2]int
	of       map[string]*fighter
	cast     map[string]*structs.Fighter
	// escaped is how many of each team got away.
	escaped [2]int
	result  outcome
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
	return newBattle(sc, ctx, rng, out)
}

// newBattle is a battle of a scenario on a server, with its first
// fighters.
func newBattle(sc scenario, ctx *simContext, rng *rand.Rand, out io.Writer) *battle {
	b := &battle{
		sc: sc, ctx: ctx, rng: rng, out: out,
		fight:  structs.NewFight(ctx),
		of:     map[string]*fighter{},
		cast:   map[string]*structs.Fighter{},
		result: outcome{StoppedBy: map[string]int{}, Severed: map[string]int{}},
	}
	b.fight.Enter = b.enter
	for team, count := range []int{max(sc.Allies, 1), max(sc.Abreast, 1)} {
		for range count {
			b.enlist(team).tire(ctx.start)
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

// enlist adds a fresh fighter to a team and to the fight.
func (b *battle) enlist(team int) *fighter {
	f := newFighter(b.side(team), team, b.enlisted[team])
	b.enlisted[team]++
	b.teams[team] = append(b.teams[team], f)
	b.of[f.id()], b.cast[f.id()] = f, f.Fighter
	b.fight.Join(f.id())
	f.Member = b.fight.Member(f.id())
	return f
}

// tire makes the fighter arrive with the skills of their side spent.
func (f *fighter) tire(at time.Time) {
	for name, left := range f.Spent {
		skill := f.Object.Unsafe.Skills[name]
		skill.LastBase, skill.LastUsedAt = left, structs.Stamp(at).Uint64()
		f.Object.Unsafe.Skills[name] = skill
	}
}

// run plays the fight until a team is gone or the time is up.
func (b *battle) run() {
	for !b.finished() {
		if !b.step(b.ctx.start.Add(fightLimit)) {
			b.result.Duration = fightLimit
			fmt.Fprintf(b.out, "no result after %v\n", fightLimit)
			return
		}
	}
}

// step has the fight go on once: it is settled for what everybody
// wants now, and if nothing comes of that the next thing happens in
// it, at its time. It reports false if that time is never, or after
// until.
func (b *battle) step(until time.Time) bool {
	if b.settle() {
		return true
	}
	at := b.fight.Next(b.ctx, b.cast)
	if at.IsZero() || at.After(until) {
		return false
	}
	b.ctx.now = at
	b.saw(b.fight.Advance(b.ctx, b.cast, b.rng))
	return true
}

// order has everybody say what they want right now.
func (b *battle) order() {
	for team, fighters := range b.teams {
		for _, f := range fighters {
			f.order(b.ctx, b.teams[1-team], b.fight.Blows(f.id()))
		}
	}
}

// settle has everybody say what they want right now and the fight
// worked out for it. It reports whether something came of that which
// must be acted on before the fight is settled.
func (b *battle) settle() bool {
	b.order()
	events := b.fight.Settle(b.ctx, b.cast, b.rng)
	b.saw(events)
	return len(events) > 0
}

// saw writes down what happened in the fight, and does what is the
// battle's to do about it.
func (b *battle) saw(events []structs.FightEvent) {
	b.result.Duration = b.ctx.now.Sub(b.ctx.start)
	for _, event := range events {
		b.tell(event)
	}
}

// tell writes down one thing that happened in the fight, and does what
// is the battle's to do about it.
func (b *battle) tell(event structs.FightEvent) {
	switch e := event.(type) {
	case structs.Struck:
		b.struck(e)
	case structs.Died:
		f := b.of[e.Fighter]
		if e.Bled {
			b.result.BledOut++
			fmt.Fprintf(b.out, "%7.1fs  %s has bled to death.\n", b.result.Duration.Seconds(), f.Name)
		} else {
			b.result.Helpless = e.Helpless
			fmt.Fprintf(b.out, "%s dies.\n", f.Name)
		}
		b.bury(f)
	case structs.PassedOut:
		fmt.Fprintf(b.out, "%s passes out.\n", b.of[e.Fighter].Name)
	case structs.GotClear:
		// The margin stood in for the way out: one who is clear is gone.
		f := b.of[e.Fighter]
		fmt.Fprintf(b.out, "%7.1fs  %s gets away with %.1f health left.\n", b.result.Duration.Seconds(), f.Name, f.Object.Unsafe.Health)
		b.escaped[f.team]++
		b.fight.Leave(b.cast, f.id())
		b.dismiss(f)
	}
}

// dismiss takes a fighter out of their team.
func (b *battle) dismiss(gone *fighter) {
	b.teams[gone.team] = slices.DeleteFunc(b.teams[gone.team], func(f *fighter) bool { return f == gone })
	delete(b.cast, gone.id())
}

// bury takes a dead fighter out of their team. One of B is replaced
// while there are more in line.
func (b *battle) bury(dead *fighter) {
	b.dismiss(dead)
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
		fmt.Fprintf(b.out, "%s wins with %.1f health left.\n", winner.Name, winner.Object.Unsafe.Health)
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

// enter puts a fighter onto the plane, see structs.Fight.Enter: as far
// from an enemy as the scenario says, and a metre round the enemy for
// each of their own team who is on it. So a team comes in side by side,
// and getting round an enemy takes time. They come in facing the one
// they are to fight, or if that one is not there yet one of that one's
// team who is: the plane cannot know that a team stands together, so
// the scenario says so. If none of them is, the one they are to fight
// is the first of the fight, and stands where the plane begins.
func (b *battle) enter(_ structs.Context, who, toward string) {
	f, plane := b.of[who], b.fight.Plane
	on := func(other *fighter) bool {
		_, found := plane[other.Object.Unsafe.ID]
		return found
	}
	enemy := b.of[toward]
	if !on(enemy) {
		if at := slices.IndexFunc(b.teams[1-f.team], on); at >= 0 {
			enemy = b.teams[1-f.team][at]
		} else {
			plane[enemy.Object.Unsafe.ID] = structs.Place{}
		}
	}
	mates := 0
	for _, mate := range b.teams[f.team] {
		if on(mate) {
			mates++
		}
	}
	apart, side := b.apart(), 1-2*float64(f.team)
	sin, cos := math.Sincos(float64(mates) / apart)
	at := plane.At(b.ctx, enemy.Object.Unsafe.ID)
	at.X, at.Y = at.X+side*apart*cos, at.Y+apart*sin
	plane[f.Object.Unsafe.ID] = structs.Place{At: at}
}

// struck counts and writes a blow that landed or fell short.
func (b *battle) struck(e structs.Struck) {
	attacker, defender, r := b.of[e.Attacker], b.of[e.Defender], e.Result
	// What was thrown is in no hand any more.
	if e.Attack.Thrown {
		maps.DeleteFunc(attacker.Held, func(_ string, item *structs.Object) bool { return item == e.Attack.Weapon.Item })
	}
	if r.OutOfReach {
		fmt.Fprintf(b.out, "%7.1fs  %s's %s falls short of %s at %.2f m\n", b.result.Duration.Seconds(), attacker.Name, e.Part, defender.Name, e.Distance)
		return
	}
	b.result.Attacks++

	who := attacker.Name + "'s " + e.Part
	fmt.Fprintf(b.out, "%7.1fs  %s attacks %s at %.2f m: force %.2f",
		b.result.Duration.Seconds(), who, defender.Name, e.Distance, r.Force)
	for _, phase := range []string{structs.ParryPhase, structs.DodgePhase, structs.BlockPhase, structs.ArmourPhase} {
		if removed, found := r.Removed[phase]; found {
			fmt.Fprintf(b.out, ", %s -%.2f", phase, removed)
		}
	}
	switch {
	case r.StoppedBy != "":
		b.result.StoppedBy[r.StoppedBy]++
		fmt.Fprintf(b.out, " -> stopped by %s\n", r.StoppedBy)
	case e.Attack.Hold.Effect == "":
		b.land(defender, r)
	case r.Held <= 0:
		fmt.Fprintf(b.out, " -> takes no hold on %s\n", defender.Name)
	case r.Part == "":
		b.result.Landed++
		fmt.Fprintf(b.out, " -> holds %s at %.2f\n", defender.Name, r.Held)
	default:
		fmt.Fprintf(b.out, " -> holds %s at %.2f", defender.Name, r.Held)
		b.land(defender, r)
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
		total, r.Part, defender.Name, defender.Object.Unsafe.Health, defender.Health)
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
// off and the parts below it. What another part still holds or wears
// stays, load and all.
func (f *fighter) shed(ctx *simContext, cut string) {
	cfg, _ := ctx.config.GetBodyConfig(f.Body)
	maps.DeleteFunc(f.Held, func(part string, _ *structs.Object) bool { return cfg.Under(part, cut) })
	maps.DeleteFunc(f.Worn, func(part string, _ []structs.Armour) bool { return cfg.Under(part, cut) })
}

// bleedsOut follows a winner until their wounds have closed, and reports
// whether they died of them.
func bleedsOut(ctx *simContext, winner *fighter, out io.Writer) bool {
	left := winner.Object.Unsafe.Health
	for len(winner.Object.Unsafe.Wounds) > 0 && !winner.Object.Dead() {
		ctx.now = ctx.now.Add(time.Second)
		winner.Object.SettleBody(ctx)
	}
	if winner.Object.Dead() {
		fmt.Fprintf(out, "%s bleeds to death afterwards.\n", winner.Name)
		return true
	}
	if lost := left - winner.Object.Unsafe.Health; lost > 0.05 {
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
