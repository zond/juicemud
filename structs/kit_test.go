package structs

import (
	"maps"
	"math"
	"slices"
	"testing"
	"time"
)

// kitContext knows the built-in types and three test weapons: a sword for
// one hand, a greatsword for two, and a shield that blocks and parries well.
func kitContext() Context {
	config := testConfig()
	for name, weapon := range DefaultWeaponConfigs() {
		config.SetWeaponConfig(name, weapon)
	}
	cut := Attack{Skills: map[string]bool{"sword": true}, Damage: map[string]float64{"slashing": 6}}
	parry := Defence{Skills: map[string]bool{"parry": true}}
	config.SetWeaponConfig("sword", WeaponConfig{Default: "cut", Attacks: map[string]Attack{"cut": cut}, Parry: parry})
	config.SetWeaponConfig("greatsword", WeaponConfig{
		Default: "cut", Attacks: map[string]Attack{"cut": cut}, Parry: parry, Hands: 2, HandPenalty: 5,
	})
	config.SetWeaponConfig("shield", WeaponConfig{
		Parry:            Defence{Skills: map[string]bool{"parry": true}, Bonus: 2},
		Block:            Defence{Skills: map[string]bool{"block": true}, Bonus: 3},
		ConditionPenalty: 10,
	})
	return newTestContext(config, time.Unix(1000, 0))
}

func human() *Object {
	o := fighter("h", 100, nil)
	o.Unsafe.BodyConfigID = "humanoid"
	return o
}

// weapon returns an item of a weapon type, with the given condition of 10.
func weapon(kind string, left float32) *Object {
	o := item(left)
	o.Unsafe.WeaponConfigID = kind
	return o
}

// attackers lists which parts attack and with what skill.
func attackers(attacks map[string]Attack) map[string]string {
	result := map[string]string{}
	for part, attack := range attacks {
		result[part] = slices.Sorted(maps.Keys(attack.Skills))[0]
	}
	return result
}

func TestKitOfEmptyHandsIsTwoFists(t *testing.T) {
	attacks, defences := human().Kit(kitContext(), nil, nil, nil, nil)

	if got := attackers(attacks); !maps.Equal(got, map[string]string{"leftHand": "unarmed", "rightHand": "unarmed"}) {
		t.Errorf("attacks with %v, want a fist on each hand", got)
	}
	if defences.Parry.Bonus != -5 || len(defences.Parry.Skills) == 0 || len(defences.Block.Skills) != 0 {
		t.Errorf("bare hands should parry at -5 and not block: %+v", defences)
	}
}

func TestKitOfAHeldWeapon(t *testing.T) {
	sword := weapon("sword", 10)

	attacks, defences := human().Kit(kitContext(), map[string]*Object{"rightHand": sword}, nil, nil, nil)

	if got := attackers(attacks); !maps.Equal(got, map[string]string{"leftHand": "unarmed", "rightHand": "sword"}) {
		t.Errorf("attacks with %v, want a sword in the right hand and a fist on the left", got)
	}
	if attacks["rightHand"].Weapon.Item != sword || defences.Parry.Item != sword {
		t.Errorf("the sword is not the item of its attack and parry")
	}
}

func TestKitWeaponInFewerHandsThanItWants(t *testing.T) {
	great := weapon("greatsword", 10)

	both, _ := human().Kit(kitContext(), map[string]*Object{"leftHand": great, "rightHand": great}, nil, nil, nil)
	if len(both) != 1 || both["leftHand"].Penalty != 0 {
		t.Errorf("in both hands: %v attacks, penalty %v; want one attack without penalty", len(both), both["leftHand"].Penalty)
	}

	one, defences := human().Kit(kitContext(), map[string]*Object{"rightHand": great}, nil, nil, nil)
	if one["rightHand"].Penalty != 5 || defences.Parry.Bonus != -5 {
		t.Errorf("in one hand: attack penalty %v and parry bonus %v, want 5 and -5", one["rightHand"].Penalty, defences.Parry.Bonus)
	}
	if got := attackers(one)["leftHand"]; got != "unarmed" {
		t.Errorf("the free hand attacks with %q, want a fist", got)
	}
}

func TestKitOneHandedWeaponInTwoHandsGainsNothing(t *testing.T) {
	ctx := kitContext()
	kind, _ := ctx.ServerConfig().GetWeaponConfig("sword")
	kind.HandPenalty = 5
	ctx.ServerConfig().SetWeaponConfig("sword", kind)
	sword := weapon("sword", 10)

	attacks, defences := human().Kit(ctx, map[string]*Object{"leftHand": sword, "rightHand": sword}, nil, nil, nil)

	if got := attacks["leftHand"]; got.Penalty != 0 || got.Overwork != 0 || defences.Parry.Bonus != 0 {
		t.Errorf("attack penalty %v and overwork %v, parry bonus %v; want 0 for all", got.Penalty, got.Overwork, defences.Parry.Bonus)
	}
}

func TestKitShieldInTooFewHandsBlocksWorse(t *testing.T) {
	ctx := kitContext()
	kind, _ := ctx.ServerConfig().GetWeaponConfig("shield")
	kind.Hands, kind.HandPenalty = 2, 5
	ctx.ServerConfig().SetWeaponConfig("shield", kind)

	_, defences := human().Kit(ctx, map[string]*Object{"leftHand": weapon("shield", 10)}, nil, nil, nil)

	if defences.Block.Bonus != -2 {
		t.Errorf("block bonus %v, want -2: the 3 of the shield less 5 for the hand it lacks", defences.Block.Bonus)
	}
}

// A shield in too few hands is more work to ward off with, to block as
// much as to parry.
func TestKitShieldInTooFewHandsIsMoreWorkToParryAndBlockWith(t *testing.T) {
	ctx := kitContext()
	kind, _ := ctx.ServerConfig().GetWeaponConfig("shield")
	kind.Hands = 2
	ctx.ServerConfig().SetWeaponConfig("shield", kind)

	_, defences := human().Kit(ctx, map[string]*Object{"leftHand": weapon("shield", 10)}, nil, nil, nil)
	if defences.Parry.Overwork != 1 || defences.Block.Overwork != 1 {
		t.Errorf("a shield for two hands in one: overwork %v to parry and %v to block, want 1 for both", defences.Parry.Overwork, defences.Block.Overwork)
	}
	both := weapon("shield", 10)
	_, defences = human().Kit(ctx, map[string]*Object{"leftHand": both, "rightHand": both}, nil, nil, nil)
	if defences.Parry.Overwork != 0 || defences.Block.Overwork != 0 {
		t.Errorf("a shield in both hands: overwork %v to parry and %v to block, want none", defences.Parry.Overwork, defences.Block.Overwork)
	}
}

// The handicaps a kit adds are the fighter's own: they are not written
// into the weapon type, where the next kit would overwrite them.
func TestKitHandicapsLeaveTheWeaponTypeAlone(t *testing.T) {
	ctx := kitContext()
	config := ctx.ServerConfig()
	// A weapon type with a handicap of its own, and room after it.
	own := make([]Requirement, 1, 4)
	own[0] = Requirement{Challenge: Challenge{Skills: map[string]bool{"knife": true}, Level: 5}, Penalty: 1}
	stab := Attack{Skills: map[string]bool{"dagger": true}, Damage: map[string]float64{"piercing": 2}, Handicaps: own}
	config.SetWeaponConfig("dagger", WeaponConfig{Default: "stab", Attacks: map[string]Attack{"stab": stab}})
	held := map[string]*Object{"rightHand": weapon("sword", 10), "leftHand": weapon("dagger", 10)}

	first, _ := human().Kit(ctx, held, nil, nil, nil)
	if got := first["leftHand"].Handicaps; len(got) != 2 || got[1].Penalty != 8 {
		t.Fatalf("the dagger beside the sword: handicaps %+v, want its own and one of 8", got)
	}
	body, _ := config.GetBodyConfig("humanoid")
	body.MultiWield.Penalty = 20
	config.SetBodyConfig("humanoid", body)
	second, _ := human().Kit(ctx, held, nil, nil, nil)
	if got := second["leftHand"].Handicaps[1].Penalty; got != 20 {
		t.Fatalf("with a body that loses 20: a handicap of %v", got)
	}
	if got := first["leftHand"].Handicaps[1].Penalty; got != 8 {
		t.Errorf("the first kit's handicap became %v when another kit was worked out, want 8 still", got)
	}
	kind, _ := config.GetWeaponConfig("dagger")
	if got := kind.Attacks["stab"].Handicaps; len(got) != 1 || got[0].Penalty != 1 {
		t.Errorf("the weapon type's own handicaps are %+v, want the one of 1", got)
	}
}

func TestKitWithoutAWorkingHand(t *testing.T) {
	ctx := kitContext()
	great := weapon("greatsword", 10)
	held := map[string]*Object{"leftHand": great, "rightHand": great}

	disabled := human()
	disabled.Unsafe.BodyParts = map[string]BodyPartState{"rightHand": {Damage: 10}}
	attacks, _ := disabled.Kit(ctx, held, nil, nil, nil)
	if len(attacks) != 1 || attacks["leftHand"].Penalty != 5 {
		t.Errorf("with a disabled hand: %v, want one attack at a penalty of 5", attacks)
	}

	// A hand on a disabled arm is no use, though the hand itself is whole.
	limp := human()
	limp.Unsafe.BodyParts = map[string]BodyPartState{"rightArm": {Damage: 20}}
	attacks, _ = limp.Kit(ctx, held, nil, nil, nil)
	if len(attacks) != 1 || attacks["leftHand"].Penalty != 5 {
		t.Errorf("with a disabled arm: %v, want one attack at a penalty of 5", attacks)
	}

	// The hand goes with the arm.
	severed := human()
	severed.Unsafe.BodyParts = map[string]BodyPartState{"rightArm": {Severed: true}}
	attacks, _ = severed.Kit(ctx, held, nil, nil, nil)
	if len(attacks) != 1 || attacks["leftHand"].Penalty != 5 {
		t.Errorf("with a lost arm: %v, want one attack at a penalty of 5", attacks)
	}
}

func TestKitDisabledHandNeitherPunchesNorHolds(t *testing.T) {
	who := human()
	who.Unsafe.BodyParts = map[string]BodyPartState{"rightHand": {Damage: 10}}
	fist := map[string]string{"leftHand": "unarmed"}

	attacks, _ := who.Kit(kitContext(), nil, nil, nil, nil)
	if got := attackers(attacks); !maps.Equal(got, fist) {
		t.Errorf("empty-handed: attacks with %v, want only the fist that works", got)
	}

	sword := weapon("sword", 10)
	attacks, defences := who.Kit(kitContext(), map[string]*Object{"rightHand": sword}, nil, nil, nil)
	if got := attackers(attacks); !maps.Equal(got, fist) || defences.Parry.Item == sword {
		t.Errorf("with a sword in the disabled hand: attacks with %v and parries with %+v, want only the fist that works", got, defences.Parry)
	}
}

func TestKitHandHoldingSomethingElseIsBusy(t *testing.T) {
	lantern := item(10)

	attacks, _ := human().Kit(kitContext(), map[string]*Object{"rightHand": lantern}, nil, nil, nil)

	if got := attackers(attacks); !maps.Equal(got, map[string]string{"leftHand": "unarmed"}) {
		t.Errorf("attacks with %v, want only the free fist", got)
	}
}

func TestKitBrokenWeaponDoesNothing(t *testing.T) {
	attacks, defences := human().Kit(kitContext(), map[string]*Object{"rightHand": weapon("sword", 0)}, nil, nil, nil)

	if _, found := attacks["rightHand"]; found || defences.Parry.Item != nil {
		t.Errorf("a broken sword attacks or parries: %v, %+v", attackers(attacks), defences.Parry)
	}
}

func TestKitPicksTheBestParryAndBlock(t *testing.T) {
	ctx := kitContext()
	sword := weapon("sword", 10)

	whole := weapon("shield", 10)
	_, defences := human().Kit(ctx, map[string]*Object{"leftHand": whole, "rightHand": sword}, nil, nil, nil)
	if defences.Parry.Item != whole || defences.Block.Item != whole {
		t.Errorf("a sound shield should parry and block")
	}

	// Seven tenths worn costs 7 levels: worse than the sword's parry.
	worn := weapon("shield", 3)
	_, defences = human().Kit(ctx, map[string]*Object{"leftHand": worn, "rightHand": sword}, nil, nil, nil)
	if defences.Parry.Item != sword || defences.Block.Item != worn {
		t.Errorf("with a worn shield the sword should parry and the shield still block")
	}
}

func TestKitOfSomethingWithoutABodyIsEmpty(t *testing.T) {
	rock := human()
	rock.Unsafe.BodyConfigID = ""

	if attacks, defences := rock.Kit(kitContext(), nil, nil, nil, nil); len(attacks) != 0 || len(defences.Parry.Skills) != 0 {
		t.Errorf("got %v and %+v, want nothing", attacks, defences)
	}
}

func TestResolveAttackPenaltyLowersTheForce(t *testing.T) {
	ctx := kitContext()
	attacker := fighter("a", 100, map[string]float32{"sword": 20})
	clumsy := &Attack{Skills: testSword.Skills, Damage: testSword.Damage, Penalty: 10}

	got := clumsy.Resolve(Act(ctx), attacker, fighter("d", 100, nil), Defences{}, paced(clumsy), 0, fixedRng(t, 0.5, 0, 0))

	if !near(got.Force, 5) {
		t.Errorf("force %v, want 5: level 20 less 10, rolled at a half", got.Force)
	}
}

func TestKitAttacksOnlyWithThePartsNamed(t *testing.T) {
	ctx := kitContext()
	held := map[string]*Object{"leftHand": weapon("shield", 10), "rightHand": weapon("sword", 10)}

	attacks, defences := human().Kit(ctx, held, nil, map[string]string{"rightHand": "foe"}, nil)

	if got := attackers(attacks); !maps.Equal(got, map[string]string{"rightHand": "sword"}) {
		t.Errorf("attacks with %v, want only the sword", got)
	}
	if len(attacks["rightHand"].Handicaps) != 0 {
		t.Errorf("one attacking part is handicapped: %+v", attacks["rightHand"].Handicaps)
	}
	if defences.Block.Item != held["leftHand"] {
		t.Errorf("the shield does not block when its hand does not attack")
	}
}

func TestKitHandicapsEveryAttackButTheMainOne(t *testing.T) {
	ctx := kitContext()

	// The humanoid loses up to 8 levels per extra attacking part. The
	// sword does more damage than the fist, so it leads.
	two, _ := human().Kit(ctx, map[string]*Object{"rightHand": weapon("sword", 10)}, nil, nil, nil)
	if got := two["rightHand"].Handicaps; len(got) != 0 {
		t.Errorf("the main attack is handicapped: %+v", got)
	}
	if got := two["leftHand"].Handicaps; len(got) != 1 || got[0].Penalty != 8 {
		t.Errorf("the fist beside the sword: handicaps %+v, want one of 8", got)
	}
}

func TestMainAttackIsTheOneThatCanDoTheMostDamage(t *testing.T) {
	unskilled := fighter("a", 100, nil)
	MainAttack := func(attacks map[string]Attack) (string, bool) {
		return unskilled.MainAttack(kitContext(), attacks)
	}
	light := Attack{Damage: map[string]float64{"slashing": 2, "fire": 1}}
	heavy := Attack{Damage: map[string]float64{"slashing": 4}}

	if got, _ := MainAttack(map[string]Attack{"a": light, "b": heavy}); got != "b" {
		t.Errorf("got %q, want the heavier b", got)
	}
	// What a critical hit adds counts: it is part of a perfect blow.
	deadly := Attack{Damage: map[string]float64{"piercing": 3}, CriticalDamage: map[string]float64{"piercing": 9}}
	if got, _ := MainAttack(map[string]Attack{"a": deadly, "b": heavy}); got != "a" {
		t.Errorf("got %q, want a, whose perfect blow does 12", got)
	}
	// Equal weapons stay in the same order, whatever order their damage
	// types are added up in.
	mixed := Attack{Damage: map[string]float64{"slashing": 0.1, "fire": 0.2, "cold": 0.3}}
	for range 200 {
		if got, _ := MainAttack(map[string]Attack{"l": mixed, "r": mixed}); got != "l" {
			t.Fatalf("got %q for equal weapons, want l every time", got)
		}
	}
	// Of equals, the first in sorted order, so the answer never changes.
	if got, _ := MainAttack(map[string]Attack{"z": heavy, "b": heavy, "m": light}); got != "b" {
		t.Errorf("got %q, want b", got)
	}
	if _, found := MainAttack(nil); found {
		t.Errorf("found a main attack among none")
	}
}

func TestKitHandicapPenaltyCountsOnceForEachExtraPart(t *testing.T) {
	ctx := kitContext()
	arm := BodyPartConfig{Parent: "body", HealthFraction: 0.2, HitWeight: 1, NaturalAttack: "fist"}
	ctx.ServerConfig().SetBodyConfig("three arms", BodyConfig{
		Parts: map[string]BodyPartConfig{
			"body": {HealthFraction: 1, HitWeight: 1},
			"a":    arm, "b": arm, "c": arm,
		},
		MultiWield: Requirement{Challenge: Challenge{Skills: map[string]bool{"multi wielding": true}}, Penalty: 8},
	})
	who := fighter("h", 100, nil)
	who.Unsafe.BodyConfigID = "three arms"

	attacks, _ := who.Kit(ctx, nil, nil, nil, nil)

	if len(attacks) != 3 {
		t.Fatalf("%d attacks, want 3", len(attacks))
	}
	if got := attacks["a"].Handicaps; len(got) != 0 {
		t.Errorf("the main attack is handicapped: %+v", got)
	}
	for _, part := range []string{"b", "c"} {
		if got := attacks[part].Handicaps; len(got) != 1 || got[0].Penalty != 16 {
			t.Errorf("%s with three attacking parts: handicaps %+v, want one of 16", part, got)
		}
	}
}

func TestResolveHandicapLowersTheAttackByHowBadlyItIsRolled(t *testing.T) {
	ctx := kitContext()
	juggling := &Attack{
		Skills: testSword.Skills, Damage: testSword.Damage, Pace: 2,
		Handicaps: []Requirement{{Challenge: Challenge{Skills: map[string]bool{"multi wielding": true}}, Penalty: 20}},
	}

	// The attack has no speed challenge, so its next use is 2 s away at no
	// cost, and at 10 levels a tenth of the stretch later.
	slowed := time.Duration(float64(2*time.Second) * math.Pow(10, 0.1))
	for _, roll := range []struct {
		mine, theirs, level float64
		next                time.Duration
	}{
		{0.5, 0.5, 20, 2 * time.Second},   // An even roll loses nothing.
		{0.75, 0.25, 20, 2 * time.Second}, // Nor does a better one.
		{0.25, 0.75, 10, slowed},          // Half way from even to the worst loses half the penalty.
	} {
		attacker := fighter("a", 100, map[string]float32{"sword": 20})
		// The handicap is rolled when the blow begins, and not again
		// when it lands: the rolls for that are the attack, the dodge
		// and the part.
		begun := juggling.Begin(Act(ctx), attacker, "d", fixedRng(t, roll.mine, roll.theirs))
		got := juggling.Resolve(Act(ctx), attacker, fighter("d", 100, nil), Defences{}, begun, 0, fixedRng(t, 0.5, 0, 0))
		if want := math.Pow(10, roll.level/10) / 2; !near(got.Force, want) {
			t.Errorf("handicap roll %v against %v: force %v, want %v", roll.mine, roll.theirs, got.Force, want)
		}
		if (begun.Took - roll.next).Abs() > time.Millisecond {
			t.Errorf("handicap roll %v against %v: the blow took %v, want %v", roll.mine, roll.theirs, begun.Took, roll.next)
		}
	}
}

func TestKitHandicapsForEachExtraTarget(t *testing.T) {
	ctx := kitContext()
	held := map[string]*Object{"rightHand": weapon("sword", 10)}

	same, _ := human().Kit(ctx, held, nil, map[string]string{"leftHand": "one", "rightHand": "one"}, nil)
	apart, _ := human().Kit(ctx, held, nil, map[string]string{"leftHand": "one", "rightHand": "other"}, nil)

	// Two parts at one target is multi wielding only. At two targets it is
	// multi targeting as well. The sword leads and pays for neither.
	if len(same["leftHand"].Handicaps) != 1 || len(apart["leftHand"].Handicaps) != 2 {
		t.Fatalf("the fist: %d handicaps at one target and %d at two, want 1 and 2",
			len(same["leftHand"].Handicaps), len(apart["leftHand"].Handicaps))
	}
	if len(same["rightHand"].Handicaps) != 0 || len(apart["rightHand"].Handicaps) != 0 {
		t.Errorf("the main attack is handicapped: %+v, %+v", same["rightHand"].Handicaps, apart["rightHand"].Handicaps)
	}
	if got := apart["leftHand"].Handicaps[1]; !got.Challenge.Skills["multi targeting"] || got.Penalty != 8 {
		t.Errorf("the second handicap is %+v, want multi targeting at 8", got)
	}
}

func TestKitEffortComesFromTheBodyAndAllGear(t *testing.T) {
	ctx := kitContext()
	body, _ := ctx.ServerConfig().GetBodyConfig("humanoid")
	body.Effort = Requirement{Challenge: Challenge{Skills: map[string]bool{"stamina": true}, Level: 2}, Penalty: 10}
	ctx.ServerConfig().SetBodyConfig("humanoid", body)
	sword, _ := ctx.ServerConfig().GetWeaponConfig("sword")
	sword.Load = 0.5
	ctx.ServerConfig().SetWeaponConfig("sword", sword)
	shield, _ := ctx.ServerConfig().GetWeaponConfig("shield")
	shield.Load = 1
	ctx.ServerConfig().SetWeaponConfig("shield", shield)
	suit := Armour{Load: 1.5, Gear: Gear{Item: item(10)}}
	held := map[string]*Object{"rightHand": weapon("sword", 10), "leftHand": weapon("shield", 10)}

	great, _ := ctx.ServerConfig().GetWeaponConfig("greatsword")
	great.Load = 2
	ctx.ServerConfig().SetWeaponConfig("greatsword", great)
	fist, _ := ctx.ServerConfig().GetWeaponConfig("fist")
	fist.Load = 4
	ctx.ServerConfig().SetWeaponConfig("fist", fist)
	twoHander := weapon("greatsword", 10)
	swordOnly := map[string]string{"rightHand": "foe"}

	for _, c := range []struct {
		name string
		held map[string]*Object
		worn map[string][]Armour
		aims map[string]string
		load float64
	}{
		// A natural attack has no load, whatever its type says.
		{"bare", nil, nil, nil, 0},
		{"with a sword", map[string]*Object{"rightHand": held["rightHand"]}, nil, nil, 0.5},
		{"with a shield that does not attack", held, nil, swordOnly, 1.5},
		{"with a broken sword", map[string]*Object{"rightHand": weapon("sword", 0)}, nil, nil, 0.5},
		{"with one weapon in two hands", map[string]*Object{"leftHand": twoHander, "rightHand": twoHander}, nil, nil, 2},
		{"in armour that is no item", nil, map[string][]Armour{"torso": {{Load: 1}}, "head": {{Load: 1}}}, nil, 2},
		// One suit over two parts is one load.
		{"in a suit too", held, map[string][]Armour{"torso": {suit}, "head": {suit}}, nil, 3},
		{"in two layers", nil, map[string][]Armour{"torso": {suit, {Load: 0.5, Gear: Gear{Item: item(10)}}}}, nil, 2},
	} {
		attacks, defences := human().Kit(ctx, c.held, c.worn, c.aims, nil)
		want := float32(2 + 10*math.Log10(1+c.load))
		if got := defences.Effort.Challenge.Level; !near(float64(got), float64(want)) || defences.Effort.Penalty != 10 {
			t.Errorf("%s: defending is effort level %v with penalty %v, want %v and 10", c.name, got, defences.Effort.Penalty, want)
		}
		for part, attack := range attacks {
			if got := attack.Effort.Challenge.Level; !near(float64(got), float64(want)) {
				t.Errorf("%s: attacking with %s is effort level %v, want %v", c.name, part, got, want)
			}
		}
		if len(defences.Armour) != len(c.worn) {
			t.Errorf("%s: %d armoured parts, want %d", c.name, len(defences.Armour), len(c.worn))
		}
	}

	// A body that takes no effort to fight with takes none under a load.
	body.Effort = Requirement{}
	ctx.ServerConfig().SetBodyConfig("humanoid", body)
	attacks, defences := human().Kit(ctx, held, nil, nil, nil)
	cut := attacks["rightHand"]
	if defences.Effort.Challenge.HasChallenge() || cut.Effort.Challenge.HasChallenge() {
		t.Errorf("a body without effort got an effort challenge from its gear")
	}
}

func TestKitPacesAttacksAndDefencesByTheWeapon(t *testing.T) {
	ctx := kitContext()
	for name, pace := range map[string]SkillDuration{"sword": 2, "shield": 3} {
		kind, _ := ctx.ServerConfig().GetWeaponConfig(name)
		kind.Pace = pace
		ctx.ServerConfig().SetWeaponConfig(name, kind)
	}
	held := map[string]*Object{"rightHand": weapon("sword", 10), "leftHand": weapon("shield", 10)}
	attacks, defences := human().Kit(ctx, held, nil, map[string]string{"rightHand": "foe"}, nil)

	// The sword's attacks come one pace apart without a speed roll.
	sword := attacks["rightHand"]
	if got := sword.Begin(Act(ctx), human(), "foe", fixedRng(t)).Took; got != 2*time.Second {
		t.Errorf("the sword's blow takes %v, want 2s", got)
	}
	// The shield parries and blocks best here, and is back on guard
	// after two thirds of its own pace of 3.
	if !near(float64(defences.Parry.Recovery), 2) || !near(float64(defences.Block.Recovery), 2) {
		t.Errorf("parry recovers in %v and block in %v, want 2", defences.Parry.Recovery, defences.Block.Recovery)
	}
}

func TestKitDodgesAsTheBodyTypeDoes(t *testing.T) {
	ctx := kitContext()
	body, _ := ctx.ServerConfig().GetBodyConfig("humanoid")
	body.Dodge = Defence{Skills: map[string]bool{"acrobatics": true}, Bonus: -2, Recovery: 1}
	ctx.ServerConfig().SetBodyConfig("humanoid", body)

	_, defences := human().Kit(ctx, nil, nil, nil, nil)

	if !defences.Dodge.Skills["acrobatics"] || defences.Dodge.Bonus != -2 || defences.Dodge.Recovery != 1 {
		t.Errorf("dodge is %+v, want the body type's", defences.Dodge)
	}
}

func TestBuiltInPersonCanDodgeAndAimAPunch(t *testing.T) {
	attacks, defences := human().Kit(kitContext(), nil, nil, nil, nil)
	if !defences.Dodge.Skills["dodge"] {
		t.Errorf("the built-in person dodges with %v, want the dodge skill", defences.Dodge.Skills)
	}
	for part, punch := range attacks {
		if punch.Aim.Cost <= 0 {
			t.Errorf("the punch of %s has no aim cost, so it cannot be aimed", part)
		}
	}
	if defences.Protect.Cost <= 0 {
		t.Errorf("the built-in person has no protect cost, so it cannot protect parts")
	}
}

func TestMainAttackIsTheOneTheFighterCanExpectMostFrom(t *testing.T) {
	sword := Attack{Skills: map[string]bool{"sword": true}, Damage: map[string]float64{"slashing": 10}}
	dagger := Attack{Skills: map[string]bool{"dagger": true}, Damage: map[string]float64{"piercing": 5}}
	attacks := map[string]Attack{"left": dagger, "right": sword}
	lead := func(who *Object, attacks map[string]Attack) string {
		part, _ := who.MainAttack(kitContext(), attacks)
		return part
	}

	// Half the damage is 3 levels. Four levels better with the dagger
	// makes up for it, two do not.
	if got := lead(fighter("a", 100, map[string]float32{"sword": 10, "dagger": 14}), attacks); got != "left" {
		t.Errorf("4 better with the dagger leads with %q, want the dagger", got)
	}
	if got := lead(fighter("a", 100, map[string]float32{"sword": 10, "dagger": 12}), attacks); got != "right" {
		t.Errorf("2 better with the dagger leads with %q, want the sword", got)
	}

	// A bad grip counts against the weapon. A worn blade does not, or
	// two daggers wearing unevenly would keep swapping the lead.
	even := fighter("a", 100, map[string]float32{"sword": 10, "dagger": 10})
	clumsy := sword
	clumsy.Penalty = 4
	if got := lead(even, map[string]Attack{"left": dagger, "right": clumsy}); got != "left" {
		t.Errorf("with the sword in a bad grip the lead is %q, want the dagger", got)
	}
	worn := sword
	worn.Weapon = Gear{Item: &Object{Unsafe: &ObjectDO{ID: "blade", Health: 5, MaxHealth: 10}}, ConditionPenalty: 10}
	if got := lead(even, map[string]Attack{"left": dagger, "right": worn}); got != "right" {
		t.Errorf("with a half worn sword the lead is %q, want it kept on the sword", got)
	}

	// Choosing rolls nothing, and an opening after a parry lowers no
	// attack, so it does not move the lead either.
	if used := even.Unsafe.Skills["sword"].LastUsedAt; used != 0 {
		t.Errorf("choosing the lead used the sword skill")
	}
	whole := sword
	whole.Weapon = Gear{Item: &Object{Unsafe: &ObjectDO{ID: "blade", Health: 10, MaxHealth: 10}}}
	whole.Weapon.Item.open(Opened, math.MaxUint64)
	if got := lead(even, map[string]Attack{"left": dagger, "right": whole}); got != "right" {
		t.Errorf("with the sword just parried the lead is %q, want it kept on the sword", got)
	}
}

// What a fighter has forgotten counts when the lead is picked, and
// picking it does not write the forgetting down.
func TestMainAttackCountsWhatHasBeenForgotten(t *testing.T) {
	config := testConfig()
	config.SetSkillConfig("sword", SkillConfig{Forget: Duration(time.Hour)})
	now := time.Unix(1000000, 0)
	ctx := newTestContext(config, now)
	attacks := map[string]Attack{
		"left":  {Skills: map[string]bool{"dagger": true}, Damage: map[string]float64{"piercing": 5}},
		"right": {Skills: map[string]bool{"sword": true}, Damage: map[string]float64{"slashing": 10}},
	}
	who := fighter("a", 100, map[string]float32{"sword": 12, "dagger": 10})
	if got, _ := who.MainAttack(ctx, attacks); got != "right" {
		t.Fatalf("two better with the sword leads with %q, want the sword", got)
	}
	// Half of the sword skill is forgotten: six levels, where the sword's
	// damage is worth three.
	rusty := who.Unsafe.Skills["sword"]
	rusty.LastUsedAt = Stamp(now.Add(-100 * time.Hour)).Uint64()
	who.Unsafe.Skills["sword"] = rusty
	if got, _ := who.MainAttack(ctx, attacks); got != "left" {
		t.Errorf("with the sword long unused the lead is %q, want the dagger", got)
	}
	if got := who.Unsafe.Skills["sword"].Practical; got != 12 {
		t.Errorf("picking the lead set the sword skill to %v", got)
	}
}

// A hand on a disabled arm holds nothing, and only parts that can hold
// hold things.
func TestKitHoldsOnlyWithAPartThatCanAndWhoseArmWorks(t *testing.T) {
	ctx := kitContext()
	sword := weapon("sword", 10)

	limp := human()
	limp.Unsafe.BodyParts = map[string]BodyPartState{"rightArm": {Damage: 20}}
	attacks, defences := limp.Kit(ctx, map[string]*Object{"rightHand": sword}, nil, nil, nil)
	if got := attackers(attacks); !maps.Equal(got, map[string]string{"leftHand": "unarmed"}) || defences.Parry.Item == sword {
		t.Errorf("with a sword in the hand of a disabled arm: attacks with %v and parries with %+v, want only the other fist", got, defences.Parry)
	}

	attacks, defences = human().Kit(ctx, map[string]*Object{"leftArm": sword}, nil, nil, nil)
	if got := attackers(attacks); !maps.Equal(got, map[string]string{"leftHand": "unarmed", "rightHand": "unarmed"}) || defences.Parry.Item == sword {
		t.Errorf("with a sword on an arm: attacks with %v and parries with %+v, want the two fists only", got, defences.Parry)
	}
}

// A body type whose parts are attached in a ring must not hang or crash
// the server.
func TestKitOfABodyTypeWithARingOfParts(t *testing.T) {
	ring := BodyConfig{Parts: map[string]BodyPartConfig{
		"a": {Parent: "b", HealthFraction: 0.5, HitWeight: 1, CanHold: true, Impairs: map[string]float64{"footwork": -3}},
		"b": {Parent: "a", HealthFraction: 0.5, HitWeight: 1},
	}}
	ctx := kitContext()
	ctx.ServerConfig().SetBodyConfig("ring", ring)
	who := fighter("r", 100, map[string]float32{"footwork": 20})
	who.Unsafe.BodyConfigID = "ring"

	attacks, _ := who.Kit(ctx, map[string]*Object{"a": weapon("sword", 10)}, nil, nil, nil)
	if len(attacks) != 1 {
		t.Errorf("attacks %v, want the sword held in the one part that holds", attacks)
	}
	if got := who.EffectiveSkills(ctx, feet); !near(got, 20) {
		t.Errorf("footwork at %v with nothing hurt, want 20", got)
	}
	who.Unsafe.BodyParts = map[string]BodyPartState{"b": {Damage: 50}}
	if attacks, _ := who.Kit(ctx, map[string]*Object{"a": weapon("sword", 10)}, nil, nil, nil); len(attacks) != 0 {
		t.Errorf("attacks %v with the part it hangs from disabled, want none", attacks)
	}
	if ring.Under("a", "nowhere") {
		t.Errorf("a part of a ring is under a part that is not there")
	}
}

// A part that hangs from one the body type does not have gives no use: a
// mistyped parent must not make a hand that nothing can disable.
func TestAPartWhoseParentIsMissingGivesNoUse(t *testing.T) {
	loose := BodyConfig{Parts: map[string]BodyPartConfig{
		"torso": {HealthFraction: 1, HitWeight: 1},
		"hand":  {Parent: "gone", HealthFraction: 0.1, HitWeight: 1, CanHold: true, Impairs: map[string]float64{"footwork": -3}},
	}}
	ctx := kitContext()
	ctx.ServerConfig().SetBodyConfig("loose", loose)
	who := fighter("l", 100, map[string]float32{"footwork": 20})
	who.Unsafe.BodyConfigID = "loose"

	if attacks, _ := who.Kit(ctx, map[string]*Object{"hand": weapon("sword", 10)}, nil, nil, nil); len(attacks) != 0 {
		t.Errorf("attacks %v, want none from a hand that hangs from nothing", attacks)
	}
	if got := who.EffectiveSkills(ctx, feet); !near(got, 17) {
		t.Errorf("footwork at %v, want 17: the hand gives no use, so all it impairs is lost", got)
	}
	if !loose.Under("hand", "gone") {
		t.Errorf("the hand is not under the part it names as its parent")
	}
}

func TestMainAttackIsNotTheOneThatNamesMostSkills(t *testing.T) {
	who := fighter("a", 100, map[string]float32{"sword": 10, "strength": 10})
	attacks := map[string]Attack{
		"one": {Skills: map[string]bool{"sword": true}, Damage: map[string]float64{"slashing": 5}},
		"two": {Skills: map[string]bool{"sword": true, "strength": true}, Damage: map[string]float64{"slashing": 4}},
	}

	if got, _ := who.MainAttack(kitContext(), attacks); got != "one" {
		t.Errorf("at the same level in every skill the lead is %q, want the one that does more damage", got)
	}
}

// A natural weapon is held by the part it is on: a hurt hand is a share
// of a hand missing from its fist, as it is from a sword held in it.
func TestAFistIsHeldByTheHandItIsOn(t *testing.T) {
	ctx := kitContext()
	fist, _ := ctx.ServerConfig().GetWeaponConfig("fist")
	if fist.HandPenalty <= 0 {
		t.Fatalf("the built-in fist has no hand penalty")
	}
	who := human()
	who.Unsafe.BodyParts = map[string]BodyPartState{"rightHand": {Damage: 5}}

	attacks, defences := who.Kit(ctx, nil, nil, nil, nil)
	if got := attacks["rightHand"]; !near(got.Penalty, fist.HandPenalty/2) || !near(got.Overwork, 0.5) || got.Weapon.Part != "rightHand" || got.Weapon.Item != nil {
		t.Errorf("the fist of a hand with half its health: penalty %v, overwork %v, gear %+v; want %v, 0.5 and the hand as its part", got.Penalty, got.Overwork, got.Weapon, fist.HandPenalty/2)
	}
	if got := attacks["leftHand"]; got.Penalty != 0 || got.Overwork != 0 || got.Weapon.Part != "leftHand" {
		t.Errorf("the fist of a whole hand: penalty %v, overwork %v, gear %+v; want 0, 0 and the hand as its part", got.Penalty, got.Overwork, got.Weapon)
	}
	if got := defences.Parry; got.Part != "leftHand" || !near(got.Bonus, fist.Parry.Bonus) || got.Overwork != 0 {
		t.Errorf("parries with %+v, want the whole hand at the fist's own bonus", got)
	}

	// With the other hand gone the hurt one parries, at the same cost.
	who.Unsafe.BodyParts["leftHand"] = BodyPartState{Damage: 10}
	_, defences = who.Kit(ctx, nil, nil, nil, nil)
	if got := defences.Parry; got.Part != "rightHand" || !near(got.Bonus, fist.Parry.Bonus-fist.HandPenalty/2) || !near(got.Overwork, 0.5) {
		t.Errorf("the hurt hand parries with %+v, want bonus %v and overwork 0.5", got, fist.Parry.Bonus-fist.HandPenalty/2)
	}

	// An arm with half its health makes half a hand too.
	who.Unsafe.BodyParts = map[string]BodyPartState{"rightArm": {Damage: 10}}
	attacks, _ = who.Kit(ctx, nil, nil, nil, nil)
	if got := attacks["rightHand"]; !near(got.Penalty, fist.HandPenalty/2) || !near(got.Overwork, 0.5) {
		t.Errorf("the fist on an arm with half its health: penalty %v, overwork %v; want %v and 0.5", got.Penalty, got.Overwork, fist.HandPenalty/2)
	}
}

// A parried punch knocks the hand out of line: that fist parries worse
// for as long as the blow took. The other fist and the fighter's own
// blows are as they were.
func TestAParriedFistIsOpenOnItsHand(t *testing.T) {
	now := time.Unix(1000, 0)
	ctx := kitContext()
	at := func(after time.Duration) Context { return newTestContext(ctx.ServerConfig(), now.Add(after)) }
	skills := map[string]float32{"sword": 20, "parry": 20, "dodge": 20}
	opening := DefaultCombatRules().Opening
	guard := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}}}
	boxer := func() *Object {
		o := fighter("a", 100, skills)
		o.Unsafe.BodyConfigID = "humanoid"
		return o
	}
	right, left := Gear{Part: "rightHand"}, Gear{Part: "leftHand"}
	punch := *testSword
	punch.Weapon = right

	who := boxer()
	took := 3 * time.Second
	if r := punch.Resolve(Act(ctx), who, fighter("d", 100, skills), guard, Blow{Took: took}, 0, fixedRng(t, 0.1, 0.9)); r.StoppedBy != ParryPhase {
		t.Fatalf("stopped by %q, want the parry", r.StoppedBy)
	}
	until := Stamp(now.Add(took)).Uint64()
	if got := who.Unsafe.Effects[Opened+"/rightHand"].ExpiresAt; got != until || who.Unsafe.Effects[Opened].ExpiresAt != until || len(who.Unsafe.Effects) != 2 {
		t.Fatalf("after a parried punch the marks are %+v, want the fighter and the right hand open for 3 s", who.Unsafe.Effects)
	}
	if got := right.penalty(ctx, who); got != opening {
		t.Errorf("the parried fist loses %v levels, want %v", got, opening)
	}
	if got := left.penalty(ctx, who); got != 0 {
		t.Errorf("the other fist loses %v levels, want 0", got)
	}
	if right.penalty(at(took-time.Millisecond), who) == 0 || right.penalty(at(took), who) != 0 {
		t.Errorf("the fist is open for some other time than the blow took")
	}

	// The parry made with that fist is lowered by the opening, the one
	// made with the other is not.
	parried := func(defender *Object, with Gear) float64 {
		defences := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}, Gear: with}}
		return testSword.Resolve(Act(ctx), fighter("e", 100, skills), defender, defences, paced(testSword), 0, fixedRng(t, 0.9, 0.5, 0, 0, 0, 0)).Removed[ParryPhase]
	}
	steady := parried(boxer(), right)
	if got, want := parried(who, right), steady*math.Pow(10, -opening/10); !near(got, want) {
		t.Errorf("a parry with the parried fist took %v, want %v", got, want)
	}
	if got := parried(who, left); !near(got, steady) {
		t.Errorf("a parry with the other fist took %v, want %v as when not open", got, steady)
	}

	// The open fighter parries with the other fist.
	if _, defences := who.Kit(ctx, nil, nil, nil, nil); defences.Parry.Part != "leftHand" {
		t.Errorf("the open fighter parries with %+v, want the fist that was not parried", defences.Parry.Gear)
	}
	if _, defences := boxer().Kit(ctx, nil, nil, nil, nil); defences.Parry.Part != "leftHand" {
		t.Fatalf("a fighter nobody parried parries with %+v; the check above shows nothing", defences.Parry.Gear)
	}
	mirrored := boxer()
	leftPunch := punch
	leftPunch.Weapon = left
	if r := leftPunch.Resolve(Act(ctx), mirrored, fighter("d", 100, skills), guard, Blow{Took: took}, 0, fixedRng(t, 0.1, 0.9)); r.StoppedBy != ParryPhase {
		t.Fatalf("stopped by %q, want the parry", r.StoppedBy)
	}
	if _, defences := mirrored.Kit(ctx, nil, nil, nil, nil); defences.Parry.Part != "rightHand" {
		t.Errorf("with the left fist parried the fighter parries with %+v, want the right", defences.Parry.Gear)
	}

	// With both fists open neither is better, and the first is kept.
	if r := punch.Resolve(Act(ctx), mirrored, fighter("d", 100, skills), guard, Blow{Took: took}, 0, fixedRng(t, 0.1, 0.9)); r.StoppedBy != ParryPhase {
		t.Fatalf("stopped by %q, want the parry", r.StoppedBy)
	}
	if _, defences := mirrored.Kit(ctx, nil, nil, nil, nil); defences.Parry.Part != "leftHand" {
		t.Errorf("with both fists parried the fighter parries with %+v, want the left as when neither was", defences.Parry.Gear)
	}

	// Their own blows with the parried fist are not lowered.
	force := func(who *Object) float64 {
		return punch.Resolve(Act(ctx), who, fighter("d", 100, nil), Defences{}, paced(&punch), 0, fixedRng(t, 0.5, 0, 0, 0, 0, 0)).Force
	}
	if got, want := force(who), force(boxer()); !near(got, want) {
		t.Errorf("a punch with the parried fist has force %v, want the %v of one nobody parried", got, want)
	}
}

// What a parry marks goes by what struck: an item is marked itself and
// no part of its holder, and a missile marks nothing, natural or not.
func TestAParryMarksTheWeaponThatStruck(t *testing.T) {
	ctx := kitContext()
	skills := map[string]float32{"sword": 20, "parry": 20}
	guard := Defences{Parry: Defence{Skills: map[string]bool{"parry": true}}}
	parried := func(with Attack) *Object {
		t.Helper()
		who := fighter("a", 100, skills)
		if r := with.Resolve(Act(ctx), who, fighter("d", 100, skills), guard, Blow{Took: time.Second}, 0, fixedRng(t, 0.1, 0.9)); r.StoppedBy != ParryPhase {
			t.Fatalf("stopped by %q, want the parry", r.StoppedBy)
		}
		return who
	}

	sword := *testSword
	sword.Weapon = Gear{Item: item(10)}
	who := parried(sword)
	if _, open := who.Unsafe.Effects[Opened]; !open || len(who.Unsafe.Effects) != 1 {
		t.Errorf("after a parried sword the fighter's marks are %+v, want only their own", who.Unsafe.Effects)
	}
	if _, open := sword.Weapon.Item.Unsafe.Effects[Opened]; !open || len(sword.Weapon.Item.Unsafe.Effects) != 1 {
		t.Errorf("after a parried sword its marks are %+v, want the one opening", sword.Weapon.Item.Unsafe.Effects)
	}

	for name, gear := range map[string]Gear{"a spat stone": {Part: "head"}, "an arrow": {Item: item(10)}} {
		shot := *testSword
		shot.Missile, shot.Weapon = true, gear
		if who := parried(shot); len(who.Unsafe.Effects) != 0 {
			t.Errorf("after %s was parried the fighter's marks are %+v, want none", name, who.Unsafe.Effects)
		}
		if gear.Item != nil && len(gear.Item.Unsafe.Effects) != 0 {
			t.Errorf("after %s was parried its marks are %+v, want none", name, gear.Item.Unsafe.Effects)
		}
	}

	// Gear that is neither an item nor on a part has no opening of its
	// own, whatever its holder's, and a parry marks only the fighter.
	if bare := parried(*testSword); len(bare.Unsafe.Effects) != 1 {
		t.Errorf("after a parried blow with no gear the marks are %+v, want only the fighter's own", bare.Unsafe.Effects)
	}
	who.open(Opened, math.MaxUint64)
	if got := (Gear{}).penalty(ctx, who); got != 0 {
		t.Errorf("gear that is nothing loses %v levels on an open fighter, want 0", got)
	}
}

// threeHanded is a person with a third arm and hand, and their context.
func threeHanded() (Context, *Object) {
	ctx := kitContext()
	body, _ := ctx.ServerConfig().GetBodyConfig("humanoid")
	body.Parts = maps.Clone(body.Parts)
	body.Parts["thirdArm"] = body.Parts["leftArm"]
	hand := body.Parts["leftHand"]
	hand.Parent = "thirdArm"
	body.Parts["thirdHand"] = hand
	ctx.ServerConfig().SetBodyConfig("threeHanded", body)
	who := human()
	who.Unsafe.BodyConfigID = "threeHanded"
	return ctx, who
}

// Only a part that attacks has a target. A second target aimed at with a
// part that is gone, disabled or busy is no second target, and the parts
// that still attack do not pay for it.
func TestATargetOfAPartThatCannotAttackIsNoTarget(t *testing.T) {
	aims := map[string]string{"leftHand": "one", "rightHand": "one", "thirdHand": "other"}
	ctx, whole := threeHanded()
	attacks, _ := whole.Kit(ctx, nil, nil, aims, nil)
	if got := attacks["rightHand"].Handicaps; len(attacks) != 3 || len(got) != 2 || !got[1].Challenge.Skills["multi targeting"] {
		t.Fatalf("three fists at two targets: %d attacks, the second fist handicapped by %+v, want multi wielding and multi targeting", len(attacks), got)
	}
	for name, c := range map[string]struct {
		parts map[string]BodyPartState
		held  map[string]*Object
	}{
		"severed":  {parts: map[string]BodyPartState{"thirdArm": {Severed: true}}},
		"disabled": {parts: map[string]BodyPartState{"thirdHand": {Damage: 10}}},
		"busy":     {held: map[string]*Object{"thirdHand": item(10)}},
	} {
		ctx, who := threeHanded()
		who.Unsafe.BodyParts = c.parts
		attacks, _ := who.Kit(ctx, c.held, nil, aims, nil)
		got := attacks["rightHand"].Handicaps
		if len(attacks) != 2 || len(got) != 1 || !got[0].Challenge.Skills["multi wielding"] {
			t.Errorf("%s third hand: %d attacks, the second fist handicapped by %+v, want multi wielding alone", name, len(attacks), got)
		}
	}
}

// An attack has one target, however many hands hold the weapon: that of
// the first of them that is aimed. One blow cannot be at two.
func TestATwoHandedWeaponHasOneTarget(t *testing.T) {
	for name, c := range map[string]struct {
		aims      map[string]string
		targeting bool
	}{
		"two hands at two, the fist at the first hand's": {aims: map[string]string{"leftHand": "one", "rightHand": "other", "thirdHand": "one"}},
		"two hands at two, the fist at a third":          {aims: map[string]string{"leftHand": "one", "rightHand": "other", "thirdHand": "third"}, targeting: true},
		"the second hand alone, the fist at its target":  {aims: map[string]string{"rightHand": "other", "thirdHand": "other"}},
		"the second hand alone, the fist at another":     {aims: map[string]string{"rightHand": "other", "thirdHand": "one"}, targeting: true},
	} {
		ctx, who := threeHanded()
		great := weapon("greatsword", 10)
		held := map[string]*Object{"leftHand": great, "rightHand": great}
		attacks, _ := who.Kit(ctx, held, nil, c.aims, nil)
		if attacks["leftHand"].Weapon.Item != great || len(attacks) != 2 {
			t.Errorf("%s: %d attacks, the greatsword's made with %+v", name, len(attacks), attacks["leftHand"].Weapon)
			continue
		}
		got := attacks["thirdHand"].Handicaps
		targeting := len(got) == 2 && got[1].Challenge.Skills["multi targeting"]
		if len(got) == 0 || !got[0].Challenge.Skills["multi wielding"] || targeting != c.targeting || len(got) > 2 {
			t.Errorf("%s: the fist is handicapped by %+v, want multi targeting: %v", name, got, c.targeting)
		}
	}
}
