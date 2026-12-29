package structs

import (
	"testing"
	"time"
)

// settle settles a distance between two with footwork, at the test speed
// of 8 m/s, and returns how it ended.
func settle(t *testing.T, mine, theirs Footing, distance float64, rolls ...float64) Settled {
	t.Helper()
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	attacker := fighter("a", 100, map[string]float32{"footwork": 10})
	defender := fighter("d", 100, map[string]float32{"footwork": 10})
	return Approach(Act(ctx), attacker, defender, mine, theirs, distance, fixedRng(t, rolls...))
}

// wanting is the footing of one who wants the opponent at distance and has
// had d to move in, with no weapon in the way.
func wanting(distance float64, d time.Duration) Footing {
	return Footing{Skills: testFootwork, Distance: distance, Time: d}
}

func TestShiftIsNothingForADefenderWhoStays(t *testing.T) {
	if got := settle(t, wanting(1, time.Second), Footing{}, 30); got.Shift != 0 || !near(got.Distance, 22) {
		t.Errorf("an attacker closed on one who does not contest: %+v, want distance 22 and no shift", got)
	}
	pressed := Footing{Skills: testFootwork, Time: ample, Distance: 0.5, Reach: inReach}
	away := Footing{Skills: testFootwork, Time: ample, Distance: 2.5, Reach: inReach}
	if got := settle(t, pressed, away, 1.5, 0.6, 0.2); got.Shift != 0 {
		t.Errorf("the attacker won the struggle and the defender shifted %v m", got.Shift)
	}
}

func TestShiftIsHowFarTheWinningDefenderBackedOff(t *testing.T) {
	pressed := Footing{Skills: testFootwork, Time: ample, Distance: 0.5, Reach: inReach}
	away := Footing{Skills: testFootwork, Time: ample, Distance: 2.5, Reach: inReach}
	if got := settle(t, pressed, away, 1.5, 0.2, 0.6); !near(got.Distance, 2) || !near(got.Shift, 0.5) {
		t.Errorf("got %+v, want distance 2 and a shift of 0.5 away", got)
	}
	if got := settle(t, away, pressed, 1.5, 0.2, 0.6); !near(got.Shift, -0.5*DefaultCombatRules().ClosingPace) {
		t.Errorf("a defender who won and closed shifted %v, want %v", got.Shift, -0.5*DefaultCombatRules().ClosingPace)
	}
}

func TestShiftIsTowardsTheAttackerWhenBothClose(t *testing.T) {
	// Each covers 8 m of the 30 between them, whoever wants to be nearer.
	for _, wants := range [][2]float64{{1, 2}, {2, 1}} {
		got := settle(t, wanting(wants[0], time.Second), wanting(wants[1], time.Second), 30)
		if !near(got.Distance, 14) || !near(got.Shift, -8) {
			t.Errorf("wanting %v: got %+v, want distance 14 and a shift of 8 towards", wants, got)
		}
	}
}

func TestShiftOfOneWhoKeepsTheirDistanceIsNoFurtherThanTheOtherLets(t *testing.T) {
	runner := func(d time.Duration) Footing {
		f := wanting(5, d)
		f.Turned = true
		return f
	}
	// The one who backs off is quicker: 16 m against 8. They want 5 m and
	// were at 4, so they go the 8 the other follows and one more.
	if got := settle(t, wanting(1, time.Second), runner(2*time.Second), 4); !near(got.Distance, 5) || !near(got.Shift, 9) {
		t.Errorf("a quicker defender backed off: %+v, want distance 5 and a shift of 9", got)
	}
	// The one who closes is quicker. The other runs their 8 m, and the
	// closer goes those and the 3 m they were short of 1 m.
	if got := settle(t, wanting(1, 2*time.Second), runner(time.Second), 4); !near(got.Distance, 1) || !near(got.Shift, 8) {
		t.Errorf("a slower defender backed off: %+v, want distance 1 and a shift of 8", got)
	}
	if got := settle(t, runner(time.Second), wanting(1, 2*time.Second), 4); !near(got.Distance, 1) || !near(got.Shift, -11) {
		t.Errorf("a quicker defender closed: %+v, want distance 1 and a shift of 11 towards", got)
	}
}

func TestShiftOfOneWhoClosesAndThenBacksOffIsWhereTheyEnded(t *testing.T) {
	// From 3 m both close to the 2 m the defender wants, half a metre
	// each. Then the defender backs off at the backing pace for the rest
	// of the second, and the attacker keeps up.
	got := settle(t, wanting(0.5, time.Second), wanting(2, time.Second), 3)
	backed := 7.5 * DefaultCombatRules().BackingPace
	if !near(got.Distance, 0.5) || !near(got.Shift, backed-0.5) || !near(got.Defender, backed+0.5) {
		t.Errorf("got %+v, want distance 0.5, a shift of %v and %v m moved", got, backed-0.5, backed+0.5)
	}
}

func TestShiftOfTwoWhoBothBackOffIsAway(t *testing.T) {
	// From 1 m both back off at the backing pace, 5.6 m in the second.
	// The attacker wants 5 m and has it after 2 m each, and then keeps it.
	got := settle(t, wanting(5, time.Second), wanting(6, time.Second), 1)
	if backed := 8 * DefaultCombatRules().BackingPace; !near(got.Distance, 5) || !near(got.Shift, backed) {
		t.Errorf("got %+v, want distance 5 and a shift of %v away", got, backed)
	}
}

func TestShiftCountsTheRunBeforeAStruggle(t *testing.T) {
	// The attacker runs 4 s at one who backs off for 1 s behind a weapon
	// that reaches 3 m, and gains 26.4 m a second on them. The 7 m to the
	// reach take 7/26.4 of their time, and footwork gets the rest.
	backing := 8 * DefaultCombatRules().BackingPace
	chased := 7 / (32 - backing)
	mine, theirs := wanting(1, 4*time.Second), wanting(20, time.Second)
	mine.Reach = 3

	if got := settle(t, mine, theirs, 10, 0.6, 0.2); !near(got.Distance, 3-2*0.5*DefaultCombatRules().ClosingPace) || !near(got.Shift, chased*backing) {
		t.Errorf("the attacker won the struggle: %+v, want a shift of %v from the run", got, chased*backing)
	}
	// The defender wins, and backs off for the rest of their second.
	if got := settle(t, mine, theirs, 10, 0.2, 0.6); !near(got.Distance, 3+(1-chased)*backing) || !near(got.Shift, backing) {
		t.Errorf("the defender won the struggle: %+v, want distance %v and a shift of %v", got, 3+(1-chased)*backing, backing)
	}
	// The same with the defender as the one who runs in.
	if got := settle(t, theirs, mine, 10, 0.6, 0.2); !near(got.Distance, 3+(1-chased)*backing) || !near(got.Shift, -chased*32) {
		t.Errorf("the attacker backed off and won: %+v, want distance %v and a shift of %v", got, 3+(1-chased)*backing, -chased*32)
	}
}

func TestJoinPutsTheFirstTwoADistanceApart(t *testing.T) {
	now := time.Unix(1000, 0)
	ctx := newTestContext(testConfig(), now)
	line := Line{}
	line.Join(ctx, "a", "b", 3)
	if got := line.Distance("a", "b"); got != 3 {
		t.Errorf("the first two stand %v m apart, want 3", got)
	}
	if !line["a"].Moved.Equal(now) || !line["b"].Moved.Equal(now) {
		t.Errorf("the two have had time to move before they met: %+v", line)
	}
}

func TestJoinLeavesOneOnTheLineWhereTheyAre(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	line := Line{"a": {At: 7, Moved: time.Unix(990, 0)}, "b": {At: 1}}
	line.Join(ctx, "a", "b", 3)
	if got := line["a"]; got.At != 7 || !got.Moved.Equal(time.Unix(990, 0)) {
		t.Errorf("joining again moved a to %+v", got)
	}
}

func TestThoseWhoFightTheSameFighterStandTogether(t *testing.T) {
	ctx := newTestContext(testConfig(), time.Unix(1000, 0))
	line := Line{}
	line.Join(ctx, "b1", "one", 3)
	// The fight has moved about, and the one has allies close behind.
	line["one"], line["b1"] = Place{At: 10}, Place{At: 11, Far: true}
	line["a2"], line["a3"] = Place{At: 9.8}, Place{At: 9.7}

	line.Join(ctx, "b2", "one", 3)
	if got := line["b2"].At; got != 13 {
		t.Errorf("a second attacker of the one at 10 came in at %v, want 13: from the side the first did", got)
	}
	line.Join(ctx, "a4", "b1", 3)
	if got := line["a4"].At; got != 8 {
		t.Errorf("one who attacks the fighter at 11 came in at %v, want 8: from the side their opponent did not", got)
	}
	line.Join(ctx, "b3", "a4", 3)
	if got := line["b3"].At; got != 11 {
		t.Errorf("one who attacks the fighter at 8 came in at %v, want 11", got)
	}
}

func TestJoinPutsAFightOfItsOwnBeyondTheLine(t *testing.T) {
	now := time.Unix(1000, 0)
	ctx := newTestContext(testConfig(), now)
	line := Line{"a": {At: -4}, "b": {At: 2}}
	line.Join(ctx, "c", "d", 3)
	if line["d"].At != 5 || line["c"].At != 8 {
		t.Errorf("two new to the line stand at %v and %v, want 5 and 8", line["d"].At, line["c"].At)
	}
	if !line["d"].Moved.Equal(now) {
		t.Errorf("the one joined to has had time to move before the fight")
	}
}

func TestNobodyHasHadTimeToMoveAtOneWhoWasNotThere(t *testing.T) {
	then := time.Unix(1000, 0)
	line := Line{"a": {Joined: then, Moved: then}, "b": {At: 3, Far: true, Joined: then, Moved: then}}
	line.Join(newTestContext(testConfig(), then.Add(5*time.Second)), "c", "a", 3)
	ctx := newTestContext(testConfig(), then.Add(7*time.Second))

	if got := line.Had(ctx, "a", "b"); got != 7*time.Second {
		t.Errorf("a has had %v to move in against b, want 7s", got)
	}
	if got := line.Had(ctx, "a", "c"); got != 2*time.Second {
		t.Errorf("a has had %v to move in against c, who came 2s ago", got)
	}
	if got := line.Had(ctx, "c", "a"); got != 2*time.Second {
		t.Errorf("c has had %v to move in, want the 2s since they came", got)
	}
}

func TestOneStepOnTheLineChangesTheDistanceToEverybody(t *testing.T) {
	then := time.Unix(1000, 0)
	ctx := newTestContext(testConfig(), then.Add(time.Second))
	line := Line{"a": {At: 0, Moved: then}, "b": {At: 3, Moved: then}, "c": {At: 4, Moved: then}}
	a, b, c := fighter("a", 100, nil), fighter("b", 100, nil), fighter("c", 100, nil)
	flee := func(from *Object) Settled {
		footing := Footing{Distance: 20, Time: line.Had(ctx, "a", from.Unsafe.ID), Turned: true}
		return line.Approach(Act(ctx), a, from, footing, Footing{}, fixedRng(t))
	}

	// A second at 8 m/s.
	if got := flee(b); !near(got.Distance, 11) {
		t.Fatalf("a ran to %v m from b, want 11", got.Distance)
	}
	if got := line.Distance("a", "c"); !near(got, 12) {
		t.Errorf("the run from b left a %v m from c, want 12", got)
	}
	if got := flee(c); got.Attacker != 0 || !near(line.Distance("a", "b"), 11) {
		t.Errorf("a ran again from c in the same second: %+v, now %v m from b", got, line.Distance("a", "b"))
	}
	if line["b"].At != 3 || !line["b"].Moved.Equal(then) {
		t.Errorf("b did not contest and is now at %+v", line["b"])
	}
}

func TestApproachOnTheLineMovesBothTheWayTheyWent(t *testing.T) {
	then := time.Unix(1000, 0)
	now := then.Add(time.Second)
	ctx := newTestContext(testConfig(), now)
	// The attacker stands above the defender or below, and each wins once.
	for _, at := range []float64{5, 2} {
		for _, rolls := range [][]float64{{0.6, 0.2}, {0.2, 0.6}} {
			line := Line{"a": {At: at, Moved: then}, "d": {At: 3.5, Moved: then}}
			attacker := fighter("a", 100, map[string]float32{"footwork": 10})
			defender := fighter("d", 100, map[string]float32{"footwork": 10})
			mine := Footing{Skills: testFootwork, Time: time.Second, Distance: 0.5, Reach: inReach}
			theirs := Footing{Skills: testFootwork, Time: time.Second, Distance: 2.5, Reach: inReach}
			got := line.Approach(Act(ctx), attacker, defender, mine, theirs, fixedRng(t, rolls...))
			if !near(line.Distance("a", "d"), got.Distance) {
				t.Errorf("from %v with rolls %v: the two stand %v m apart, settled at %v", at, rolls, line.Distance("a", "d"), got.Distance)
			}
			moved := line["d"].At - 3.5
			if at > 3.5 {
				moved = -moved
			}
			if !near(moved, got.Shift) {
				t.Errorf("from %v with rolls %v: the defender went %v m away, want %v", at, rolls, moved, got.Shift)
			}
			if !line["a"].Moved.Equal(now) || !line["d"].Moved.Equal(now) {
				t.Errorf("from %v with rolls %v: one who struggled has time left to move in: %+v", at, rolls, line)
			}
		}
	}
}

func TestTwoWhoSettledDoNotSetOutAgainForARoundingError(t *testing.T) {
	then := time.Unix(1000, 0)
	ctx := newTestContext(testConfig(), then.Add(time.Minute))
	a, d := fighter("a", 100, nil), fighter("d", 100, nil)
	// Places that are no round numbers: 0.1+0.2 is not 0.3 in floating
	// point, and neither is a place 1.2 m from one.
	for _, at := range []float64{0.1 + 0.2, 1e3 / 3, -7.7} {
		line := Line{"a": {At: at + 5, Moved: then}, "d": {At: at, Moved: then}}
		line.Approach(Act(ctx), a, d, Footing{Distance: 1.2, Time: time.Minute}, Footing{}, fixedRng(t))
		if got := line.Distance("a", "d"); !near(got, 1.2) {
			t.Errorf("from %v: the two settled at 1.2 m and stand %v apart", at, got)
		}
		// A distance that is no round number: a third of 4 m.
		third := 4.0 / 3
		line.Approach(Act(ctx), a, d, Footing{Distance: third, Time: time.Minute}, Footing{}, fixedRng(t))
		same := Footing{Skills: testFootwork, Distance: third, Time: time.Minute, Reach: inReach}
		if got := line.Approach(Act(ctx), a, d, same, same, fixedRng(t)); got.Attacker != 0 || got.Defender != 0 {
			t.Errorf("from %v: two at the 4/3 m both want moved: %+v", at, got)
		}
		// One who stands at the edge of a reach of 5/3 m is inside it,
		// though the line may measure a hair more: footwork decides, and
		// with even rolls nobody moves. Outside it both would run.
		reach := 5.0 / 3
		line.Approach(Act(ctx), a, d, Footing{Distance: reach, Time: time.Minute}, Footing{}, fixedRng(t))
		in := Footing{Skills: testFootwork, Distance: 1, Time: time.Minute, Reach: reach}
		out := Footing{Skills: testFootwork, Distance: 20, Time: time.Minute}
		if got := line.Approach(Act(ctx), a, d, in, out, fixedRng(t, 0.4, 0.4)); got.Attacker != 0 || got.Defender != 0 {
			t.Errorf("from %v: one at the edge of a reach of 5/3 m was not pressed: %+v", at, got)
		}
		// The same when it is the defender who is at the edge of one.
		in.Reach, out.Reach = 0, reach
		if got := line.Approach(Act(ctx), a, d, in, out, fixedRng(t, 0.4, 0.4)); got.Attacker != 0 || got.Defender != 0 {
			t.Errorf("from %v: a defender at the edge of a reach of 5/3 m was not pressed: %+v", at, got)
		}
		line.Approach(Act(ctx), a, d, Footing{Distance: 1.2, Time: time.Minute}, Footing{}, fixedRng(t))
		// Two who have what they want do not move, and roll nothing.
		content := Footing{Skills: testFootwork, Distance: 1.2, Time: time.Minute, Reach: inReach}
		if got := line.Approach(Act(ctx), a, d, content, content, fixedRng(t)); got.Attacker != 0 || got.Defender != 0 {
			t.Errorf("from %v: two at the distance both want moved: %+v", at, got)
		}
	}
}

func TestOneWhoCannotContestKeepsTheirTimeWhenAttacked(t *testing.T) {
	then := time.Unix(1000, 0)
	ctx := newTestContext(testConfig(), then.Add(time.Second))
	line := Line{"a": {At: 30, Moved: then}, "d": {Moved: then}}
	a, d := fighter("a", 100, nil), fighter("d", 100, nil)
	// The defender was given time, but has no footwork to contest with.
	line.Approach(Act(ctx), a, d, Footing{Distance: 30, Time: time.Second}, Footing{Distance: 1, Time: time.Second}, fixedRng(t))
	if got := line.Had(ctx, "d", "a"); got != time.Second {
		t.Errorf("one who did not contest has %v left to move in, want the second they had", got)
	}
}

func TestAHairsBreadthIsNoDistance(t *testing.T) {
	ctx, defender := bodied(t)
	attacker := fighter("a", 100, map[string]float32{"sword": 10})
	blade := *testSword
	blade.Distance, blade.Outer = 1, 1.0/3
	reach := func(distance float64) bool {
		return !blade.Resolve(Act(ctx), attacker, defender, Defences{}, distance, fixedRng(t, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5)).OutOfReach
	}
	if furthest := blade.Range(ctx); !reach(furthest+hair/10) || reach(furthest+hair*10) {
		t.Errorf("a blow from a tenth of a hair beyond its range reached: %v, and from ten hairs beyond: %v", reach(furthest+hair/10), reach(furthest+hair*10))
	}

	retreat := Retreat{Distance: 20.0 / 3}
	if !retreat.Clear(20.0/3-hair/10) || retreat.Clear(20.0/3-hair*10) {
		t.Errorf("a tenth of a hair short of far enough is clear: %v, and ten hairs short: %v", retreat.Clear(20.0/3-hair/10), retreat.Clear(20.0/3-hair*10))
	}
}

func TestOneWhoFleesIsPressedAHairOutsideAReach(t *testing.T) {
	ctx, o := bodied(t)
	reach := 5.0 / 3
	if footing, _ := o.Retreating(ctx, reach+hair/10, reach); footing.Turned {
		t.Errorf("one a tenth of a hair outside a reach turned to run: %+v", footing)
	}
	if footing, _ := o.Retreating(ctx, reach+hair*10, reach); !footing.Turned {
		t.Errorf("one ten hairs outside a reach did not turn to run: %+v", footing)
	}
}

func TestOneWhoStandsWhereTheyAreDoesNotStirOneWhoIsContent(t *testing.T) {
	then := time.Unix(1000, 0)
	ctx := newTestContext(testConfig(), then.Add(time.Minute))
	a, d := fighter("a", 100, nil), fighter("d", 100, map[string]float32{"footwork": 10})
	for _, at := range []float64{3, 12.34, -7.7, 1e3 / 3} {
		line := Line{"a": {At: at + 5, Moved: then}, "d": {At: at, Moved: then}}
		want := 4.0 / 3
		line.Approach(Act(ctx), a, d, Footing{Distance: want, Time: time.Minute}, Footing{}, fixedRng(t))
		// An archer who stands still wants the distance as it is
		// measured. The other wants what they have, a hair from that,
		// and a reach that ends there.
		standing := Footing{Distance: line.Distance("a", "d"), Reach: want}
		content := Footing{Skills: testFootwork, Distance: want, Reach: want, Time: time.Minute}
		if got := line.Approach(Act(ctx), a, d, standing, content, fixedRng(t)); got.Attacker != 0 || got.Defender != 0 {
			t.Errorf("from %v: %+v", at, got)
		}
		// Two wishes that are a rounding error apart are one wish.
		other := content
		other.Distance = 0.1 + 0.2 + want - 0.3
		if got := line.Approach(Act(ctx), a, d, other, content, fixedRng(t)); got.Attacker != 0 || got.Defender != 0 {
			t.Errorf("from %v, with wishes a rounding error apart: %+v", at, got)
		}
	}
	if d.Unsafe.Skills["footwork"].LastUsedAt != 0 {
		t.Errorf("footwork was rolled though nobody wanted to move")
	}
}

func TestLimitsAHairApartAreTheSameWhereverTheFightersStart(t *testing.T) {
	// Sums and products that are a rounding error off the number written.
	best, outer, part := 0.41, 0.5, 0.4
	// Two who want the same distance run to it from far off and stop,
	// and roll nothing.
	if got := settle(t, wanting(1.2, ample), wanting(part*3, ample), 3); !near(got.Distance, 1.2) || !near(got.Attacker+got.Defender, 1.8) {
		t.Errorf("two who want 1.2 m and 3 times 0.4 m, from 3 m: %+v, want 1.2 m apart after 1.8 m", got)
	}
	// One who wants to stand at the edge of a reach is inside it there:
	// footwork decides, and with even rolls nobody gets further.
	short := wanting(best, ample)
	edge := wanting(0.91, ample)
	edge.Reach = best + outer
	if got := settle(t, short, edge, 3, 0.4, 0.4); !near(got.Distance, 0.91) {
		t.Errorf("one closed past the edge of a reach without a struggle, to %v m", got.Distance)
	}
}

func TestNoReachIsNoReachHoweverNearTheOpponent(t *testing.T) {
	ctx, o := bodied(t)
	if footing, _ := o.Retreating(ctx, hair/2, 0); !footing.Turned || footing.Reach != 0 {
		t.Errorf("one half a hair from an unarmed opponent backs away from a reach: %+v", footing)
	}
}

func TestOneAttackedInTheInstantTheAttackerJoinsKeepsTheirTime(t *testing.T) {
	then := time.Unix(1000, 0)
	ctx := newTestContext(testConfig(), then.Add(time.Second))
	line := Line{"d": {Moved: then}, "c": {At: 2, Far: true, Moved: then}}
	a, d := fighter("a", 100, nil), fighter("d", 100, nil)
	line.Join(ctx, "a", "d", 30)
	// The defender has had no time at one who just came, so they have
	// not moved, and still have their second at the third.
	line.Approach(Act(ctx), a, d, wanting(30, 0), wanting(1, line.Had(ctx, "d", "a")), fixedRng(t))
	if got := line.Had(ctx, "d", "c"); got != time.Second {
		t.Errorf("one attacked by a newcomer has %v left to move in at another, want the second they had", got)
	}
}
