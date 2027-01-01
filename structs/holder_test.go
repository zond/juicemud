package structs

import (
	"testing"
	"time"
)

// clinch is a hold made by hand, which holds the one who makes it to
// what they hold.
func clinch() *Attack {
	hold := grip()
	hold.Hold.Holder = Holding
	return hold
}

// One who takes hold of somebody is under the effect their hold names,
// as strongly and for as long as the one they hold is held, and it
// spares the one they hold.
func TestOneWhoHoldsIsUnderTheEffectTheirHoldNames(t *testing.T) {
	now := time.Unix(1000, 0)
	for name, dodge := range map[string]float32{"a hold that takes nearly fully": 0, "a hold that takes in part": defended} {
		holder, defender := thrower(), fighter("d", 100, map[string]float32{"dodge": dodge})
		hold := clinch()
		hold.Resolve(Act(holdContext(now)), holder, defender, testDodge, paced(hold), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5))
		held, holding := defender.Unsafe.Effects[heldBy("a")], holder.Unsafe.Effects["holding//on/d"]
		if held.Strength <= 0 || held.Strength >= 1 {
			t.Fatalf("%s holds at %v, want a share", name, held.Strength)
		}
		if holding.ConfigID != Holding || holding.Strength != held.Strength || holding.ExpiresAt != held.ExpiresAt || holding.Spares != "d" {
			t.Errorf("%s leaves the holder under %+v, want the built-in type as strong and as long as %+v, sparing d", name, holding, held)
		}
	}
}

// A hold that names nothing for the holder, or something nobody knows,
// costs the holder nothing, and neither does one that does not take.
func TestAHoldCostsTheHolderOnlyWhatItNamesAndOnlyWhenItTakes(t *testing.T) {
	plain, odd, missed, thrown, shot := grip(), clinch(), clinch(), clinch(), clinch()
	odd.Hold.Holder = "no such type"
	thrown.Thrown, shot.Missile = true, true
	for name, c := range map[string]struct {
		hold  *Attack
		dodge float32
	}{
		"a hold that names nothing":     {plain, 0},
		"a hold that names what is not": {odd, 0},
		"a hold that is dodged in full": {missed, 60},
		// What is in the air holds by itself.
		"a hold that is thrown": {thrown, 0},
		"a hold that is shot":   {shot, 0},
	} {
		holder, defender := thrower(), fighter("d", 100, map[string]float32{"dodge": c.dodge})
		got := c.hold.Resolve(Act(holdContext(time.Unix(1000, 0))), holder, defender, testDodge, paced(c.hold), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5))
		if took := got.Held > 0; took != (c.dodge == 0) {
			t.Fatalf("%s took hold at %v against a dodge of %v", name, got.Held, c.dodge)
		}
		if len(holder.Unsafe.Effects) != 0 {
			t.Errorf("%s leaves the holder under %+v, want nothing", name, holder.Unsafe.Effects)
		}
	}
}

// One who holds somebody defends worse against everybody else, and as
// well as ever against the one they hold.
func TestOneWhoHoldsIsEasierToHitForAllButTheOneTheyHold(t *testing.T) {
	now := time.Unix(1000, 0)
	for attackerID, lost := range map[string]float64{"d": 0, "c": 6} {
		holder := fighter("a", 100, map[string]float32{"sword": 20, "dodge": defended})
		defender := fighter("d", 100, nil)
		hold := clinch()
		hold.Resolve(Act(holdContext(now)), holder, defender, Defences{}, paced(hold), 0, fixedRng(t, 0.5, 0.5, 0.5))
		attacker := fighter(attackerID, 100, map[string]float32{"sword": 20})
		got := testSword.Resolve(Act(holdContext(now)), attacker, holder, testDodge, paced(testSword), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5))
		if want := rolled(10 - lost*float64(holder.Unsafe.Effects["holding//on/d"].Strength)); !near(got.Removed[DodgePhase], want) {
			t.Errorf("one who holds d dodges %v off the blow of %s, want %v", got.Removed[DodgePhase], attackerID, want)
		}
	}
}

// What holding does to the holder ends when the hand lets go: by
// choice, or by striking the one it held. A hand that holds on keeps
// it, as strong and as long as the hold then is, and the other hand's
// hold is its own.
func TestWhatHoldingDoesToTheHolderEndsWithTheHold(t *testing.T) {
	now := time.Unix(1000, 0)
	hand := func(part string) *Attack {
		hold := clinch()
		hold.Weapon.Part = part
		return hold
	}
	take := func(t *testing.T, after time.Duration, hold *Attack, holder, defender *Object, rolls ...float64) {
		t.Helper()
		hold.Resolve(Act(holdContext(now.Add(after))), holder, defender, testDodge, paced(hold), 0, fixedRng(t, rolls...))
	}
	both := func(t *testing.T) (holder, defender *Object) {
		t.Helper()
		holder, defender = thrower(), fighter("d", 100, map[string]float32{"dodge": defended})
		take(t, 0, hand("left"), holder, defender, 0.5, 0.5, 0.5, 0.5)
		take(t, 0, hand("right"), holder, defender, 0.5, 0.5, 0.5, 0.5)
		if len(holder.Unsafe.Effects) != 2 {
			t.Fatalf("holding with both hands leaves the holder under %+v, want one effect for each hand", holder.Unsafe.Effects)
		}
		return holder, defender
	}
	only := func(t *testing.T, name string, holder *Object) {
		t.Helper()
		if _, left := holder.Unsafe.Effects["holding/left/on/d"]; left || len(holder.Unsafe.Effects) != 1 {
			t.Errorf("%s, the holder is under %+v, want only what the right hand's hold does", name, holder.Unsafe.Effects)
		}
	}

	holder, defender := both(t)
	hand("left").Weapon.LetGo(holder, defender)
	only(t, "after the left hand let go", holder)

	holder, defender = both(t)
	punch := *testSword
	punch.Weapon.Part = "left"
	punch.Resolve(Act(holdContext(now)), holder, defender, testDodge, paced(&punch), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5))
	only(t, "after the left hand struck", holder)

	// A second hold with the hand five seconds later that takes worse:
	// the strength of the first, the end of the second.
	holder, defender = both(t)
	first := holder.Unsafe.Effects["holding/left/on/d"]
	take(t, 5*time.Second, hand("left"), holder, defender, 0.1, 0.5, 0.5, 0.5)
	again, held := holder.Unsafe.Effects["holding/left/on/d"], defender.Unsafe.Effects[heldBy("a")+"left"]
	if again.Strength != first.Strength || again.ExpiresAt <= first.ExpiresAt || again.Strength != held.Strength || again.ExpiresAt != held.ExpiresAt {
		t.Errorf("after holding on worse, the holder is under %+v and the held one under %+v; want both at the first strength %v and ending later than %v", again, held, first.Strength, first.ExpiresAt)
	}

	// A second hold with the hand that lasts a shorter time: the end of
	// the first, for the holder as for the one held.
	holder, defender = both(t)
	first = holder.Unsafe.Effects["holding/left/on/d"]
	brief := hand("left")
	brief.Hold.Time = 1
	take(t, 0, brief, holder, defender, 0.5, 0.5, 0.5, 0.5)
	if got := holder.Unsafe.Effects["holding/left/on/d"]; got.ExpiresAt != first.ExpiresAt || got.ExpiresAt != defender.Unsafe.Effects[heldBy("a")+"left"].ExpiresAt {
		t.Errorf("after holding on for a shorter time, what holding does ends at %v; want %v, when the hold does", got.ExpiresAt, first.ExpiresAt)
	}

	// A second hold that does not take leaves both as they were.
	holder, defender = both(t)
	first = holder.Unsafe.Effects["holding/left/on/d"]
	take(t, 5*time.Second, hand("left"), holder, defender, 0.01, 0.99, 0.99)
	if got := holder.Unsafe.Effects["holding/left/on/d"]; got != first {
		t.Errorf("after a hold that did not take, the holder is under %+v, want %+v as before", got, first)
	}
}

// What holding does to the holder is not a hold on them: the one they
// hold strikes back with the same hand, which lets go of whatever that
// hand held of the holder, and the holder is as exposed as before.
func TestABlowByTheOneHeldDoesNotEndWhatHoldingDoesToTheHolder(t *testing.T) {
	now := time.Unix(1000, 0)
	for name, part := range map[string]string{"a hand of the same name": "left", "no hand named": ""} {
		holder, defender := thrower(), fighter("d", 100, map[string]float32{"sword": 20})
		hold := clinch()
		hold.Weapon.Part = part
		hold.Resolve(Act(holdContext(now)), holder, defender, testDodge, paced(hold), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5))
		before := len(holder.Unsafe.Effects)
		punch := *testSword
		punch.Weapon.Part = part
		punch.Resolve(Act(holdContext(now)), defender, holder, testDodge, paced(&punch), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5))
		if _, exposed := holder.Unsafe.Effects[hold.Weapon.holding(defender)]; !exposed || before != 1 {
			t.Errorf("struck back with %s, the holder went from %d effects to %+v; want what holding does still there", name, before, holder.Unsafe.Effects)
		}
	}
}

// The names in the ID of a hold cannot be taken for each other, also
// when they have slashes in them: letting go with one hand ends no hold
// of another holder or hand.
func TestLettingGoEndsNoHoldThatOnlyLooksLikeItsOwn(t *testing.T) {
	now := time.Unix(1000, 0)
	held := fighter("d", 100, nil)
	grab := func(holder *Object, part string) *Attack {
		hold := clinch()
		hold.Weapon.Part = part
		hold.Resolve(Act(holdContext(now)), holder, held, testDodge, paced(hold), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5))
		return hold
	}
	plain, slashed := fighter("a", 100, map[string]float32{"sword": 20}), fighter("a/b", 100, map[string]float32{"sword": 20})
	odd, other := grab(plain, "b/c"), grab(slashed, "c")
	if len(held.Unsafe.Effects) != 2 {
		t.Fatalf("held by a with b/c and by a/b with c, d is under %+v, want two holds", held.Unsafe.Effects)
	}
	odd.Weapon.LetGo(plain, held)
	if len(held.Unsafe.Effects) != 1 || len(slashed.Unsafe.Effects) != 1 || len(plain.Unsafe.Effects) != 0 {
		t.Errorf("after a let go, d is under %+v, a/b under %+v and a under %+v; want only the hold of a/b left", held.Unsafe.Effects, slashed.Unsafe.Effects, plain.Unsafe.Effects)
	}
	other.Weapon.LetGo(slashed, held)
	if len(held.Unsafe.Effects) != 0 || len(slashed.Unsafe.Effects) != 0 {
		t.Errorf("after both let go, d is under %+v and a/b under %+v, want nothing", held.Unsafe.Effects, slashed.Unsafe.Effects)
	}
}

// A hand that takes hold again with a hold that names nothing for the
// holder is no longer under what its first hold named.
func TestHoldingOnWithAHoldThatNamesNothingEndsWhatTheFirstDid(t *testing.T) {
	now := time.Unix(1000, 0)
	holder, defender := thrower(), fighter("d", 100, nil)
	for _, hold := range []*Attack{clinch(), grip()} {
		hold.Resolve(Act(holdContext(now)), holder, defender, testDodge, paced(hold), 0, fixedRng(t, 0.5, 0.5, 0.5, 0.5))
	}
	if len(holder.Unsafe.Effects) != 0 || len(defender.Unsafe.Effects) != 1 {
		t.Errorf("the holder is under %+v and the one held under %+v; want the holder free and the hold there", holder.Unsafe.Effects, defender.Unsafe.Effects)
	}
}
