package structs

import (
	"maps"
	"testing"
	"time"
)

// A part makes the attack that is named for it, and the default of its
// weapon when none is.
func TestAPartMakesTheAttackNamedForIt(t *testing.T) {
	attacks, defences := human().Kit(kitContext(), nil, nil, nil, map[string]string{"leftHand": "grab"})

	if got := attackers(attacks); !maps.Equal(got, map[string]string{"leftHand": "wrestling", "rightHand": "unarmed"}) {
		t.Errorf("attacks with %v, want the left hand wrestling and the right punching", got)
	}
	if grab := attacks["leftHand"]; grab.Hold.Effect != Held || !grab.Hold.Ward["wrestling"] || grab.Weapon.Part != "leftHand" {
		t.Errorf("the grab is %+v, want a hold of the built-in type, warded off by wrestling, by the left hand", grab)
	}
	if len(defences.Parry.Skills) == 0 {
		t.Errorf("a hand that grabs does not parry")
	}
}

// A name the weapon does not have is no attack: the weapon still
// defends.
func TestANameTheWeaponDoesNotHaveIsNoAttack(t *testing.T) {
	sword := weapon("sword", 10)
	attacks, defences := human().Kit(kitContext(), map[string]*Object{"rightHand": sword}, nil, nil, map[string]string{"rightHand": "no such attack"})

	if got := attackers(attacks); !maps.Equal(got, map[string]string{"leftHand": "unarmed"}) {
		t.Errorf("attacks with %v, want the fist alone", got)
	}
	if defences.Parry.Item != sword {
		t.Errorf("a sword with an attack it does not have does not parry")
	}
}

// What is held in two hands makes the attack named for the first of
// them that has one named.
func TestAWeaponInTwoHandsMakesTheAttackNamedForEitherHand(t *testing.T) {
	ctx := kitContext()
	great, _ := ctx.ServerConfig().GetWeaponConfig("greatsword")
	great.Attacks = map[string]Attack{
		"cut":    great.Attacks["cut"],
		"thrust": {Skills: map[string]bool{"spear": true}, Damage: map[string]float64{"piercing": 6}},
	}
	ctx.ServerConfig().SetWeaponConfig("greatsword", great)
	item := weapon("greatsword", 10)
	held := map[string]*Object{"leftHand": item, "rightHand": item}

	for name, uses := range map[string]map[string]string{
		"the right hand":       {"rightHand": "thrust"},
		"the left hand":        {"leftHand": "thrust"},
		"the left hand first":  {"leftHand": "thrust", "rightHand": "cut"},
		"a part not holding":   {"head": "cut", "rightHand": "thrust"},
		"the left of two same": {"leftHand": "thrust", "rightHand": "thrust"},
	} {
		attacks, _ := human().Kit(ctx, held, nil, nil, uses)
		if got := attackers(attacks); !maps.Equal(got, map[string]string{"leftHand": "spear"}) {
			t.Errorf("named for %s: attacks with %v, want the thrust under the left hand", name, got)
		}
	}
	if attacks, _ := human().Kit(ctx, held, nil, nil, map[string]string{"head": "thrust"}); !maps.Equal(attackers(attacks), map[string]string{"leftHand": "sword"}) {
		t.Errorf("named for a part that does not hold it: attacks with %v, want the default cut", attackers(attacks))
	}
}

// A hold is expected to hurt nobody when the lead is picked, whatever
// it does when it holds well: a fist leads a grab, and a grab leads
// when there is nothing else.
func TestAHoldLeadsOnlyWhenNothingHurts(t *testing.T) {
	who := human()
	who.Unsafe.Skills["wrestling"] = Skill{Name: "wrestling", Practical: 30, Theoretical: 30}
	ctx := kitContext()
	attacks, _ := who.Kit(ctx, nil, nil, nil, map[string]string{"leftHand": "grab"})
	if got, _ := who.MainAttack(ctx, attacks); got != "rightHand" {
		t.Errorf("a master wrestler with a grab and a fist leads with %q, want the fist", got)
	}
	attacks, _ = who.Kit(ctx, nil, nil, nil, map[string]string{"leftHand": "grab", "rightHand": "grab"})
	if got, found := who.MainAttack(ctx, attacks); !found || got != "leftHand" {
		t.Errorf("with two grabs the lead is %q, found %v; want the first of them", got, found)
	}
}

// testGrip holds for ten seconds, and wrenches for 20 when it holds at
// more than 0.8, in proportion to how far above.
func testGrip() *Attack {
	grip := testNet()
	grip.Missile = false
	grip.Damage = map[string]float64{"slashing": 20}
	grip.CriticalShare, grip.CriticalDamage = 0.8, map[string]float64{"slashing": 20}
	return grip
}

// gripped is the result of a test grip thrown at that roll on one with
// the test body, whose shape alone takes 5 of the force, and the one it
// was made on. part is the roll that picks what is wrenched.
func gripped(t *testing.T, grip *Attack, roll float64, armour map[string][]Armour, part ...float64) (AttackResult, *Object) {
	t.Helper()
	ctx, defender := bodied(t)
	rolls := append([]float64{roll, 0.5}, part...)
	return grip.Resolve(Act(ctx), thrower(), defender, Defences{Dodge: Defence{Bonus: 13}, Armour: armour}, paced(grip), 0, fixedRng(t, rolls...)), defender
}

// A hold that takes at more than the attack's critical share hurts by
// how far above it is, and what is written as plain damage is not done.
func TestAHoldThatTakesFirmlyHurts(t *testing.T) {
	got, defender := gripped(t, testGrip(), 0.5, nil, 0.1)
	// 45 of 50 is left: halfway from 0.8 to all of it.
	if !near(got.Held, 0.9) || !near(got.Severity, 0.5) || got.Part != "arm" || !near(got.Damage["slashing"], 10) || got.Severed {
		t.Errorf("held at %v, severity %v, %v to the %q, severed %v; want 0.9, 0.5 and 10 to the arm", got.Held, got.Severity, got.Damage, got.Part, got.Severed)
	}
	if !near(float64(defender.Unsafe.Health), 90) || len(defender.Unsafe.Effects) != 1 {
		t.Errorf("health %v with the effects %+v, want 90 and held", defender.Unsafe.Health, defender.Unsafe.Effects)
	}

	// 15 of 20 is left: a hold, and not one that hurts.
	got, defender = gripped(t, testGrip(), 0.2, nil)
	if !near(got.Held, 0.75) || got.Severity != 0 || got.Part != "" || got.Damage != nil || defender.Unsafe.Health != 100 {
		t.Errorf("held at %v, severity %v, %v to the %q, health %v; want a hold of 0.75 and nothing hurt", got.Held, got.Severity, got.Damage, got.Part, defender.Unsafe.Health)
	}
}

// Armour does nothing against a hold that hurts, and the weapon that
// holds is not worn by it.
func TestArmourDoesNothingAgainstAHoldThatHurts(t *testing.T) {
	grip := testGrip()
	glove := item(10)
	grip.Weapon, grip.WearFactor = Gear{Item: glove}, 1
	suit := item(10)
	layer := plate(100)
	layer.Gear = Gear{Item: suit}
	armour := map[string][]Armour{"arm": {layer}, "head": {layer}, "torso": {layer}}

	got, defender := gripped(t, grip, 0.5, armour, 0.1)

	if !near(got.Damage["slashing"], 10) || got.StoppedBy != "" || len(got.Removed) != 1 || !near(float64(defender.Unsafe.Health), 90) {
		t.Errorf("through plate %v was done, stopped by %q, removed %v, health %v; want 10 with only the dodge taking anything", got.Damage, got.StoppedBy, got.Removed, defender.Unsafe.Health)
	}
	if suit.Unsafe.Health != 10 || glove.Unsafe.Health != 10 {
		t.Errorf("the armour is at %v and the weapon at %v of 10, want neither worn", suit.Unsafe.Health, glove.Unsafe.Health)
	}
}

// A hold with nothing to wrench with, or that never counts as firm,
// only holds, and so does one on something without a body.
func TestAHoldHurtsOnlyWithCriticalDamageOnABody(t *testing.T) {
	for name, change := range map[string]func(*Attack){
		"no critical damage": func(grip *Attack) { grip.CriticalDamage = nil },
		"no critical share":  func(grip *Attack) { grip.CriticalShare = 0 },
	} {
		grip := testGrip()
		change(grip)
		if got, defender := gripped(t, grip, 0.5, nil); !near(got.Held, 0.9) || got.Part != "" || got.Severity != 0 || defender.Unsafe.Health != 100 {
			t.Errorf("%s: held at %v, part %q, severity %v, health %v; want a hold of 0.9 that hurts nothing", name, got.Held, got.Part, got.Severity, defender.Unsafe.Health)
		}
	}
	grip := testGrip()
	bodiless := fighter("d", 100, nil)
	bodiless.Unsafe.BodyConfigID = ""
	got := grip.Resolve(Act(holdContext(time.Unix(1000, 0))), thrower(), bodiless, Defences{Dodge: Defence{Bonus: 13}}, paced(grip), 0, fixedRng(t, 0.5, 0.5))
	if !near(got.Held, 0.9) || got.Part != "" || got.Damage != nil || bodiless.Unsafe.Health != 100 {
		t.Errorf("without a body: held at %v, part %q, damage %v; want held and not hurt", got.Held, got.Part, got.Damage)
	}
}

// A hold that never took hurts nobody: one of a type nobody knows.
func TestAHoldThatDoesNotTakeDoesNotHurt(t *testing.T) {
	grip := testGrip()
	grip.Hold.Effect = "no such type"
	if got, defender := gripped(t, grip, 0.5, nil); got.Held != 0 || got.Part != "" || defender.Unsafe.Health != 100 {
		t.Errorf("held at %v, part %q, health %v; want nothing", got.Held, got.Part, defender.Unsafe.Health)
	}
}

// holds puts holds on a defender: by the fist of a, by a net of a, by
// the fist of b, and the mark of an opening that ends as theirs do.
func holds(net *Object) *Object {
	defender := fighter("d", 100, nil)
	hold := Effect{ConfigID: Held, ExpiresAt: Stamp(time.Unix(2000, 0)).Uint64(), Strength: 0.9}
	defender.Unsafe.Effects = map[string]Effect{
		Held + "/a/leftHand":         hold,
		"mud/a/leftHand":             {ConfigID: "mud", Strength: 1},
		Held + "/a/rightHand":        hold,
		Held + "/a/" + net.Unsafe.ID: hold,
		Held + "/b/leftHand":         hold,
		Opened + "/a/leftHand":       {ExpiresAt: hold.ExpiresAt, Strength: 1},
	}
	return defender
}

func ids(effects map[string]Effect) map[string]bool {
	result := map[string]bool{}
	for id := range effects {
		result[id] = true
	}
	return result
}

// Letting go ends the holds one hand or item of one holder has on
// somebody, of whatever type, and nothing else.
func TestLettingGoEndsTheHoldsOfThatHandAlone(t *testing.T) {
	net := item(10)
	net.Unsafe.ID = "net"
	a := fighter("a", 100, nil)

	defender := holds(net)
	Gear{Part: "leftHand"}.LetGo(a, defender)
	want := map[string]bool{Held + "/a/rightHand": true, Held + "/a/net": true, Held + "/b/leftHand": true, Opened + "/a/leftHand": true}
	if got := ids(defender.Unsafe.Effects); !maps.Equal(got, want) {
		t.Errorf("after the left hand of a let go the effects are %v, want %v", got, want)
	}

	defender = holds(net)
	Gear{Item: net}.LetGo(a, defender)
	if _, found := defender.Unsafe.Effects[Held+"/a/net"]; found || len(defender.Unsafe.Effects) != 5 {
		t.Errorf("after the net of a let go the effects are %v, want all but the net's", ids(defender.Unsafe.Effects))
	}

	Gear{Part: "leftHand"}.LetGo(a, fighter("e", 100, nil))
}

// The hand that strikes somebody has let go of them to do it, whether
// the blow lands, is stopped or falls short. A hand that takes hold
// again has not, and one that fails to leaves the hold as it was.
func TestTheHandThatStrikesLetsGo(t *testing.T) {
	net := item(10)
	net.Unsafe.ID = "net"
	ctx := holdContext(time.Unix(1000, 0))
	punch := &Attack{Skills: map[string]bool{"sword": true}, Damage: map[string]float64{"slashing": 1}, Weapon: Gear{Part: "leftHand"}, Pace: 2, Distance: 0.5, Outer: 0.5}
	for name, strike := range map[string]func(defender *Object) AttackResult{
		"lands": func(defender *Object) AttackResult {
			return punch.Resolve(Act(ctx), thrower(), defender, Defences{}, paced(punch), 0.5, fixedRng(t, 0.5, 0, 0))
		},
		"is dodged": func(defender *Object) AttackResult {
			return punch.Resolve(Act(ctx), thrower(), defender, Defences{Dodge: Defence{Bonus: 60}}, paced(punch), 0.5, fixedRng(t, 0.5, 0.9))
		},
		"falls short": func(defender *Object) AttackResult {
			return punch.Resolve(Act(ctx), thrower(), defender, Defences{}, paced(punch), 5, fixedRng(t, 0.5))
		},
	} {
		defender := holds(net)
		strike(defender)
		if _, found := defender.Unsafe.Effects[Held+"/a/leftHand"]; found || len(defender.Unsafe.Effects) != 4 {
			t.Errorf("a punch that %s: the effects are %v, want the left hand of a to have let go and no other", name, ids(defender.Unsafe.Effects))
		}
	}

	grip := testGrip()
	grip.Weapon = Gear{Part: "leftHand"}
	defender := holds(net)
	before := defender.Unsafe.Effects[Held+"/a/leftHand"]
	want := map[string]bool{Held + "/a/leftHand": true, Held + "/a/rightHand": true, Held + "/a/net": true, Held + "/b/leftHand": true, Opened + "/a/leftHand": true}
	if got := grip.Resolve(Act(ctx), thrower(), defender, Defences{Dodge: Defence{Bonus: 60}}, paced(grip), 0, fixedRng(t, 0.5, 0.9)); got.StoppedBy != DodgePhase || !maps.Equal(ids(defender.Unsafe.Effects), want) || defender.Unsafe.Effects[Held+"/a/leftHand"] != before {
		t.Errorf("a grip taken again and dodged was stopped by %q and left the effects %v, want it dodged, the hold as it was and only the hand's hold of another kind gone", got.StoppedBy, defender.Unsafe.Effects)
	}
}

// A hand or an item has one hold on somebody at most: taking a hold of
// another kind lets go of the one it had, whether the new one takes or
// not, and of nobody else's.
func TestAHandHoldsSomebodyOneWayAtMost(t *testing.T) {
	net := item(10)
	net.Unsafe.ID = "net"
	ctx := holdContext(time.Unix(1000, 0))
	ctx.ServerConfig().SetEffect("choked", EffectConfig{Slows: 1})
	choke := testGrip()
	choke.Hold.Effect, choke.Weapon = "choked", Gear{Part: "leftHand"}
	others := map[string]bool{Held + "/a/rightHand": true, Held + "/a/net": true, Held + "/b/leftHand": true, Opened + "/a/leftHand": true}

	defender := holds(net)
	choke.Resolve(Act(ctx), thrower(), defender, Defences{Dodge: Defence{Bonus: 60}}, paced(choke), 0, fixedRng(t, 0.5, 0.9))
	if got := ids(defender.Unsafe.Effects); !maps.Equal(got, others) {
		t.Errorf("after a choke that was dodged the effects are %v, want the left hand of a to have let go: %v", got, others)
	}

	defender = holds(net)
	choke.Resolve(Act(ctx), thrower(), defender, Defences{Dodge: Defence{Bonus: 13}}, paced(choke), 0, fixedRng(t, 0.2, 0.5))
	others["choked/a/leftHand"] = true
	if got := ids(defender.Unsafe.Effects); !maps.Equal(got, others) {
		t.Errorf("after a choke that took the effects are %v, want %v", got, others)
	}
}

// A hold that hurts is as heavy as the one who holds makes it: the
// power skills of the attack are rolled for it.
func TestAHoldThatHurtsHasThePowerOfTheHolder(t *testing.T) {
	wrench := func(strength float32) float64 {
		ctx, defender := bodied(t)
		grip := testGrip()
		grip.Power = map[string]bool{"strength": true}
		holder := fighter("a", 100, map[string]float32{"sword": 20, "strength": strength})
		got := grip.Resolve(Act(ctx), holder, defender, Defences{Dodge: Defence{Bonus: 13}}, paced(grip), 0, fixedRng(t, 0.5, 0.5, 0.1, 0.5, 0.5))
		return got.Damage["slashing"]
	}
	if weak, strong := wrench(0), wrench(40); weak <= 0 || strong <= weak*2 {
		t.Errorf("a wrench does %v with no strength and %v with 40 levels of it, want far more with", weak, strong)
	}
}

// A hold that hurts opens a wound like any blow.
func TestAHoldThatHurtsOpensAWound(t *testing.T) {
	ctx, defender := bodiedAs(t, bleeder())
	grip := testGrip()

	// 10 slashing to the torso, times the bleeding factor of 0.01.
	got := grip.Resolve(Act(ctx), thrower(), defender, Defences{Dodge: Defence{Bonus: 13}}, paced(grip), 0, fixedRng(t, 0.5, 0.5, 0.9))
	if !near(got.Damage["slashing"], 10) || !near(got.Bleeding, 0.1) || len(defender.Unsafe.Wounds) != 1 {
		t.Errorf("a wrench of %v opened a wound draining %v, with the wounds %+v; want 10 and one draining 0.1", got.Damage, got.Bleeding, defender.Unsafe.Wounds)
	}
}

// Holding on hurts by how firmly the hand took hold this time, not by
// how firmly it holds: a loose grip taken again on one held firmly
// wrenches nothing, and says how it took.
func TestHoldingOnHurtsByHowItTookThisTime(t *testing.T) {
	ctx, defender := bodied(t)
	grip := testGrip()
	resolve := func(roll float64, part ...float64) AttackResult {
		return grip.Resolve(Act(ctx), thrower(), defender, Defences{Dodge: Defence{Bonus: 13}}, paced(grip), 0, fixedRng(t, append([]float64{roll, 0.5}, part...)...))
	}
	if firm := resolve(0.5, 0.9); !near(firm.Held, 0.9) || !near(float64(defender.Unsafe.Health), 90) {
		t.Fatalf("the firm hold took at %v and left the health %v, want 0.9 and 90", firm.Held, defender.Unsafe.Health)
	}

	loose := resolve(0.2)
	if !near(loose.Held, 0.75) || loose.Severity != 0 || loose.Part != "" || loose.Damage != nil || !near(float64(defender.Unsafe.Health), 90) {
		t.Errorf("a loose hold taken again took at %v, severity %v, %v to the %q, health %v; want 0.75 and nothing hurt", loose.Held, loose.Severity, loose.Damage, loose.Part, defender.Unsafe.Health)
	}
	if got := defender.Unsafe.Effects[heldBy("a")]; !near(float64(got.Strength), 0.9) {
		t.Errorf("the hold is kept at %v, want the 0.9 of the firm one", got.Strength)
	}
}

// Holding on to a hold that never ends does not end it, and only a
// hold of the same kind is held on to: something else kept under the
// same name is replaced.
func TestHoldingOnKeepsAHoldThatNeverEnds(t *testing.T) {
	now := time.Unix(1000, 0)
	defender := fighter("d", 100, nil)
	defender.Unsafe.Effects = map[string]Effect{heldBy("a"): {ConfigID: Held, Strength: 0.2}}
	took := throwAt(t, defender, "a", nil, now, 10, 0.5).Held
	if got, want := defender.Unsafe.Effects[heldBy("a")], (Effect{ConfigID: Held, Strength: float32(took)}); got != want || took <= 0.2 {
		t.Errorf("a hold that never ends, held on to at %v, is %+v; want %+v", took, got, want)
	}

	defender.Unsafe.Effects = map[string]Effect{heldBy("a"): {Strength: 1}}
	took = throwAt(t, defender, "a", nil, now, 10, 0.5).Held
	want := Effect{ConfigID: Held, ExpiresAt: Stamp(now.Add(10 * time.Second)).Uint64(), Strength: float32(took)}
	if got := defender.Unsafe.Effects[heldBy("a")]; got != want || took >= 1 {
		t.Errorf("a hold taken where something of no kind was kept is %+v, want %+v", got, want)
	}
}

// An attack whose weapon is thrown flies, whatever else it says: it is
// in nobody's way, and warding it off opens nobody.
func TestWhatIsThrownIsAMissile(t *testing.T) {
	ctx := holdContext(time.Unix(1000, 0))
	bolas := testNet("wrestling")
	bolas.Missile, bolas.Thrown, bolas.Distance, bolas.Outer = false, true, 3, 3
	if got := bolas.Reach(ctx); got != 0 {
		t.Errorf("what is thrown is in the way out to %v m, want nowhere", got)
	}
	attacker := thrower()
	defender := fighter("d", 100, map[string]float32{"wrestling": 23})
	got := bolas.Resolve(Act(ctx), attacker, defender, Defences{}, Blow{Took: time.Minute}, 3, fixedRng(t, 0.5, 0.5))
	if got.StoppedBy != ParryPhase || len(attacker.Unsafe.Effects) != 0 {
		t.Errorf("stopped by %q with the thrower's effects %+v, want it warded off and nobody open", got.StoppedBy, attacker.Unsafe.Effects)
	}
}

// The built-in fist can grab: a hold of the built-in types for six
// seconds at the distance of a punch, fought off by wrestling as hard as
// a punch is knocked aside by a hand.
func TestTheBuiltInFistGrabs(t *testing.T) {
	fist := DefaultWeaponConfigs()["fist"]
	grab, found := fist.Attacks["grab"]
	punch := fist.Attacks[fist.Default]
	if !found || fist.Default != "punch" {
		t.Fatalf("the fist has the attacks %v and the default %q, want a grab beside the punch it makes when none is named", fist.Attacks, fist.Default)
	}
	if grab.Hold.Effect != Held || grab.Hold.Holder != Holding || grab.Hold.Time != 6 || !maps.Equal(grab.Hold.Ward, map[string]bool{"wrestling": true}) || !maps.Equal(grab.Skills, map[string]bool{"wrestling": true}) {
		t.Errorf("the grab is %+v, want a built-in hold of 6 s made and warded off by wrestling", grab)
	}
	if grab.Distance != punch.Distance || grab.DefencePenalty[ParryPhase] != -fist.Parry.Bonus || len(grab.Damage) != 0 {
		t.Errorf("the grab is made from %v m with %v off the ward and the damage %v; want the %v m of the punch, the %v a hand loses at a parry, and none", grab.Distance, grab.DefencePenalty, grab.Damage, punch.Distance, -fist.Parry.Bonus)
	}
	if grab.CriticalShare != 0.8 || !maps.Equal(grab.CriticalDamage, map[string]float64{"bludgeoning": 8}) {
		t.Errorf("the grab wrenches for %v above %v, want 8 bludgeoning above 0.8", grab.CriticalDamage, grab.CriticalShare)
	}
}
