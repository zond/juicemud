package main

import (
	"io"
	"testing"
)

// The fights are random but seeded, so each result is the same every run.
// The claims are orderings with a margin, not exact numbers, so tuning the
// rules does not break them unless it breaks what they say.
const invariantFights = 400

type measure func(*summary) float64

func aWins(s *summary) float64   { return float64(s.wins["A"]) / invariantFights }
func escapes(s *summary) float64 { return float64(s.escaped) / invariantFights }
func beaten(s *summary) float64  { return float64(s.beaten) / invariantFights }

// results runs scenarios by name, each once however often it is asked for.
type results struct {
	t      *testing.T
	byName map[string]scenario
	done   map[string]*summary
}

func newResults(t *testing.T) *results {
	r := &results{t: t, byName: map[string]scenario{}, done: map[string]*summary{}}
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
		r.done[name] = simulate(sc, invariantFights, 1, io.Discard, 0)
	}
	return m(r.done[name])
}

func TestEvenFightsAreEven(t *testing.T) {
	r := newResults(t)
	for _, name := range []string{
		"parry and dodge, equal",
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

func TestCombatOrderings(t *testing.T) {
	r := newResults(t)
	const even = "parry and dodge, equal"
	for _, c := range []struct {
		why        string
		more, less string
		by         float64
		of         measure
	}{
		{"a longer weapon wins", "A spear, B sword", even, 0.1, aWins},
		{"a longer weapon wins", even, "A dagger, B sword", 0.1, aWins},
		{"a longer weapon wins", "A spear, B dagger", even, 0.1, aWins},
		{"a two-handed sword beats a one-handed", "hands: greatsword against sword", even, 0.03, aWins},

		{"more skill wins more", "A 2 better at sword only", even, 0.1, aWins},
		{"more skill wins more", "A 5 better at sword only", "A 2 better at sword only", 0.05, aWins},
		{"skill at everything beats skill at one thing", "A 2 better at everything", "A 2 better at sword only", 0.05, aWins},
		{"footwork gets the short weapon in", "A dagger, 5 better footwork, B sword", "A dagger, B sword", 0.2, aWins},

		{"a hurt foot is worse for one who needs distance", "legs: spear against sword", "legs: spear on one foot against sword", 0.1, aWins},
		{"two hurt feet are worse than one", "legs: spear on one foot against sword", "legs: spear on no feet against sword", 0.05, aWins},
		{"a hurt foot is worse for one who needs distance", "legs: dagger against sword", "legs: dagger on one foot against sword", 0.1, aWins},
		{"a lame opponent is easier", "legs: spear against sword on one foot", "legs: spear against sword", 0.05, aWins},
		{"it is harder to flee on a hurt foot", "flee: from a sword", "legs: flee on one foot from a sword", 0.2, escapes},
		{"it is easier to flee from the lame", "legs: flee from a sword on one foot", "flee: from a sword", 0.05, escapes},
		{"a weapon in too few hands is worse", "hands: greatsword against sword", "hands: greatsword in one hand against sword", 0.2, aWins},
		{"a weapon in too few hands tires sooner", "stamina: effort only: two hands, 5 better, against a line of 20", "stamina: effort only: one hand, 5 better, against a line of 20", 1, beaten},
		{"no parry is worse", even, "A cannot parry, B can", 0.2, aWins},

		{"a shield helps", "A has a shield, B has none", even, 0.1, aWins},
		{"armour helps", "A leather, B none", even, 0.1, aWins},
		{"heavier armour helps more", "A mail, B none", "A leather, B none", 0.1, aWins},
		{"heavier armour helps more", "A plate, B mail", even, 0.1, aWins},

		{"numbers win", even, "many: one against two", 0.3, aWins},
		{"numbers win", "many: one against two", "many: one against three", 0, aWins},
		{"numbers win", "many: three against two", even, 0.2, aWins},
		{"skill can beat numbers", "many: one, 5 better, against two", "many: one against two", 0.3, aWins},
		{"it is harder to flee from more", "flee: from a sword", "flee: from two swords", 0.2, escapes},

		{"the fresh beat the tired", "stamina: A fresh, B straight from one fight", "stamina: parry and dodge, equal", 0.03, aWins},
		{"the more tired, the worse", "stamina: A fresh, B straight from three fights", "stamina: A fresh, B straight from one fight", 0.05, aWins},

		{"holding a stance well pays", "stance: aggressive, 10 better at it, against none", "stance: aggressive against none", 0.1, aWins},
		{"holding a stance badly costs", "stance: aggressive against none", "stance: aggressive, 10 worse at it, against none", 0.1, aWins},
		{"a trained aim beats an untrained", "aim: head 5, aim 10 better", "aim: head 5, aim 10 worse", 0.1, aWins},
	} {
		more, less := r.of(c.more, c.of), r.of(c.less, c.of)
		if more < less+c.by {
			t.Errorf("%s: %q gave %.2f and %q gave %.2f, want the first higher by %.2f", c.why, c.more, more, c.less, less, c.by)
		}
	}
}
