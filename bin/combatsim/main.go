// Command combatsim runs many fights without a server and reports how they
// ended. It is how the combat rules are checked: see the build list in
// docs/combat-system.md.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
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
	// Attack is nil for something that does not fight back.
	Attack   *structs.Attack
	Defences structs.Defences
	// Footwork is the skills rolled to get to, or keep, a distance.
	Footwork map[string]bool
	// Spent is what is left, from 0 to 1, of skills used just before the
	// fight, by skill name. It is how a side arrives tired.
	Spent map[string]float32
}

// footing is how the fighter contests distance: with its footwork, for the
// best distance of its attack. One that cannot attack does not contest.
func (f *fighter) footing(ctx structs.Context) structs.Footing {
	if !f.canAttack(ctx) {
		return structs.Footing{}
	}
	return structs.Footing{Skills: f.Footwork, Distance: f.Attack.Distance}
}

func (f *fighter) canAttack(ctx structs.Context) bool {
	return f.Attack != nil && !f.Attack.Weapon.Broken() && !f.object.Unconscious(ctx)
}

type scenario struct {
	Name string
	A, B side
	// Line is how many of B stand in line. A fresh one steps up when the
	// one before dies, while A keeps its wounds and tiredness. Zero is one.
	Line         int
	SkillConfigs map[string]structs.SkillConfig
}

// fighter is a side in one running fight.
type fighter struct {
	side
	object *structs.Object
	// items are what the fighter fights with, by what it is used as.
	items map[string]*structs.Object
	next  time.Time
}

func newFighter(s side) *fighter {
	if s.Body == "" {
		s.Body = "humanoid"
	}
	o := &structs.Object{Unsafe: &structs.ObjectDO{
		ID:           s.Name,
		Health:       s.Health,
		MaxHealth:    s.Health,
		BodyConfigID: s.Body,
		Skills:       map[string]structs.Skill{},
	}}
	for name, level := range s.Skills {
		o.Unsafe.Skills[name] = structs.Skill{Name: name, Practical: level, Theoretical: level}
	}
	f := &fighter{side: s, object: o}
	f.equip()
	return f
}

// The numbers for the test gear are placeholders. Every item gives a roll
// made with it 10 levels less when its condition is gone.
const (
	weaponHealth = 10
	shieldHealth = 40
	// weaponWear is the share of the damage a weapon deals that it takes
	// itself, before the wear roll.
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
	if f.Attack != nil {
		attack := *f.Attack
		attack.Weapon, attack.WearFactor = item("weapon", weaponHealth), weaponWear
		attack.Wear, attack.Sparing = structs.Challenge{Skills: attack.Skills, Level: 10}, weaponSparing
		f.Attack = &attack
		f.Defences.Parry.Gear = attack.Weapon
	}
	if len(f.Defences.Block.Skills) > 0 {
		f.Defences.Block.Gear = item("shield", shieldHealth)
	}
	if len(f.Defences.Armour) == 0 {
		return
	}
	suit := item("armour", f.ArmourHealth)
	worn := make(map[string][]structs.Armour, len(f.Defences.Armour))
	for part, layers := range f.Defences.Armour {
		for _, layer := range layers {
			layer.Gear = suit
			worn[part] = append(worn[part], layer)
		}
	}
	f.Defences.Armour = worn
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
	// WinnerDies is whether the winner bled to death afterwards.
	WinnerDies bool
	// Helpless is whether the loser passed out before the blow that killed.
	Helpless bool
	// Parts counts the blows that landed, by body part.
	Parts map[string]int
	// Severed counts the parts cut off, by body part.
	Severed map[string]int
	// StoppedBy counts the attacks each phase stopped, by phase name.
	StoppedBy map[string]int
}

// fight runs one fight to the death and writes what happened to out.
func fight(sc scenario, rng *rand.Rand, out io.Writer) (result outcome) {
	start := time.Unix(1_000_000_000, 0)
	ctx := &simContext{Context: context.Background(), now: start, config: structs.NewServerConfig()}
	for name, cfg := range sc.SkillConfigs {
		ctx.config.SetSkillConfig(name, cfg)
	}
	for name, body := range structs.DefaultBodyConfigs() {
		ctx.config.SetBodyConfig(name, body)
	}
	for name, kind := range structs.DefaultDamageTypes() {
		ctx.config.SetDamageType(name, kind)
	}

	fighters := []*fighter{newFighter(sc.A), newFighter(sc.B)}
	for _, f := range fighters {
		for name, left := range f.Spent {
			skill := f.object.Unsafe.Skills[name]
			skill.LastBase, skill.LastUsedAt = left, structs.Stamp(start).Uint64()
			f.object.Unsafe.Skills[name] = skill
		}
	}
	for i, f := range fighters {
		if f.Attack != nil {
			f.next = start.Add(f.Attack.Interval(ctx, f.object, fighters[1-i].Name, rng))
		}
	}

	distance := startDistance(fighters)

	result = outcome{StoppedBy: map[string]int{}, Parts: map[string]int{}, Severed: map[string]int{}}
	defer func() { result.Wear = fighters[0].wear() }()
	// dies handles a death and reports whether it ended the fight.
	dies := func(dead, other *fighter) bool {
		if dead == fighters[1] {
			result.Beaten++
		}
		if dead == fighters[0] || result.Beaten >= sc.Line {
			result.Winner = other.Name
			fmt.Fprintf(out, "%s dies. %s wins with %.1f health left.\n",
				dead.Name, other.Name, other.object.Unsafe.Health)
			result.WinnerDies = bleedsOut(ctx, other, out)
			return true
		}
		fmt.Fprintf(out, "%s number %d dies. %s has %.1f health left and faces the next.\n",
			dead.Name, result.Beaten, other.Name, other.object.Unsafe.Health)
		fighters[1] = newFighter(sc.B)
		fighters[1].next = ctx.now.Add(sc.B.Attack.Interval(ctx, fighters[1].object, other.Name, rng))
		distance = startDistance(fighters)
		return false
	}
	for {
		attacker, defender := nextAttacker(ctx, fighters, rng)
		if attacker == nil || attacker.next.Sub(start) > fightLimit {
			result.Duration = fightLimit
			fmt.Fprintf(out, "no result after %v\n", fightLimit)
			return result
		}
		ctx.now = attacker.next
		result.Duration = ctx.now.Sub(start)
		attacker.object.SettleBody(ctx)
		defender.object.SettleBody(ctx)
		if attacker.object.Dead() && defender.object.Dead() {
			fmt.Fprintf(out, "%7.1fs  both have bled to death.\n", result.Duration.Seconds())
			return result
		}
		if bled, other := bledOut(attacker, defender); bled != nil {
			result.BledOut++
			fmt.Fprintf(out, "%7.1fs  %s has bled to death.\n", result.Duration.Seconds(), bled.Name)
			if dies(bled, other) {
				return result
			}
			continue
		}
		result.Attacks++

		wasOut := defender.object.Unconscious(ctx)
		distance = structs.Approach(ctx, attacker.object, defender.object, attacker.footing(ctx), defender.footing(ctx), distance, rng)
		r := attacker.Attack.Resolve(ctx, attacker.object, defender.object, defender.Defences, distance, rng)
		attacker.next = ctx.now.Add(r.Next)

		fmt.Fprintf(out, "%7.1fs  %s attacks %s at %.2f m: force %.2f",
			result.Duration.Seconds(), attacker.Name, defender.Name, distance, r.Force)
		for _, phase := range []string{structs.ParryPhase, structs.DodgePhase, structs.BlockPhase, structs.ArmourPhase} {
			if removed, found := r.Removed[phase]; found {
				fmt.Fprintf(out, ", %s -%.2f", phase, removed)
			}
		}
		if r.StoppedBy != "" {
			result.StoppedBy[r.StoppedBy]++
			fmt.Fprintf(out, " -> stopped by %s\n", r.StoppedBy)
			continue
		}
		result.Landed++
		result.Parts[r.Part]++
		total := 0.0
		for _, amount := range r.Damage {
			total += amount
		}
		fmt.Fprintf(out, " -> %.1f damage to the %s, %s at %.1f of %.0f",
			total, r.Part, defender.Name, defender.object.Unsafe.Health, defender.Health)
		if r.Severity > 0 {
			result.Criticals++
			fmt.Fprintf(out, ", critical %.2f", r.Severity)
		}
		if r.Bleeding > 0 {
			result.Wounds++
			fmt.Fprintf(out, ", bleeding %.2f/s", r.Bleeding)
		}
		fmt.Fprintln(out)
		if r.Severed {
			result.Severed[r.Part]++
			fmt.Fprintf(out, "%s's %s is cut off.\n", defender.Name, r.Part)
		}
		if !defender.object.Dead() {
			if !wasOut && defender.object.Unconscious(ctx) {
				fmt.Fprintf(out, "%s passes out.\n", defender.Name)
			}
			continue
		}
		result.Helpless = wasOut
		if dies(defender, attacker) {
			return result
		}
	}
}

// bledOut returns whichever of the two has died, and the other.
func bledOut(a, b *fighter) (dead, other *fighter) {
	switch {
	case a.object.Dead():
		return a, b
	case b.object.Dead():
		return b, a
	}
	return nil, nil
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

// startDistance is as far apart as the longer weapon wants: it gets the
// first say, and the shorter has to work its way in.
func startDistance(fighters []*fighter) float64 {
	distance := 0.0
	for _, f := range fighters {
		if f.Attack != nil {
			distance = max(distance, f.Attack.Distance)
		}
	}
	return distance
}

// nextAttacker returns whoever attacks next and whom they attack, or nil if
// nobody can attack. A tie is settled by the rng so neither side is favoured.
func nextAttacker(ctx structs.Context, fighters []*fighter, rng *rand.Rand) (attacker, defender *fighter) {
	a, b := fighters[0], fighters[1]
	switch aCan, bCan := a.canAttack(ctx), b.canAttack(ctx); {
	case !aCan && !bCan:
		return nil, nil
	case !bCan:
		return a, b
	case !aCan:
		return b, a
	case a.next.Equal(b.next) && rng.IntN(2) == 0, a.next.Before(b.next):
		return a, b
	default:
		return b, a
	}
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
	parts      map[string]int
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
	s.bledOut += o.BledOut
	s.wounds += o.Wounds
	s.criticals += o.Criticals
	for name, lost := range o.Wear {
		s.wear[name] += lost
	}
	for part, n := range o.Parts {
		s.parts[part] += n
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

func run(scenarios []scenario, fights int, seed uint64, logDir string, loggedFights int) error {
	table := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "scenario\tA wins\tB wins\tno result\tB beaten\tkilled helpless\tbeheaded\tlimbs lost\tcriticals\twounds\tbled out\twinner dies\tmedian time\t10%-90% time\tattacks/fight\tparried\tdodged\tblocked\tarmour\tlanded\tweapon wear\tshield wear\tarmour wear")
	for i, sc := range scenarios {
		out := io.Discard
		if logDir != "" {
			f, err := os.Create(filepath.Join(logDir, strings.ReplaceAll(sc.Name, " ", "-")+".log"))
			if err != nil {
				return err
			}
			defer f.Close()
			out = f
		}
		sum := &summary{wins: map[string]int{}, stoppedBy: map[string]int{}, parts: map[string]int{}, severed: map[string]int{}, wear: map[string]float64{}}
		for n := range fights {
			if n == loggedFights {
				out = io.Discard
			}
			fmt.Fprintf(out, "--- %s, fight %d ---\n", sc.Name, n+1)
			// One stream per fight, so a fight can be rerun alone from its numbers.
			sum.add(fight(sc, rand.New(rand.NewPCG(seed+uint64(i), uint64(n))), out))
		}
		pct := func(n int) string { return fmt.Sprintf("%.1f%%", 100*float64(n)/float64(fights)) }
		of := func(n int) string { return fmt.Sprintf("%.0f%%", 100*float64(n)/float64(sum.attacks)) }
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%.1f\t%s\t%s\t%.2f\t%.2f\t%.1f\t%s\t%s\t%v\t%v-%v\t%.1f\t%s\t%s\t%s\t%s\t%s\t%.1f%%\t%.1f%%\t%.1f%%\n",
			sc.Name, pct(sum.wins[sc.A.Name]), pct(sum.wins[sc.B.Name]), pct(sum.wins[""]),
			float64(sum.beaten)/float64(fights), pct(sum.helpless),
			pct(sum.severed["head"]), float64(sum.limbsLost())/float64(fights),
			float64(sum.criticals)/float64(fights),
			float64(sum.wounds)/float64(fights), pct(sum.bledOut), pct(sum.winnerDies),
			sum.percentile(0.5), sum.percentile(0.1), sum.percentile(0.9),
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
	flag.Float64Var(&swordDamage, "damage", swordDamage, "Damage of a perfect sword or spear blow. The dagger does half.")
	flag.Float64Var(&swordCritical, "critical", swordCritical, "Damage the most severe critical hit adds for a sword or spear. The dagger adds half.")
	flag.Float64Var(&swordShare, "share", swordShare, "Share of its force a sword or spear blow must keep to be critical. The dagger needs a third less room above it.")
	flag.Parse()

	if *logDir != "" {
		if err := os.MkdirAll(*logDir, 0o755); err != nil {
			log.Fatal(err)
		}
	}
	if err := run(scenarios(), *fights, *seed, *logDir, *logged); err != nil {
		log.Fatal(err)
	}
}
