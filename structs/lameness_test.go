package structs

import (
	"maps"
	"strings"
	"testing"
)

// skilled is a person with every named skill at 20.
func skilled(names ...string) *Object {
	who := human()
	for _, name := range names {
		who.Unsafe.Skills[name] = Skill{Name: name, Practical: 20, Theoretical: 20}
	}
	return who
}

func level(ctx Context, who *Object, skill string) float64 {
	return who.EffectiveSkills(ctx, map[string]bool{skill: true})
}

func TestTheSkillsThatNeedMovingLoseTheShareOfCarryingUseLost(t *testing.T) {
	ctx := kitContext()
	for _, c := range []struct {
		name  string
		parts map[string]BodyPartState
		share float64
	}{
		{"whole", nil, 0},
		{"a foot at half health", map[string]BodyPartState{"leftFoot": {Damage: 5}}, 0.25},
		{"a useless foot", map[string]BodyPartState{"leftFoot": {Damage: 10}}, 0.5},
		{"a leg cut off, which takes its foot with it", map[string]BodyPartState{"leftLeg": {Severed: true}}, 0.5},
		{"a useless foot and the other at half health", map[string]BodyPartState{"leftFoot": {Damage: 10}, "rightFoot": {Damage: 5}}, 0.75},
		{"both feet useless", map[string]BodyPartState{"leftFoot": {Damage: 10}, "rightFoot": {Damage: 10}}, 1},
		{"a useless hand", map[string]BodyPartState{"leftHand": {Damage: 10}}, 0},
	} {
		who := skilled("dodge", "footwork", "running", "sword")
		who.Unsafe.BodyParts = c.parts
		// Running is not in the list: speed goes by the same share, but
		// not through a skill, see TestHurtFeetTakeTheirShareOfAPersonsSpeed.
		for skill, levels := range map[string]float64{"dodge": 6, "footwork": 6, "running": 0, "sword": 0} {
			if got, want := level(ctx, who, skill), 20-levels*c.share; !near(got, want) {
				t.Errorf("%s: %s at %v, want %v", c.name, skill, got, want)
			}
		}
	}
}

func TestABodyThatNothingCarriesOrThatItsRootCarriesIsNeverLame(t *testing.T) {
	ctx := kitContext()
	ctx.ServerConfig().SetBodyConfig("rooted", BodyConfig{Parts: map[string]BodyPartConfig{
		"trunk":  {HealthFraction: 1, HitWeight: 1},
		"branch": {Parent: "trunk", HealthFraction: 0.2, HitWeight: 1},
	}})
	ctx.ServerConfig().SetBodyConfig("snake", BodyConfig{Parts: map[string]BodyPartConfig{
		"body": {HealthFraction: 1, HitWeight: 1, Carries: true},
		"head": {Parent: "body", HealthFraction: 0.2, HitWeight: 1},
	}})
	for body, parts := range map[string]map[string]BodyPartState{
		"rooted": {"branch": {Severed: true}, "trunk": {Damage: 50}},
		// Wounds to the root make a body pass out, and do not lame it.
		"snake": {"body": {Damage: 90}, "head": {Damage: 10}},
	} {
		who := fighter(body, 100, map[string]float32{"dodge": 20})
		who.Unsafe.BodyConfigID, who.Unsafe.BodyParts = body, parts
		if got := level(ctx, who, "dodge"); !near(got, 20) {
			t.Errorf("a hurt %s body dodges at %v, want 20", body, got)
		}
	}
}

func TestLamenessIsASettingOfTheServer(t *testing.T) {
	config := kitContext().ServerConfig()
	ctx := newTestContext(config, kitContext().Now())
	if got, want := config.GetLameness().Skills, (map[string]float64{"footwork": 6, "dodge": 6}); !maps.Equal(got, want) {
		t.Fatalf("lameness of a server that set none lowers %v, want %v", got, want)
	}
	if data, err := config.MarshalJSON(); err != nil || strings.Contains(string(data), "Lameness") {
		t.Errorf("a lameness that was never set was stored: %s, %v", data, err)
	}
	footless := func() *Object {
		who := skilled("dodge", "climbing")
		who.Unsafe.BodyParts = map[string]BodyPartState{"leftFoot": {Damage: 10}, "rightFoot": {Damage: 10}}
		return who
	}

	config.SetLameness(Lameness{Skills: map[string]float64{"climbing": 4}})
	data, err := config.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	loaded := NewServerConfig()
	if err := loaded.UnmarshalJSON(data); err != nil {
		t.Fatal(err)
	}
	if got := loaded.GetLameness().Skills; !maps.Equal(got, map[string]float64{"climbing": 4}) {
		t.Errorf("lameness read back as %v", got)
	}
	if dodge, climbing := level(ctx, footless(), "dodge"), level(ctx, footless(), "climbing"); !near(dodge, 20) || !near(climbing, 16) {
		t.Errorf("with only climbing listed, one without feet dodges at %v and climbs at %v, want 20 and 16", dodge, climbing)
	}

	// One that is set and empty lowers nothing: it is not the default.
	config.SetLameness(Lameness{})
	if data, err = config.MarshalJSON(); err != nil {
		t.Fatal(err)
	}
	loaded = NewServerConfig()
	if err := loaded.UnmarshalJSON(data); err != nil {
		t.Fatal(err)
	}
	if got := loaded.GetLameness().Skills; len(got) != 0 {
		t.Errorf("an empty lameness read back as %v", got)
	}
	if dodge, climbing := level(ctx, footless(), "dodge"), level(ctx, footless(), "climbing"); !near(dodge, 20) || !near(climbing, 20) {
		t.Errorf("with nothing listed, one without feet dodges at %v and climbs at %v, want 20 and 20", dodge, climbing)
	}
}

// Attack.Penalty is what the attack, speed, power and aim rolls lose, and
// each has a test of its own for that.
func TestAWeaponsAttackParryAndBlockLoseItsLamePenaltyByTheShare(t *testing.T) {
	ctx := kitContext()
	config := ctx.ServerConfig()
	for name, lame := range map[string]float64{"sword": 2, "greatsword": 2, "shield": 4} {
		kind, _ := config.GetWeaponConfig(name)
		kind.LamePenalty = lame
		config.SetWeaponConfig(name, kind)
	}
	plain, _ := config.GetWeaponConfig("sword")
	plain.LamePenalty = 0
	config.SetWeaponConfig("plain sword", plain)

	for _, c := range []struct {
		name  string
		parts map[string]BodyPartState
		share float64
	}{
		{"whole", nil, 0},
		{"a foot at half health", map[string]BodyPartState{"leftFoot": {Damage: 5}}, 0.25},
		{"a useless foot", map[string]BodyPartState{"leftFoot": {Damage: 10}}, 0.5},
		{"no feet", map[string]BodyPartState{"leftFoot": {Damage: 10}, "rightFoot": {Damage: 10}}, 1},
	} {
		kit := func(left, right *Object) (map[string]Attack, Defences) {
			who := human()
			who.Unsafe.BodyParts = c.parts
			held := map[string]*Object{}
			if left != nil {
				held["leftHand"] = left
			}
			if right != nil {
				held["rightHand"] = right
			}
			return who.Kit(ctx, held, nil, nil, nil)
		}

		attacks, defences := kit(weapon("shield", 10), weapon("sword", 10))
		if got, want := attacks["rightHand"].Penalty, 2*c.share; !near(got, want) {
			t.Errorf("%s: the sword attacks at a penalty of %v, want %v", c.name, got, want)
		}
		// The shield parries better than the sword by 2, and loses 4.
		if got, want := defences.Block.Bonus, 3-4*c.share; !near(got, want) {
			t.Errorf("%s: the shield blocks at a bonus of %v, want %v", c.name, got, want)
		}
		if got, want := defences.Parry.Bonus, max(2-4*c.share, -2*c.share); !near(got, want) {
			t.Errorf("%s: the best parry has a bonus of %v, want %v", c.name, got, want)
		}

		attacks, defences = kit(nil, weapon("sword", 10))
		if got, want := defences.Parry.Bonus, -2*c.share; !near(got, want) {
			t.Errorf("%s: the sword parries at a bonus of %v, want %v", c.name, got, want)
		}
		if got, want := attacks["leftHand"].Penalty, 2.25*c.share; !near(got, want) {
			t.Errorf("%s: the built-in fist attacks at a penalty of %v, want %v", c.name, got, want)
		}

		// On top of what a missing hand costs.
		great := weapon("greatsword", 10)
		attacks, _ = kit(nil, great)
		if got, want := attacks["rightHand"].Penalty, 5+2*c.share; !near(got, want) {
			t.Errorf("%s: a greatsword in one hand attacks at a penalty of %v, want %v", c.name, got, want)
		}

		attacks, defences = kit(nil, weapon("plain sword", 10))
		if attacks["rightHand"].Penalty != 0 || defences.Parry.Bonus != 0 {
			t.Errorf("%s: a weapon with no lame penalty attacks at a penalty of %v and parries at a bonus of %v, want 0 and 0", c.name, attacks["rightHand"].Penalty, defences.Parry.Bonus)
		}
	}
}

// What a part lists for itself is apart from lameness: a wing lowers
// flying, and the legs that carry the bird do not.
func TestAPartLowersTheSkillsItListsWhateverCarriesTheBody(t *testing.T) {
	ctx := kitContext()
	ctx.ServerConfig().SetBodyConfig("bird", BodyConfig{Parts: map[string]BodyPartConfig{
		"body": {HealthFraction: 1, HitWeight: 1},
		"wing": {Parent: "body", HealthFraction: 0.2, HitWeight: 1, Impairs: map[string]float64{"flying": -4}},
		"leg":  {Parent: "body", HealthFraction: 0.2, HitWeight: 1, Carries: true},
	}})
	for _, c := range []struct {
		name             string
		parts            map[string]BodyPartState
		flying, footwork float64
	}{
		{"whole", nil, 20, 20},
		{"a useless wing", map[string]BodyPartState{"wing": {Damage: 20}}, 16, 20},
		{"a wing at half health", map[string]BodyPartState{"wing": {Damage: 10}}, 18, 20},
		{"a useless leg", map[string]BodyPartState{"leg": {Damage: 20}}, 20, 14},
	} {
		who := fighter("bird", 100, map[string]float32{"flying": 20, "footwork": 20})
		who.Unsafe.BodyConfigID, who.Unsafe.BodyParts = "bird", c.parts
		if flying, footwork := level(ctx, who, "flying"), level(ctx, who, "footwork"); !near(flying, c.flying) || !near(footwork, c.footwork) {
			t.Errorf("%s: flying at %v and footwork at %v, want %v and %v", c.name, flying, footwork, c.flying, c.footwork)
		}
	}
}
