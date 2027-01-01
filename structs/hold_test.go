package structs

import (
	"fmt"
	"math"
	"testing"
	"time"
)

// holdContext is a test context whose server has its own effect type
// for a hold, one that takes all the speed only at full strength, so
// that what is left of the speed shows the strength of a hold.
func holdContext(now time.Time) *testContext {
	config := testConfig()
	config.SetEffect(Held, EffectConfig{Skills: map[string]float64{"footwork": -6, "dodge": -6}, Slows: 1})
	return newTestContext(config, now)
}

// heldBy is where the hold of a fighter with no weapon is kept on whoever
// they hold.
func heldBy(holder string) string {
	return Held + "/" + holder + "/"
}

// testNet is thrown with the sword skill and holds for ten seconds. It is
// warded off with the given skills.
func testNet(ward ...string) *Attack {
	net := &Attack{Skills: map[string]bool{"sword": true}, Hold: Hold{Effect: Held, Time: 10}, Pace: 2, Missile: true}
	if len(ward) > 0 {
		net.Hold.Ward = map[string]bool{}
	}
	for _, skill := range ward {
		net.Hold.Ward[skill] = true
	}
	return net
}

// thrower rolls a force of 50 at 0.5 with the test net.
func thrower() *Object {
	return fighter("a", 100, map[string]float32{"sword": 20})
}

func TestAHoldThatLandsHoldsByTheShareOfItsForceThatIsLeft(t *testing.T) {
	now := time.Unix(1000, 0)
	ctx := holdContext(now)
	defender := fighter("d", 100, map[string]float32{"dodge": 13})
	// What is written as damage on an attack that holds is not done.
	net := testNet()
	net.Damage = map[string]float64{"slashing": 20}

	got := net.Resolve(Act(ctx), thrower(), defender, testDodge, paced(net), 0, fixedRng(t, 0.5, 0.5))

	// A dodge at 13 less the defence penalty of 3 takes 5 of the 50.
	if !near(got.Force, 50) || !near(got.Removed[DodgePhase], 5) || len(got.Removed) != 1 || got.StoppedBy != "" {
		t.Fatalf("force %v, removed %v, stopped by %q; want 50, the dodge alone taking 5, and not stopped", got.Force, got.Removed, got.StoppedBy)
	}
	if !near(got.Held, 0.9) {
		t.Errorf("held at %v, want the 0.9 of the force that was left", got.Held)
	}
	want := Effect{ConfigID: Held, ExpiresAt: Stamp(now.Add(10 * time.Second)).Uint64(), Strength: float32(got.Held)}
	if effect := defender.Unsafe.Effects[heldBy("a")]; effect != want || len(defender.Unsafe.Effects) != 1 {
		t.Errorf("the effects on the defender are %+v, want only %+v under %q", defender.Unsafe.Effects, want, heldBy("a"))
	}
	if got.Part != "" || got.Damage != nil || got.Severity != 0 || defender.Unsafe.Health != 100 {
		t.Errorf("the hold hit %q for %v, severity %v, and left health %v; want nothing hit and nothing done", got.Part, got.Damage, got.Severity, defender.Unsafe.Health)
	}
}

func TestAHoldThatIsDodgedHoldsNobody(t *testing.T) {
	ctx := holdContext(time.Unix(1000, 0))
	defender := fighter("d", 100, map[string]float32{"dodge": 40})
	net := testNet()

	got := net.Resolve(Act(ctx), thrower(), defender, testDodge, paced(net), 0, fixedRng(t, 0.5, 0.9))

	if got.StoppedBy != DodgePhase || got.Held != 0 || len(defender.Unsafe.Effects) != 0 {
		t.Errorf("stopped by %q, held at %v, effects %+v; want it dodged and nobody held", got.StoppedBy, got.Held, defender.Unsafe.Effects)
	}
}

// The skills a hold names ward it off where a parry would be, and the
// better the defender is at them the less they are held.
func TestAHoldIsWardedOffWithTheSkillsItNames(t *testing.T) {
	grip := testNet("wrestling")
	grip.Missile = false
	held := func(wrestling float32) (AttackResult, *Object) {
		t.Helper()
		ctx := holdContext(time.Unix(1000, 0))
		defender := fighter("d", 100, map[string]float32{"wrestling": wrestling})
		return grip.Resolve(Act(ctx), thrower(), defender, Defences{}, paced(grip), 0, fixedRng(t, 0.5, 0.5, 0)), defender
	}
	poor, _ := held(13)
	good, wrestler := held(23)
	// At 13 less the defence penalty the ward takes 5 of the 50, and ten
	// levels better ten times that.
	if !near(poor.Removed[ParryPhase], 5) || !near(poor.Held, 0.9) {
		t.Errorf("a ward at 13 took %v and left a hold of %v, want 5 and 0.9", poor.Removed[ParryPhase], poor.Held)
	}
	if good.StoppedBy != ParryPhase || good.Held != 0 || len(wrestler.Unsafe.Effects) != 0 {
		t.Errorf("a ward at 23 left it stopped by %q, held at %v, with effects %+v; want it warded off and nobody held", good.StoppedBy, good.Held, wrestler.Unsafe.Effects)
	}
	if used := wrestler.Unsafe.Skills["wrestling"].LastUsedAt; used == 0 {
		t.Errorf("warding off did not use the skill")
	}
}

// Warding a hold off is a parry made with the body: it opens the one
// who tried to hold, and is itself worse while the defender is open.
func TestWardingOffAHoldCountsAsAParry(t *testing.T) {
	now := time.Unix(1000, 0)
	ctx := holdContext(now)
	grip := testNet("wrestling")
	grip.Missile = false
	attacker := thrower()
	defender := fighter("d", 100, map[string]float32{"wrestling": 23})

	got := grip.Resolve(Act(ctx), attacker, defender, Defences{}, paced(grip), 0, fixedRng(t, 0.5, 0.5))

	want := Effect{ExpiresAt: Stamp(now.Add(grip.Pace.Duration())).Uint64(), Strength: 1}
	if got.StoppedBy != ParryPhase || attacker.Unsafe.Effects[Opened] != want {
		t.Fatalf("stopped by %q with the holder's effects %+v, want it warded off and the holder open for the time of the blow", got.StoppedBy, attacker.Unsafe.Effects)
	}

	open := fighter("d", 100, map[string]float32{"wrestling": 13})
	open.open(Opened, math.MaxUint64)
	got = grip.Resolve(Act(ctx), thrower(), open, Defences{}, paced(grip), 0, fixedRng(t, 0.5, 0.5, 0))
	if want := 5 * math.Pow(10, -DefaultCombatRules().Opening/10); !near(got.Removed[ParryPhase], want) {
		t.Errorf("one who is open warded off %v, want %v: the opening off a ward of 5", got.Removed[ParryPhase], want)
	}
}

// Nobody wards anything off unconscious.
func TestOneWhoIsOutWardsOffNoHold(t *testing.T) {
	ctx, defender := bodied(t)
	defender.Unsafe.Skills = map[string]Skill{"wrestling": {Name: "wrestling", Practical: 30}}
	strike(t, ctx, defender, 0.3)
	if !defender.Unconscious(ctx) {
		t.Fatalf("the defender is awake, want them out")
	}
	grip := testNet("wrestling")

	got := grip.Resolve(Act(ctx), thrower(), defender, Defences{}, paced(grip), 0, fixedRng(t, 0.5, 0))

	if _, warded := got.Removed[ParryPhase]; warded || got.Held <= 0.99 {
		t.Errorf("removed %v and held at %v, want no ward and all but all of the hold", got.Removed, got.Held)
	}
	if used := defender.Unsafe.Skills["wrestling"].LastUsedAt; used != 0 {
		t.Errorf("the ward skill was used while unconscious")
	}
}

// A weapon, a shield and armour do nothing against a hold: it is as
// strong on one who has them all as on one who has none.
func TestAHoldIsNotParriedBlockedOrStoppedByArmour(t *testing.T) {
	skills := map[string]float32{"parry": 40, "block": 40, "dodge": 13}
	held := func(defences Defences) AttackResult {
		t.Helper()
		ctx := holdContext(time.Unix(1000, 0))
		net := testNet()
		return net.Resolve(Act(ctx), thrower(), fighter("d", 100, skills), defences, paced(net), 0, fixedRng(t, 0.5, 0.5))
	}
	shield, suit := item(10), plate(100)
	suit.Gear = Gear{Item: item(10)}
	armed := testDodge
	armed.Parry = Defence{Skills: map[string]bool{"parry": true}, Gear: Gear{Item: item(10)}}
	armed.Block = Defence{Skills: map[string]bool{"block": true}, Gear: Gear{Item: shield}}
	armed.Armour = map[string][]Armour{"torso": {suit}}

	bare, got := held(testDodge), held(armed)

	if got.Held != bare.Held || len(got.Removed) != 1 || !near(got.Held, 0.9) {
		t.Errorf("with weapon, shield and armour held at %v after %v, bare at %v; want 0.9 both ways and only the dodge", got.Held, got.Removed, bare.Held)
	}
	if shield.Unsafe.Health != 10 || suit.Item.Unsafe.Health != 10 {
		t.Errorf("the shield is at %v and the armour at %v of 10, want neither worn", shield.Unsafe.Health, suit.Item.Unsafe.Health)
	}
}

// A hold lands on no part, so aiming it and protecting parts from it can
// change nothing: neither is rolled, and neither costs anything.
func TestAHoldIsNeitherAimedNorProtectedAgainst(t *testing.T) {
	ctx := kitContext()
	net := testNet()
	net.Aim = Focus{Parts: head, Strength: 5, Cost: 1, Challenge: Challenge{Skills: map[string]bool{"aim": true}}}
	defences := testDodge
	defences.Protect = Focus{Parts: head, Strength: 5, Cost: 1, Challenge: Challenge{Skills: map[string]bool{"protect": true}}}
	attacker, defender := thrower(), headed("d", map[string]float32{"dodge": 13})

	got := net.Resolve(Act(ctx), attacker, defender, defences, paced(net), 0, fixedRng(t, 0.5, 0.5))

	if !near(got.Force, 50) || !near(got.Removed[DodgePhase], 5) {
		t.Errorf("force %v and the dodge took %v, want 50 and 5: nothing paid for aiming or protecting", got.Force, got.Removed[DodgePhase])
	}
	if attacker.Unsafe.Skills["aim"].LastUsedAt != 0 || defender.Unsafe.Skills["protect"].LastUsedAt != 0 {
		t.Errorf("aim or protect was rolled for a hold")
	}
}

// throwAt throws a test net that holds for so many seconds, by a named
// thrower with an item or without, at a defender whose shape alone takes
// the same 5 from every throw: the roll of the throw is all that says
// how strongly it holds.
func throwAt(t *testing.T, defender *Object, by string, with *Object, at time.Time, seconds SkillDuration, roll float64) AttackResult {
	t.Helper()
	net := testNet()
	net.Hold.Time, net.Weapon.Item = seconds, with
	holder := fighter(by, 100, map[string]float32{"sword": 20})
	return net.Resolve(Act(holdContext(at)), holder, defender, Defences{Dodge: Defence{Bonus: 13}}, paced(net), 0, fixedRng(t, roll, 0.5))
}

// Of several holds on one fighter the strongest counts while it lasts,
// and when it is over the next: a short firm grip frees nobody from a
// net.
func TestOfSeveralHoldsTheStrongestCountsWhileItLasts(t *testing.T) {
	now := time.Unix(1000, 0)
	defender := fighter("d", 100, nil)
	long := throwAt(t, defender, "a", nil, now, 10, 0.5).Held
	short := throwAt(t, defender, "b", nil, now, 1, 0.9).Held
	if long >= short || len(defender.Unsafe.Effects) != 2 {
		t.Fatalf("held at %v for long and %v for short with the effects %+v, want the short one stronger and both kept", long, short, defender.Unsafe.Effects)
	}
	if left, until := defender.Slowed(holdContext(now)); !until.Equal(now.Add(time.Second)) {
		t.Errorf("with %v left the speed is looked at again at %v, want when the short hold ends", left, until)
	}
	// Reading the skills removes what has run out, so time only goes on.
	for _, tc := range []struct {
		after time.Duration
		want  float64
	}{{0, short}, {500 * time.Millisecond, short}, {time.Second, long}, {9 * time.Second, long}, {10 * time.Second, 0}} {
		after, want := tc.after, tc.want
		ctx := holdContext(now.Add(after))
		if left, _ := defender.Slowed(ctx); !near(left, 1-want) {
			t.Errorf("%v on, %v of the speed is left, want %v", after, left, 1-want)
		}
		if got := -defender.EffectiveSkills(ctx, map[string]bool{"footwork": true}); !near(got, 6*want) {
			t.Errorf("%v on, footwork has lost %v levels, want %v", after, got, 6*want)
		}
	}
}

// A hold belongs to who holds and with what. Taking it again while it
// lasts is holding on: it is then as strong as the stronger of the two
// and lasts as long as the longer, whichever came first. Those of
// others are left alone.
func TestTakingHoldAgainIsHoldingOn(t *testing.T) {
	now := time.Unix(1000, 0)
	defender := fighter("d", 100, nil)
	firm := throwAt(t, defender, "a", nil, now, 10, 0.9).Held
	loose := throwAt(t, defender, "a", nil, now.Add(time.Second), 3, 0.5).Held
	want := Effect{ConfigID: Held, ExpiresAt: Stamp(now.Add(10 * time.Second)).Uint64(), Strength: float32(firm)}
	if got := defender.Unsafe.Effects[heldBy("a")]; firm <= loose || loose <= 0 || got != want || len(defender.Unsafe.Effects) != 1 {
		t.Errorf("after a firm hold of %v for long and then a loose one of %v for short by the same hand the effects are %+v, want only %+v", firm, loose, defender.Unsafe.Effects, want)
	}
	other := fighter("e", 100, nil)
	throwAt(t, other, "a", nil, now, 3, 0.5)
	throwAt(t, other, "a", nil, now.Add(time.Second), 10, 0.9)
	want.ExpiresAt = Stamp(now.Add(11 * time.Second)).Uint64()
	if got := other.Unsafe.Effects[heldBy("a")]; got != want || len(other.Unsafe.Effects) != 1 {
		t.Errorf("after a loose hold for short and then a firm one for long the effects are %+v, want only %+v", other.Unsafe.Effects, want)
	}
	// A hold that has run out is not held on to.
	late := throwAt(t, other, "a", nil, now.Add(time.Minute), 3, 0.5).Held
	want = Effect{ConfigID: Held, ExpiresAt: Stamp(now.Add(time.Minute + 3*time.Second)).Uint64(), Strength: float32(late)}
	if got := other.Unsafe.Effects[heldBy("a")]; got != want {
		t.Errorf("a hold taken when the last had run out is %+v, want %+v", got, want)
	}

	net := item(10)
	net.Unsafe.ID = "net"
	throwAt(t, defender, "a", net, now.Add(time.Second), 10, 0.5)
	throwAt(t, defender, "b", nil, now.Add(time.Second), 10, 0.5)
	for _, id := range []string{heldBy("a"), heldBy("a") + "net", heldBy("b")} {
		if _, found := defender.Unsafe.Effects[id]; !found || len(defender.Unsafe.Effects) != 3 {
			t.Errorf("the effects are %+v, want one under %q among three", defender.Unsafe.Effects, id)
		}
	}
}

// A hold for no time, or of an effect type nobody knows, takes no hold
// and says so.
func TestAHoldThatCanDoNothingTakesNoHold(t *testing.T) {
	for name, change := range map[string]func(*Attack){
		"no time":         func(net *Attack) { net.Hold.Time = 0 },
		"an unknown type": func(net *Attack) { net.Hold.Effect = "no such type" },
	} {
		defender := fighter("d", 100, nil)
		net := testNet()
		change(net)
		got := net.Resolve(Act(holdContext(time.Unix(1000, 0))), thrower(), defender, Defences{}, paced(net), 0, fixedRng(t, 0.5, 0))
		if got.Held != 0 || len(defender.Unsafe.Effects) != 0 || got.Part != "" || got.StoppedBy != "" {
			t.Errorf("%s: held at %v with the effects %+v, part %q, stopped by %q; want no hold and nothing else", name, got.Held, defender.Unsafe.Effects, got.Part, got.StoppedBy)
		}
	}
}

// The built-in effect types are there on a server that has set none,
// and a server's own of the same name comes first.
func TestTheBuiltInEffectTypesAreThereOnAnyServer(t *testing.T) {
	config := NewServerConfig()
	if got, found := config.GetEffect(Held); !found || got.Slows != 2 || got.Attack != 6 || got.Defence != 9 || len(got.Skills) != 0 {
		t.Errorf("a server that has set nothing has the effect type %+v, found %v; want the built-in one", got, found)
	}
	if got, found := config.GetEffect(Holding); !found || got.Slows != 0 || got.Attack != 0 || got.Defence != 6 || len(got.Skills) != 0 {
		t.Errorf("a server that has set nothing has the effect type %+v for one who holds, found %v; want the built-in one", got, found)
	}
	// The built-in hold holds fast from half strength, on a server
	// that has set nothing.
	bare := newTestContext(testConfig(), time.Unix(1000, 0))
	for strength, want := range map[float64]float64{0.25: 0.5, 0.5: 0, 0.9: 0} {
		who := human()
		who.affect("x", Effect{ConfigID: Held}, strength)
		if left, _ := who.Slowed(bare); !near(left, want) || who.Mobile(bare) != (want > 0) {
			t.Errorf("held at %v by the built-in hold, %v of the speed is left and mobile is %v; want %v", strength, left, who.Mobile(bare), want)
		}
	}
	config.SetEffect(Held, EffectConfig{Slows: 0.5})
	if got, _ := config.GetEffect(Held); got.Slows != 0.5 || len(got.Skills) != 0 {
		t.Errorf("a server with its own type gets %+v, want its own", got)
	}
	if _, found := config.GetEffect("no such type"); found {
		t.Errorf("an effect type nobody has set was found")
	}
}

// No effect is stronger than all of what its type does, and no slowing
// takes more than all the speed: two that each would do not give any
// back.
func TestNoEffectDoesMoreThanAllOfWhatItsTypeDoes(t *testing.T) {
	who := fighter("d", 100, nil)
	for strength, want := range map[float64]float32{2: 1, -1: 0} {
		who.affect("x", Effect{ConfigID: Held}, strength)
		if got := who.Unsafe.Effects["x"].Strength; got != want {
			t.Errorf("an effect put on at %v is stored at the strength %v, want %v", strength, got, want)
		}
	}

	ctx := holdContext(time.Unix(1000, 0))
	ctx.config.SetEffect("tar", EffectConfig{Slows: 1.5})
	ctx.config.SetEffect("glue", EffectConfig{Slows: 1.5})
	ctx.config.SetEffect("wind", EffectConfig{Slows: -1})
	who.Unsafe.Effects = map[string]Effect{"a": {ConfigID: "tar", Strength: 1}, "b": {ConfigID: "glue", Strength: 1}, "c": {ConfigID: "wind", Strength: 1}}
	if left, _ := who.Slowed(ctx); left != 0 {
		t.Errorf("under two effects that each take more than all the speed, and one that would give some, %v is left; want none", left)
	}
	who.Unsafe.Effects = map[string]Effect{"a": {ConfigID: Held, Strength: 2}, "b": {ConfigID: "tar", Strength: 2}}
	if left, _ := who.Slowed(ctx); left != 0 {
		t.Errorf("under two stored effects of strength 2, %v of the speed is left; want none", left)
	}
	if got := who.EffectiveSkills(ctx, map[string]bool{"dodge": true}); !near(got, -6) {
		t.Errorf("held at a stored strength of 2, dodge is at %v; want the 6 levels off that the type takes at most", got)
	}
}

// An effect type that takes more than all the speed at full strength
// holds in place from the strength where it has taken all of it.
func TestAnEffectTypeCanHoldFastBelowFullStrength(t *testing.T) {
	ctx := holdContext(time.Unix(1000, 0))
	ctx.config.SetEffect("tar", EffectConfig{Slows: 2})
	who := fighter("d", 100, nil)
	for strength, want := range map[float32]float64{0.25: 0.5, 0.5: 0, 1: 0} {
		who.Unsafe.Effects = map[string]Effect{"a": {ConfigID: "tar", Strength: strength}}
		if left, _ := who.Slowed(ctx); !near(left, want) {
			t.Errorf("an effect that slows by 2 leaves %v of the speed at a strength of %v, want %v", left, strength, want)
		}
	}
}

// What several effect types leave of the speed is the same number every
// time it is asked for: a caller compares it with what it got before.
func TestWhatIsLeftOfTheSpeedIsTheSameEveryTime(t *testing.T) {
	ctx := holdContext(time.Unix(1000, 0))
	// Shares with no short binary form: three factors of few digits
	// multiply to the same number in any order.
	for name, slows := range map[string]float64{"tar": 0.9, "glue": 0.7, "mud": 0.3} {
		ctx.config.SetEffect(name, EffectConfig{Slows: slows})
	}
	who := fighter("d", 100, nil)
	for step := range 100 {
		base := float32(step) / 300
		who.Unsafe.Effects = map[string]Effect{"a": {ConfigID: "tar", Strength: 0.1 + base}, "b": {ConfigID: "glue", Strength: 0.3 + base}, "c": {ConfigID: "mud", Strength: 0.6 + base}}
		first, _ := who.Slowed(ctx)
		for range 50 {
			if left, _ := who.Slowed(ctx); left != first {
				t.Fatalf("with strengths from %v the speed left is %v and then %v", 0.1+base, first, left)
			}
		}
	}
}

// What rolls no skill is never asked what its skills are changed by, and
// must still not keep every hold that was ever on it.
func TestHoldsThatHaveRunOutDoNotPileUp(t *testing.T) {
	now := time.Unix(1000, 0)
	crate := fighter("d", 100, nil)
	net := testNet()
	for i := range 100 {
		ctx := holdContext(now.Add(time.Duration(i) * time.Minute))
		holder := thrower()
		holder.Unsafe.ID = fmt.Sprint("holder", i)
		if got := net.Resolve(Act(ctx), holder, crate, Defences{}, paced(net), 0, fixedRng(t, 0.5, 0)); got.Held <= 0 {
			t.Fatalf("throw %d held at %v, want a hold", i, got.Held)
		}
		if len(crate.Unsafe.Effects) != 1 {
			t.Fatalf("after throw %d, a minute after the last, there are %d effects on the crate; want the one hold that has not run out", i, len(crate.Unsafe.Effects))
		}
	}
}

func TestTheOneWhoHoldsIsNotHeld(t *testing.T) {
	ctx := holdContext(time.Unix(1000, 0))
	attacker, defender := thrower(), fighter("d", 100, nil)
	grip := testNet()
	grip.Missile = false

	if got := grip.Resolve(Act(ctx), attacker, defender, Defences{}, paced(grip), 0, fixedRng(t, 0.5, 0)); got.Held <= 0 {
		t.Fatalf("held at %v, want a hold", got.Held)
	}

	if left, _ := attacker.Slowed(ctx); left != 1 || len(attacker.Unsafe.Effects) != 0 {
		t.Errorf("the holder keeps %v of their speed with the effects %+v, want all of it and none", left, attacker.Unsafe.Effects)
	}
}

// One who is held is slower by the share their effect type says, times
// the strength of the hold, until it runs out. The speed itself is
// lowered: the test server rolls no skill for it.
func TestOneWhoIsHeldIsSlowerByTheStrengthOfTheHold(t *testing.T) {
	now := time.Unix(1000, 0)
	ctx := holdContext(now)
	defender := fighter("d", 100, map[string]float32{"dodge": 13})
	net := testNet()
	net.Resolve(Act(ctx), thrower(), defender, testDodge, paced(net), 0, fixedRng(t, 0.5, 0.5))

	pace := ctx.ServerConfig().GetSpeed().Pace
	if got := defender.Speed(ctx, "a", Requirement{}, fixedRng(t)); !near(got, pace*0.1) {
		t.Errorf("held at 0.9 the speed is %v, want a tenth of %v", got, pace)
	}
	left, until := defender.Slowed(ctx)
	if !near(left, 0.1) || !until.Equal(now.Add(10*time.Second)) {
		t.Errorf("held at 0.9 for 10 s, %v of the speed is left until %v; want 0.1 until %v", left, until, now.Add(10*time.Second))
	}

	ctx.now = now.Add(10 * time.Second)
	if got := defender.Speed(ctx, "a", Requirement{}, fixedRng(t)); !near(got, pace) {
		t.Errorf("when the hold has run out the speed is %v, want %v", got, pace)
	}
	if left, until := defender.Slowed(ctx); left != 1 || !until.IsZero() {
		t.Errorf("when the hold has run out %v of the speed is left until %v, want all of it and no time", left, until)
	}
}

func TestEffectsThatSlowAreTakenOffTheSpeedOneAfterAnother(t *testing.T) {
	now := time.Unix(1000, 0)
	ctx := holdContext(now)
	ctx.config.SetEffect("mud", EffectConfig{Slows: 0.5})
	ctx.config.SetEffect("drunk", EffectConfig{Skills: map[string]float64{"footwork": -5}})
	who := fighter("a", 100, nil)
	who.Unsafe.Effects = map[string]Effect{
		"bog":     {ConfigID: "mud", Strength: 1},
		"net":     {ConfigID: Held, Strength: 0.5, ExpiresAt: Stamp(now.Add(time.Minute)).Uint64()},
		"bolas":   {ConfigID: Held, Strength: 0.25, ExpiresAt: Stamp(now.Add(time.Second)).Uint64()},
		"ale":     {ConfigID: "drunk", Strength: 1, ExpiresAt: Stamp(now.Add(time.Millisecond)).Uint64()},
		"old":     {ConfigID: Held, Strength: 1, ExpiresAt: Stamp(now).Uint64()},
		"nothing": {ConfigID: Held},
		"unknown": {ConfigID: "no such type", Strength: 1},
	}

	// Half for the mud and half again for the stronger of the two holds,
	// which are of one type. Until is when the first of those ends that
	// will: what slows nobody does not count.
	if left, until := who.Slowed(ctx); !near(left, 0.25) || !until.Equal(now.Add(time.Second)) {
		t.Errorf("%v of the speed is left until %v, want 0.25 until %v", left, until, now.Add(time.Second))
	}
	if got, want := who.Speed(ctx, "d", Requirement{}, fixedRng(t)), ctx.ServerConfig().GetSpeed().Pace*0.25; !near(got, want) {
		t.Errorf("the speed is %v, want %v", got, want)
	}
}

// One who is held fast cannot move, like one with no foot to stand on,
// until the hold is over.
func TestOneWhoIsHeldFastCannotMove(t *testing.T) {
	now := time.Unix(1000, 0)
	ctx := holdContext(now)
	who := human()
	if !who.Mobile(ctx) {
		t.Fatalf("a healthy person cannot move")
	}
	who.affect(heldBy("a"), Effect{ConfigID: Held, ExpiresAt: Stamp(now.Add(time.Second)).Uint64()}, 0.99)
	if !who.Mobile(ctx) {
		t.Errorf("one held all but fast cannot move")
	}
	who.affect(heldBy("a"), Effect{ConfigID: Held, ExpiresAt: Stamp(now.Add(time.Second)).Uint64()}, 1)
	if left, _ := who.Slowed(ctx); left != 0 || who.Mobile(ctx) {
		t.Errorf("held fast, %v of the speed is left and mobile is %v; want none and not", left, who.Mobile(ctx))
	}
	if !who.Mobile(holdContext(now.Add(time.Second))) {
		t.Errorf("when the hold is over they still cannot move")
	}
}

// Held fast, the effect type of these tests takes six levels off footwork and dodge,
// and by its strength less.
func TestTheSkillsOfAnEffectChangeByItsStrength(t *testing.T) {
	ctx := holdContext(time.Unix(1000, 0))
	for strength, want := range map[float32]float64{1: 14, 0.5: 17, 0: 20} {
		who := fighter("a", 100, map[string]float32{"footwork": 20, "dodge": 20, "sword": 20})
		who.Unsafe.Effects = map[string]Effect{Held: {ConfigID: Held, Strength: strength}}
		for _, skill := range []string{"footwork", "dodge"} {
			if got := who.EffectiveSkills(ctx, map[string]bool{skill: true}); !near(got, want) {
				t.Errorf("held at %v, %s is at %v, want %v", strength, skill, got, want)
			}
		}
		if got := who.EffectiveSkills(ctx, map[string]bool{"sword": true}); !near(got, 20) {
			t.Errorf("held at %v, the sword is at %v, want 20", strength, got)
		}
	}
}

// held puts the built-in hold on a fighter at a strength, for good.
func (f *facing) held(who *Object, strength float32) {
	who.Unsafe.Effects = map[string]Effect{Held: {ConfigID: Held, Strength: strength}}
}

// One who is held runs slower by the strength of the hold: the built-in
// one takes twice its strength of the speed.
func TestOneWhoIsHeldRunsSlower(t *testing.T) {
	for strength, want := range map[float32]float64{0: 13, 0.25: 9, 0.5: 5} {
		f := face(t, 5)
		f.held(f.a, strength)
		f.move(0, fleeing(0), Footing{})
		if got := f.distance(time.Second); !near(got, want) {
			t.Errorf("held at %v, one who runs at 8 m/s from 5 m is %v m off after a second, want %v", strength, got, want)
		}
	}
}

// One who is held fast is come for exactly as one who cannot move for
// want of feet: no footwork is rolled, and the other picks the distance.
func TestOneWhoIsHeldFastIsComeForAsOneWhoCannotMove(t *testing.T) {
	closed := func(stop func(*facing)) (time.Time, float64) {
		t.Helper()
		f := face(t, 1.5)
		stop(f)
		look := f.pair(0, pressedWanting(1.5), pressedWanting(0.5))
		if used := f.a.Unsafe.Skills["footwork"].LastUsedAt + f.d.Unsafe.Skills["footwork"].LastUsedAt; used != 0 {
			t.Errorf("footwork was rolled against one who cannot move")
		}
		return look, f.distance(look.Sub(then))
	}
	rootedAt, rootedOff := closed(func(f *facing) { f.rooted(f.a) })
	heldAt, heldOff := closed(func(f *facing) { f.held(f.a, 1) })
	if !heldAt.Equal(rootedAt) || heldOff != rootedOff || !near(heldOff, 0.5) || heldAt.IsZero() {
		t.Errorf("the other is %v m from one held fast at %v, and %v m from one without feet at %v; want 0.5 both, at the same time", heldOff, heldAt, rootedOff, rootedAt)
	}
}

// One who is held fast stands while the other comes for them. When the
// other stands too nobody moves, and Plane.Move has no time to look
// again at: the time the hold ends is the caller's to keep, see
// Object.Slowed.
func TestOneWhoIsHeldFastStandsWhileTheOtherComes(t *testing.T) {
	f := face(t, 5)
	f.held(f.a, 1)
	look := f.pair(0, fleeing(0), wanting(3))
	if at := f.plane.At(f.ctx(time.Minute), "a"); at != (Point{X: 5}) {
		t.Errorf("one held fast is at %v after a minute, want where they stood", at)
	}
	if got := f.distance(look.Sub(then)); !near(got, 3) {
		t.Errorf("the other is %v m off when movement is next looked at, want the 3 they wanted", got)
	}
	if look := f.pair(look.Sub(then), fleeing(0), wanting(3)); !look.IsZero() {
		t.Errorf("with one held fast and the other where they want to be, movement is looked at again at %v, want never", look)
	}
}

// warded is how much of a grip rolled at 50 a defender with wrestling 13
// wards off: 5, when nothing else is in play.
func warded(t *testing.T, ctx *testContext, grip *Attack, defender *Object, defences Defences) float64 {
	t.Helper()
	return grip.Resolve(Act(ctx), thrower(), defender, defences, paced(grip), 0, fixedRng(t, 0.5, 0.5, 0)).Removed[ParryPhase]
}

// grip is a hold made by hand and warded off by wrestling.
func grip() *Attack {
	hold := testNet("wrestling")
	hold.Missile = false
	return hold
}

// The weapon in the defender's hand does not ward off a hold: neither
// its bonus to a parry, its condition nor its recovery time changes the
// ward, and its parry skill is not used.
func TestAWeaponInTheHandDoesNotChangeTheWard(t *testing.T) {
	ctx := holdContext(time.Unix(1000, 0))
	worn := item(10)
	worn.Unsafe.Health = 1
	armed := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}, Bonus: 10, Recovery: 100, Gear: Gear{Item: worn, ConditionPenalty: 10}}}
	defender := fighter("d", 100, map[string]float32{"wrestling": 13, "parry": 40})

	if got := warded(t, ctx, grip(), defender, armed); !near(got, 5) {
		t.Errorf("with a weapon in the hand the ward took %v, want the 5 it takes without", got)
	}
	if defender.Unsafe.Skills["parry"].LastUsedAt != 0 {
		t.Errorf("the parry skill was used against a hold")
	}
}

// The ward recovers as its skills recharge, not in the recovery time of
// a weapon: with a skill that needs no time and a weapon in the hand
// that needs an hour, a second ward a second later is as good as the
// first.
func TestTheWardRecoversAsItsSkillsRecharge(t *testing.T) {
	start := time.Unix(1000, 0)
	config := testConfig()
	config.SetSkillConfig("wrestling", SkillConfig{Reuse: 0.5})
	slow := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}, Recovery: 3600}}
	defender := fighter("d", 1000, map[string]float32{"wrestling": 13})
	ward := func(after time.Duration) (float64, float32) {
		took := warded(t, newTestContext(config, start.Add(after)), grip(), defender, slow)
		return took, defender.Unsafe.Skills["wrestling"].LastBase
	}
	first, left := ward(0)
	if left != 0.5 {
		t.Fatalf("a first ward left %v of the skill, want 0.5", left)
	}
	if again, left := ward(time.Second); !near(again, first) || left != 0.5 {
		t.Errorf("a second ward a second later took %v and left %v of the skill, want the %v of the first and 0.5", again, left, first)
	}
}

// What makes every defence harder makes the ward harder: the attack's
// own penalty for it, a blow from behind, and a stance, each by its
// levels.
func TestTheWardIsLoweredLikeAParry(t *testing.T) {
	ctx := holdContext(time.Unix(1000, 0))
	wrestler := func() *Object { return fighter("d", 100, map[string]float32{"wrestling": 13}) }
	lowered := func(levels float64) float64 { return 5 * math.Pow(10, -levels/10) }

	hard := grip()
	hard.DefencePenalty = map[string]float64{ParryPhase: 4}
	if got := warded(t, ctx, hard, wrestler(), Defences{}); !near(got, lowered(4)) {
		t.Errorf("a hold that is 4 levels harder to ward off lost %v, want %v", got, lowered(4))
	}
	behind := DefaultCombatRules().BehindPenalty
	if got := warded(t, ctx, grip(), wrestler(), Defences{Side: math.Pi}); !near(got, lowered(behind)) {
		t.Errorf("a hold from behind lost %v, want %v", got, lowered(behind))
	}
	if got := warded(t, ctx, grip(), wrestler(), Defences{Stance: Stance{Parry: -4}}); !near(got, lowered(4)) {
		t.Errorf("in a stance that parries 4 levels worse the ward took %v, want %v", got, lowered(4))
	}
}

// Effort lowers the ward as it does every defence: with the same dice,
// a bad effort roll that costs levels leaves less warded off than one
// that costs next to nothing.
func TestTheWardIsLoweredByEffort(t *testing.T) {
	ctx := holdContext(time.Unix(1000, 0))
	took := func(penalty float64) float64 {
		t.Helper()
		defender := fighter("d", 100, map[string]float32{"wrestling": 13, "stamina": 0})
		effort := testEffort
		effort.Penalty = penalty
		hold := grip()
		return hold.Resolve(Act(ctx), thrower(), defender, Defences{Effort: effort}, paced(hold), 0, fixedRng(t, 0.01, 0.5, 0.5, 0.5, 0.5)).Removed[ParryPhase]
	}
	if cheap, dear := took(1e-9), took(15); cheap <= 0 || dear >= cheap/2 {
		t.Errorf("the ward took %v when a bad effort roll cost nothing and %v when it cost up to 15 levels, want far less", cheap, dear)
	}
}

// An attack that holds does none of its written damage, so none is
// expected of it when the main attack is picked.
func TestAHoldIsNotTheMainAttackForDamageItDoesNotDo(t *testing.T) {
	ctx := holdContext(time.Unix(1000, 0))
	who := fighter("a", 100, map[string]float32{"sword": 10})
	net := *testNet()
	net.Damage = map[string]float64{"slashing": 1000}
	net.CriticalDamage = map[string]float64{"slashing": 1000}
	if got, _ := who.MainAttack(ctx, map[string]Attack{"leftHand": net, "rightHand": *testSword}); got != "rightHand" {
		t.Errorf("beside a sword, a net with damage written on it leads from %q; want the sword in the right hand", got)
	}
}
