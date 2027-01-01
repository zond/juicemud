package main

import (
	"encoding/json"
	"io"
	"math"
	"math/rand/v2"
	"slices"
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
		{"plate tires its wearer", askew, "stamina: sword in weightless plate, from three fights, against fresh sword", "stamina: sword in plate, from three fights, against fresh sword", 0.1, aWins},

		{"a hurt foot is worse for one who needs distance", plain, "A spear, B sword", "legs: spear on one foot against sword", 0.1, aWins},
		{"two hurt feet are worse than one", plain, "legs: spear on one foot against sword", "legs: spear on no feet against sword", 0.05, aWins},
		// A dagger wins too seldom against a sword for a wide margin.
		{"a hurt foot is worse for one who needs distance", plain, "A dagger, B sword", "legs: dagger on one foot against sword", 0.05, aWins},
		{"one who cannot step fights worse", plain, even, "legs: sword on one foot against sword", 0.15, aWins},
		{"two hurt feet are worse than one", plain, "legs: sword on one foot against sword", "legs: sword on no feet against sword", 0.1, aWins},
		{"a weapon that needs the legs less loses less with them", plain, "legs: steady sword on no feet against sword", "legs: sword on no feet against sword", 0.15, aWins},
		{"a lame opponent is easier", plain, "legs: spear against sword on one foot", "A spear, B sword", 0.05, aWins},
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
		{"a second weapon does not make the first worse", goal, "hands: sword and fist against sword", "parry and dodge, equal", -0.08, aWins},
		{"a fist that cannot reach adds nothing", goal, "parry and dodge, equal", "hands: sword and fist against sword", -0.08, aWins},
		{"a quicker weapon holds off two better", goal, "many: one dagger, 3 better, against two daggers", "many: one slow dagger, 3 better, against two daggers", 0.08, aWins},
		{"a second weapon that reaches helps", goal, "hands: two daggers against sword", "hands: one of two daggers against sword", 0.1, aWins},
		{"training with two weapons pays", goal, "hands: two daggers, 10 better at it, against sword", "hands: two daggers against sword", 0.03, aWins},
		{"skill can beat numbers", goal, "many: one, 5 better, against two", "many: one against two", 0.3, aWins},
		{"an opening after a parry shortens the fight", goal, "parry and dodge, equal, a parry opens nobody", "parry and dodge, equal", 1.5, seconds},
		{"footwork gets the short weapon in", goal, "A dagger, 5 better footwork, B sword", "A dagger, B sword", 0.2, aWins},
		// The test net holds for 4 seconds and is easy to dodge, which
		// is what makes it worth about a sword arm in a duel, see
		// docs/combat-targets.md. It stops one runner in ten, and the
		// margin leaves room for chance at this number of fights.
		{"a net keeps one who flees from getting away", goal, "flee: from a sword", "flee: from a sword and a net", 0.04, escapes},
		{"wrestling helps the one who grabs", goal, "hands: grab and fist, 5 better at wrestling, against both fists", "hands: grab and fist against both fists", 0.1, aWins},
	})
}

// TestWrestlingAgainstBoxing checks the directions that the counts of
// mixed martial arts fights give, see docs/combat-targets.md: the one
// who also holds beats the one who only strikes, by more if that one
// knows no wrestling, and holding with one hand and striking with the
// other beats holding with both.
func TestWrestlingAgainstBoxing(t *testing.T) {
	const ufc = "UFC statistics"
	newResults(t).check([]ordering{
		{"one who holds and strikes beats one who only strikes", ufc, "hands: grab and fist against both fists", "hands: grab and fist against grab and fist", 0.03, aWins},
		{"one who knows no wrestling is easier to hold", ufc, "hands: grab and fist against both fists who know no wrestling", "hands: grab and fist against both fists", 0.08, aWins},
		{"holding and striking beats holding alone", ufc, "hands: grab and fist against both fists", "hands: both hands grab against both fists", 0.06, aWins},
	})
}

// TestOneWhoIsHeldIsEasierForTheOthers checks that a hold by one lets
// the blows of the other land: one who is 3 levels better with their
// fists beats two who each grab and punch 47% of the time when a hold
// takes nothing off the defences, and 26% when it takes the 9 levels
// of the built-in hold.
func TestOneWhoIsHeldIsEasierForTheOthers(t *testing.T) {
	const name = "many: both fists, 3 better, against two with a grab and a fist"
	if got := newResults(t).of(name, aWins); got > 0.37 {
		t.Errorf("%s: A wins %.0f%%, want under 37%%", name, 100*got)
	}
}

// TestOneWhoHoldsIsEasierForTheOthers checks that holding one of
// several enemies is a risk, and not a ruinous one. One who is 3
// levels better beats two boxers 23% of the time with both fists, 17%
// while holding one of them with one hand and 20% with both. If
// holding cost the holder nothing it would be a shelter, and at the 9
// levels that being held costs the holder with one hand would win
// 14%. The differences asked for are a few points, so these fights
// are run more often than the others.
func TestOneWhoHoldsIsEasierForTheOthers(t *testing.T) {
	const (
		goal     = "the design"
		boxer    = "many: both fists, 3 better, against two with both fists"
		oneHand  = "many: grab and fist, 3 better, against two with both fists"
		twoHands = "many: both hands grab, 3 better, against two with both fists"
	)
	r := newResults(t)
	r.fights = 6000
	// A margin below zero says "not worse by more than this".
	r.check([]ordering{
		{"one hand that holds among enemies is a risk", goal, boxer, oneHand, 0.03, aWins},
		{"one hand that holds among enemies is not ruin", goal, oneHand, boxer, -0.08, aWins},
		{"two hands that hold among enemies are a risk", goal, boxer, twoHands, 0.015, aWins},
		{"two hands that hold among enemies are not ruin", goal, twoHands, boxer, -0.07, aWins},
	})
}

// TestANetHelpsAgainstOneWhoStays checks that a net thrown once is worth
// the hand it takes in a duel. It is worth a few points, so these fights
// are run more often than the others: over fewer, a net that did nothing
// would pass half the time.
func TestANetHelpsAgainstOneWhoStays(t *testing.T) {
	r := newResults(t)
	r.fights = 8000
	r.check([]ordering{
		{"a net helps against one who stays", "the design", "hands: sword and net against sword", "hands: sword and fist against sword", 0.015, aWins},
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
		{"a trained aimer gains by aiming", goal, "aim: head 5, aim 10 better", "parry and dodge, equal", 0.03, aWins},
		{"an untrained aimer loses by aiming", goal, "parry and dodge, equal", "aim: head 5, aim 10 worse", 0.05, aWins},
		{"aiming hard without the training for it costs", goal, "parry and dodge, equal", "aim: head 10", 0.08, aWins},
		{"a bare part is a better aim than an armoured one", goal, "aim: head 5 against a mail shirt", "aim: torso 5 against a mail shirt", 0.05, aWins},
		// Stray blows that find a foot also count, since one on hurt
		// feet fights worse, so it takes a well trained aim to beat
		// them clearly.
		{"aiming at a bare part pays against armour", goal, "aim: head 5 against a mail shirt, aim 10 better", "aim: none against a mail shirt", 0.05, aWins},
		{"aiming at armour does not pay", goal, "aim: none against a mail shirt", "aim: torso 5 against a mail shirt", 0.05, aWins},
	})
}

func TestAFightStartsAtTheRulesDistanceUnlessTheScenarioSaysOtherwise(t *testing.T) {
	config := structs.NewServerConfig()
	apart := func(sc scenario) float64 {
		b := newBattle(sc, &simContext{config: config}, rand.New(rand.NewPCG(1, 1)), io.Discard)
		x, y := b.teams[0][0], b.teams[1][0]
		b.enter(b.ctx, x.id(), y.id())
		b.enter(b.ctx, y.id(), x.id())
		return b.distance(x, y)
	}
	sc := scenario{A: side{Name: "x"}, B: side{Name: "y"}}
	if got, want := apart(sc), structs.DefaultCombatRules().Start; got != want {
		t.Errorf("a fight started at %v m, want the %v of the combat rules", got, want)
	}
	sc.Start = 30
	if got := apart(sc); got != 30 {
		t.Errorf("a fight in a scenario that starts at 30 m started at %v m", got)
	}
}

// mustered is a battle brought up to date at its start: the fighters
// have picked their targets, come onto the plane and been set moving.
func mustered(t *testing.T, sc scenario) *battle {
	t.Helper()
	b := muster(sc, rand.New(rand.NewPCG(1, 1)), io.Discard)
	b.plan()
	return b
}

// arranged is a battle whose fighters were put in place before the
// fight was first worked out: arrange does it.
func arranged(t *testing.T, sc scenario, arrange func(b *battle)) *battle {
	t.Helper()
	b := muster(sc, rand.New(rand.NewPCG(1, 1)), io.Discard)
	arrange(b)
	b.plan()
	return b
}

// put puts a fighter at a place on the plane, standing.
func (b *battle) put(f *fighter, at structs.Point) {
	b.fight.Put(f.id(), at)
}

// stand puts a fighter that far up the X axis of the plane, standing.
func (b *battle) stand(f *fighter, at float64) {
	b.put(f, structs.Point{X: at})
}

func TestOneWhoFleesIsGoneWhenEverybodyIsFarEnoughAway(t *testing.T) {
	sc := scenario{A: with(person("A", 10), func(s *side) { s.FleeAt = 1 }), B: person("B", 10), Abreast: 2}
	b := mustered(t, sc)
	a, near, far := b.teams[0][0], b.teams[1][0], b.teams[1][1]
	b.stand(a, 0)
	b.stand(near, 5)
	b.stand(far, 100)
	if !b.plan() || b.escaped[0] != 0 {
		t.Fatalf("one fled 5 m from a pursuer and was gone")
	}
	b.stand(near, 100)
	if b.plan() {
		t.Errorf("the fight goes on after the only one of a team got away")
	}
	if _, found := b.fight.Plane[a.Object.Unsafe.ID]; found || b.escaped[0] != 1 || len(b.teams[0]) != 0 {
		t.Errorf("one with everybody 100 m off: on the plane %v, escaped %v, team %v", found, b.escaped[0], b.teams[0])
	}
}

func TestOneWhoHasBegunToFleeDoesNotTurnBack(t *testing.T) {
	sc := scenario{A: with(person("A", 10), func(s *side) { s.FleeAt = 0.5 }), B: person("B", 10)}
	b := mustered(t, sc)
	a, other := b.teams[0][0], b.teams[1][0]
	if a.Flees || !b.attacks(a, other) {
		t.Fatalf("one at full health who flees at half flees %v and attacks %v", a.Flees, b.attacks(a, other))
	}
	a.Object.Unsafe.Health = 4
	b.plan()
	if !a.Flees || b.attacks(a, other) {
		t.Fatalf("one at 4 of 10 health who flees at half flees %v and attacks %v", a.Flees, b.attacks(a, other))
	}
	a.Object.Unsafe.Health = 10
	b.plan()
	if !a.Flees || b.attacks(a, other) {
		t.Errorf("one who fled and is whole again flees %v and attacks %v, want still fleeing", a.Flees, b.attacks(a, other))
	}
}

func TestOneWhoCannotAttackHoldsNobodyInTheFight(t *testing.T) {
	flees := func(s *side) { s.FleeAt = 1 }
	// Each is the other's target, 3 m apart, and neither attacks.
	b := muster(scenario{A: with(person("A", 10), flees), B: with(person("B", 10), flees)}, rand.New(rand.NewPCG(1, 1)), io.Discard)
	a, other := b.teams[0][0], b.teams[1][0]
	b.order()
	went := b.fight.Settle(b.ctx, b.cast, b.rng)
	if got := b.holding(a); len(got) != 0 {
		t.Errorf("one who flees from one who flees is held by %v, want by nobody: nobody is after them", len(got))
	}
	if struck, did := b.blow(other, b.leads(other)); did {
		t.Errorf("one who flees struck a blow: %+v", struck)
	}
	b.saw(went)
	if b.plan() || b.escaped[0] != 1 {
		t.Errorf("with nobody after them, %v of team A got away, want the one", b.escaped[0])
	}
}

func TestAShotForgetsTheMovingBeforeIt(t *testing.T) {
	// Too healthy for the shots to end the fight, and the target cannot
	// come and make the archer move.
	archer := with(with(person("A", 10), holding("bow", "bow")), hardy)
	b := mustered(t, scenario{A: archer, B: with(person("B", 10), stuck), Start: 30})
	a := b.teams[0][0]
	// The archer walks while the first arrow is on its way, and stands
	// from when it is loosed.
	walking := b.place(a)
	walking.Velocity, walking.Since, walking.Until = structs.Point{X: 2}, b.ctx.now, b.ctx.now.Add(time.Minute)
	b.fight.Plane[a.id()] = walking
	if first := b.struckBy(t, a); first.Attack.Moved <= 0 {
		t.Fatalf("an archer who walked before the shot had moved %v m as it was loosed: the test shows nothing", first.Attack.Moved)
	}
	b.fight.Plane.Stand(b.ctx, a.id())
	if second := b.struckBy(t, a); second.Attack.Moved != 0 {
		t.Errorf("an archer who shot and stood had moved %v m since their last shot as the next was loosed", second.Attack.Moved)
	}
}

func TestABlowThatFallsShortWasStillMade(t *testing.T) {
	// The target cannot come back to where the blow reaches them.
	b := mustered(t, scenario{A: person("A", 10), B: with(person("B", 10), noFeet), Start: 1})
	a, target := b.teams[0][0], b.teams[1][0]
	if len(b.blows(a)) != 1 {
		t.Fatalf("a swordsman a metre from their target has begun %v blows", len(b.blows(a)))
	}
	// The target is out of reach by the time the blow lands, and the
	// swordsman has walked after them.
	b.stand(target, b.at(a).X+30)
	short := b.struckBy(t, a)
	if !short.Result.OutOfReach || short.Attack.Moved <= 0 {
		t.Fatalf("the blow at a target 30 m off fell short: %v, after %v m walked; the test shows nothing", short.Result.OutOfReach, short.Attack.Moved)
	}
	if len(b.blows(a)) != 0 || b.result.Attacks != 0 {
		t.Errorf("after a blow that fell short: %v blows on the way, %v attacks that could land", len(b.blows(a)), b.result.Attacks)
	}
	if next, did := b.blow(a, b.leads(a)); !did || next.Attack.Moved != 0 {
		t.Errorf("a blow struck right after one that fell short was struck: %v, after %v m moved; want none since the last", did, next.Attack.Moved)
	}
}

func TestAnArcherWhoKitesStandsAtTheirBestDistance(t *testing.T) {
	archer := with(person("A", 10), func(s *side) { holding("bow", "bow")(s); s.Kites = true })
	// The target is up the X axis, that much inside the best distance.
	going := func(inside float64) structs.Point {
		b := arranged(t, scenario{A: archer, B: person("B", 10)}, func(b *battle) {
			b.stand(b.teams[0][0], 0)
			b.stand(b.teams[1][0], b.weapon(b.teams[0][0]).Distance-inside)
		})
		return b.going(b.teams[0][0])
	}
	// A distance on the plane is a rounding error off: here a little under.
	if got := going(1e-9); got != (structs.Point{}) {
		t.Errorf("an archer a rounding error inside their best distance backs away: %+v", got)
	}
	if got := going(1); got.X >= 0 {
		t.Errorf("an archer who kites goes %+v with the target a metre inside their best distance, want away from them", got)
	}
}

func TestOneWhoStandsToShootIsNotMoved(t *testing.T) {
	archer := with(person("A", 10), holding("bow", "bow"))
	b := mustered(t, scenario{A: archer, B: person("B", 10), Start: 30})
	a, target := b.teams[0][0], b.teams[1][0]
	if got := b.fight.Plane[a.Object.Unsafe.ID]; got.Velocity != (structs.Point{}) || !b.due(a).IsZero() {
		t.Errorf("an archer with the target in reach moves: %+v", got)
	}
	if got := b.fight.Plane[target.Object.Unsafe.ID]; got.Velocity == (structs.Point{}) || b.due(target).IsZero() {
		t.Errorf("a swordsman 30 m from an archer stands: %+v", got)
	}
	// With a target who cannot come, there is no movement to look at,
	// and nothing happens until the arrow lands.
	b = mustered(t, scenario{A: archer, B: with(person("B", 10), stuck), Start: 30})
	a = b.teams[0][0]
	if at, who, _ := b.next(); who != a || !at.After(b.ctx.now.Add(time.Second)) {
		t.Errorf("an archer and a target who both stand: the fight needs attention %v from now, for a blow of %v; want when the arrow lands, more than a second on", at.Sub(b.ctx.now), who)
	}
}

func TestABlowBeginsWhenTheTargetComesIntoReach(t *testing.T) {
	both := with(person("A", 10), func(s *side) { holding("", "sword")(s); s.EveryPart = true; hardy(s) })
	b := mustered(t, scenario{A: both, B: with(person("B", 10), stuck), Start: 10})
	a, target := b.teams[0][0], b.teams[1][0]
	if len(b.blows(a)) != 0 {
		t.Fatalf("one 10 m from their target has begun %v blows", len(b.blows(a)))
	}
	for len(b.blows(a)) == 0 {
		at, _, _ := b.next()
		if at.IsZero() {
			t.Fatalf("nothing more happens, and no blow has begun")
		}
		b.ctx.now = at
		b.plan()
	}
	if got, want := b.distance(a, target), b.weapon(a).Range(b.ctx); structs.Within(want, got) != got {
		t.Errorf("the first blow began %v m from the target, want at the edge of the sword's reach, %v", got, want)
	}
	// The fist beside the sword is still out of reach, and waits.
	if blows := b.blows(a); len(blows) != 1 || blows["rightHand"].With != a.items["weapon"].Unsafe.ID {
		t.Errorf("at the edge of the sword's reach the blows begun are %v, want the sword's alone", blows)
	}
	// They lead with the sword, and so go on to its distance, and not
	// to that of the fist.
	b.played(5*time.Second, func() {})
	sword, _ := b.ctx.config.GetWeaponConfig("sword")
	if got, want := b.distance(a, target), sword.Attacks[sword.Default].Distance; b.going(a) != (structs.Point{}) || math.Abs(got-want) > 1e-3 {
		t.Errorf("one with a sword and a fist, and a target who cannot move, goes %+v, %v m from them; want standing at the sword's distance, %v m", b.going(a), got, want)
	}
}

func TestAnArrowOnTheStringIsLoosedAtOnce(t *testing.T) {
	archer := with(person("A", 10), func(s *side) { holding("bow", "bow")(s); s.Drawn = true })
	b := mustered(t, scenario{A: archer, B: person("B", 10), Start: 30})
	a := b.teams[0][0]
	bow := b.leads(a)
	if got, begun := b.blows(a)[bow]; !begun || !got.Lands.Equal(b.ctx.start) {
		t.Fatalf("the first shot with an arrow on the string is begun: %v, and lands %v after the start", begun, got.Lands.Sub(b.ctx.start))
	}
	b.strike(a, bow)
	b.plan()
	if got, begun := b.blows(a)[bow]; !begun || !got.Lands.After(b.ctx.start) {
		t.Errorf("the second shot lands at once too")
	}
}

func TestOneWhoseWeaponChangesMovesToItsDistanceAndGivesUpTheBlow(t *testing.T) {
	b := mustered(t, scenario{A: person("A", 10), B: person("B", 10), Start: 1.2})
	a := b.teams[0][0]
	if got := b.place(a); got.Velocity != (structs.Point{}) || len(b.blows(a)) != 1 {
		t.Fatalf("a swordsman at their distance moves at %v m/s and has begun %v blows", got.Velocity, len(b.blows(a)))
	}
	// The hand now holds a dagger, which does not reach from here.
	b.ctx.now = b.ctx.now.Add(time.Millisecond)
	a.Held["rightHand"] = &structs.Object{Unsafe: &structs.ObjectDO{ID: "A's dagger", Health: weaponHealth, MaxHealth: weaponHealth, BodyConfigID: "object", WeaponConfigID: "dagger"}}
	b.plan()
	dagger := b.weapon(a)
	if b.leads(a) != "rightHand" || dagger.Weapon.Item != a.Held["rightHand"] || dagger.Reaches(b.ctx, 1.2) {
		t.Fatalf("with a dagger in the hand the main attack is %q, %+v", b.leads(a), dagger)
	}
	// The two now want different distances inside the reach of the
	// sword, so it comes to footwork.
	if got := b.place(a); got.Since != b.ctx.now || !b.contested(a) {
		t.Errorf("the movement of one whose sword became a dagger was not worked out anew: %+v, with footwork deciding: %v", got, b.contested(a))
	}
	if got := b.blows(a); len(got) != 0 {
		t.Errorf("the blow begun with the sword is still on its way for the dagger: %+v", got)
	}

	// A weapon that is made for another distance and reaches as far as
	// it did is a reason to work the movement out anew too.
	b = mustered(t, scenario{A: person("A", 10), B: person("B", 10), Start: 1.2})
	a = b.teams[0][0]
	reach := b.weapon(a).Reach(b.ctx)
	cfg, _ := b.ctx.config.GetWeaponConfig("sword")
	attack := cfg.Attacks[cfg.Default]
	attack.Distance = 1
	attack.Outer = reach - attack.Distance
	cfg.Attacks = map[string]structs.Attack{cfg.Default: attack}
	b.ctx.config.SetWeaponConfig("sword", cfg)
	if got := b.weapon(a); got.Reach(b.ctx) != reach || got.Distance != 1 {
		t.Fatalf("the sword is now made for %v m and reaches %v m, want for 1 m and the %v m it reached: the test shows nothing", got.Distance, got.Reach(b.ctx), reach)
	}
	b.ctx.now = b.ctx.now.Add(time.Millisecond)
	b.plan()
	if got := b.place(a); got.Since != b.ctx.now || got.Velocity == (structs.Point{}) {
		t.Errorf("one whose sword is made for a nearer distance goes %+v, want set moving from now", got)
	}
}

func TestABlowIsGivenUpForANewTarget(t *testing.T) {
	b := mustered(t, scenario{A: person("A", 10), B: person("B", 10), Abreast: 2, Start: 1})
	a := b.teams[0][0]
	lead := b.leads(a)
	first := a.targets[lead]
	if len(b.blows(a)) != 1 {
		t.Fatalf("a swordsman a metre from their target has begun %v blows", len(b.blows(a)))
	}
	begun := b.blows(a)[lead]
	b.ctx.now = b.ctx.now.Add(time.Millisecond)
	b.plan()
	if a.targets[lead] != first || b.blows(a)[lead] != begun {
		t.Errorf("aiming again at a target still worth attacking gave it or the blow up")
	}
	other := b.teams[1][0]
	if other == first {
		other = b.teams[1][1]
	}
	// The first is not worth attacking any more, and the other is out
	// of reach, so that no new blow begins.
	out(first)
	b.put(other, structs.Point{X: b.at(a).X + 30})
	b.plan()
	if got := a.targets[lead]; got != other || b.partner(a) != other || len(b.blows(a)) != 0 {
		t.Errorf("after turning to a new target %v blows are on their way", len(b.blows(a)))
	}
}

// With a sword whose speed is rolled with the sword skill, and a skill
// that is spent by one use, the next blow is no slower than the first
// only if it begins in the action of the landing.
func TestTheNextBlowBeginsInTheActionOfTheLanding(t *testing.T) {
	sc := scenario{A: person("A", 10), B: person("B", 10), Start: 1,
		SkillConfigs: map[string]structs.SkillConfig{"sword": {Recharge: 10}}}
	b := muster(sc, rand.New(rand.NewPCG(1, 1)), io.Discard)
	cfg, _ := b.ctx.config.GetWeaponConfig("sword")
	attack := cfg.Attacks["attack"]
	attack.Speed = attack.Skills
	cfg.Attacks = map[string]structs.Attack{"attack": attack}
	b.ctx.config.SetWeaponConfig("sword", cfg)
	b.plan()
	a := b.teams[0][0]
	lead := b.leads(a)
	first := b.blows(a)[lead]
	if first.Took == 0 {
		t.Fatalf("no blow has begun")
	}
	b.ctx.now = first.Lands
	b.strike(a, lead)
	if !b.plan() {
		t.Fatalf("the fight was over after one blow")
	}
	// In an action of its own the speed roll finds the skill spent, and
	// the blow takes many times as long.
	if second := b.blows(a)[lead]; second.Took == 0 || second.Took > 3*first.Took {
		t.Errorf("the first blow took %v and the next, begun as it landed, %v", first.Took, second.Took)
	}
}

// chain is four who stand in a row: A moves for B, B for C, and C and D
// for each other. A stands where C does, in front of B, so they have no
// way round B to go.
func chain(t *testing.T) (b *battle, a, bb, c, d *fighter) {
	t.Helper()
	b = arranged(t, scenario{A: person("A", 10), B: person("B", 10), Allies: 2, Abreast: 2}, func(b *battle) {
		a, c, bb, d = b.teams[0][0], b.teams[0][1], b.teams[1][0], b.teams[1][1]
		for f, target := range map[*fighter]*fighter{a: bb, bb: c, c: d, d: c} {
			f.retarget(b.leads(f), target)
		}
		for f, at := range map[*fighter]float64{a: 0, bb: -1.2, c: 0, d: 30} {
			b.stand(f, at)
		}
	})
	for f, target := range map[*fighter]*fighter{a: bb, bb: c, c: d, d: c} {
		if got := b.partner(f); got != target {
			t.Fatalf("%s moves for %v, want for %s: the test shows nothing", f.Name, got, target.Name)
		}
	}
	return b, a, bb, c, d
}

func TestEverybodyIsWorkedOutAfterTheOneTheyMoveFor(t *testing.T) {
	b, a, bb, c, d := chain(t)
	speed := func(f *fighter) float64 {
		velocity := b.fight.Plane[f.Object.Unsafe.ID].Velocity
		if velocity.Y != 0 {
			t.Errorf("%s, in a row along the X axis, moves at %+v, off it", f.Name, velocity)
		}
		return velocity.X
	}
	if speed(c) <= 0 || speed(d) >= 0 {
		t.Fatalf("two swordsmen 30 m apart move at %v and %v m/s, want towards each other", speed(c), speed(d))
	}
	// B has C where they want them, and keeps up as C sets out. Worked
	// out before the pair, B would find C standing and stand.
	if speed(bb) <= 0 {
		t.Errorf("one who moves for somebody in a pair moves at %v m/s, want after them", speed(bb))
	}
	// And A keeps up with B, which takes working B out first.
	if speed(a) <= 0 {
		t.Errorf("one who moves for one who moves for another moves at %v m/s, want after them", speed(a))
	}
}

func TestOneWhoMovesForSomebodySetMovingAnewIsWorkedOutAnew(t *testing.T) {
	b, a, bb, c, d := chain(t)
	all := []*fighter{a, bb, c, d}
	places := func() (result []structs.Place) {
		for _, f := range all {
			result = append(result, b.place(f))
		}
		return result
	}
	// With nothing changed and nobody's time come, nobody is worked out.
	was := places()
	next, _, _ := b.next()
	b.ctx.now = b.ctx.now.Add(50 * time.Millisecond)
	b.plan()
	at, _, _ := b.next()
	if got := places(); !slices.Equal(got, was) || !at.Equal(next) {
		t.Fatalf("with nothing changed and nobody's time come, somebody was worked out anew: %+v, was %+v; the fight needs attention at %v, was %v", got, was, at, next)
	}
	// D is slowed, which is a reason to work D out, and C who moves for
	// D. B moves for C, and A for B.
	b.hold(d, 0.3, time.Minute)
	b.plan()
	for _, f := range all {
		if got := b.place(f); got.Since != b.ctx.now {
			t.Errorf("when D was slowed and set moving anew, %s was not worked out anew: %+v", f.Name, got)
		}
	}
}

// met is a battle of one against two that has just been worked out
// with A moving for the first of the two, who is that far up the X axis
// from them. The other is 100 m off, and holds nobody.
func met(t *testing.T, a, enemy side, apart float64) (b *battle, f, first, other *fighter) {
	t.Helper()
	b = arranged(t, scenario{A: a, B: enemy, Abreast: 2}, func(b *battle) {
		f, first, other = b.teams[0][0], b.teams[1][0], b.teams[1][1]
		b.stand(f, 0)
		b.stand(first, apart)
		b.stand(other, 100)
		f.retarget(b.leads(f), first)
	})
	if got := b.partner(f); got != first {
		t.Fatalf("with the other 100 m off, the one moves for %v, want the first of the two", got)
	}
	return b, f, first, other
}

// near has the three of a battle stand with the other of the two nearer
// than the first.
func (b *battle) near(f, first, other *fighter) {
	b.stand(f, 0)
	b.stand(first, 5)
	b.stand(other, 3)
}

// kept is a battle of one against two in which A has moved for the
// first of the two since now, and keeps that one for a step of the
// combat rules if they flee. The other has come nearer since.
func kept(t *testing.T, a side) (b *battle, f, first, other *fighter) {
	t.Helper()
	b, f, first, other = met(t, a, person("B", 10), 5)
	b.near(f, first, other)
	return b, f, first, other
}

func fleer(s *side) { s.FleeAt = 1 }

// stride is the step of the combat rules of a battle.
func stride(b *battle) time.Duration {
	return b.ctx.config.GetCombatRules().Step.Duration()
}

func TestOneWhoFleesKeepsThePursuerTheyRunFromUntilTheTimeIsUp(t *testing.T) {
	b, a, first, other := kept(t, with(person("A", 10), fleer))
	if got := b.holding(a); len(got) != 2 || got[0] != other {
		t.Fatalf("the nearest of those who hold the one fleeing is %v, want the one 3 m off", got)
	}
	if got := b.partner(a); got != first {
		t.Errorf("one who flees turns to %s in the middle of a step, want to keep %s", got.Name, first.Name)
	}
	b.ctx.now = b.ctx.now.Add(stride(b))
	if got := b.partner(a); got != other {
		t.Errorf("when the time is up one who flees runs from %s, want the nearest, %s", got.Name, other.Name)
	}
}

func TestAnOpponentWhoIsNoneAnyMoreIsNotKept(t *testing.T) {
	// The pursuer who is kept stops pursuing: they have passed out, and
	// attack nobody.
	b, a, first, other := kept(t, with(person("A", 10), fleer))
	out(first)
	b.plan()
	if got := b.partner(a); got != other {
		t.Errorf("one who flees keeps running from %s, who pursues no longer", got.Name)
	}
	// They aim at nobody.
	b, a, first, other = kept(t, with(person("A", 10), fleer))
	first.Aims = map[string]string{}
	b.fight.Changed()
	if got := b.fight.Settle(b.ctx, b.cast, b.rng); len(got) != 0 {
		t.Fatalf("settling the fight made %+v happen", got)
	}
	if got := b.partner(a); got != other {
		t.Errorf("one who flees keeps running from %s, who aims at them no longer", got.Name)
	}
	// They die. One who flees has only the living for pursuers, and one
	// who does not takes a new target.
	b, a, first, other = kept(t, with(person("A", 10), fleer))
	b.kill(first)
	if got := b.partner(a); got != other {
		t.Errorf("one who flees keeps running from %s, who is dead", got.Name)
	}
	b, a, first, other = kept(t, person("A", 10))
	b.kill(first)
	b.plan()
	if got := b.partner(a); got != other {
		t.Errorf("one whose opponent died keeps moving for %s", got.Name)
	}
}

// Only one who flees keeps an opponent: one who fights moves for the
// target of their main attack, whoever that is now.
func TestOneWhoTakesANewTargetMovesForItAtOnce(t *testing.T) {
	b, a, first, other := kept(t, person("A", 10))
	if got := b.partner(a); got != first {
		t.Fatalf("one who fights moves for %s, want their target, %s", got.Name, first.Name)
	}
	a.retarget(b.leads(a), other)
	b.plan()
	if got := b.partner(a); got != other {
		t.Errorf("one who takes a new target in the middle of a step moves for %s, want the new target, %s", got.Name, other.Name)
	}
}

func TestOneWhoStartsToFleePicksAnew(t *testing.T) {
	b, a, first, other := kept(t, person("A", 10))
	if got := b.partner(a); got != first {
		t.Fatalf("one who fights moves for %s, want their target", got.Name)
	}
	a.Flees = true
	b.plan()
	if got := b.partner(a); got != other {
		t.Errorf("one who starts to flee runs from %s, want the nearest pursuer, %s, and not the target they fought", got.Name, other.Name)
	}
}

// The time kept from the fight is not the runner's: one who starts to
// flee from the very opponent they fought keeps them for a time of
// their own.
func TestOneWhoStartsToFleeFromTheirTargetKeepsThemForTheirOwnTime(t *testing.T) {
	b, a, target, other := met(t, person("A", 10), person("B", 10), 5)
	began := b.ctx.now
	b.ctx.now = began.Add(100 * time.Millisecond)
	a.Flees = true
	b.plan()
	if got := b.partner(a); got != target {
		t.Fatalf("one who starts to flee with their target the only one near runs from %v, want from the target", got)
	}
	fled := b.ctx.now
	// The other comes nearer than the target.
	b.near(a, target, other)
	b.ctx.now = began.Add(stride(b))
	if got := b.partner(a); got != target {
		t.Errorf("a step after they set out at their target, one who began to flee later runs from %s, want still from the target: the time is their own, and not what was left of the old one", got.Name)
	}
	b.ctx.now = fled.Add(stride(b))
	if got := b.partner(a); got != other {
		t.Errorf("a step after they began to flee, they run from %s, want the nearest, %s", got.Name, other.Name)
	}
}

// slowed puts a hold on a fighter that leaves them that share of their
// speed for a minute, which is a reason to work their movement out anew
// while they are on their way.
func (b *battle) slowed(t *testing.T, f *fighter, strength float32) {
	t.Helper()
	b.hold(f, strength, time.Minute)
	b.plan()
	if got := b.place(f); got.Since != b.ctx.now || got.Velocity == (structs.Point{}) {
		t.Fatalf("%s, slowed on their way, goes %+v, want worked out anew from now: the test shows nothing", f.Name, got)
	}
}

func TestAPursuerIsKeptForAStep(t *testing.T) {
	// Worked out anew before the time is up, with the same pursuer,
	// they keep them no longer for it.
	b, a, first, other := met(t, with(person("A", 10), fleer), person("B", 10), 5)
	began := b.ctx.now
	b.ctx.now = began.Add(100 * time.Millisecond)
	b.slowed(t, a, 0.2)
	b.near(a, first, other)
	b.ctx.now = began.Add(stride(b) - time.Millisecond)
	if got := b.partner(a); got != first {
		t.Errorf("just before the time is up one who flees runs from %s, want to keep %s", got.Name, first.Name)
	}
	b.ctx.now = began.Add(stride(b))
	if got := b.partner(a); got != other {
		t.Errorf("worked out anew in the middle of a step, one keeps their pursuer a step from then: when the first time is up they run from %s, want the nearest, %s", got.Name, other.Name)
	}

	// When the time is up, the next working out sets a new time.
	b, a, first, other = met(t, with(person("A", 10), fleer), person("B", 10), 5)
	began = b.ctx.now
	b.ctx.now = began.Add(100 * time.Millisecond)
	b.slowed(t, a, 0.2)
	middle := b.ctx.now
	b.ctx.now = began.Add(stride(b))
	b.slowed(t, a, 0.3)
	b.near(a, first, other)
	b.ctx.now = middle.Add(stride(b))
	if got := b.partner(a); got != first {
		t.Fatalf("worked out when the time was up, one who flees runs from %s %v later, want to keep %s for a step more", got.Name, b.ctx.now.Sub(began.Add(stride(b))), first.Name)
	}
	b.ctx.now = began.Add(2 * stride(b))
	if got := b.partner(a); got != other {
		t.Errorf("two steps after they set out, one who flees runs from %s, want the nearest, %s", got.Name, other.Name)
	}
}

// The time is the pursuer's own: one picked while the time of the last
// was still running is kept for a step from then, not for what was left
// of the old time.
func TestAPursuerPickedInTheMiddleOfAStepIsKeptForTheirOwnTime(t *testing.T) {
	b, a, first, other := kept(t, with(person("A", 10), fleer))
	began := b.ctx.now
	// The pursuer who is kept passes out, and pursues nobody.
	b.ctx.now = began.Add(500 * time.Millisecond)
	out(first)
	b.plan()
	picked := b.ctx.now
	if got := b.partner(a); got != other {
		t.Fatalf("one whose pursuer gave up runs from %v, want the other", got)
	}
	// They come to, nearer than the other.
	first.Object.Unsafe.BodyParts = nil
	b.near(a, other, first)
	b.plan()
	if got := b.holding(a); len(got) != 2 || got[0] != first {
		t.Fatalf("the nearest of those who hold the one fleeing is %v, want the one who came to: the test shows nothing", got)
	}
	b.ctx.now = began.Add(stride(b))
	if got := b.partner(a); got != other {
		t.Errorf("a pursuer picked with a second left of the old time is kept for that second only: they run from %s, want to keep %s for a step", got.Name, other.Name)
	}
	b.ctx.now = picked.Add(stride(b))
	if got := b.partner(a); got != first {
		t.Errorf("a step after they picked a pursuer, one who flees runs from %s, want the nearest, %s", got.Name, first.Name)
	}
}

// When the time is up, the fight is looked at, also when nothing else
// happens then: one who flees then turns to the nearest.
func TestTheFightIsLookedAtWhenThePursuerIsKeptNoLonger(t *testing.T) {
	// keeps is a fight with two who cannot follow, in which nothing but
	// the movement of the one needs looking at, and that later than a
	// step from the start: it was worked out anew in the middle of one.
	keeps := func(a side, apart float64) (b *battle, f, other *fighter, began time.Time) {
		b, f, _, other = met(t, a, with(person("B", 10), noFeet), apart)
		began = b.ctx.now
		b.ctx.now = began.Add(500 * time.Millisecond)
		b.slowed(t, f, 0.3)
		if due := b.due(f); !due.After(began.Add(stride(b))) {
			t.Fatalf("the movement of the one is over %v after the start, want later than a step: the test shows nothing", due.Sub(began))
		}
		return b, f, other, began
	}
	b, a, _, began := keeps(with(person("A", 10), fleer), 5)
	if got, want := b.fight.Next(b.ctx, b.cast), began.Add(stride(b)); !got.Equal(want) {
		t.Fatalf("with nothing else happening, the fight is looked at %v after the start, want when the pursuer is kept no longer, %v after it", got.Sub(began), want.Sub(began))
	}
	// A time that is up is nothing to look at again.
	b.ctx.now = began.Add(stride(b))
	b.saw(b.fight.Advance(b.ctx, b.cast, b.rng))
	b.plan()
	if got := b.fight.Next(b.ctx, b.cast); !got.After(b.ctx.now) || len(b.teams[0]) != 1 {
		t.Errorf("when the time is up and nothing has changed, the fight is looked at again %v later, want later than now", got.Sub(b.ctx.now))
	}
	// With the other nearer by then, the one who flees turns to them.
	b, a, other, began := keeps(with(person("A", 10), fleer), 5)
	b.ctx.now = began.Add(stride(b))
	at := b.at(a)
	b.put(other, structs.Point{X: at.X - 3, Y: at.Y})
	b.saw(b.fight.Advance(b.ctx, b.cast, b.rng))
	b.plan()
	if got := b.partner(a); got != other {
		t.Errorf("when the time is up one who flees runs from %s, want the nearest, %s", got.Name, other.Name)
	}
	// One who does not flee keeps nobody, and has no such time.
	b, _, _, began = keeps(person("A", 10), 30)
	if got := b.fight.Next(b.ctx, b.cast); !got.After(began.Add(stride(b))) {
		t.Errorf("one who fights has a time to be looked at for the opponent they keep: %v after the start", got.Sub(began))
	}
}

// A pursuer need not move for the one who flees: only another part
// than the one they lead with may aim at them. The one fleeing keeps
// them all the same.
func TestOneWhoFleesKeepsAPursuerWhoDoesNotMoveForThem(t *testing.T) {
	// The pursuer's fist goes for the first of two who flee, and the
	// sword they lead with for the second.
	pursuer := with(person("B", 10), func(s *side) { holding("", "sword")(s); s.EveryPart, s.Spread = true, true })
	b := mustered(t, scenario{A: with(person("A", 10), fleer), B: pursuer, Allies: 2, Start: 10})
	a, p := b.teams[0][0], b.teams[1][0]
	if len(p.Aims) < 2 {
		t.Fatalf("one who attacks with every part aims with %v", p.targets)
	}
	if b.partner(a) != p || b.partner(p) == a || b.partner(p) == nil {
		t.Fatalf("one who flees runs from %v, who moves for %v, want from the pursuer, who moves for the other", b.partner(a), b.partner(p))
	}
	b.keepsAgainst(t, a, p)
}

// keepsAgainst checks that one who flees from a pursuer since now
// keeps them for a step, by having another join the fight nearer.
func (b *battle) keepsAgainst(t *testing.T, runner, pursuer *fighter) {
	t.Helper()
	began := b.ctx.now
	nearer := b.enlist(pursuer.team)
	nearer.retarget(b.leads(nearer), runner)
	at := b.at(runner)
	b.put(nearer, structs.Point{X: at.X, Y: at.Y + 3})
	b.plan()
	if got := b.holding(runner); len(got) < 2 || got[0] != nearer {
		t.Fatalf("the nearest of those who hold the one fleeing is %v, want the one who joined 3 m off: the test shows nothing", got)
	}
	if got := b.partner(runner); got != pursuer {
		t.Errorf("one who flees from %s runs from %s when that one joins nearer in the same instant, want to keep the pursuer for a step", pursuer.Name, got.Name)
	}
	b.ctx.now = began.Add(stride(b))
	if got := b.partner(runner); got != nearer {
		t.Errorf("a step on, one who flees runs from %s, want the nearest, %s", got.Name, nearer.Name)
	}
}

// It is the same whichever of two who move for each other comes first
// when the movement is worked out.
func TestOneWhoFleesKeepsTheirPursuerOnEitherSide(t *testing.T) {
	b := mustered(t, scenario{A: person("A", 10), B: with(person("B", 10), fleer), Start: 10})
	b.keepsAgainst(t, b.teams[1][0], b.teams[0][0])
}

// What a fighter wants goes by how far the opponent's weapon reaches: a
// change of that is a reason to work their movement out anew.
func TestAChangeOfTheOpponentsReachWorksTheMovementOutAnew(t *testing.T) {
	b := mustered(t, scenario{A: person("A", 10), B: person("B", 10), Start: 1.2})
	a, other := b.teams[0][0], b.teams[1][0]
	if got := b.weapon(other).Reach(b.ctx); got <= 0 {
		t.Fatalf("the opponent's sword reaches %v m: the test shows nothing", got)
	}
	was := b.place(a)
	b.ctx.now = b.ctx.now.Add(time.Millisecond)
	b.plan()
	if got := b.place(a); got != was {
		t.Fatalf("with nothing changed the movement was worked out anew: %+v, was %+v; the test shows nothing", got, was)
	}
	// The same attack from the same distance, but in nobody's way.
	cfg, _ := b.ctx.config.GetWeaponConfig("sword")
	attack := cfg.Attacks[cfg.Default]
	attack.Missile = true
	cfg.Attacks = map[string]structs.Attack{cfg.Default: attack}
	b.ctx.config.SetWeaponConfig("sword", cfg)
	if got := b.weapon(other).Reach(b.ctx); got != 0 {
		t.Fatalf("the opponent's sword, now a missile, reaches %v m: the test shows nothing", got)
	}
	b.plan()
	if got := b.place(a); got.Since != b.ctx.now {
		t.Errorf("when the opponent's weapon reaches nowhere any more, the movement is not worked out anew: %+v", got)
	}
}

// A distance a hair from the edge of a reach is taken for the edge, and
// the footing's reach is then that distance. What a fighter wants must
// not go by that number: it changes as soon as they move, and their
// movement would be worked out anew for nothing.
func TestAHairAtTheEdgeOfAReachDoesNotWorkTheMovementOutAnew(t *testing.T) {
	var reach float64
	// Put there by hand, they crossed no edge that anything looked at.
	b := arranged(t, scenario{A: with(person("A", 10), fleer), B: person("B", 10)}, func(b *battle) {
		// The pursuer stands to strike, so no footwork decides for the
		// two: what that decided would stand whatever they want.
		cfg, _ := b.ctx.config.GetWeaponConfig("sword")
		attack := cfg.Attacks[cfg.Default]
		attack.MovePenalty = 5
		cfg.Attacks = map[string]structs.Attack{cfg.Default: attack}
		b.ctx.config.SetWeaponConfig("sword", cfg)
		reach = b.weapon(b.teams[1][0]).Reach(b.ctx)
		b.stand(b.teams[0][0], 0)
		b.stand(b.teams[1][0], reach+5e-7)
	})
	a, pursuer := b.teams[0][0], b.teams[1][0]
	was := b.place(a)
	if b.contested(a) || !was.Until.After(b.ctx.now.Add(time.Nanosecond)) || b.place(pursuer).Velocity != (structs.Point{}) {
		t.Fatalf("one who flees from one who stands a hair past the edge of their reach: footwork decides %v, and they are at %+v and %+v, want the one running and nothing rolled", b.contested(a), was, b.place(pursuer))
	}
	// Before the one who flees is out of the reach, which is looked at.
	b.ctx.now = b.ctx.now.Add(was.Until.Sub(b.ctx.now) / 2)
	// Walked there: one who is put has everything worked out anew.
	moved := structs.Place{At: structs.Point{X: reach - 0.002}, Since: b.ctx.now}
	b.fight.Plane[pursuer.id()] = moved
	b.plan()
	if got := b.place(a); got != was || b.place(pursuer) != moved {
		t.Errorf("a moment on, 2 mm inside the reach, the two are worked out anew: %+v and %+v, were %+v and %+v", got, b.place(pursuer), was, moved)
	}
}

// A hurt hand moves the lead to the other fist. The blow under way with
// the hurt hand is finished first.
func TestABlowUnderWayIsFinishedBeforeTheFighterChangesHands(t *testing.T) {
	bare := holding("", "")
	b := mustered(t, scenario{A: with(person("A", 10), bare), B: with(with(person("B", 10), bare), hardy), Start: 0.5})
	a := b.teams[0][0]
	if blows := b.blows(a); a.Aims["leftHand"] == "" || len(a.Aims) != 1 || len(blows) != 1 || blows["leftHand"].Took == 0 {
		t.Fatalf("a boxer in reach aims %v and has begun %+v, want one blow with the left", a.Aims, blows)
	}
	begun := b.blows(a)["leftHand"]
	a.Object.Unsafe.BodyParts = map[string]structs.BodyPartState{"leftHand": {Damage: 0.01}}
	if lead := b.leads(a); lead != "rightHand" {
		t.Fatalf("with the left hand scratched the lead is %q; the check below shows nothing", lead)
	}

	b.plan()
	if blows := b.blows(a); a.Aims["leftHand"] == "" || len(a.Aims) != 1 || len(blows) != 1 || blows["leftHand"] != begun {
		t.Errorf("with a blow under way the boxer aims %v and the blows are %+v, want the left hand and its blow kept", a.Aims, blows)
	}

	b.ctx.now = begun.Lands
	b.strike(a, "leftHand")
	b.plan()
	if blows := b.blows(a); a.Aims["rightHand"] == "" || len(a.Aims) != 1 || len(blows) != 1 || blows["rightHand"].Took == 0 {
		t.Errorf("with the blow done the boxer aims %v and the blows are %+v, want the right hand and a blow begun with it", a.Aims, blows)
	}
}

// What was held in a hand that is cut off, and worn on it, is on the
// fighter no longer, and they stop paying for its load.
func TestOneWhoLosesAHandShedsWhatWasOnIt(t *testing.T) {
	effort := structs.Requirement{Challenge: structs.Challenge{Skills: map[string]bool{"stamina": true}, Level: 2}, Penalty: 10}
	guarded := func(s *side) {
		shield(s)
		s.Armour, s.ArmourHealth = map[string][]structs.Armour{"leftHand": {mail}}, 10
	}
	b := mustered(t, scenario{A: with(person("A", 10), guarded), B: person("B", 10), Effort: effort})
	a := b.teams[0][0]
	_, light := a.Object.Kit(b.ctx, map[string]*structs.Object{"rightHand": a.Held["rightHand"]}, nil, nil, nil)
	level := func() float32 {
		_, defences := a.Object.Kit(b.ctx, a.Held, a.Worn, nil, nil)
		return defences.Effort.Challenge.Level
	}
	laden := level()
	if a.Held["leftHand"] == nil || len(a.Worn["leftHand"]) == 0 || laden <= light.Effort.Challenge.Level {
		t.Fatalf("with shield and mail on the left hand the effort level is %v, and %v with the sword alone", laden, light.Effort.Challenge.Level)
	}

	// The arm goes, and the hand with it.
	a.Object.Unsafe.BodyParts = map[string]structs.BodyPartState{"leftArm": {Severed: true}}
	b.land(a, structs.AttackResult{Part: "leftArm", Severed: true})
	b.plan()

	if a.Held["leftHand"] != nil || len(a.Worn["leftHand"]) != 0 || a.Held["rightHand"] == nil {
		t.Errorf("after losing the arm: holds %v and wears %v, want the sword alone", a.Held, a.Worn)
	}
	if got, want := level(), light.Effort.Challenge.Level; got != want {
		t.Errorf("after losing the arm the effort level is %v, want %v: the sword alone", got, want)
	}

	// A weapon for two hands stays in the hand that is left.
	great := mustered(t, scenario{A: with(person("A", 10), holding("greatsword", "greatsword")), B: person("B", 10)})
	g := great.teams[0][0]
	blade := g.Held["rightHand"]
	if blade == nil || g.Held["leftHand"] != blade {
		t.Fatalf("the greatsword is held as %v, want one item in both hands", g.Held)
	}
	g.Object.Unsafe.BodyParts = map[string]structs.BodyPartState{"leftHand": {Severed: true}}
	great.land(g, structs.AttackResult{Part: "leftHand", Severed: true})
	if _, held := g.Held["leftHand"]; held || g.Held["rightHand"] != blade {
		t.Errorf("after losing a hand the greatsword is held as %v, want it in the right hand alone", g.Held)
	}
}

// One with a choice attacks an opponent who still stands, and one who
// has passed out only when nobody stands.
func TestAStandingOpponentIsAttackedBeforeOneWhoHasPassedOut(t *testing.T) {
	b := mustered(t, scenario{A: person("A", 10), B: person("B", 10), Abreast: 2})
	down, up := b.teams[1][0], b.teams[1][1]
	out := func(f *fighter) {
		f.Object.Unsafe.BodyParts = map[string]structs.BodyPartState{"head": {Damage: 10}}
		if !f.Object.Unconscious(b.ctx) || f.Object.Dead() {
			t.Fatalf("%s with a disabled head is not out, or is dead", f.Name)
		}
	}
	out(down)
	if got := worthAttacking(b.ctx, b.teams[1]); len(got) != 1 || got[0] != up {
		t.Errorf("with one opponent out, %d are worth attacking, want only the one who stands", len(got))
	}
	out(up)
	if got := worthAttacking(b.ctx, b.teams[1]); len(got) != 2 {
		t.Errorf("with both opponents out, %d are worth attacking, want both", len(got))
	}
}

// reshaped is a fight not yet planned, with the body of a person changed.
func reshaped(sc scenario, change func(*structs.BodyConfig)) *battle {
	b := muster(sc, rand.New(rand.NewPCG(1, 1)), io.Discard)
	body, _ := b.ctx.config.GetBodyConfig("humanoid")
	change(&body)
	b.ctx.config.SetBodyConfig("humanoid", body)
	return b
}

// A body with no footwork is bad at struggling over a distance, but it walks.
func TestThoseWithoutFootworkWalkUpAndFight(t *testing.T) {
	b := reshaped(scenario{A: person("A", 10), B: person("B", 10)}, func(body *structs.BodyConfig) { body.Footwork = nil })
	b.plan()
	for _, f := range []*fighter{b.teams[0][0], b.teams[1][0]} {
		if got := b.fight.Plane[f.Object.Unsafe.ID]; got.Velocity == (structs.Point{}) {
			t.Errorf("%s, without footwork and 3 m from their target, stands: %+v", f.Name, got)
		}
	}
	b.run()
	if b.result.Attacks == 0 || b.result.Winner == "" {
		t.Errorf("two without footwork made %v attacks and the winner is %q", b.result.Attacks, b.result.Winner)
	}
}

// One who flees struggles out of a reach with the footwork skills of
// their body, like anybody. A body without any backs out all the same,
// and rolls for it at level 0.
func TestOneWhoFleesRollsTheFootworkOfTheirBody(t *testing.T) {
	// At 1.5 m the pursuer wants to be nearer and the one fleeing further.
	sc := scenario{A: with(person("A", 10), fleer), B: person("B", 10), Start: 1.5}
	for name, c := range map[string]struct {
		footwork map[string]bool
		rolled   bool
	}{
		"a person":                 {map[string]bool{"footwork": true}, true},
		"a body with no footwork":  {nil, false},
		"a body that names others": {map[string]bool{"dodge": true}, false},
	} {
		b := reshaped(sc, func(body *structs.BodyConfig) { body.Footwork = c.footwork })
		b.plan()
		a, pursuer := b.teams[0][0], b.teams[1][0]
		if b.due(a).IsZero() || !b.due(a).Equal(b.due(pursuer)) {
			t.Errorf("%s: the movement of one who flees in reach of the pursuer is over at %v and the pursuer's at %v, want one time for the pair", name, b.due(a), b.due(pursuer))
		}
		for _, f := range []*fighter{a, pursuer} {
			if got := f.Object.Unsafe.Skills["footwork"].LastUsedAt != 0; got != c.rolled {
				t.Errorf("%s: %s rolled footwork in the struggle: %v, want %v", name, f.Name, got, c.rolled)
			}
		}
		if c.footwork["dodge"] && a.Object.Unsafe.Skills["dodge"].LastUsedAt == 0 {
			t.Errorf("%s: one who flees did not roll the skills their body names for footwork", name)
		}
	}
}

// noFeet disables both feet: nothing carries the body.
func noFeet(s *side) { s.Hurt = map[string]float32{"leftFoot": 100, "rightFoot": 100} }

// One who cannot move stands, and whoever fights them picks the distance.
func TestOneWithoutFeetStandsAndTheOpponentPicksTheDistance(t *testing.T) {
	b := mustered(t, scenario{A: person("A", 10), B: with(person("B", 10), noFeet)})
	a, rooted := b.teams[0][0], b.teams[1][0]
	if rooted.Object.Mobile(b.ctx) {
		t.Fatalf("one with both feet disabled can move")
	}
	if got := b.fight.Plane[rooted.Object.Unsafe.ID]; got.Velocity != (structs.Point{}) {
		t.Errorf("one without feet moves: %+v", got)
	}
	place := b.fight.Plane[a.Object.Unsafe.ID]
	if place.Velocity == (structs.Point{}) || place.Until.IsZero() {
		t.Fatalf("the opponent of one without feet does not come: %+v", place)
	}
	// They are looked at on the way, at the edge of the reach of the one
	// who cannot move, and go on from there.
	for range 3 {
		if place = b.fight.Plane[a.Object.Unsafe.ID]; place.Velocity == (structs.Point{}) {
			break
		}
		b.ctx.now = place.Until
		b.plan()
	}
	if place.Velocity != (structs.Point{}) {
		t.Fatalf("the opponent of one without feet is still moving after three looks: %+v", place)
	}
	if got, want := b.distance(a, rooted), b.weapon(a).Distance; math.Abs(got-want) > 1e-3 {
		t.Errorf("the opponent of one without feet stops %v m off, want their best distance, %v", got, want)
	}
	for n := range 30 {
		b := muster(scenario{A: person("A", 10), B: with(person("B", 10), noFeet)}, rand.New(rand.NewPCG(1, uint64(n))), io.Discard)
		fighters := []*fighter{b.teams[0][0], b.teams[1][0]}
		b.plan()
		was := b.at(fighters[1])
		if got := b.ran()[fighters[1]]; got != was {
			t.Errorf("fight %d: one without feet went from %v to %v", n, was, got)
		}
		for _, f := range fighters {
			if got := f.Object.Unsafe.Skills["footwork"]; got.LastUsedAt != 0 {
				t.Errorf("fight %d: %s rolled footwork in a fight with one who cannot move", n, f.Name)
			}
		}
		if b.result.Attacks == 0 {
			t.Errorf("fight %d: nobody attacked", n)
		}
	}
}

// One who cannot move cannot flee.
func TestOneWithoutFeetDoesNotGetAway(t *testing.T) {
	escaped := func(change func(*side)) (n int) {
		for seed := range 60 {
			b := muster(scenario{A: with(with(person("A", 10), fleer), change), B: person("B", 10)}, rand.New(rand.NewPCG(1, uint64(seed))), io.Discard)
			b.run()
			n += b.escaped[0]
		}
		return n
	}
	if got := escaped(func(*side) {}); got < 20 {
		t.Fatalf("%d of 60 with feet get away from a sword, want many: the test shows nothing", got)
	}
	if got := escaped(noFeet); got != 0 {
		t.Errorf("%d of 60 without feet get away from a sword, want none", got)
	}
}

// lame disables both of a fighter's feet in the middle of a fight.
func lame(f *fighter) {
	f.Object.Unsafe.BodyParts = map[string]structs.BodyPartState{"leftFoot": {Damage: 100}, "rightFoot": {Damage: 100}}
}

// One who can no longer move is stopped when it happens, not when their
// time to be looked at comes: nothing else about what they want changed.
func TestOneWhoLosesTheirFeetOnTheWayStopsAtOnce(t *testing.T) {
	b := mustered(t, scenario{A: person("A", 10), B: person("B", 10), Start: 30})
	a := b.teams[0][0]
	if got := b.fight.Plane[a.Object.Unsafe.ID]; got.Velocity == (structs.Point{}) {
		t.Fatalf("a swordsman 30 m from their target stands: %+v", got)
	}
	b.ctx.now = b.ctx.now.Add(50 * time.Millisecond)
	if !b.ctx.now.Before(b.due(a)) {
		t.Fatalf("the swordsman is due to be looked at already: the test shows nothing")
	}
	lame(a)
	b.plan()
	if got := b.fight.Plane[a.Object.Unsafe.ID]; got.Velocity != (structs.Point{}) {
		t.Errorf("one who lost both feet 50 ms ago still moves: %+v", got)
	}
}

// One who flees and can no longer move flees no longer: they stand and
// fight on.
func TestOneWhoFleesAndLosesTheirFeetFightsOn(t *testing.T) {
	b := mustered(t, scenario{A: with(person("A", 10), fleer), B: person("B", 10)})
	a, other := b.teams[0][0], b.teams[1][0]
	if got := b.place(a); got.Velocity == (structs.Point{}) || b.attacks(a, other) {
		t.Fatalf("one who flees: moving %+v, attacking %v", got, b.attacks(a, other))
	}
	b.ctx.now = b.ctx.now.Add(50 * time.Millisecond)
	lame(a)
	b.plan()
	if got := b.place(a); got.Velocity != (structs.Point{}) {
		t.Errorf("one who fled and lost both feet still moves: %+v", got)
	}
	if !b.attacks(a, other) || len(b.teams[0]) != 1 {
		t.Errorf("one who fled and lost both feet attacks %v and is in the fight %v, want them to fight on", b.attacks(a, other), len(b.teams[0]) == 1)
	}
}

// One who cannot move does not leave a fight, however far off everybody
// is, and strikes at whoever comes into reach.
func TestOneWithoutFeetWhoWouldFleeStaysAndStrikesBack(t *testing.T) {
	rooted := with(with(person("A", 10), fleer), noFeet)
	struck := 0
	for seed := range 20 {
		b := muster(scenario{A: rooted, B: person("B", 10), Start: 25}, rand.New(rand.NewPCG(1, uint64(seed))), io.Discard)
		a, opponent := b.teams[0][0], b.teams[1][0]
		b.run()
		if b.escaped[0] != 0 {
			t.Errorf("fight %d: one without feet got away from an opponent 25 m off", seed)
		}
		if got := a.Object.Unsafe.Skills["sword"]; got.LastUsedAt != 0 {
			struck++
		}
		// Both bleeding to death at once is an end too.
		if b.result.Winner == "" && !(a.Object.Dead() && opponent.Object.Dead()) {
			t.Errorf("fight %d: no winner after %v", seed, b.result.Duration)
		}
	}
	// Not all: the opponent comes in as they like, and may fell them
	// with the first blow.
	if struck < 15 {
		t.Errorf("one without feet struck at the opponent who came in %d of 20 fights, want nearly all", struck)
	}
	b := muster(scenario{A: rooted, B: with(with(person("B", 10), fleer), noFeet), Start: 25}, rand.New(rand.NewPCG(1, 1)), io.Discard)
	b.run()
	if b.escaped[0] != 0 || b.escaped[1] != 0 || b.result.Winner != "" || b.result.Duration != fightLimit {
		t.Errorf("two without feet, 25 m apart: %v and %v got away, winner %q after %v, want no result", b.escaped[0], b.escaped[1], b.result.Winner, b.result.Duration)
	}
}

// The arrow on the string was drawn before the fight: loosing it is no
// work. The next one is drawn in the fight.
func TestAnArrowOnTheStringCostsNoEffort(t *testing.T) {
	archer := with(person("A", 10), func(s *side) { holding("bow", "bow")(s); s.Drawn = true })
	b := mustered(t, winded(scenario{A: archer, B: person("B", 10), Start: 30}))
	a := b.teams[0][0]
	bow := b.leads(a)
	if got, begun := b.blows(a)[bow]; !begun || !got.Lands.Equal(b.ctx.start) || got.Effort != 0 {
		t.Fatalf("the first shot is begun: %v, lands %v after the start and effort costs it %v", begun, got.Lands.Sub(b.ctx.start), got.Effort)
	}
	if got := a.Object.Unsafe.Skills["stamina"]; got.LastUsedAt != 0 {
		t.Errorf("the arrow on the string was work: stamina is %+v", got)
	}
	b.strike(a, bow)
	b.plan()
	if got := a.Object.Unsafe.Skills["stamina"]; got.LastUsedAt == 0 {
		t.Errorf("drawing the second arrow was no work")
	}
}

// footless gives the fight a body like a person's without footwork, for
// the sides whose Body is "footless".
func footless(b *battle) *battle {
	body, _ := b.ctx.config.GetBodyConfig("humanoid")
	body.Footwork = nil
	b.ctx.config.SetBodyConfig("footless", body)
	return b
}

// Two who move for each other are worked out together, whether they have
// footwork or not: otherwise the first one worked out moves as if the
// other stood, and the fight depends on the side.
func TestTwoWithoutFootworkAreWorkedOutAsAPair(t *testing.T) {
	bare := func(s *side) { s.Body = "footless" }
	spear, dagger := with(with(person("A", 10), holding("spear", "spear")), bare), with(with(person("B", 10), holding("", "dagger")), bare)
	b := footless(muster(scenario{A: spear, B: dagger}, rand.New(rand.NewPCG(1, 1)), io.Discard))
	b.plan()
	a, d := b.teams[0][0], b.teams[1][0]
	if b.due(a).IsZero() || !b.due(a).Equal(b.due(d)) {
		t.Fatalf("the movement of the two is over at %v and %v, want one time for the pair", b.due(a), b.due(d))
	}
	// The spear stops at its best distance, and does not rush past it.
	then := *b.ctx
	then.now = b.due(a)
	best := b.weapon(a).Distance
	if got := b.fight.Plane.Distance(&then, a.Object.Unsafe.ID, d.Object.Unsafe.ID); math.Abs(got-best) > 1e-3 {
		t.Errorf("the two are looked at again %v m apart, want the spear's best distance, %v", got, best)
	}
}

// One without footwork rolls it at level 0, so they are worse at keeping
// and at getting a distance, on whichever side they are.
func TestHavingNoFootworkIsAHandicap(t *testing.T) {
	const fights = 300
	bare := func(s *side) { s.Body = "footless" }
	run := func(sc scenario) (aWins, bWins, escaped float64) {
		for n := range fights {
			b := footless(muster(sc, rand.New(rand.NewPCG(1, uint64(n))), io.Discard))
			b.run()
			switch b.result.Winner {
			case sc.A.Name:
				aWins++
			case sc.B.Name:
				bWins++
			}
			escaped += float64(b.escaped[0])
		}
		return aWins / fights, bWins / fights, escaped / fights
	}
	spear, dagger := with(person("spear", 10), holding("spear", "spear")), with(person("dagger", 10), holding("", "dagger"))
	both, _, _ := run(scenario{A: spear, B: dagger})
	first, _, _ := run(scenario{A: spear, B: with(dagger, bare)})
	_, second, _ := run(scenario{A: with(dagger, bare), B: spear})
	t.Logf("the spear wins %.1f%% against a dagger with footwork, and %.1f%% as A and %.1f%% as B against one without", 100*both, 100*first, 100*second)
	if first < both+0.1 || second < both+0.1 {
		t.Errorf("the spear wins %.1f%% against a dagger with footwork, and %.1f%% as A and %.1f%% as B against one without, want clearly more", 100*both, 100*first, 100*second)
	}
	if math.Abs(first-second) > 0.1 {
		t.Errorf("against a dagger without footwork the spear wins %.1f%% as A and %.1f%% as B, want the same", 100*first, 100*second)
	}
	runner, sword := with(person("runner", 10), fleer), person("sword", 10)
	_, _, away := run(scenario{A: runner, B: sword})
	_, _, easily := run(scenario{A: runner, B: with(sword, bare)})
	t.Logf("%.1f%% get away from a sword with footwork and %.1f%% from one without", 100*away, 100*easily)
	if easily < away+0.1 {
		t.Errorf("%.1f%% get away from a sword with footwork and %.1f%% from one without, want clearly more", 100*away, 100*easily)
	}
}

// A fight under two names is run twice for one result.
func TestNoTwoScenariosAreTheSameFight(t *testing.T) {
	seen := map[string]string{}
	for _, sc := range scenarios() {
		name := sc.Name
		sc.Name = ""
		fight, err := json.Marshal(sc)
		if err != nil {
			t.Fatal(err)
		}
		if first, found := seen[string(fight)]; found {
			t.Errorf("%q is the same fight as %q", name, first)
		}
		seen[string(fight)] = name
	}
}

// The simulator's way out is 20 m beyond what the pursuer's weapon
// reaches, so that getting away from a spear is no shorter a run than
// from a dagger.
func TestOneWhoFleesIsGoneTwentyMetresOutOfReach(t *testing.T) {
	for name, c := range map[string]struct {
		pursuer      side
		short, clear float64
	}{
		"sword": {person("B", 10), 21.5, 21.9},
		"spear": {with(person("B", 10), holding("spear", "spear")), 22.8, 23.2},
	} {
		b := mustered(t, scenario{A: with(person("A", 10), fleer), B: c.pursuer})
		a, pursuer := b.teams[0][0], b.teams[1][0]
		if got, want := b.weapon(pursuer).Reach(b.ctx), c.clear-0.2-exit; got < want-1e-9 || got > want+1e-9 {
			t.Fatalf("a %s is in the way of one who flees for %v m, want %v", name, got, want)
		}
		b.stand(a, 0)
		b.stand(pursuer, c.short)
		if !b.plan() || b.escaped[0] != 0 {
			t.Errorf("one who fled %v m from a %s was gone", c.short, name)
		}
		b.stand(pursuer, c.clear)
		if b.plan() || b.escaped[0] != 1 {
			t.Errorf("one who fled %v m from a %s was not gone", c.clear, name)
		}
	}
}

// archer gives a fighter of a battle a bow in both hands.
func archer(f *fighter) {
	bow := &structs.Object{Unsafe: &structs.ObjectDO{ID: f.Name + "'s bow", Health: weaponHealth, MaxHealth: weaponHealth, BodyConfigID: "object", WeaponConfigID: "bow"}}
	f.Held = map[string]*structs.Object{"leftHand": bow, "rightHand": bow}
}

// A missile holds nobody: one who flees from archers only is free to go
// wherever they stand, also between two of them.
func TestOneWhoFleesFromArchersIsFreeAtOnce(t *testing.T) {
	// A sword in the second hand: the two cannot be mustered with bows,
	// since one who flees from bows alone is gone before the test begins.
	for name, at := range map[string][2]float64{"3 m off": {3, 3.5}, "12 m off": {12, 12.5}, "on both sides": {15, -15}} {
		b := mustered(t, scenario{A: with(person("A", 10), fleer), B: with(person("B", 10), noFeet), Abreast: 2})
		a, first, second := b.teams[0][0], b.teams[1][0], b.teams[1][1]
		b.stand(a, 0)
		b.stand(first, at[0])
		b.stand(second, at[1])
		archer(first)
		if !b.plan() || b.escaped[0] != 0 {
			t.Fatalf("%s: one who flees from an archer and a swordsman was gone at once", name)
		}
		if got := b.holding(a); slices.Contains(got, first) || len(b.blows(first)) != 1 || first.Aims[b.leads(first)] != a.id() {
			t.Fatalf("%s: the archer holds the one who flees: %v, and has %v shots at them on the way; want not, and one", name, slices.Contains(got, first), len(b.blows(first)))
		}
		archer(second)
		if b.plan() || b.escaped[0] != 1 {
			t.Errorf("%s: one who flees from two archers was not gone at once", name)
		}
	}
}

// Who is nearest is not who holds one who flees. An archer holds nobody,
// so with an archer nearer than a swordsman they run from the swordsman
// from the start, also when that takes them past the archer.
func TestOneWhoFleesRunsFromTheSwordAndNotTheBow(t *testing.T) {
	for name, at := range map[string]float64{"on the same side": 19.5, "on the other side": -19.5} {
		b := arranged(t, scenario{A: with(person("A", 10), fleer), B: with(person("B", 10), noFeet), Abreast: 2}, func(b *battle) {
			archer(b.teams[1][0])
			b.stand(b.teams[0][0], 0)
			b.stand(b.teams[1][0], 19)
			b.stand(b.teams[1][1], at)
		})
		a, bowman, sword := b.teams[0][0], b.teams[1][0], b.teams[1][1]
		if len(b.teams[0]) != 1 {
			t.Fatalf("%s: the fight is over before it began", name)
		}
		if b.distance(a, bowman) >= b.distance(a, sword) || len(b.blows(bowman)) != 1 || bowman.Aims[b.leads(bowman)] != a.id() {
			t.Fatalf("%s: the archer is not the nearest of those who aim at the one fleeing, with a shot on the way: the test shows nothing", name)
		}
		if got := b.partner(a); got != sword {
			t.Fatalf("%s: one who flees runs from %v, want the swordsman", name, got.Name)
		}
		// Away from the swordsman, which on the other side is towards
		// the archer.
		if got := b.fight.Plane[a.Object.Unsafe.ID].Velocity; got.X*at >= 0 || got.Y != 0 {
			t.Errorf("%s: with the swordsman at %v m up the X axis, one who flees goes at %+v m/s, want straight away from them", name, at, got)
		}
		b.run()
		if b.escaped[0] != 1 || b.result.Duration > time.Minute {
			t.Errorf("%s: %v got away from an archer and a swordsman who cannot follow, after %v", name, b.escaped[0], b.result.Duration)
		}
	}
}

// One who is clear of the nearest pursuer and not of one further off,
// whose weapon reaches further, runs on from that one, and does not
// stand between the two for good.
func TestOneWhoFleesRunsFromThePursuerWhoStillHoldsThem(t *testing.T) {
	// placed is the fight with the one who flees at that place.
	placed := func(at float64) (b *battle, a, dagger, spear *fighter) {
		b = arranged(t, scenario{A: with(person("A", 10), fleer), B: with(person("B", 10), noFeet), Abreast: 2}, func(b *battle) {
			a, dagger, spear = b.teams[0][0], b.teams[1][0], b.teams[1][1]
			dagger.Held = map[string]*structs.Object{"rightHand": {Unsafe: &structs.ObjectDO{ID: "B's dagger", Health: weaponHealth, MaxHealth: weaponHealth, BodyConfigID: "object", WeaponConfigID: "dagger"}}}
			long := &structs.Object{Unsafe: &structs.ObjectDO{ID: "B's spear", Health: weaponHealth, MaxHealth: weaponHealth, BodyConfigID: "object", WeaponConfigID: "spear"}}
			spear.Held = map[string]*structs.Object{"leftHand": long, "rightHand": long}
			b.stand(a, at)
			b.stand(dagger, 19)
			b.stand(spear, 19.5)
		})
		if len(b.teams[0]) != 1 {
			t.Fatalf("with the one who flees at %v m the fight is over", at)
		}
		return b, a, dagger, spear
	}
	b, a, dagger, spear := placed(0)
	short, far := b.weapon(dagger).Reach(b.ctx), b.weapon(spear).Reach(b.ctx)
	if short <= 0 || far < short+1 {
		t.Fatalf("the dagger holds one who flees for %v m and the spear for %v m, want the spear a metre more", short, far)
	}
	if got := b.holding(a); len(got) != 2 || got[0] != dagger {
		t.Fatalf("the nearest of those who hold the one fleeing is not the one with the dagger: the test shows nothing")
	}
	if got := b.partner(a); got != dagger {
		t.Errorf("19 m from a dagger, one who flees runs from %v, want the one with the dagger", got.Name)
	}
	b.run()
	if b.escaped[0] != 1 || b.result.Duration > time.Minute {
		t.Errorf("one who flees from a dagger and a spear that cannot follow: %v got away, after %v", b.escaped[0], b.result.Duration)
	}
	// Just clear of the dagger, the spear is half a metre further off
	// and holds for more than that.
	b, a, _, spear = placed(19 - short - exit)
	if got := b.partner(a); got != spear {
		t.Fatalf("clear of the dagger and not of the spear, one who flees runs from %v, want the one with the spear", got.Name)
	}
	if got := b.place(a); got.Velocity == (structs.Point{}) || b.due(a).IsZero() {
		t.Errorf("clear of the dagger and not of the spear, one who flees stands: %+v", got)
	}
}

// What holds one who flees is the furthest attack aimed at them, not the
// pursuer's main attack: they run for its reach, and when it is aimed at
// them no longer their movement is worked out anew.
func TestOneWhoFleesIsHeldByTheFurthestAttackAimedAtThem(t *testing.T) {
	// The pursuer leads with a sword, and has in the other hand a pike:
	// a sword that does less and is made for 2 m further off. They stand
	// that far up the X axis from the one who flees, and cannot follow.
	piked := func(s *side) { holding("pike", "sword")(s); s.EveryPart = true }
	armed := with(with(person("B", 10), noFeet), piked)
	pikes := func(sc scenario) *battle {
		b := muster(sc, rand.New(rand.NewPCG(1, 1)), io.Discard)
		pike, _ := b.ctx.config.GetWeaponConfig("sword")
		long := pike.Attacks[pike.Default]
		long.Distance += 2
		long.Damage = map[string]float64{"slashing": 1}
		pike.Attacks = map[string]structs.Attack{pike.Default: long}
		b.ctx.config.SetWeaponConfig("pike", pike)
		return b
	}
	var reach float64
	placed := func(apart func(reach float64) float64) (b *battle, a, pursuer *fighter) {
		b = pikes(scenario{A: with(person("A", 10), fleer), B: armed})
		a, pursuer = b.teams[0][0], b.teams[1][0]
		reach = b.weapon(pursuer).Reach(b.ctx)
		b.stand(a, 0)
		b.stand(pursuer, apart(reach))
		b.plan()
		return b, a, pursuer
	}
	// Clear of the sword, and not of the attack that reaches 2 m further.
	// One so armed leads with the sword: against somebody who cannot
	// move they go to its distance, and not to the pike's.
	led := pikes(scenario{A: with(person("A", 10), stuck), B: with(with(person("B", 10), hardy), piked)})
	led.plan()
	led.played(5*time.Second, func() {})
	sword, _ := led.ctx.config.GetWeaponConfig("sword")
	if got, want := led.distance(led.teams[0][0], led.teams[1][0]), sword.Attacks[sword.Default].Distance; math.Abs(got-want) > 1e-3 {
		t.Fatalf("one with a sword and a pike stands %v m from somebody who cannot move, want at the sword's distance, %v m: they do not lead with the sword", got, want)
	}
	b, a, pursuer := placed(func(reach float64) float64 { return reach + exit + 1 })
	if len(pursuer.Aims) != 2 || reach <= 0 {
		t.Fatalf("the pursuer has %v attacks, and the one they lead with reaches %v m; want two", len(pursuer.Aims), reach)
	}
	if b.escaped[0] != 0 || !slices.Contains(b.holding(a), pursuer) {
		t.Fatalf("%v m from a sword that reaches %v m and an attack that reaches 2 m further, %v got away, want them held by the longer one", reach+exit+1, reach, b.escaped[0])
	}
	// They run for its reach, and are gone when they are clear of it.
	last := b.ran()
	if got, want := math.Hypot(last[a].X-last[pursuer].X, last[a].Y-last[pursuer].Y), reach+2+exit; b.escaped[0] != 1 || got < want || got > want+0.01 {
		t.Errorf("%v got away, let go %v m from the pursuer, want the one, at %v m", b.escaped[0], got, want)
	}
	// When the long attack is aimed at them no longer, they are clear.
	b, a, pursuer = placed(func(reach float64) float64 { return reach + exit + 1 })
	delete(pursuer.Held, "leftHand")
	if b.plan() || b.escaped[0] != 1 {
		t.Errorf("when the long attack is gone, %v got away from %v m, want the one: they are clear of the sword", b.escaped[0], reach+exit+1)
	}
	// Out of both reaches before and after: turning is not what
	// changes, and their movement is worked out anew all the same.
	b, a, pursuer = placed(func(float64) float64 { return 6 })
	was := b.place(a)
	delete(pursuer.Held, "leftHand")
	b.ctx.now = b.ctx.now.Add(time.Millisecond)
	if b.contested(a) || was.Velocity.X >= 0 || !b.ctx.now.Before(b.due(a)) {
		t.Fatalf("6 m from the pursuer the one who flees goes %+v, with footwork deciding: %v; want them running and not due: the test shows nothing", was, b.contested(a))
	}
	b.plan()
	if got := b.place(a); got.Since != b.ctx.now || got.Velocity.X >= 0 || b.contested(a) {
		t.Errorf("when the long attack is gone, the one who flees goes %+v, want worked out anew from now, and running still", got)
	}
}

// One who flees is let go when their own run has taken them clear: the
// time their movement is to be looked at again is enough, with nothing
// else happening in the fight.
func TestOneWhoFleesIsLetGoWhenTheirRunHasTakenThemClear(t *testing.T) {
	b := mustered(t, scenario{A: with(person("A", 10), fleer), B: with(person("B", 10), noFeet), Start: 5})
	a, pursuer := b.teams[0][0], b.teams[1][0]
	if len(b.holding(a)) != 1 || b.due(a).IsZero() {
		t.Fatalf("5 m from a swordsman, one who flees is held by %v and on their way: %v", len(b.holding(a)), !b.due(a).IsZero())
	}
	clear := b.weapon(pursuer).Reach(b.ctx) + exit
	last := b.ran()
	if b.escaped[0] != 1 || b.result.Duration > time.Minute {
		t.Fatalf("one who flees from a swordsman who cannot follow: %v got away, after %v", b.escaped[0], b.result.Duration)
	}
	// They went at the moment they were clear, and no further.
	if got := math.Hypot(last[a].X-last[pursuer].X, last[a].Y-last[pursuer].Y); got < clear || got > clear+0.01 {
		t.Errorf("one who flees was let go %v m from the swordsman, want at %v m", got, clear)
	}
}

// Only an attack the pursuer has now holds one who flees: a target left
// from a part that attacks no longer does not.
func TestAnOldTargetHoldsNobody(t *testing.T) {
	b := mustered(t, scenario{A: with(person("A", 10), fleer), B: person("B", 10), Start: 5})
	a, pursuer := b.teams[0][0], b.teams[1][0]
	if got := b.holding(a); len(got) != 1 {
		t.Fatalf("one who flees from a swordsman is held by %v: the test shows nothing", len(got))
	}
	// The pursuer passes out: they attack no longer, and the target of
	// their sword is left from when they did.
	lead := b.leads(pursuer)
	out(pursuer)
	b.order()
	b.fight.Changed()
	b.fight.Settle(b.ctx, b.cast, b.rng)
	if pursuer.targets[lead] != a || pursuer.Aims[lead] != a.id() {
		t.Fatalf("the one who passed out has forgotten whom they aimed at: the test shows nothing")
	}
	if got := b.holding(a); len(got) != 0 {
		t.Errorf("one whose attacks aim at nobody holds the one an old target names")
	}
}

// Moving in a fight tires whoever does it, and not only one who flees:
// one who walks up to their opponent pays for it with the effort of
// their kit.
func TestOneWhoWalksUpToFightHasTheEffortOfTheirKit(t *testing.T) {
	b := muster(winded(scenario{A: person("A", 10), B: person("B", 10), Start: 5}), rand.New(rand.NewPCG(1, 1)), io.Discard)
	a := b.teams[0][0]
	if got := a.Object.Unsafe.Skills["stamina"]; got.LastUsedAt != 0 {
		t.Fatalf("before the fight stamina is %+v: the test shows nothing", got)
	}
	b.plan()
	if len(b.blows(a)) != 0 || b.going(a) == (structs.Point{}) {
		t.Fatalf("5 m from the other, the fighter has begun %+v and goes %+v; want no blow, and on their way", b.blows(a), b.going(a))
	}
	if got := a.Object.Unsafe.Skills["stamina"]; got.LastUsedAt == 0 {
		t.Errorf("one who walks up to fight does so without the effort of their kit: stamina is %+v, want it rolled", got)
	}
}

// One who flees does not attack, but still tires: the effort of their
// kit is worked out, and what they do to get away is paid with it.
func TestOneWhoFleesStillHasTheEffortOfTheirKit(t *testing.T) {
	b := muster(winded(scenario{A: with(person("A", 10), fleer), B: person("B", 10), Start: 5}), rand.New(rand.NewPCG(1, 1)), io.Discard)
	a, other := b.teams[0][0], b.teams[1][0]
	if got := a.Object.Unsafe.Skills["stamina"]; got.LastUsedAt != 0 {
		t.Fatalf("before the fight stamina is %+v: the test shows nothing", got)
	}
	b.plan()
	if b.attacks(a, other) || b.going(a) == (structs.Point{}) {
		t.Fatalf("the one who flees attacks %v and goes %+v", b.attacks(a, other), b.going(a))
	}
	if got := a.Object.Unsafe.Skills["stamina"]; got.LastUsedAt == 0 {
		t.Errorf("one who flees runs without the effort of their kit: stamina is %+v, want it rolled", got)
	}
}
