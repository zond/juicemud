package main

import (
	"fmt"
	"maps"
	"math"
	"time"

	"github.com/zond/juicemud/structs"
)

// swordDamage and swordCritical are what an unopposed sword blow does, and what
// the most severe critical hit adds to it. swordShare is the share of its
// force a sword blow must keep to be critical. They are variables so that a
// run can try other values.
var swordDamage, swordCritical, swordShare = 6.0, 6.0, 0.9

// beyond is how much further than its best distance a test weapon reaches,
// in metres.
var beyond = 0.5

func sword() *structs.Attack {
	return &structs.Attack{
		Skills:         map[string]bool{"sword": true},
		Power:          map[string]bool{"sword": true, "strength": true},
		Damage:         map[string]float64{"slashing": swordDamage},
		CriticalShare:  swordShare,
		CriticalDamage: map[string]float64{"slashing": swordCritical},
		Distance:       1.2,
		Outer:          beyond,
		Speed:          map[string]bool{"speed": true},
		Handling:       10,
		Pace:           3,
	}
}

// dagger does half the sword's damage twice as often, and needs a cleaner
// blow for a critical hit.
func dagger() *structs.Attack {
	d := sword()
	d.Damage = map[string]float64{"piercing": swordDamage / 2}
	d.CriticalShare = 1 - (1-swordShare)*2/3
	d.CriticalDamage = map[string]float64{"piercing": swordCritical / 2}
	d.Distance = 0.6
	d.Pace = 1.5
	return d
}

// person is a fighter with a sword and every skill at the same level. They
// dodge, and parry with the sword.
func person(name string, level float32) side {
	return side{
		Name:   name,
		Health: 10,
		Skills: map[string]float32{"sword": level, "parry": level, "dodge": level, "block": level, "speed": level, "strength": level, "running": level, "footwork": level, "unarmed": level, "wrestling": level, "multi wielding": level, "multi targeting": level, "aggressive stance": level, "defensive stance": level, "aim": level, "protect": level},
		Holds:  map[string]string{"rightHand": "sword"},
	}
}

// aimCost is how many levels an even aim roll costs per level of
// strength. It is a placeholder.
var aimCost = 0.1

// opening is CombatRules.Opening for the fights.
var opening = structs.DefaultCombatRules().Opening

// behind is CombatRules.BehindPenalty for the fights.
var behind = structs.DefaultCombatRules().BehindPenalty

// effortPenalty is how many levels the worst effort roll costs.
var effortPenalty = 10.0

// loads are how much work the test weapons and armours are to fight with,
// where 1 is as much again as fighting with nothing. They are placeholders.
var loads = map[string]float64{
	"dagger": 0.1, "sword": 0.25, "bastard": 0.25, "spear": 0.3, "short spear": 0.25, "greatsword": 0.5, "shield": 0.4, "bow": 0.2, "net": 0.1,
	"leather": 0.2, "mail": 0.7, "platemail": 1,
}

// lamePenalty is how many levels a roll with the test sword loses when the
// fighter has no foot left. A dagger, which is all stepping in and out,
// loses half again as much, and a bow, which is shot standing, half. It
// is a placeholder.
var lamePenalty = 1.5

// weaponTypes are the test weapon types. The greatsword does half again the sword's damage from further off,
// more slowly, and wants two hands.
func weaponTypes() map[string]structs.WeaponConfig {
	worn := func(attack *structs.Attack) map[string]structs.Attack {
		attack.WearFactor, attack.Sparing = weaponWear, weaponSparing
		attack.Aim = structs.Focus{Challenge: structs.Challenge{Skills: map[string]bool{"aim": true}}, Cost: aimCost}
		return map[string]structs.Attack{"attack": *attack}
	}
	parry := structs.Defence{Skills: map[string]bool{"parry": true}}
	short := parry
	short.Bonus = daggerParry
	clumsy := parry
	clumsy.Bonus = -5
	// A shield knocks a blow aside less neatly than a sword, and better
	// than a dagger. Its bash is a heavy punch, made with the block skill.
	wide := parry
	wide.Bonus = -2
	bash := sword()
	bash.Skills, bash.Power = map[string]bool{"block": true}, map[string]bool{"strength": true}
	bash.Damage, bash.CriticalDamage, bash.CriticalShare = map[string]float64{"bludgeoning": 3}, nil, 0
	bash.Distance, bash.Outer = 0.5, 0.5
	// The long spear hits a quarter harder than the short one, since two
	// hands drive it.
	long := spear()
	long.Damage = map[string]float64{"piercing": swordDamage * 1.25}
	long.CriticalDamage = map[string]float64{"piercing": swordCritical * 1.25}
	// One hand cannot slide along the shaft, so the short spear is the
	// worse of the two once an opponent is past its point.
	handy := spear()
	handy.Distance, handy.Inner = 1.8, 0.4
	// The bow does the sword's damage from far off, more slowly. An arrow
	// is very hard to parry, and hard to dodge or block. Up close it still shoots, a little worse: it
	// only needs room for the arrow to leave the string.
	bow := sword()
	bow.Damage = map[string]float64{"piercing": swordDamage}
	bow.CriticalDamage = map[string]float64{"piercing": swordCritical}
	bow.Distance, bow.Inner, bow.Outer = 15, 14, 45
	bow.DefencePenalty = map[string]float64{structs.ParryPhase: 15, structs.DodgePhase: 5, structs.BlockPhase: 5}
	bow.Pace = 5.25
	bow.MovePenalty, bow.Missile = 5, true
	// The net is thrown from a few steps off and holds for four
	// seconds. It hurts nobody and can only be dodged, which something
	// that wide and slow makes two levels easier. It is thrown once:
	// the hand is then empty.
	net := &structs.Attack{
		Skills:         map[string]bool{"throwing": true},
		Hold:           structs.Hold{Effect: structs.Held, Time: 4},
		DefencePenalty: map[string]float64{structs.DodgePhase: -2},
		Distance:       3, Inner: 3, Outer: 3,
		Speed:    map[string]bool{"speed": true},
		Handling: 10,
		Missile:  true,
		Thrown:   true,
	}
	great := sword()
	great.Damage = map[string]float64{"slashing": swordDamage * 1.5}
	great.CriticalDamage = map[string]float64{"slashing": swordCritical * 1.5}
	great.Distance, great.Inner = 1.6, 1.4
	great.Pace = 4.5
	return map[string]structs.WeaponConfig{
		"sword":  {LamePenalty: lamePenalty, Load: loads["sword"], Pace: sword().Pace, Default: "attack", Attacks: worn(sword()), Parry: parry, ConditionPenalty: 10},
		"dagger": {LamePenalty: lamePenalty * 1.5, Load: loads["dagger"], Pace: dagger().Pace, Default: "attack", Attacks: worn(dagger()), Parry: short, ConditionPenalty: 10},
		"spear":  {LamePenalty: lamePenalty, Load: loads["spear"], Pace: spear().Pace, Default: "attack", Attacks: worn(long), Parry: parry, ConditionPenalty: 10, Hands: 2, HandPenalty: 2},
		// The short spear is the one for one hand, beside a shield.
		"short spear": {LamePenalty: lamePenalty, Load: loads["short spear"], Pace: spear().Pace, Default: "attack", Attacks: worn(handy), Parry: parry, ConditionPenalty: 10},
		"greatsword":  {LamePenalty: lamePenalty, Load: loads["greatsword"], Pace: great.Pace, Default: "attack", Attacks: worn(great), Parry: parry, ConditionPenalty: 10, Hands: 2, HandPenalty: 5},
		// bastard is a sword that wants two hands but loses nothing on the
		// roll in one, so that only the effort of a missing hand tells them
		// apart.
		"bastard": {LamePenalty: lamePenalty, Load: loads["bastard"], Pace: sword().Pace, Default: "attack", Attacks: worn(sword()), Parry: parry, ConditionPenalty: 10, Hands: 2},
		// The next four differ from the sword or dagger in one thing each.
		"sword without parry": {LamePenalty: lamePenalty, Load: loads["sword"], Pace: sword().Pace, Default: "attack", Attacks: worn(sword()), ConditionPenalty: 10},
		"steady sword":        {Load: loads["sword"], Pace: sword().Pace, Default: "attack", Attacks: worn(sword()), Parry: parry, ConditionPenalty: 10},
		"clumsy dagger":       {LamePenalty: lamePenalty * 1.5, Load: loads["dagger"], Pace: dagger().Pace, Default: "attack", Attacks: worn(dagger()), Parry: clumsy, ConditionPenalty: 10},
		"slow dagger":         {LamePenalty: lamePenalty * 1.5, Load: loads["dagger"], Pace: sword().Pace, Default: "attack", Attacks: worn(dagger()), Parry: short, ConditionPenalty: 10},
		"bow":                 {LamePenalty: lamePenalty / 2, Load: loads["bow"], Pace: bow.Pace, Default: "attack", Attacks: worn(bow), ConditionPenalty: 10, Hands: 2, HandPenalty: 10},
		"shield":              {LamePenalty: lamePenalty, Load: loads["shield"], Pace: 3, Default: "attack", Attacks: worn(bash), Parry: wide, Block: structs.Defence{Skills: map[string]bool{"block": true}}, ConditionPenalty: 10},
		"net":                 {Load: loads["net"], Pace: 4, Default: "attack", Attacks: map[string]structs.Attack{"attack": *net}},
	}
}

// bodies are the test body types, each made from the person of the fight.
func bodies() map[string]func(structs.BodyConfig) structs.BodyConfig {
	return map[string]func(structs.BodyConfig) structs.BodyConfig{
		// fistless cannot punch or parry with a bare hand.
		"fistless": func(body structs.BodyConfig) structs.BodyConfig {
			body.Parts = maps.Clone(body.Parts)
			for partID, part := range body.Parts {
				part.NaturalAttack = ""
				body.Parts[partID] = part
			}
			return body
		},
	}
}

// stances are the test stances. Each moves three levels between attack and
// defence, and has its own skill, which it is as hard to hold as a skill of
// 10.
func stances() map[string]structs.Stance {
	held := func(stance string) structs.Challenge {
		return structs.Challenge{Skills: map[string]bool{stance + " stance": true}, Level: 10}
	}
	return map[string]structs.Stance{
		"aggressive": {Attack: 3, Parry: -3, Dodge: -3, Block: -3, Challenge: held("aggressive")},
		"defensive":  {Attack: -3, Parry: 3, Dodge: 3, Block: 3, Challenge: held("defensive")},
	}
}

// holding makes a side fight with what is in their hands and with any hand
// that is free.
func holding(left, right string) func(*side) {
	return func(s *side) {
		s.Holds = map[string]string{}
		if left != "" {
			s.Holds["leftHand"] = left
		}
		if right != "" {
			s.Holds["rightHand"] = right
		}
	}
}

// spear does the sword's damage from twice as far away. The two spear
// types are made from it. A grip that slides shorter keeps it of some use
// inside its point, less than a sword is inside its own distance.
func spear() *structs.Attack {
	s := sword()
	s.Damage = map[string]float64{"piercing": swordDamage}
	s.CriticalDamage = map[string]float64{"piercing": swordCritical}
	s.Distance, s.Inner = 2.5, 0.8
	return s
}

func strength(edge float32) func(*side) {
	return func(s *side) { s.Skills["strength"] += edge }
}

func footwork(edge float32) func(*side) {
	return func(s *side) { s.Skills["footwork"] += edge }
}

// daggerParry is the bonus a dagger parries at. A short blade with a small
// guard and little leverage stops a blow worse than a sword does.
const daggerParry = -3

// staminaReuse is what is left of stamina after each second of work,
// before any rest. The gaps between uses in a fight are far shorter than
// its recharge time, so next to nothing comes back during one.
const staminaReuse = 0.97

// winded makes fighting an effort for people: stamina against level 0 with
// nothing wielded or worn, and more under a load.
func winded(sc scenario) scenario {
	sc.Name = "stamina: " + sc.Name
	sc.SkillConfigs = maps.Clone(sc.SkillConfigs)
	if sc.SkillConfigs == nil {
		sc.SkillConfigs = map[string]structs.SkillConfig{}
	}
	sc.SkillConfigs["stamina"] = structs.SkillConfig{Recharge: 600, Reuse: staminaReuse, Forget: structs.DefaultSkillConfig().Forget}
	sc.Effort = structs.Requirement{Challenge: structs.Challenge{Skills: map[string]bool{"stamina": true}}, Penalty: effortPenalty}
	return both(sc, func(s *side) {
		s.Skills = maps.Clone(s.Skills)
		s.Skills["stamina"] = 10
	})
}

// after returns a change that makes a side arrive having worked for that
// many seconds. 15 stands for one fight: what an even sword fight takes
// at the median.
func after(seconds float64) func(*side) {
	return func(s *side) { s.Spent = map[string]float32{"stamina": float32(math.Pow(staminaReuse, seconds))} }
}

// noParry gives a side a sword that cannot parry and hands that cannot
// either, so that only the dodge is left.
func noParry(s *side) {
	s.Holds, s.Body = map[string]string{"rightHand": "sword without parry"}, "fistless"
}

// suit returns a kit that covers every part of the humanoid with one layer.
// The wearer gets the skill the armour is used with at their sword level.
func suit(armour structs.Armour, health float32) func(*side) {
	return func(s *side) {
		s.ArmourHealth = health
		s.Skills = maps.Clone(s.Skills)
		for skill := range armour.Use.Challenge.Skills {
			s.Skills[skill] = s.Skills["sword"]
		}
		s.Armour = map[string][]structs.Armour{}
		for part := range structs.DefaultBodyConfigs()["humanoid"].Parts {
			s.Armour[part] = []structs.Armour{armour}
		}
	}
}

// shirt is a suit that covers the torso only.
func shirt(armour structs.Armour, health float32) func(*side) {
	return func(s *side) {
		suit(armour, health)(s)
		s.Armour = map[string][]structs.Armour{"torso": s.Armour["torso"]}
	}
}

// The test armours are placeholders. Leather is easy to wear and protects a
// little. Mail is good against cuts and poor against points. Plate is good
// against everything and takes the most skill to wear well. Each weight of
// armour has its own skill.
var (
	leather = structs.Armour{
		Load:       loads["leather"],
		Protection: map[string]float64{"slashing": 3, "piercing": 1, "bludgeoning": 3},
		Use:        structs.Requirement{Challenge: structs.Challenge{Skills: map[string]bool{"light armour": true}}, Penalty: 1},
		Deflection: 0.1,
	}
	mail = structs.Armour{
		Load:       loads["mail"],
		Protection: map[string]float64{"slashing": 8, "piercing": 5, "bludgeoning": 2},
		Use:        structs.Requirement{Challenge: structs.Challenge{Skills: map[string]bool{"medium armour": true}, Level: 5}, Penalty: 3},
		Deflection: 0.4,
	}
	platemail = structs.Armour{
		Load:       loads["platemail"],
		Protection: map[string]float64{"slashing": 11, "piercing": 9, "bludgeoning": 6},
		Use:        structs.Requirement{Challenge: structs.Challenge{Skills: map[string]bool{"heavy armour": true}, Level: 10}, Penalty: 5},
		Deflection: 0.8,
	}
)

// weightlessMail shows what the load of mail alone costs.
var weightlessMail = func() structs.Armour {
	light := mail
	light.Load = 0
	return light
}()

func shield(s *side) {
	s.Holds = maps.Clone(s.Holds)
	s.Holds["leftHand"] = "shield"
}

func drawn(s *side) { s.Drawn = true }

// netted gives a side a net in the left hand beside what is in the right,
// and the skill to throw it at their sword level.
func netted(s *side) {
	s.Holds, s.Skills = maps.Clone(s.Holds), maps.Clone(s.Skills)
	s.Holds["leftHand"], s.Skills["throwing"] = "net", s.Skills["sword"]
	s.EveryPart = true
}

// grabs makes the left hand of a side grab instead of punch, beside
// what the right does.
func grabs(s *side) {
	s.Uses, s.EveryPart = map[string]string{"leftHand": "grab"}, true
}

// grapples makes both hands of a side grab, so that it hurts only by
// what a firm hold wrenches.
func grapples(s *side) {
	s.Uses, s.EveryPart = map[string]string{"leftHand": "grab", "rightHand": "grab"}, true
}

// mate is a side as the second kind of fighter of a team, see
// scenario.Mate.
func mate(s side) *side { return &s }

func with(s side, change func(*side)) side {
	change(&s)
	return s
}

func both(sc scenario, change func(*side)) scenario {
	sc.A, sc.B = with(sc.A, change), with(sc.B, change)
	return sc
}

func scenarios() []scenario {
	tiring := structs.SkillConfig{Recharge: structs.Duration(6 * time.Second), Forget: structs.DefaultSkillConfig().Forget}
	tire := map[string]structs.SkillConfig{"sword": tiring, "parry": tiring, "dodge": tiring, "block": tiring}
	swordOnly := func(edge float32) func(*side) {
		return func(s *side) { s.Skills["sword"] += edge }
	}
	all := []scenario{
		{Name: "parry and dodge, equal, a parry opens nobody", A: person("A", 10), B: person("B", 10), NoOpening: true},
		both(scenario{Name: "dodge only, equal", A: person("A", 10), B: person("B", 10)}, noParry),
		{Name: "parry and dodge, equal", A: person("A", 10), B: person("B", 10)},
		both(scenario{Name: "all three, equal", A: person("A", 10), B: person("B", 10)}, shield),
		{Name: "A 2 better at everything", A: person("A", 12), B: person("B", 10)},
		{Name: "A 5 better at everything", A: person("A", 15), B: person("B", 10)},
		{Name: "A 10 better at everything", A: person("A", 20), B: person("B", 10)},
		{Name: "A 2 better at sword only", A: with(person("A", 10), swordOnly(2)), B: person("B", 10)},
		{Name: "A 5 better at sword only", A: with(person("A", 10), swordOnly(5)), B: person("B", 10)},
		both(scenario{Name: "all three, A 2 better at sword", A: with(person("A", 10), swordOnly(2)), B: person("B", 10)}, shield),
		both(scenario{Name: "all three, A 5 better at sword", A: with(person("A", 10), swordOnly(5)), B: person("B", 10)}, shield),
		{Name: "A has a shield, B has none", A: with(person("A", 10), shield), B: person("B", 10)},
		{Name: "A 5 better at strength only", A: with(person("A", 10), strength(5)), B: person("B", 10)},
		{Name: "A 10 better at strength only", A: with(person("A", 10), strength(10)), B: person("B", 10)},
		{Name: "A 20 better at strength only", A: with(person("A", 10), strength(20)), B: person("B", 10)},
		{Name: "A 10 better at strength, B 10 better at speed", A: with(person("A", 10), strength(10)), B: with(person("B", 10), func(s *side) { s.Skills["speed"] += 10 })},
		{Name: "A 10 better at speed only", A: with(person("A", 10), func(s *side) { s.Skills["speed"] += 10 }), B: person("B", 10)},
		{Name: "A cannot parry, B can", A: with(person("A", 10), noParry), B: person("B", 10)},
		{Name: "A dagger, B sword", A: with(person("A", 10), holding("", "dagger")), B: person("B", 10)},
		{Name: "A dagger that parries 5 worse, B sword", A: with(person("A", 10), holding("", "clumsy dagger")), B: person("B", 10)},
		{Name: "A dagger, 5 better footwork, B sword", A: with(with(person("A", 10), holding("", "dagger")), footwork(5)), B: person("B", 10)},
		{Name: "A dagger, 10 better footwork, B sword", A: with(with(person("A", 10), holding("", "dagger")), footwork(10)), B: person("B", 10)},
		{Name: "A dagger, B sword with 5 better footwork", A: with(person("A", 10), holding("", "dagger")), B: with(person("B", 10), footwork(5))},
		{Name: "A dagger, B dagger", A: with(person("A", 10), holding("", "dagger")), B: with(person("B", 10), holding("", "dagger"))},
		{Name: "A spear, B sword", A: with(person("A", 10), holding("spear", "spear")), B: person("B", 10)},
		{Name: "A spear, B sword with 5 better footwork", A: with(person("A", 10), holding("spear", "spear")), B: with(person("B", 10), footwork(5))},
		{Name: "A spear in one hand, B sword", A: with(person("A", 10), holding("", "spear")), B: person("B", 10)},
		{Name: "A spear, B short spear", A: with(person("A", 10), holding("spear", "spear")), B: with(person("B", 10), holding("", "short spear"))},
		{Name: "A short spear, B sword", A: with(person("A", 10), holding("", "short spear")), B: person("B", 10)},
		{Name: "A spear, B dagger", A: with(person("A", 10), holding("spear", "spear")), B: with(person("B", 10), holding("", "dagger"))},
		{Name: "parry and dodge, skills tire", A: person("A", 10), B: person("B", 10), SkillConfigs: tire},
		both(scenario{Name: "all three, skills tire", A: person("A", 10), B: person("B", 10), SkillConfigs: tire}, shield),
		{Name: "A against a crate", A: person("A", 10), B: side{Name: "B", Health: 10, Body: "object"}},
	}
	spearman := holding("spear", "spear")
	duel := scenario{Name: "parry and dodge, equal", A: person("A", 10), B: person("B", 10)}
	for _, sc := range []scenario{
		duel,
		both(scenario{Name: "all three, equal", A: person("A", 10), B: person("B", 10)}, shield),
		{Name: "A 2 better at sword only", A: with(person("A", 10), swordOnly(2)), B: person("B", 10)},
		{Name: "A has a shield, B has none", A: with(person("A", 10), shield), B: person("B", 10)},
		{Name: "A cannot parry, B can", A: with(person("A", 10), noParry), B: person("B", 10)},
		{Name: "A spear, B sword", A: with(person("A", 10), spearman), B: person("B", 10)},
		{Name: "A spear, B sword with 5 better footwork", A: with(person("A", 10), spearman), B: with(person("B", 10), footwork(5))},
	} {
		all = append(all, winded(sc))
	}
	for _, spent := range []struct {
		name    string
		seconds float64
	}{{"one fight", 15}, {"three fights", 45}} {
		sc := winded(duel)
		sc.Name = "stamina: A fresh, B straight from " + spent.name
		sc.B = with(sc.B, after(spent.seconds))
		all = append(all, sc)
	}
	for _, edge := range []float32{3, 5, 8} {
		line := scenario{
			Name: fmt.Sprintf("A %v better at everything, against a line of 20", edge),
			A:    person("A", 10+edge), B: person("B", 10), Line: 20,
		}
		all = append(all, line, winded(line))
	}
	kits := []struct {
		name string
		kit  func(*side)
	}{
		{"dagger", holding("", "dagger")},
		{"sword", func(*side) {}},
		{"spear", spearman},
		{"sword and shield", shield},
		{"short spear and shield", func(s *side) { holding("", "short spear")(s); shield(s) }},
	}
	for i, a := range kits {
		for _, b := range kits[i+1:] {
			all = append(all, winded(scenario{
				Name: a.name + " against " + b.name,
				A:    with(person("A", 10), a.kit), B: with(person("B", 10), b.kit),
			}))
		}
	}
	p := func(name string, level float32, kits ...func(*side)) side {
		s := person(name, level)
		for _, kit := range kits {
			s = with(s, kit)
		}
		return s
	}
	// The archer starts with an arrow on the string.
	archer := p("A", 10, holding("bow", "bow"), drawn)
	all = append(all,
		scenario{Name: "A short spear and shield, B sword and shield", A: p("A", 10, holding("", "short spear"), shield), B: p("B", 10, shield)},
		scenario{Name: "A spear, B short spear and shield", A: with(person("A", 10), holding("spear", "spear")), B: p("B", 10, holding("", "short spear"), shield)},
		scenario{Name: "A bow, B sword, from 30 m", Start: 30, A: archer, B: p("B", 10)},
		scenario{Name: "A bow that backs away, B sword, from 30 m", Start: 30, A: with(archer, func(s *side) { s.Kites = true }), B: p("B", 10)},
		scenario{Name: "A bow, B sword, from 10 m", Start: 10, A: archer, B: p("B", 10)},
		scenario{Name: "A bow, B sword, from 2 m", Start: 2, A: archer, B: p("B", 10)},
		scenario{Name: "A bow, B sword and shield, from 30 m", Start: 30, A: archer, B: p("B", 10, shield)},
		scenario{Name: "A bow, B sword and shield, from 10 m", Start: 10, A: archer, B: p("B", 10, shield)},
		scenario{Name: "A bow, B sword with 5 better footwork, from 30 m", Start: 30, A: archer, B: p("B", 10, footwork(5))},
		scenario{Name: "A bow, B spear, from 30 m", Start: 30, A: archer, B: p("B", 10, holding("spear", "spear"))},
		scenario{Name: "A bow, B dagger, from 30 m", Start: 30, A: archer, B: p("B", 10, holding("", "dagger"))},
		scenario{Name: "A bow, B bow, from 30 m", Start: 30, A: archer, B: p("B", 10, holding("bow", "bow"), drawn)},
		scenario{Name: "A bow, B sword, both mail, from 30 m", Start: 30, A: with(archer, shirt(mail, 60)), B: p("B", 10, shirt(mail, 60))},
		scenario{Name: "A bow, B sword in plate, from 30 m", Start: 30, A: archer, B: p("B", 10, suit(platemail, 60))},
		scenario{Name: "A leather, B none", A: p("A", 10, suit(leather, 60)), B: p("B", 10)},
		scenario{Name: "A mail shirt, B none", A: p("A", 10, shirt(mail, 60)), B: p("B", 10)},
		scenario{Name: "A mail, B none", A: p("A", 10, suit(mail, 200)), B: p("B", 10)},
		scenario{Name: "A plate, B none", A: p("A", 10, suit(platemail, 300)), B: p("B", 10)},
		scenario{Name: "A plate, B mail", A: p("A", 10, suit(platemail, 300)), B: p("B", 10, suit(mail, 200))},
		scenario{Name: "both mail", A: p("A", 10, suit(mail, 200)), B: p("B", 10, suit(mail, 200))},
		scenario{Name: "both plate", A: p("A", 10, suit(platemail, 300)), B: p("B", 10, suit(platemail, 300))},
		scenario{Name: "both mail and shield", A: p("A", 10, suit(mail, 200), shield), B: p("B", 10, suit(mail, 200), shield)},
		scenario{Name: "both mail, A 2 better at sword only", A: p("A", 10, suit(mail, 200), swordOnly(2)), B: p("B", 10, suit(mail, 200))},
		scenario{Name: "A none and 5 better at everything, B mail", A: p("A", 15), B: p("B", 10, suit(mail, 200))},
		scenario{Name: "A none and 5 better at everything, B plate", A: p("A", 15), B: p("B", 10, suit(platemail, 300))},
		scenario{Name: "A dagger, B sword, both mail", A: p("A", 10, holding("", "dagger"), suit(mail, 200)), B: p("B", 10, suit(mail, 200))},
		scenario{Name: "A spear, B sword, both mail", A: p("A", 10, spearman, suit(mail, 200)), B: p("B", 10, suit(mail, 200))},
		scenario{Name: "A spear, B sword, both plate", A: p("A", 10, spearman, suit(platemail, 300)), B: p("B", 10, suit(platemail, 300))},
	)
	for _, worn := range []struct {
		name   string
		armour structs.Armour
		health float32
	}{{"mail", mail, 200}, {"plate", platemail, 300}} {
		// The weightless twin shows what the load alone costs.
		weightless := worn.armour
		weightless.Load = 0
		all = append(all,
			winded(scenario{Name: "sword in weightless " + worn.name + ", from three fights, against fresh sword", A: p("A", 10, suit(weightless, worn.health), after(45)), B: p("B", 10)}),
			winded(scenario{Name: "sword in " + worn.name + " against sword", A: p("A", 10, suit(worn.armour, worn.health)), B: p("B", 10)}),
			winded(scenario{Name: "sword in " + worn.name + ", from three fights, against fresh sword", A: p("A", 10, suit(worn.armour, worn.health), after(45)), B: p("B", 10)}),
			winded(scenario{Name: "sword in " + worn.name + ", 5 better, against a line of 20", A: p("A", 15, suit(worn.armour, worn.health)), B: p("B", 10), Line: 20}),
		)
	}
	everyPart := func(s *side) { s.EveryPart = true }
	wielding := func(edge float32) func(*side) {
		return func(s *side) { s.Skills["multi wielding"] += edge }
	}
	wrestling := func(edge float32) func(*side) {
		return func(s *side) { s.Skills["wrestling"] += edge }
	}
	unarmed := func(edge float32) func(*side) {
		return func(s *side) { s.Skills["unarmed"] += edge }
	}
	all = append(all,
		scenario{Name: "hands: fist against fist", A: p("A", 10, holding("", "")), B: p("B", 10, holding("", ""))},
		scenario{Name: "hands: both fists against one fist", A: p("A", 10, holding("", ""), everyPart), B: p("B", 10, holding("", ""))},
		scenario{Name: "hands: both fists, 10 better at it, against one fist", A: p("A", 10, holding("", ""), everyPart, wielding(10)), B: p("B", 10, holding("", ""))},
		scenario{Name: "hands: sword and fist against sword", A: p("A", 10, holding("", "sword"), everyPart), B: p("B", 10, holding("", "sword"))},
		scenario{Name: "hands: sword and fist, 10 better at it, against sword", A: p("A", 10, holding("", "sword"), everyPart, wielding(10)), B: p("B", 10, holding("", "sword"))},
		scenario{Name: "hands: sword and net against sword", A: p("A", 10, netted), B: p("B", 10, holding("", "sword"))},
		scenario{Name: "hands: grab and fist against both fists", A: p("A", 10, holding("", ""), grabs), B: p("B", 10, holding("", ""), everyPart)},
		scenario{Name: "hands: grab and fist, 5 better at wrestling, against both fists", A: p("A", 10, holding("", ""), grabs, wrestling(5)), B: p("B", 10, holding("", ""), everyPart)},
		scenario{Name: "hands: grab and fist against grab and fist", A: p("A", 10, holding("", ""), grabs), B: p("B", 10, holding("", ""), grabs)},
		scenario{Name: "hands: both hands grab against both fists", A: p("A", 10, holding("", ""), grapples), B: p("B", 10, holding("", ""), everyPart)},
		scenario{Name: "hands: both hands grab, 5 better at wrestling, against both fists", A: p("A", 10, holding("", ""), grapples, wrestling(5)), B: p("B", 10, holding("", ""), everyPart)},
		scenario{Name: "hands: grab and fist against both hands grab", A: p("A", 10, holding("", ""), grabs), B: p("B", 10, holding("", ""), grapples)},
		scenario{Name: "hands: grab and fist against both fists who know no wrestling", A: p("A", 10, holding("", ""), grabs), B: p("B", 10, holding("", ""), everyPart, wrestling(-10))},
		scenario{Name: "hands: both hands grab against both fists who know no wrestling", A: p("A", 10, holding("", ""), grapples), B: p("B", 10, holding("", ""), everyPart, wrestling(-10))},
		scenario{Name: "hands: grab and fist against sword", A: p("A", 10, holding("", ""), grabs), B: p("B", 10, holding("", "sword"))},
		scenario{Name: "hands: sword and grab against sword and fist", A: p("A", 10, holding("", "sword"), grabs), B: p("B", 10, holding("", "sword"), everyPart)},
		scenario{Name: "hands: fist against sword", A: p("A", 10, holding("", "")), B: p("B", 10, holding("", "sword"))},
		scenario{Name: "hands: both fists against sword", A: p("A", 10, holding("", ""), everyPart), B: p("B", 10, holding("", "sword"))},
		scenario{Name: "hands: fist 5 better unarmed against sword", A: p("A", 10, holding("", ""), unarmed(5)), B: p("B", 10, holding("", "sword"))},
		scenario{Name: "hands: sword and shield against sword and fist", A: p("A", 10, holding("shield", "sword")), B: p("B", 10, holding("", "sword"), everyPart)},
		scenario{Name: "hands: one of two daggers against sword", A: p("A", 10, holding("dagger", "dagger")), B: p("B", 10, holding("", "sword"))},
		scenario{Name: "hands: two daggers against sword", A: p("A", 10, holding("dagger", "dagger"), everyPart), B: p("B", 10, holding("", "sword"))},
		scenario{Name: "hands: two daggers, 10 better at it, against sword", A: p("A", 10, holding("dagger", "dagger"), everyPart, wielding(10)), B: p("B", 10, holding("", "sword"))},
		scenario{Name: "hands: greatsword against sword", A: p("A", 10, holding("greatsword", "greatsword")), B: p("B", 10, holding("", "sword"))},
		scenario{Name: "hands: greatsword in one hand against sword", A: p("A", 10, holding("", "greatsword")), B: p("B", 10, holding("", "sword"))},
	)
	spread := func(s *side) { s.Spread = true }
	targeting := func(edge float32) func(*side) {
		return func(s *side) { s.Skills["multi targeting"] += edge }
	}
	all = append(all,
		scenario{Name: "many: one against two", A: p("A", 10), B: p("B", 10), Abreast: 2},
		scenario{Name: "many: one against three", A: p("A", 10), B: p("B", 10), Abreast: 3},
		scenario{Name: "many: three against one", A: p("A", 10), B: p("B", 10), Allies: 3},
		scenario{Name: "many: one, 5 better, against two", A: p("A", 15), B: p("B", 10), Abreast: 2},
		scenario{Name: "many: one, 5 better, against three", A: p("A", 15), B: p("B", 10), Abreast: 3},
		scenario{Name: "many: one, 10 better, against three", A: p("A", 20), B: p("B", 10), Abreast: 3},
		scenario{Name: "many: one, 10 better, against six, three at a time", A: p("A", 20), B: p("B", 10), Abreast: 3, Line: 6},
		scenario{Name: "many: one with a shield against two", A: p("A", 10, shield), B: p("B", 10), Abreast: 2},
		scenario{Name: "many: one in plate against three", A: p("A", 10, suit(platemail, 300)), B: p("B", 10), Abreast: 3},
		scenario{Name: "many: two against two", A: p("A", 10), B: p("B", 10), Allies: 2, Abreast: 2},
		scenario{Name: "many: three against three", A: p("A", 10), B: p("B", 10), Allies: 3, Abreast: 3},
		scenario{Name: "many: three against two", A: p("A", 10), B: p("B", 10), Allies: 3, Abreast: 2},
		scenario{Name: "many: two daggers against one sword", A: p("A", 10, holding("", "dagger")), B: p("B", 10), Allies: 2},
		// Blows from two daggers come faster than a sword's parry recovers,
		// and about as fast as a dagger's. The slow twin differs only in
		// its pace, the sword's, so it also strikes half as often. Three
		// levels better makes the fight close enough to show it.
		scenario{Name: "many: one dagger, 3 better, against two daggers", A: p("A", 13, holding("", "dagger")), B: p("B", 10, holding("", "dagger")), Abreast: 2},
		scenario{Name: "many: one slow dagger, 3 better, against two daggers", A: p("A", 13, holding("", "slow dagger")), B: p("B", 10, holding("", "dagger")), Abreast: 2},
		scenario{Name: "many: two spears against one sword", A: p("A", 10, spearman), B: p("B", 10), Allies: 2},
		scenario{Name: "many: sword against two fists", A: p("A", 10, holding("", "sword")), B: p("B", 10, holding("", "")), Abreast: 2},
		scenario{Name: "many: both fists, 3 better, against two with both fists", A: p("A", 13, holding("", ""), everyPart), B: p("B", 10, holding("", ""), everyPart), Abreast: 2},
		scenario{Name: "many: both fists, 3 better, against two with a grab and a fist", A: p("A", 13, holding("", ""), everyPart), B: p("B", 10, holding("", ""), grabs), Abreast: 2},
		scenario{Name: "many: one, 5 better, against two with a sword and a net", A: p("A", 15), B: p("B", 10, netted), Abreast: 2},
		scenario{Name: "many: one, 5 better, against a sword and a net and a sword", A: p("A", 15), B: p("B", 10, netted), Mate: mate(p("B", 10)), Abreast: 2},
		scenario{Name: "many: both fists, 3 better, against a grab and a fist and both fists", A: p("A", 13, holding("", ""), everyPart), B: p("B", 10, holding("", ""), grabs), Mate: mate(p("B", 10, holding("", ""), everyPart)), Abreast: 2},
		scenario{Name: "many: both fists, 3 better, against both hands that grab and both fists", A: p("A", 13, holding("", ""), everyPart), B: p("B", 10, holding("", ""), grapples), Mate: mate(p("B", 10, holding("", ""), everyPart)), Abreast: 2},
		scenario{Name: "many: grab and fist, 3 better, against two with both fists", A: p("A", 13, holding("", ""), grabs), B: p("B", 10, holding("", ""), everyPart), Abreast: 2},
		scenario{Name: "many: both hands grab, 3 better, against two with both fists", A: p("A", 13, holding("", ""), grapples), B: p("B", 10, holding("", ""), everyPart), Abreast: 2},
		scenario{Name: "many: one dagger of two, 5 better, against two", A: p("A", 15, holding("dagger", "dagger")), B: p("B", 10, holding("", "sword")), Abreast: 2},
		scenario{Name: "many: two daggers, 5 better, on one of two", A: p("A", 15, holding("dagger", "dagger"), everyPart), B: p("B", 10, holding("", "sword")), Abreast: 2},
		scenario{Name: "many: two daggers, 5 better, spread over two", A: p("A", 15, holding("dagger", "dagger"), everyPart, spread), B: p("B", 10, holding("", "sword")), Abreast: 2},
		scenario{Name: "many: two daggers, 5 better, spread over two, 10 better at both skills", A: p("A", 15, holding("dagger", "dagger"), everyPart, spread, wielding(10), targeting(10)), B: p("B", 10, holding("", "sword")), Abreast: 2},
	)
	in := func(stance string) func(*side) {
		return func(s *side) { s.Stance = stance }
	}
	standing := func(edge float32) func(*side) {
		return func(s *side) { s.Skills[s.Stance+" stance"] += edge }
	}
	swordsman := holding("", "sword")
	all = append(all,
		scenario{Name: "stance: aggressive against none", A: p("A", 10, swordsman, in("aggressive")), B: p("B", 10, swordsman)},
		scenario{Name: "stance: defensive against none", A: p("A", 10, swordsman, in("defensive")), B: p("B", 10, swordsman)},
		scenario{Name: "stance: aggressive against defensive", A: p("A", 10, swordsman, in("aggressive")), B: p("B", 10, swordsman, in("defensive"))},
		scenario{Name: "stance: both aggressive", A: p("A", 10, swordsman, in("aggressive")), B: p("B", 10, swordsman, in("aggressive"))},
		scenario{Name: "stance: both defensive", A: p("A", 10, swordsman, in("defensive")), B: p("B", 10, swordsman, in("defensive"))},
		scenario{Name: "stance: aggressive, 10 worse at it, against none", A: p("A", 10, swordsman, in("aggressive"), standing(-10)), B: p("B", 10, swordsman)},
		scenario{Name: "stance: aggressive, 10 better at it, against none", A: p("A", 10, swordsman, in("aggressive"), standing(10)), B: p("B", 10, swordsman)},
		scenario{Name: "stance: defensive, 10 worse at it, against none", A: p("A", 10, swordsman, in("defensive"), standing(-10)), B: p("B", 10, swordsman)},
		scenario{Name: "stance: defensive, 10 better at it, against none", A: p("A", 10, swordsman, in("defensive"), standing(10)), B: p("B", 10, swordsman)},
		scenario{Name: "stance: aggressive against two", A: p("A", 10, swordsman, in("aggressive")), B: p("B", 10, swordsman), Abreast: 2},
		scenario{Name: "stance: defensive against two", A: p("A", 10, swordsman, in("defensive")), B: p("B", 10, swordsman), Abreast: 2},
		scenario{Name: "stance: two aggressive against one", A: p("A", 10, swordsman, in("aggressive")), B: p("B", 10, swordsman), Allies: 2},
		scenario{Name: "stance: aggressive with shield against shield", A: p("A", 10, holding("shield", "sword"), in("aggressive")), B: p("B", 10, holding("shield", "sword"))},
		scenario{Name: "stance: defensive with shield against shield", A: p("A", 10, holding("shield", "sword"), in("defensive")), B: p("B", 10, holding("shield", "sword"))},
	)
	aiming := func(strength float32, parts ...string) func(*side) {
		return func(s *side) { s.Aim, s.AimStrength = parts, strength }
	}
	protecting := func(strength float32, parts ...string) func(*side) {
		return func(s *side) { s.Protect, s.ProtectStrength = parts, strength }
	}
	skilled := func(skill string, edge float32) func(*side) {
		return func(s *side) { s.Skills[skill] += edge }
	}
	arms := []string{"leftArm", "rightArm", "leftHand", "rightHand"}
	legs := []string{"leftLeg", "rightLeg", "leftFoot", "rightFoot"}
	all = append(all,
		scenario{Name: "aim: head 2", A: p("A", 10, swordsman, aiming(2, "head")), B: p("B", 10, swordsman)},
		scenario{Name: "aim: head 5", A: p("A", 10, swordsman, aiming(5, "head")), B: p("B", 10, swordsman)},
		scenario{Name: "aim: head 10", A: p("A", 10, swordsman, aiming(10, "head")), B: p("B", 10, swordsman)},
		scenario{Name: "aim: head 5, aim 10 better", A: p("A", 10, swordsman, aiming(5, "head"), skilled("aim", 10)), B: p("B", 10, swordsman)},
		scenario{Name: "aim: head 10, aim 10 better", A: p("A", 10, swordsman, aiming(10, "head"), skilled("aim", 10)), B: p("B", 10, swordsman)},
		scenario{Name: "aim: head 5, aim 10 worse", A: p("A", 10, swordsman, aiming(5, "head"), skilled("aim", -10)), B: p("B", 10, swordsman)},
		scenario{Name: "aim: head and torso 5", A: p("A", 10, swordsman, aiming(5, "head", "torso")), B: p("B", 10, swordsman)},
		scenario{Name: "aim: torso 5", A: p("A", 10, swordsman, aiming(5, "torso")), B: p("B", 10, swordsman)},
		scenario{Name: "aim: arms 5", A: p("A", 10, swordsman, aiming(5, arms...)), B: p("B", 10, swordsman)},
		scenario{Name: "aim: sword arm and hand 5", A: p("A", 10, swordsman, aiming(5, "rightArm", "rightHand")), B: p("B", 10, swordsman)},
		scenario{Name: "aim: sword arm and hand 5, aim 10 better", A: p("A", 10, swordsman, aiming(5, "rightArm", "rightHand"), skilled("aim", 10)), B: p("B", 10, swordsman)},
		scenario{Name: "aim: sword arm and hand 10, aim 10 better", A: p("A", 10, swordsman, aiming(10, "rightArm", "rightHand"), skilled("aim", 10)), B: p("B", 10, swordsman)},
		scenario{Name: "aim: sword hand 10, aim 10 better", A: p("A", 10, swordsman, aiming(10, "rightHand"), skilled("aim", 10)), B: p("B", 10, swordsman)},
		scenario{Name: "aim: legs 5", A: p("A", 10, swordsman, aiming(5, legs...)), B: p("B", 10, swordsman)},
		scenario{Name: "aim: head 5 against mail", A: p("A", 10, swordsman, aiming(5, "head")), B: p("B", 10, swordsman, suit(mail, 200))},
		scenario{Name: "aim: none against a mail shirt", A: p("A", 10, swordsman), B: p("B", 10, swordsman, shirt(mail, 60))},
		scenario{Name: "aim: head 5 against a mail shirt", A: p("A", 10, swordsman, aiming(5, "head")), B: p("B", 10, swordsman, shirt(mail, 60))},
		scenario{Name: "aim: head 5 against a mail shirt, aim 5 better", A: p("A", 10, swordsman, aiming(5, "head"), skilled("aim", 5)), B: p("B", 10, swordsman, shirt(mail, 60))},
		scenario{Name: "aim: head 5 against a mail shirt, aim 10 better", A: p("A", 10, swordsman, aiming(5, "head"), skilled("aim", 10)), B: p("B", 10, swordsman, shirt(mail, 60))},
		scenario{Name: "aim: torso 5 against a mail shirt", A: p("A", 10, swordsman, aiming(5, "torso")), B: p("B", 10, swordsman, shirt(mail, 60))},
		scenario{Name: "aim: head and legs 5 against a mail shirt", A: p("A", 10, swordsman, aiming(5, append(legs, "head")...)), B: p("B", 10, swordsman, shirt(mail, 60))},
		scenario{Name: "aim: head and legs 5 against a mail shirt, aim 5 better", A: p("A", 10, swordsman, aiming(5, append(legs, "head")...), skilled("aim", 5)), B: p("B", 10, swordsman, shirt(mail, 60))},
		scenario{Name: "aim: head 5, aim 5 better", A: p("A", 10, swordsman, aiming(5, "head"), skilled("aim", 5)), B: p("B", 10, swordsman)},
		scenario{Name: "protect: head and legs 5 in a mail shirt", A: p("A", 10, swordsman, shirt(mail, 60), protecting(5, append(legs, "head")...)), B: p("B", 10, swordsman)},
		scenario{Name: "protect: head and legs 5 in a mail shirt, protect 5 better", A: p("A", 10, swordsman, shirt(mail, 60), protecting(5, append(legs, "head")...), skilled("protect", 5)), B: p("B", 10, swordsman)},
		scenario{Name: "protect: head 5, protect 5 better", A: p("A", 10, swordsman, protecting(5, "head"), skilled("protect", 5)), B: p("B", 10, swordsman)},
		scenario{Name: "protect: head 2", A: p("A", 10, swordsman, protecting(2, "head")), B: p("B", 10, swordsman)},
		scenario{Name: "protect: head 5", A: p("A", 10, swordsman, protecting(5, "head")), B: p("B", 10, swordsman)},
		scenario{Name: "protect: head 10", A: p("A", 10, swordsman, protecting(10, "head")), B: p("B", 10, swordsman)},
		scenario{Name: "protect: head 5, protect 10 better", A: p("A", 10, swordsman, protecting(5, "head"), skilled("protect", 10)), B: p("B", 10, swordsman)},
		scenario{Name: "protect: head 5, protect 10 worse", A: p("A", 10, swordsman, protecting(5, "head"), skilled("protect", -10)), B: p("B", 10, swordsman)},
		scenario{Name: "protect: head and torso 5", A: p("A", 10, swordsman, protecting(5, "head", "torso")), B: p("B", 10, swordsman)},
		scenario{Name: "protect: head 5 against aim head 5", A: p("A", 10, swordsman, protecting(5, "head")), B: p("B", 10, swordsman, aiming(5, "head"))},
		scenario{Name: "protect: nothing against aim head 5", A: p("A", 10, swordsman), B: p("B", 10, swordsman, aiming(5, "head"))},
		scenario{Name: "protect: nothing against a good aimer", A: p("A", 10, swordsman), B: p("B", 10, swordsman, aiming(10, "head"), skilled("aim", 10))},
		scenario{Name: "protect: head 5 against a good aimer", A: p("A", 10, swordsman, protecting(5, "head")), B: p("B", 10, swordsman, aiming(10, "head"), skilled("aim", 10))},
		scenario{Name: "protect: head 10, protect 10 better, against a good aimer", A: p("A", 10, swordsman, protecting(10, "head"), skilled("protect", 10)), B: p("B", 10, swordsman, aiming(10, "head"), skilled("aim", 10))},
		scenario{Name: "protect: head 5 against two", A: p("A", 10, swordsman, protecting(5, "head")), B: p("B", 10, swordsman), Abreast: 2},
	)
	fleeAt := func(share float32) func(*side) {
		return func(s *side) { s.FleeAt = share }
	}
	all = append(all,
		scenario{Name: "flee: from a sword", A: p("A", 10, fleeAt(1)), B: p("B", 10)},
		winded(scenario{Name: "flee: from a sword", A: p("A", 10, fleeAt(1)), B: p("B", 10)}),
		winded(scenario{Name: "flee: from a sword, straight from three fights", A: p("A", 10, after(45), fleeAt(1)), B: p("B", 10)}),
		winded(scenario{Name: "flee: in mail from a sword, straight from three fights", A: p("A", 10, suit(mail, 200), after(45), fleeAt(1)), B: p("B", 10)}),
		winded(scenario{Name: "flee: in weightless mail from a sword, straight from three fights", A: p("A", 10, suit(weightlessMail, 200), after(45), fleeAt(1)), B: p("B", 10)}),
		scenario{Name: "flee: from a sword, 5 better footwork", A: p("A", 10, fleeAt(1), footwork(5)), B: p("B", 10)},
		scenario{Name: "flee: from a sword, 5 worse footwork", A: p("A", 10, fleeAt(1), footwork(-5)), B: p("B", 10)},
		scenario{Name: "flee: from a dagger", A: p("A", 10, fleeAt(1)), B: p("B", 10, holding("", "dagger"))},
		scenario{Name: "flee: from a spear", A: p("A", 10, fleeAt(1)), B: p("B", 10, spearman)},
		scenario{Name: "flee: from a spear, from arm's length", A: p("A", 10, fleeAt(1)), B: p("B", 10, spearman), Start: 0.4},
		scenario{Name: "flee: from a sword and a net", A: p("A", 10, fleeAt(1)), B: p("B", 10, netted)},
		scenario{Name: "flee: from two with a sword and a net", A: p("A", 10, fleeAt(1)), B: p("B", 10, netted), Abreast: 2},
		scenario{Name: "flee: from both fists", A: p("A", 10, fleeAt(1)), B: p("B", 10, holding("", ""), everyPart)},
		scenario{Name: "flee: from two with both fists", A: p("A", 10, fleeAt(1)), B: p("B", 10, holding("", ""), everyPart), Abreast: 2},
		scenario{Name: "flee: from three with both fists", A: p("A", 10, fleeAt(1)), B: p("B", 10, holding("", ""), everyPart), Abreast: 3},
		scenario{Name: "flee: from a grab and a fist", A: p("A", 10, fleeAt(1)), B: p("B", 10, holding("", ""), grabs)},
		scenario{Name: "flee: from two with a grab and a fist", A: p("A", 10, fleeAt(1)), B: p("B", 10, holding("", ""), grabs), Abreast: 2},
		scenario{Name: "flee: from three with a grab and a fist", A: p("A", 10, fleeAt(1)), B: p("B", 10, holding("", ""), grabs), Abreast: 3},
		scenario{Name: "flee: from three with a sword and a fist", A: p("A", 10, fleeAt(1)), B: p("B", 10, holding("", "sword"), everyPart), Abreast: 3},
		scenario{Name: "flee: from three with a sword and a grab", A: p("A", 10, fleeAt(1)), B: p("B", 10, holding("", "sword"), grabs), Abreast: 3},
		scenario{Name: "flee: from two swords", A: p("A", 10, fleeAt(1)), B: p("B", 10), Abreast: 2},
		scenario{Name: "flee: from three swords", A: p("A", 10, fleeAt(1)), B: p("B", 10), Abreast: 3},
		scenario{Name: "flee: from three swords, 5 better footwork", A: p("A", 10, fleeAt(1), footwork(5)), B: p("B", 10), Abreast: 3},
		scenario{Name: "flee: in a defensive stance from a sword", A: p("A", 10, swordsman, in("defensive"), fleeAt(1)), B: p("B", 10, swordsman)},
		scenario{Name: "flee: at half health from a sword", A: p("A", 10, fleeAt(0.5)), B: p("B", 10)},
		scenario{Name: "flee: at half health from a sword, both do", A: p("A", 10, fleeAt(0.5)), B: p("B", 10, fleeAt(0.5))},
		scenario{Name: "flee: at half health, 3 worse at everything", A: p("A", 7, fleeAt(0.5)), B: p("B", 10)},
		scenario{Name: "flee: at half health from two swords", A: p("A", 10, fleeAt(0.5)), B: p("B", 10), Abreast: 2},
	)
	hurt := func(parts ...string) func(*side) {
		return func(s *side) {
			s.Hurt = map[string]float32{}
			for _, part := range parts {
				s.Hurt[part] = 2
			}
		}
	}
	dagger := holding("", "dagger")
	all = append(all,
		winded(scenario{Name: "greatsword against sword", A: p("A", 10, holding("greatsword", "greatsword")), B: p("B", 10, swordsman)}),
		winded(scenario{Name: "greatsword in one hand against sword", A: p("A", 10, holding("", "greatsword")), B: p("B", 10, swordsman)}),
		winded(scenario{Name: "greatsword in one hand against greatsword in one hand", A: p("A", 10, holding("", "greatsword")), B: p("B", 10, holding("", "greatsword"))}),
		winded(scenario{Name: "effort only: two hands against two hands", A: p("A", 10, holding("bastard", "bastard")), B: p("B", 10, holding("bastard", "bastard"))}),
		winded(scenario{Name: "effort only: one hand against two hands", A: p("A", 10, holding("", "bastard")), B: p("B", 10, holding("bastard", "bastard"))}),
		winded(scenario{Name: "effort only: one hand against two of two hands", A: p("A", 10, holding("", "bastard")), B: p("B", 10, holding("bastard", "bastard")), Abreast: 2}),
		winded(scenario{Name: "effort only: two hands against two of two hands", A: p("A", 10, holding("bastard", "bastard")), B: p("B", 10, holding("bastard", "bastard")), Abreast: 2}),
		winded(scenario{Name: "greatsword against two swords", A: p("A", 10, holding("greatsword", "greatsword")), B: p("B", 10, swordsman), Abreast: 2}),
		scenario{Name: "legs: sword on one foot against sword", A: p("A", 10, hurt("leftFoot")), B: p("B", 10)},
		scenario{Name: "legs: sword on no feet against sword", A: p("A", 10, hurt("leftFoot", "rightFoot")), B: p("B", 10)},
		scenario{Name: "legs: steady sword on no feet against sword", A: p("A", 10, holding("", "steady sword"), hurt("leftFoot", "rightFoot")), B: p("B", 10)},
		scenario{Name: "legs: spear on one foot against sword", A: p("A", 10, spearman, hurt("leftFoot")), B: p("B", 10)},
		scenario{Name: "legs: spear on no feet against sword", A: p("A", 10, spearman, hurt("leftFoot", "rightFoot")), B: p("B", 10)},
		scenario{Name: "legs: spear against sword on one foot", A: p("A", 10, spearman), B: p("B", 10, hurt("leftFoot"))},
		scenario{Name: "legs: spear against sword on no feet", A: p("A", 10, spearman), B: p("B", 10, hurt("leftFoot", "rightFoot"))},
		scenario{Name: "legs: dagger on one foot against sword", A: p("A", 10, dagger, hurt("leftFoot")), B: p("B", 10)},
		scenario{Name: "legs: dagger against sword on one foot", A: p("A", 10, dagger), B: p("B", 10, hurt("leftFoot"))},
		scenario{Name: "legs: flee on one foot from a sword", A: p("A", 10, fleeAt(1), hurt("leftFoot")), B: p("B", 10)},
		scenario{Name: "legs: flee on one foot, 5 better footwork, from a sword", A: p("A", 10, fleeAt(1), hurt("leftFoot"), footwork(5)), B: p("B", 10)},
		scenario{Name: "legs: flee on no feet from a sword", A: p("A", 10, fleeAt(1), hurt("leftFoot", "rightFoot")), B: p("B", 10)},
		scenario{Name: "legs: flee from a sword on one foot", A: p("A", 10, fleeAt(1)), B: p("B", 10, hurt("leftFoot"))},
		scenario{Name: "legs: flee from a sword on no feet", A: p("A", 10, fleeAt(1)), B: p("B", 10, hurt("leftFoot", "rightFoot"))},
		scenario{Name: "legs: spear aims at legs 5, aim 10 better, against sword", A: p("A", 10, holding("spear", "spear"), aiming(5, legs...), skilled("aim", 10)), B: p("B", 10, swordsman)},
		scenario{Name: "legs: sword aims at legs 5, aim 10 better, against spear", A: p("A", 10, swordsman, aiming(5, legs...), skilled("aim", 10)), B: p("B", 10, holding("spear", "spear"))},
		scenario{Name: "legs: sword aims at legs 5 against spear", A: p("A", 10, swordsman, aiming(5, legs...)), B: p("B", 10, holding("spear", "spear"))},
		scenario{Name: "legs: sword aims at legs 5, aim 10 better, against one who flees", A: p("A", 10, swordsman, aiming(5, legs...), skilled("aim", 10)), B: p("B", 10, swordsman, fleeAt(1))},
		scenario{Name: "legs: sword against one who flees", A: p("A", 10, swordsman), B: p("B", 10, swordsman, fleeAt(1))},
		scenario{Name: "legs: spear aims at legs 5 against sword", A: p("A", 10, holding("spear", "spear"), aiming(5, legs...)), B: p("B", 10, swordsman)},
		scenario{Name: "legs: spear aims at legs 5 against dagger", A: p("A", 10, holding("spear", "spear"), aiming(5, legs...)), B: p("B", 10, holding("", "dagger"))},
		scenario{Name: "legs: spear aims at legs 5, aim 10 better, against dagger", A: p("A", 10, holding("spear", "spear"), aiming(5, legs...), skilled("aim", 10)), B: p("B", 10, holding("", "dagger"))},
		winded(scenario{Name: "effort only: two hands, 5 better, against a line of 20", A: p("A", 15, holding("bastard", "bastard")), B: p("B", 10, swordsman), Line: 20}),
		winded(scenario{Name: "effort only: one hand, 5 better, against a line of 20", A: p("A", 15, holding("", "bastard")), B: p("B", 10, swordsman), Line: 20}),
		winded(scenario{Name: "effort only: two hands, 8 better, against a line of 20", A: p("A", 18, holding("bastard", "bastard")), B: p("B", 10, swordsman), Line: 20}),
		winded(scenario{Name: "effort only: one hand, 8 better, against a line of 20", A: p("A", 18, holding("", "bastard")), B: p("B", 10, swordsman), Line: 20}),
		scenario{Name: "A bow with an arrow on the string, B sword, met in a room", A: archer, B: p("B", 10)},
		scenario{Name: "A bow, B sword, met in a room", A: p("A", 10, holding("bow", "bow")), B: p("B", 10)},
		winded(scenario{Name: "flee: in mail from a sword", A: p("A", 10, suit(mail, 200), fleeAt(1)), B: p("B", 10)}),
		winded(scenario{Name: "flee: in weightless mail from a sword", A: p("A", 10, suit(weightlessMail, 200), fleeAt(1)), B: p("B", 10)}),
		winded(scenario{Name: "flee: in mail from a sword, straight from one fight", A: p("A", 10, suit(mail, 200), after(15), fleeAt(1)), B: p("B", 10)}),
		winded(scenario{Name: "flee: in weightless mail from a sword, straight from one fight", A: p("A", 10, suit(weightlessMail, 200), after(15), fleeAt(1)), B: p("B", 10)}),
	)
	return all
}
