package main

import (
	"io"
	"testing"

	"github.com/zond/juicemud/structs"
)

// withBehind simulates a scenario with that behind penalty.
func withBehind(t *testing.T, penalty float64, name string) *summary {
	t.Helper()
	defer func(was float64) { behind = was }(behind)
	behind = penalty
	for _, sc := range scenarios() {
		if sc.Name == name {
			return simulate(sc, invariantFights, 1, io.Discard, 0)
		}
	}
	t.Fatalf("no scenario named %q", name)
	return nil
}

// Being got round is what numbers cost: without the behind penalty one
// against two does better, and a duel is the same fight.
func TestTheBehindPenaltyCostsTheOneWhoIsSurrounded(t *testing.T) {
	const many = "many: one, 5 better, against two"
	if with, without := aWins(withBehind(t, structs.DefaultCombatRules().BehindPenalty, many)), aWins(withBehind(t, 0, many)); with > without-0.03 {
		t.Errorf("%s: A wins %.3f with the behind penalty and %.3f without, want at least 0.03 fewer with", many, with, without)
	}
	const duel = "parry and dodge, equal"
	if with, without := withBehind(t, 6, duel), withBehind(t, 0, duel); aWins(with) != aWins(without) || seconds(with) != seconds(without) {
		t.Errorf("%s: A wins %.3f in %.1f s with a behind penalty and %.3f in %.1f s without, want the same fight", duel, aWins(with), seconds(with), aWins(without), seconds(without))
	}
}
