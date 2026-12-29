package main

import (
	"io"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/zond/juicemud/structs"
)

// The fights are random but seeded, so each result is the same every run.
// Most claims are orderings with a margin, and the few that give a range
// keep it wide, so tuning the rules does not break them unless it breaks
// what they say.
//
// Every claim about real fights names what it rests on. Nobody has measured
// win rates between different weapons, so a source here supports the
// direction of a claim, never its size, unless the source measured one.
const invariantFights = 800

type measure func(*summary) float64

func aWins(s *summary) float64   { return float64(s.wins["A"]) / float64(len(s.durations)) }
func escapes(s *summary) float64 { return float64(s.escaped) / float64(len(s.durations)) }
func beaten(s *summary) float64  { return float64(s.beaten) / float64(len(s.durations)) }
func seconds(s *summary) float64 { return s.percentile(0.5).Seconds() }
func winnerDies(s *summary) float64 {
	return float64(s.winnerDies) / float64(len(s.durations))
}

// results runs scenarios by name, each once however often it is asked for.
type results struct {
	t      *testing.T
	fights int
	byName map[string]scenario
	done   map[string]*summary
}

func newResults(t *testing.T) *results {
	r := &results{t: t, fights: invariantFights, byName: map[string]scenario{}, done: map[string]*summary{}}
	for _, sc := range scenarios() {
		r.byName[sc.Name] = sc
	}
	return r
}

func (r *results) of(name string, m measure) float64 {
	r.t.Helper()
	sc, found := r.byName[name]
	if !found {
		r.t.Fatalf("no scenario named %q", name)
	}
	if r.done[name] == nil {
		r.done[name] = simulate(sc, r.fights, 1, io.Discard, 0)
	}
	return m(r.done[name])
}

// ordering says the first scenario scores higher than the second by at
// least a margin.
type ordering struct {
	claim, basis string
	more, less   string
	by           float64
	of           measure
}

func (r *results) check(orderings []ordering) {
	r.t.Helper()
	for _, c := range orderings {
		more, less := r.of(c.more, c.of), r.of(c.less, c.of)
		if more < less+c.by {
			r.t.Errorf("%s (%s): %q gave %.2f and %q gave %.2f, want the first higher by %.2f", c.claim, c.basis, c.more, more, c.less, less, c.by)
		}
	}
}

const even = "parry and dodge, equal"

// Sources, by the short name used below. Silver, Merkert, and Johnson and
// MacKay were read; the others are known through summaries.
const (
	// George Silver, Paradoxes of Defence (1599), section 21, ranks the
	// weapons: short staff and half pike over two-handed sword over
	// one-handed. A polemic, not data, and he also holds that a weapon can
	// be too long. He does not cover the dagger here.
	silver = "Silver 1599"
	// Rating systems of the Elo kind, used for fencing and HEMA, rest on
	// win rate rising steadily with the skill gap, with upsets at any
	// small gap.
	elo = "Elo-type ratings"
	// Williams, The Knight and the Blast Furnace (2003): mail resists
	// sword cuts at the energy a man delivers, and points do better
	// against it.
	williams = "Williams 2003"
	// Karger, Niemeyer and Brinkmann (1999), physical activity after
	// sharp-force wounds: people stay active for seconds to minutes with
	// wounds that kill them.
	karger = "Karger et al. 1999"
	// Merkert (2019) timed longsword bouts between nine fencers, ended by
	// one decisive hit or two lesser ones: mean 25 s, from 8 s to 89 s.
	merkert = "Merkert 2019"
	// Johnson and MacKay (2015), on numbers in melee: more attackers win,
	// and narrow ground gives the outnumbered one-on-one fights. Nothing
	// on fleeing.
	johnson = "Johnson and MacKay 2015"
	// Boxers hit measurably less hard when tired. It supports the
	// direction only: the loss measured was a few percent.
	fatigue = "boxing fatigue studies"
	// Walking in plate took about twice the energy of walking without. It
	// supports the direction only, and was not measured in a fight. Mail
	// is inferred from it.
	askew = "Askew and others 2012"
	// What people who spar with mixed weapons say, on forums and in
	// videos, known through summaries: a spear in two hands is shortened
	// or uses its butt when a sword gets inside, a spear in one hand is
	// close to useless there. Opinion, with no tallies found.
	practice = "sparring accounts"
	// Measured: about 5.5 s for an armed man to cover 30 m, 3.5 to 7 s
	// between shots of a war bow, and arrows shot at shields, mail and
	// plate. No tally of archers against swordsmen was found, so only
	// the directions are asked for.
	archery = "closing times and arrow tests"
	// Things no study was found for, that follow from how bodies work.
	plain = "common sense"
)

// TestEvenFightsAreEven checks that nothing favours one side of a mirror
// match. It rests on symmetry alone.
func TestEvenFightsAreEven(t *testing.T) {
	r := newResults(t)
	for _, name := range []string{
		even,
		"all three, equal",
		"A dagger, B dagger",
		"hands: fist against fist",
		"both mail",
		"many: two against two",
		"stance: both aggressive",
	} {
		if got := r.of(name, aWins); got < 0.4 || got > 0.6 {
			t.Errorf("%s: A wins %.0f%%, want about half", name, 100*got)
		}
	}
}

// TestFightsMatchWhatIsKnown checks the rules against what is known about
// real fights.
func TestFightsMatchWhatIsKnown(t *testing.T) {
	r := newResults(t)
	r.check([]ordering{
		{"a longer weapon wins", silver, "A spear, B sword", even, 0.1, aWins},
		{"a longer weapon wins", plain, even, "A dagger, B sword", 0.1, aWins},
		{"a longer weapon wins", plain, "A spear, B dagger", even, 0.1, aWins},
		{"an archer does better the further off the fight starts", archery, "A bow, B sword, from 30 m", "A bow, B sword, from 2 m", 0.05, aWins},
		{"an archer who backs away from a runner is caught", archery, "A bow, B sword, from 30 m", "A bow that backs away, B sword, from 30 m", 0.15, aWins},
		{"a shield is cover from arrows", archery, "A bow, B sword, from 30 m", "A bow, B sword and shield, from 30 m", 0.1, aWins},
		{"plate keeps arrows out", archery, "A bow, B sword, from 30 m", "A bow, B sword in plate, from 30 m", 0.3, aWins},
		// A spear in one hand cannot be shortened once the sword is
		// past its point. The accounts do not say it beats a sword, only
		// that it does worse against one than the spear in two hands.
		{"a spear in one hand holds a sword off worse than one in two", practice, "A spear, B sword", "A short spear, B sword", 0.05, aWins},
		{"a longer weapon wins", plain, "A spear, B short spear", even, 0.1, aWins},
		{"a two-handed weapon is worse in one hand", plain, "A spear, B sword", "A spear in one hand, B sword", 0.05, aWins},
		{"a two-handed sword beats a one-handed", silver, "hands: greatsword against sword", even, 0.03, aWins},
		{"armed beats unarmed", plain, even, "hands: fist against sword", 0.3, aWins},

		{"more skill wins more", elo, "A 2 better at sword only", even, 0.1, aWins},
		{"more skill wins more", elo, "A 5 better at sword only", "A 2 better at sword only", 0.05, aWins},

		{"the stronger hits harder", plain, "A 10 better at strength only", even, 0.05, aWins},
		{"the stronger hits harder", plain, "A 20 better at strength only", "A 10 better at strength only", 0.03, aWins},
		{"armour helps", plain, "A leather, B none", even, 0.1, aWins},
		{"heavier armour helps more", plain, "A mail, B none", "A leather, B none", 0.1, aWins},
		{"heavier armour helps more", plain, "A plate, B mail", even, 0.1, aWins},
		// The spear against the sword in mail would not do here: the
		// spear gains from mail even when mail stops both alike.
		{"mail stops cuts better than thrusts", williams, "A dagger, B sword, both mail", "A dagger, B sword", 0.1, aWins},
		{"armour lengthens a fight", plain, "both mail", even, 10, seconds},

		{"numbers win", johnson, even, "many: one against two", 0.3, aWins},
		{"numbers win", johnson, "many: one, 5 better, against two", "many: one, 5 better, against three", 0.05, aWins},
		{"numbers win", johnson, "many: three against two", even, 0.2, aWins},
		{"it is harder to flee when tired", fatigue, "stamina: flee: from a sword", "stamina: flee: from a sword, straight from three fights", 0.3, escapes},
		// Straight from three fights next to nobody gets away from a
		// fresh pursuer, under a load or not, so that would not do here.
		{"it is harder to flee under a load", askew, "stamina: flee: in weightless mail from a sword, straight from one fight", "stamina: flee: in mail from a sword, straight from one fight", 0.1, escapes},
		{"it is harder to flee from more", plain, "flee: from a sword", "flee: from two swords", 0.2, escapes},

		{"the fresh beat the tired", fatigue, "stamina: A fresh, B straight from one fight", "stamina: parry and dodge, equal", 0.03, aWins},
		{"the more tired, the worse", fatigue, "stamina: A fresh, B straight from three fights", "stamina: A fresh, B straight from one fight", 0.05, aWins},
		{"mail tires its wearer", askew, "stamina: sword in weightless mail, from three fights, against fresh sword", "stamina: sword in mail, from three fights, against fresh sword", 0.1, aWins},
		{"plate tires its wearer", askew, "stamina: sword in weightless plate, from three fights, against fresh sword", "stamina: sword in plate, from three fights, against fresh sword", 0.15, aWins},

		{"a hurt foot is worse for one who needs distance", plain, "legs: spear against sword", "legs: spear on one foot against sword", 0.1, aWins},
		{"two hurt feet are worse than one", plain, "legs: spear on one foot against sword", "legs: spear on no feet against sword", 0.05, aWins},
		// A dagger wins too seldom against a sword for a wide margin.
		{"a hurt foot is worse for one who needs distance", plain, "legs: dagger against sword", "legs: dagger on one foot against sword", 0.05, aWins},
		{"a lame opponent is easier", plain, "legs: spear against sword on one foot", "legs: spear against sword", 0.05, aWins},
		{"it is harder to flee on a hurt foot", plain, "flee: from a sword", "legs: flee on one foot from a sword", 0.2, escapes},
		{"it is easier to flee from the lame", plain, "legs: flee from a sword on one foot", "flee: from a sword", 0.05, escapes},
		{"a weapon in too few hands is worse", plain, "hands: greatsword against sword", "hands: greatsword in one hand against sword", 0.2, aWins},
		{"a weapon in too few hands tires sooner", plain, "stamina: effort only: two hands, 5 better, against a line of 20", "stamina: effort only: one hand, 5 better, against a line of 20", 1, beaten},
		{"a shield helps", plain, "A has a shield, B has none", even, 0.1, aWins},
		{"one who cannot parry is worse off", plain, even, "A cannot parry, B can", 0.2, aWins},
	})

	// The weaker fighter still wins sometimes.
	if got := r.of("A 2 better at sword only", aWins); got > 0.95 {
		t.Errorf("upsets happen (%s): two levels better wins %.0f%%, want the weaker to win sometimes", elo, 100*got)
	}
	// Some winners die of their wounds afterwards.
	if got := r.of(even, winnerDies); got < 0.02 || got > 0.3 {
		t.Errorf("mortal wounds do not stop a fighter at once (%s): the winner dies afterwards in %.0f%% of even fights, want between 2%% and 30%%", karger, 100*got)
	}
	// The measured bouts ended on a hit judged decisive, and ours go on
	// until one side is dead, so the range is kept loose.
	if got := r.of(even, seconds); got < 10 || got > 60 {
		t.Errorf("an even unarmoured fight lasts tens of seconds (%s): median %.0f s", merkert, got)
	}
}

// TestOurOwnRules checks what the design promises and no source says: that
// a choice helps when done well and hurts when done badly (design goal 6 of
// docs/combat-system.md), and that skill counts wherever it is used.
func TestOurOwnRules(t *testing.T) {
	const goal = "the design"
	newResults(t).check([]ordering{
		{"holding a stance well pays", goal, "stance: aggressive, 10 better at it, against none", "stance: aggressive against none", 0.1, aWins},
		{"holding a stance badly costs", goal, "stance: aggressive against none", "stance: aggressive, 10 worse at it, against none", 0.1, aWins},
		{"a trained aim beats an untrained", goal, "aim: head 5, aim 10 better", "aim: head 5, aim 10 worse", 0.1, aWins},
		{"skill at everything beats skill at one thing", goal, "A 2 better at everything", "A 2 better at sword only", 0.05, aWins},
		// A margin below zero says "not worse by more than this".
		{"a second weapon does not make the first worse", goal, "hands: sword and fist against sword", "hands: sword against sword", -0.08, aWins},
		{"a fist that cannot reach adds nothing", goal, "hands: sword against sword", "hands: sword and fist against sword", -0.08, aWins},
		{"a quicker weapon holds off two better", goal, "many: one dagger, 3 better, against two daggers", "many: one slow dagger, 3 better, against two daggers", 0.08, aWins},
		{"a second weapon that reaches helps", goal, "hands: two daggers against sword", "hands: one of two daggers against sword", 0.1, aWins},
		{"training with two weapons pays", goal, "hands: two daggers, 10 better at it, against sword", "hands: two daggers against sword", 0.03, aWins},
		{"skill can beat numbers", goal, "many: one, 5 better, against two", "many: one against two", 0.3, aWins},
		{"an opening after a parry shortens the fight", goal, "parry and dodge, equal, a parry opens nobody", "parry and dodge, equal", 1.5, seconds},
		{"footwork gets the short weapon in", goal, "A dagger, 5 better footwork, B sword", "A dagger, B sword", 0.2, aWins},
	})
}

// TestAimingIsATrade checks that aiming at body parts pays where there is
// a reason for it and for those trained in it, and costs otherwise (design
// goal 6 of docs/combat-system.md). The effects are a few points each, so
// these fights are run more often than the others.
func TestAimingIsATrade(t *testing.T) {
	const goal = "the design"
	r := newResults(t)
	r.fights = 3000
	r.check([]ordering{
		{"a trained aimer gains by aiming", goal, "aim: head 5, aim 10 better", "aim: none against none", 0.03, aWins},
		{"an untrained aimer loses by aiming", goal, "aim: none against none", "aim: head 5, aim 10 worse", 0.05, aWins},
		{"aiming hard without the training for it costs", goal, "aim: none against none", "aim: head 10", 0.08, aWins},
		{"a bare part is a better aim than an armoured one", goal, "aim: head 5 against a mail shirt", "aim: torso 5 against a mail shirt", 0.05, aWins},
		{"aiming at a bare part pays against armour", goal, "aim: head 5 against a mail shirt, aim 5 better", "aim: none against a mail shirt", 0.03, aWins},
		{"aiming at armour does not pay", goal, "aim: none against a mail shirt", "aim: torso 5 against a mail shirt", 0.05, aWins},
	})
}

func TestAFightStartsAtTheRulesDistanceUnlessTheScenarioSaysOtherwise(t *testing.T) {
	config := structs.NewServerConfig()
	x, y := newFighter(side{Name: "x"}, 0, 0), newFighter(side{Name: "y"}, 1, 0)
	b := &battle{ctx: &simContext{config: config}, line: structs.Line{}}
	if got, want := b.distance(x, y), structs.DefaultCombatRules().Start; got != want {
		t.Errorf("a fight started at %v m, want the %v of the combat rules", got, want)
	}
	b.sc.Start, b.line = 30, structs.Line{}
	if got := b.distance(x, y); got != 30 {
		t.Errorf("a fight in a scenario that starts at 30 m started at %v m", got)
	}
}

func TestATeamComesOntoTheLineTogetherAndTheDeadLeaveIt(t *testing.T) {
	ctx := &simContext{config: structs.NewServerConfig(), now: time.Unix(1000, 0)}
	b := &battle{ctx: ctx, line: structs.Line{}, out: io.Discard}
	for team := range 2 {
		for slot := range 2 {
			b.teams[team] = append(b.teams[team], newFighter(side{Name: []string{"A", "B"}[team]}, team, slot))
		}
	}
	a1, a2, b1, b2 := b.teams[0][0], b.teams[0][1], b.teams[1][0], b.teams[1][1]
	// Each picks a target who is not on the line yet.
	b.meet(a1, b1)
	b.meet(a2, b2)
	b.meet(b2, a2)
	if b.distance(a1, a2) != 0 || b.distance(b1, b2) != 0 || b.distance(a1, b2) != structs.DefaultCombatRules().Start {
		t.Errorf("two against two came onto the line as %+v", b.line)
	}
	if got := b.line["A2"].Moved; !got.Equal(ctx.now) {
		t.Errorf("A2 has moved up to %v, want the time they picked a target", got)
	}
	b.bury(a1)
	if _, found := b.line["A"]; found {
		t.Errorf("the dead are still on the line")
	}
}

// mustered is a battle whose fighters have picked their targets and come
// onto the line, a second ago.
func mustered(t *testing.T, sc scenario) *battle {
	t.Helper()
	b := muster(sc, rand.New(rand.NewPCG(1, 1)), io.Discard)
	b.next()
	b.ctx.now = b.ctx.now.Add(time.Second)
	return b
}

// stand puts a fighter at a place on the line.
func (b *battle) stand(f *fighter, at float64) {
	place := b.line[f.object.Unsafe.ID]
	place.At = at
	b.line[f.object.Unsafe.ID] = place
}

func TestOneWhoGetsAwayLeavesTheLineAndThoseFarEnoughStandStill(t *testing.T) {
	sc := scenario{A: with(person("A", 10), func(s *side) { s.FleeAt = 1 }), B: person("B", 10), Abreast: 2}
	b := mustered(t, sc)
	a, near, far := b.teams[0][0], b.teams[1][0], b.teams[1][1]
	b.stand(a, 0)
	b.stand(near, 5)
	b.stand(far, 100)
	b.stepBack(a)
	if got := b.line[far.object.Unsafe.ID]; got.At != 100 || !got.Moved.Before(b.ctx.now) {
		t.Errorf("one who was far enough away was moved by a step back: %+v", got)
	}
	if b.escaped[0] != 0 {
		t.Fatalf("one fled 5 m from a pursuer and was gone")
	}
	b.stand(near, 100)
	b.stepBack(a)
	if _, found := b.line[a.object.Unsafe.ID]; found || b.escaped[0] != 1 || len(b.teams[0]) != 0 {
		t.Errorf("one with everybody 100 m off: on the line %v, escaped %v, team %v", found, b.escaped[0], b.teams[0])
	}
}

func TestAShotForgetsTheMovingBeforeIt(t *testing.T) {
	archer := with(person("A", 10), holding("bow", "bow"))
	b := mustered(t, scenario{A: archer, B: person("B", 10), Start: 30})
	a := b.teams[0][0]
	a.moved = 3
	b.strike(a, a.main)
	if a.moved != 0 {
		t.Errorf("an archer who shot has still moved %v m since their last shot", a.moved)
	}
}

func TestAnAttackOutOfReachForgetsNoMoving(t *testing.T) {
	b := mustered(t, scenario{A: person("A", 10), B: person("B", 10), Start: 30})
	a := b.teams[0][0]
	a.moved = 3
	b.strike(a, a.main)
	if b.result.Attacks != 0 {
		t.Fatalf("a sword reached from 30 m")
	}
	if a.moved < 3 {
		t.Errorf("one who could not reach has moved %v m since their last attack, want the 3 from before and what they ran", a.moved)
	}
}

func TestAnArcherWhoKitesStandsAtTheirBestDistance(t *testing.T) {
	archer := with(person("A", 10), func(s *side) { holding("bow", "bow")(s); s.Kites = true })
	b := mustered(t, scenario{A: archer, B: person("B", 10), Start: 30})
	a, target := b.teams[0][0], b.teams[1][0]
	best := a.attacks[a.main].Distance
	// A distance on the line is a rounding error off: here a little under.
	if got := a.footing(b.ctx, target, best-1e-9, time.Second); got.Skills != nil {
		t.Errorf("an archer a rounding error inside their best distance backs away: %+v", got)
	}
	if got := a.footing(b.ctx, target, best-1, time.Second); got.Skills == nil {
		t.Errorf("an archer who kites stands with the target a metre inside their best distance")
	}
}

func TestOnlyTheMainAttackMovesTheFighter(t *testing.T) {
	both := with(person("A", 10), func(s *side) { holding("", "sword")(s); s.EveryPart = true })
	b := mustered(t, scenario{A: both, B: person("B", 10), Start: 10})
	a := b.teams[0][0]
	id := a.object.Unsafe.ID
	before := b.line[id]
	b.strike(a, "leftHand")
	if got := b.line[id]; got != before {
		t.Errorf("a fist beside a sword moved the fighter from %+v to %+v", before, got)
	}
	b.strike(a, a.main)
	if got := b.line[id]; got.At == before.At {
		t.Errorf("the main attack of one 10 m off did not move them")
	}
}
