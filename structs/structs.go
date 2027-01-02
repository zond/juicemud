//go:generate bencgen --in schema.benc --out ./ --file schema --lang go
//go:generate go run ../decorator/decorator.go -in schema.go -out decorated.go -pkg structs
package structs

import (
	"context"
	"encoding/binary"
	"hash/fnv"
	"iter"
	"maps"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/errors"
	"github.com/zond/juicemud"
	"github.com/zond/juicemud/lang"

	"math/rand/v2"

	goccy "github.com/goccy/go-json"
)

var (
	lastEventCounter uint64 = 0
)

// MinValue is the floor value for skill rolls to prevent -Inf and division by zero.
const MinValue = 1e-9

// MaxLevel is the highest level a roll is made at. A float holds
// numbers up to about ten to the power of 308, and the highest roll
// at this level over the lowest there is, MinValue, is still one.
const MaxLevel = 2900

// ceiling is the highest a roll at the level can come out.
func ceiling(level float64) float64 {
	return math.Pow(10, min(level, MaxLevel)/10)
}

// SkillsKey returns a canonical string key for a set of skills.
// Skills are sorted alphabetically and comma-joined (e.g., "awareness,senses").
// Used for looking up ChallengeDurations and seeding deterministic RNG.
func SkillsKey(skills map[string]bool) string {
	names := make([]string, 0, len(skills))
	for name := range skills {
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, ",")
}

// Context provides game-time and configuration access for skill operations.
// Game time pauses when the server is down, so skills don't decay/recharge
// during maintenance. The implementation lives in the game package.
type Context interface {
	context.Context
	Now() time.Time // Game time (may differ from wall clock)
	ServerConfig() *ServerConfig
}

// Action is the context of one action, see Act. used holds each skill an
// object has had levelled or rolled in it.
type Action struct {
	Context
	used map[usedSkill]*skillUse
}

// skillUse is one skill of one object in an action.
type skillUse struct {
	// lastUsedAt and lastBase are the skill's before the action.
	lastUsedAt uint64
	lastBase   float32
	// forgot is whether the skill has been levelled, which forgets it.
	forgot bool
	// rolled is whether a roll has tired and trained the skill, and
	// coeff is the recharge coefficient that roll found it at.
	rolled bool
	coeff  float64
	// uses is how many uses the work in the action is worth, if stated
	// says any work was stated, and until is the time the skill's work
	// is paid for up to: see Action.work.
	uses   float64
	stated bool
	until  int64
}

// left is the share of the skill that is left right after the action so
// far: each use leaves the Reuse share of what it had. A skill without a
// recharge time of its own is used once, whatever is stated: only the
// recovery time of what it is used with can tire it.
func (u *skillUse) left(sk SkillConfig) float32 {
	uses := 1.0
	if u.stated && sk.Recharge > 0 {
		uses = u.uses
	}
	return float32(u.coeff * math.Pow(sk.Reuse, uses))
}

type usedSkill struct {
	object, skill string
}

type actionKey struct{}

func (a *Action) Value(key any) any {
	if key == (actionKey{}) {
		return a
	}
	return a.Context.Value(key)
}

// actionOf returns the action ctx is inside, or nil.
func actionOf(ctx Context) *Action {
	a, _ := ctx.Value(actionKey{}).(*Action)
	return a
}

// use returns the object's use of the skill in the action. A nil action
// sees every use as the first.
func (a *Action) use(object string, skill *Skill) *skillUse {
	fresh := &skillUse{lastUsedAt: skill.LastUsedAt, lastBase: skill.LastBase, until: Timestamp(skill.LastUsedAt).Nanoseconds()}
	if a == nil {
		return fresh
	}
	key := usedSkill{object, skill.Name}
	if use, found := a.used[key]; found {
		return use
	}
	a.used[key] = fresh
	return fresh
}

// work says that who does work in the action that these skills are rolled
// for, from now and for the given time. The skills pay for the part of
// it they have not paid for already: a second of it is one use. A
// skill's LastUsedAt is then the end of the work it has paid for, which
// can be after now.
//
// A skill keeps only that end, so all time before it counts as paid.
// That is why work is said ahead, when it begins, and never afterwards:
// work said afterwards would be written off by any work said while it
// went on. And it only counts if the action also rolls the skill.
//
// overwork is how many times more work than plain work it is, on top:
// that much of the time is added, whatever of it was paid already.
//
// It may come before or after the rolls that name the skills. No time
// says there is no work, and a roll for it then tires nothing.
// Caller must hold write access to who.
func (a *Action) work(who *Object, skills map[string]bool, lasting time.Duration, overwork float64) {
	now := Stamp(a.Now()).Nanoseconds()
	for name := range skills {
		skill := who.Unsafe.Skills[name]
		skill.Name = name
		use := a.use(who.Unsafe.ID, &skill)
		start, end := max(now, use.until), now+lasting.Nanoseconds()
		if end > start {
			use.uses += time.Duration(end - start).Seconds()
			use.until = end
		}
		use.uses += lasting.Seconds() * overwork
		use.stated = true
		if use.rolled {
			skill.LastBase = use.left(a.ServerConfig().GetSkillConfig(name))
			skill.LastUsedAt = uint64(max(now, use.until))
			who.storeSkill(name, skill)
		}
	}
}

// Act returns a context for one action: something done in one go that
// takes several rolls, such as a blow rolled for its force and its
// power. With it, each skill of each object is used
// once however many of the rolls name it. Every roll sees the skill as
// rested as it was when the action began, and the skill is forgotten and
// trained once: trained by the first roll that names it, against what
// that roll is up against. Without it, a skill with a
// recharge time is spent by the first roll and fails the second.
//
// The action can say which stretch of time the work it is rolled for
// covers, see Action.work, and a skill then tires as by one use for each
// second of it not paid for already. If nothing is said the action is
// one use of the skill.
//
// Inside an action, that action is returned, also when ctx only wraps
// one: what the wrapper changes is then lost. An Action must not be used
// by several goroutines at once. Rolls in one action must be given
// an rng: without one, two rolls of the same skills against the same
// target are seeded alike and come out the same.
func Act(ctx Context) *Action {
	if a := actionOf(ctx); a != nil {
		return a
	}
	return &Action{Context: ctx, used: map[usedSkill]*skillUse{}}
}

type Timestamp uint64

func (t Timestamp) Uint64() uint64 {
	return uint64(t)
}

func (t Timestamp) Nanoseconds() int64 {
	return int64(t)
}

func (t Timestamp) Time() time.Time {
	return time.Unix(0, int64(t))
}

func Stamp(t time.Time) Timestamp {
	return Timestamp(t.UnixNano())
}

type Serializable[T any] interface {
	Marshal([]byte)
	Unmarshal([]byte) error
	Size() int
	*T
}

type Snapshottable[T any] interface {
	Serializable[T]
	Lock()
	Unlock()
	RLock()
	RUnlock()
	SetPostUnlock(func(t *T))
	GetID() string
	Describe() string
	Serialized() []byte
}

// Clone returns a deep copy of t. It copies from Serialized, not from Size
// followed by Marshal, because t may change between those two calls and then
// overrun the buffer.
func Clone[T any, S Snapshottable[T]](t *T) (*T, error) {
	result := new(T)
	if err := S(result).Unmarshal(S(t).Serialized()); err != nil {
		return nil, juicemud.WithStack(err)
	}
	return result, nil
}

func (e *Exit) Name() string {
	if len(e.Descriptions) == 0 {
		return "nameless"
	}
	return e.Descriptions[0].Short
}

func (o *Object) Name() string {
	if descs := o.GetDescriptions(); len(descs) > 0 {
		return descs[0].Short
	}
	return "nameless"
}

func (o *Object) Unique() bool {
	if descs := o.GetDescriptions(); len(descs) > 0 {
		return descs[0].Unique
	}
	return false
}

// Indef returns the object's name with an indefinite article ("a"/"an"),
// unless the object is unique (proper noun), in which case just the name.
func (o *Object) Indef() string {
	name := o.Name()
	if o.Unique() {
		return name
	}
	return lang.Indef(name)
}

func (o *Object) HasCallback(name string, tag string) bool {
	callbacks := o.GetCallbacks()
	tags, found := callbacks[name]
	if !found {
		return false
	}
	_, found = tags[tag]
	return found
}

// UpdateState atomically reads, modifies, and writes the object's state as a typed value.
// The state is deserialized into T, passed to the update function, and serialized back.
// The object is locked during the entire operation.
func UpdateState[T any](obj *Object, update func(*T) error) error {
	obj.Lock()
	defer obj.Unlock()

	var data T
	if obj.Unsafe.State != "" && obj.Unsafe.State != "{}" {
		if err := goccy.Unmarshal([]byte(obj.Unsafe.State), &data); err != nil {
			return err
		}
	}

	if err := update(&data); err != nil {
		return err
	}

	newState, err := goccy.Marshal(data)
	if err != nil {
		return err
	}
	obj.Unsafe.State = string(newState)
	return nil
}

// FindExit returns a pointer to a copy of the exit leading to destination, or nil if not found.
// The returned pointer is heap-allocated and safe to store beyond the Object's lifetime.
func (o *Object) FindExit(destination string) *Exit {
	exits := o.GetExits()
	for i := range exits {
		if exits[i].Destination == destination {
			exitCopy := exits[i]
			return &exitCopy
		}
	}
	return nil
}

// PostUnmarshal initializes nil map fields on an ObjectDO to empty maps.
// Called automatically by Object.Unmarshal via PostUnmarshaler interface.
func (o *ObjectDO) PostUnmarshal() {
	if o.Callbacks == nil {
		o.Callbacks = map[string]map[string]bool{}
	}
	if o.Content == nil {
		o.Content = map[string]bool{}
	}
	if o.Skills == nil {
		o.Skills = map[string]Skill{}
	}
	if o.BodyParts == nil {
		o.BodyParts = map[string]BodyPartState{}
	}
}

func MakeObject(ctx context.Context) (*Object, error) {
	obj := &Object{
		Unsafe: &ObjectDO{
			ID: juicemud.NextUniqueID(),
		},
	}
	obj.Unsafe.PostUnmarshal()
	return obj, nil
}

// CreateKey generates a unique, sortable key combining timestamp and counter.
func (e *Event) CreateKey() {
	eventCounter := juicemud.Increment(&lastEventCounter)
	atSize := binary.Size(e.At)
	k := make([]byte, atSize+binary.Size(eventCounter))
	binary.BigEndian.PutUint64(k, uint64(e.At))
	binary.BigEndian.PutUint64(k[atSize:], eventCounter)
	e.Key = string(k)
}

// Check tests the challenger's skills against this challenge's difficulty.
// Returns positive for success (score = 10 * log10(yourRoll / challengeRoll)), negative for failure.
// Uses uniform roll comparison - both sides roll in [0, 10^(level/10)], at MaxLevel at most.
// If rng is nil, generates one internally using multiSkillRng.
// Updates skill state (LastUsedAt, LastBase) and applies learning if enabled.
//
// It takes write access to the challenger for the roll, so what the roll
// stored is saved when it is done. IMPORTANT: Caller must not hold the
// challenger, in any way: the lock is not re-entrant. Code that holds
// it, as all of combat does, rolls through what it holds instead.
func (c *Challenge) Check(ctx Context, challenger *Object, targetID string, rng *rand.Rand) float64 {
	if !c.HasChallenge() {
		return 1
	}
	challenger.Lock()
	defer challenger.Unlock()
	return c.check(ctx, challenger, targetID, rng)
}

// check is Check for a caller that holds write access to the challenger.
// A given rng is used on, which lets CheckWithDetails continue the
// sequence for blame.
func (c *Challenge) check(ctx Context, challenger *Object, targetID string, rng *rand.Rand) float64 {
	if !c.HasChallenge() {
		return 1 // No challenge means automatic success (positive score)
	}

	// Compute mean effective level (includes forgetting persistence and recharge folding)
	effective := challenger.EffectiveSkills(ctx, c.Skills)

	// Generate RNG if not provided
	if rng == nil {
		rng = multiSkillRng(ctx, c.Skills, challenger.Unsafe.ID, targetID)
	}

	// Your roll (also applies side effects: learning, state updates)
	yourRoll := challenger.roll(ctx, c.Skills, targetID, effective, float64(c.Level), 0, rng)

	// Challenge roll from same RNG sequence
	challengeMax := ceiling(float64(c.Level))
	challengeRoll := math.Max(MinValue, rng.Float64()*challengeMax)

	// Score: positive for success, negative for failure
	return 10 * math.Log10(yourRoll/challengeRoll)
}

// CheckWithDetails is like Check but also returns the name of a blamed skill on failure.
// Blame is probabilistic, weighted by inverse effective level (weaker skills blamed more often).
// Like Check it takes write access to the challenger: caller must not
// hold them.
func (c *Challenge) CheckWithDetails(ctx Context, challenger *Object, targetID string) (float64, string) {
	if !c.HasChallenge() {
		return 1, ""
	}
	challenger.Lock()
	defer challenger.Unlock()
	// Generate RNG once, use for both check and blame
	rng := multiSkillRng(ctx, c.Skills, challenger.Unsafe.ID, targetID)

	act := Act(ctx)
	score := c.check(act, challenger, targetID, rng)
	if score > 0 {
		return score, ""
	}

	// Compute blame weights: weaker skills (lower effective) get higher weight
	// Weight = 1 / max(1, effective) so lower effective = higher probability of blame
	type skillWeight struct {
		name   string
		weight float64
	}
	weights := make([]skillWeight, 0, len(c.Skills))
	totalWeight := 0.0

	// Sorted so the same roll always blames the same skill: map order is random.
	modifiers := challenger.skillModifiers(ctx)
	for _, name := range slices.Sorted(maps.Keys(c.Skills)) {
		skill := challenger.Unsafe.Skills[name]
		skill.Name = name
		// The level the skill was rolled at: the roll has tired it since.
		use := act.use(challenger.Unsafe.ID, &skill)
		skill.LastUsedAt, skill.LastBase = use.lastUsedAt, use.lastBase
		effective := skill.chargedPracticalLevel(ctx, 0) + modifiers[name]
		// Use inverse of effective as weight (clamped to avoid division by zero/negative)
		weight := 1.0 / math.Max(1, effective)
		weights = append(weights, skillWeight{name, weight})
		totalWeight += weight
	}

	// Use next value from same RNG sequence for consistent blame
	r := rng.Float64() * totalWeight

	// Pick skill based on weighted random selection
	cumulative := 0.0
	for _, sw := range weights {
		cumulative += sw.weight
		if r < cumulative {
			return score, sw.name
		}
	}

	// Fallback to last skill (shouldn't happen)
	if len(weights) > 0 {
		return score, weights[len(weights)-1].name
	}
	return score, ""
}

// quality rolls the challenge and returns how well it went, from 0 to 1,
// see Quality. A challenge without skills counts as an even roll.
// Caller must hold write access to the challenger.
func (c *Challenge) quality(ctx Context, challenger *Object, targetID string, rng *rand.Rand) float64 {
	if !c.HasChallenge() {
		return 0.5
	}
	return Quality(c.check(ctx, challenger, targetID, rng))
}

// HasChallenge returns true if the challenge has any skills defined.
func (c *Challenge) HasChallenge() bool {
	return len(c.Skills) > 0
}

// Merge combines two challenges by unioning their Skills and adding their Levels.
// If c has no skills, returns other. If other has no skills, returns c.
func (c Challenge) Merge(other Challenge) Challenge {
	if !c.HasChallenge() {
		return other
	}
	if !other.HasChallenge() {
		return c
	}
	result := Challenge{
		Skills:  make(map[string]bool, len(c.Skills)+len(other.Skills)),
		Level:   c.Level + other.Level, // Sum: stacked challenges are harder
		Message: c.Message,
	}
	for skill := range c.Skills {
		result.Skills[skill] = true
	}
	for skill := range other.Skills {
		result.Skills[skill] = true
	}
	if result.Message == "" {
		result.Message = other.Message
	}
	return result
}

type Descriptions []Description

// Matches reports whether pattern, which may hold glob wildcards, matches the
// whole short description or one of its words in any of the descriptions.
func (d Descriptions) Matches(pattern string) bool {
	return d.matches(pattern, false)
}

// matches is Matches, ignoring case if foldCase is set.
func (d Descriptions) matches(pattern string, foldCase bool) bool {
	if foldCase {
		pattern = strings.ToLower(pattern)
	}
	for _, desc := range d {
		short := desc.Short
		if foldCase {
			short = strings.ToLower(short)
		}
		if match, _ := filepath.Match(pattern, short); match {
			return true
		}
		for _, word := range strings.Fields(short) {
			if match, _ := filepath.Match(pattern, word); match {
				return true
			}
		}
	}
	return false
}

// Detect returns all descriptions the viewer can perceive.
// This includes descriptions with no challenge (always visible) and
// descriptions where the viewer overcomes the challenge.
// Returns nil if no descriptions are visible.
// It rolls for the viewer, see Challenge.Check: caller must not hold them.
func (d Descriptions) Detect(ctx Context, viewer *Object, targetID string) []Description {
	var result []Description
	for _, desc := range d {
		// No challenge = always visible, or check the challenge
		if !desc.Challenge.HasChallenge() || desc.Challenge.Check(ctx, viewer, targetID, nil) > 0 {
			result = append(result, desc)
		}
	}
	return result
}

// Long returns the concatenated Long texts from all descriptions.
// Empty Long texts are skipped, and non-empty texts are separated by a space.
func (d Descriptions) Long() string {
	var parts []string
	for _, desc := range d {
		if desc.Long != "" {
			parts = append(parts, desc.Long)
		}
	}
	return strings.Join(parts, " ")
}

// AddDescriptionChallenge returns a copy with added difficulty on all descriptions.
// The added challenge is merged into each description's existing challenge.
func (o *Object) AddDescriptionChallenge(added Challenge) (*Object, error) {
	if !added.HasChallenge() {
		return o, nil
	}
	cpy, err := Clone(o)
	if err != nil {
		return nil, juicemud.WithStack(err)
	}

	for i := range cpy.Unsafe.Descriptions {
		cpy.Unsafe.Descriptions[i].Challenge = cpy.Unsafe.Descriptions[i].Challenge.Merge(added)
	}

	return cpy, nil
}

// EffectiveSkills computes the mean effective level for a set of skills.
// For each skill: applies forgetting (persisted to Practical), folds recharge into effective.
// Returns the arithmetic mean of all effective values.
// IMPORTANT: Must be called immediately before Roll since Roll updates LastUsedAt.
// IMPORTANT: Caller must hold write access to the object (modifies Skills).
func (o *Object) EffectiveSkills(ctx Context, skills map[string]bool) float64 {
	return o.effectiveSkills(ctx, skills, 0)
}

// effectiveSkills is EffectiveSkills for a use with its own recovery time,
// see Skill.rechargeCoeff. It must be followed by roll with the same recovery.
func (o *Object) effectiveSkills(ctx Context, skills map[string]bool, recovery SkillDuration) float64 {
	level, _ := o.modifiedSkills(ctx, skills, recovery)
	return level
}

// storeSkill writes a skill of the object. An object built in Go, and
// not loaded from storage, may have no map for them yet. Caller must
// hold write access to the object.
func (o *Object) storeSkill(name string, skill Skill) {
	if o.Unsafe.Skills == nil {
		o.Unsafe.Skills = map[string]Skill{}
	}
	o.Unsafe.Skills[name] = skill
}

// modifiedSkills is effectiveSkills, and with it how many of those
// levels are there because of what changes the skills right now, see
// skillModifiers: below 0 if that has lowered them.
func (o *Object) modifiedSkills(ctx Context, skills map[string]bool, recovery SkillDuration) (level, modified float64) {
	if len(skills) == 0 {
		return 0, 0
	}

	sum := 0.0
	modifiers := o.skillModifiers(ctx)
	action := actionOf(ctx)
	for name := range skills {
		skill := o.Unsafe.Skills[name]
		if skill.Name == "" {
			skill.Name = name
		}

		// Forgetting is worked out from the last use and written to
		// Practical, so doing it again before a roll has moved the last
		// use would forget the same time twice.
		use := action.use(o.Unsafe.ID, &skill)
		if !use.forgot {
			use.forgot = true
			skill.Practical = float32(skill.practicalPostForget(ctx))
			o.storeSkill(name, skill)
		}
		skill.LastUsedAt, skill.LastBase = use.lastUsedAt, use.lastBase
		sum += skill.chargedPracticalLevel(ctx, recovery) + modifiers[name]
		modified += modifiers[name]
	}

	return sum / float64(len(skills)), modified / float64(len(skills))
}

// skillModifiers is how many levels each skill is changed by right now: by
// body parts that do not work, by hurt legs and by the temporary effects on
// the object. They change what a roll is made at, not the skill itself.
// Effects that have run out are removed.
// Caller must hold write access to the object.
func (o *Object) skillModifiers(ctx Context) map[string]float64 {
	modifiers := map[string]float64{}
	if cfg, ok := o.bodyConfig(ctx); ok {
		if lame := o.lame(cfg); lame > 0 {
			for skill, levels := range ctx.ServerConfig().GetLameness().Skills {
				modifiers[skill] -= levels * lame
			}
		}
		// Parts here and effects below are added in sorted order, so that
		// the same wounds and effects always give the same level to the
		// last digit.
		for _, partID := range slices.Sorted(maps.Keys(cfg.Parts)) {
			part := cfg.Parts[partID]
			if len(part.Impairs) == 0 {
				continue
			}
			lost := 1 - o.working(cfg, partID)
			for skill, levels := range part.Impairs {
				modifiers[skill] += levels * lost
			}
		}
	}
	o.forget(Stamp(ctx.Now()).Uint64())
	strongest := o.strongest(ctx, "")
	for _, configID := range slices.Sorted(maps.Keys(strongest)) {
		cfg, _ := ctx.ServerConfig().GetEffect(configID)
		for skill, levels := range cfg.Skills {
			modifiers[skill] += levels * strongest[configID]
		}
	}
	return modifiers
}

// Roll generates a uniform roll and handles side effects.
// Returns a value in [MinValue, 10^(precomputedEffective/10)] for comparison, at MaxLevel at most.
// Updates LastUsedAt, LastBase for all skills and applies learning if object has Learning enabled.
// If rng is nil, generates one internally using multiSkillRng.
// If rng is provided, uses it (for static challenges needing multiple rolls from same sequence).
// IMPORTANT: Caller must hold write access to the object (modifies Skills).
func (o *Object) Roll(ctx Context, skills map[string]bool, target string, precomputedEffective, opposingEffective float64, rng *rand.Rand) float64 {
	return o.roll(ctx, skills, target, precomputedEffective, opposingEffective, 0, rng)
}

// roll is Roll for a use with its own recovery time, see Skill.rechargeCoeff.
func (o *Object) roll(ctx Context, skills map[string]bool, target string, precomputedEffective, opposingEffective float64, recoveryTime SkillDuration, rng *rand.Rand) float64 {
	if rng == nil {
		rng = multiSkillRng(ctx, skills, o.Unsafe.ID, target)
	}

	at := Stamp(ctx.Now())
	maxRoll := ceiling(precomputedEffective)
	roll := math.Max(MinValue, rng.Float64()*maxRoll)

	// Update each skill's state and apply learning
	action := actionOf(ctx)
	for name := range skills {
		skill := o.Unsafe.Skills[name]
		if skill.Name == "" {
			skill.Name = name
		}
		use := action.use(o.Unsafe.ID, &skill)
		if use.rolled {
			continue
		}
		use.rolled = true

		// Apply learning BEFORE updating LastUsedAt (learning uses time since last use)
		// Recovery always happens (compensates for forgetting decay)
		// Growth only happens if Learning is enabled
		recovery, growth := skill.learningGains(ctx, recoveryTime, opposingEffective)
		skill.Practical += float32(recovery)
		if o.Unsafe.Learning {
			skill.Practical += float32(growth)
			skill.Theoretical += float32(growth)
		}

		// Update state after learning
		use.coeff = skill.rechargeCoeff(ctx, recoveryTime)
		skill.LastBase = use.left(ctx.ServerConfig().GetSkillConfig(name))
		skill.LastUsedAt = uint64(max(at.Nanoseconds(), use.until))

		o.storeSkill(name, skill)
	}

	return roll
}

// Filter returns a copy with only descriptions and exits the viewer can perceive.
// Multiple descriptions may be included if the viewer overcomes challenges for multiple descriptions.
// The object is copied under its read lock and the copy is filtered. It
// rolls for the viewer, see Challenge.Check: caller must not hold them.
func (o *Object) Filter(ctx Context, viewer *Object) (*Object, error) {
	cpy, err := Clone(o)
	if err != nil {
		return nil, juicemud.WithStack(err)
	}

	cpy.Unsafe.Descriptions = Descriptions(cpy.Unsafe.Descriptions).Detect(ctx, viewer, cpy.Unsafe.ID)

	exits := Exits{}
	for _, exit := range cpy.Unsafe.Exits {
		exitDescs := Descriptions(exit.Descriptions).Detect(ctx, viewer, cpy.Unsafe.ID)
		if len(exitDescs) > 0 {
			exit.Descriptions = exitDescs
			exits = append(exits, exit)
		}
	}
	cpy.Unsafe.Exits = exits

	return cpy, nil
}

type Exits []Exit

func (e Exits) Short() string {
	result := sort.StringSlice{}
	for _, exit := range e {
		if len(exit.Descriptions) == 0 {
			continue
		}
		result = append(result, exit.Descriptions[0].Short)
	}
	sort.Sort(result)
	return strings.Join(result, ", ")
}

type Content map[string]*Object

func (c Content) Short() []string {
	result := sort.StringSlice{}

	indef := map[string]int{}
	for _, obj := range c {
		name := obj.Name()
		if obj.Unique() {
			result = append(result, name)
		} else {
			indef[name] += 1
		}
	}

	for name, count := range indef {
		result = append(result, lang.Card(count, name))
	}

	sort.Sort(result)
	return result
}

func (c Content) Sorted() iter.Seq2[string, *Object] {
	return func(yield func(string, *Object) bool) {
		keys := make(sort.StringSlice, 0, len(c))
		for k := range c {
			keys = append(keys, k)
		}
		sort.Sort(keys)
		for _, k := range keys {
			if !yield(k, c[k]) {
				return
			}
		}
	}
}

type Location struct {
	Container *Object
	Content   Content
}

func (l *Location) Describe() string {
	b, _ := goccy.MarshalIndent(l, "", "  ")
	return string(b)
}

func (l *Location) AddDescriptionChallenge(added Challenge) (*Location, error) {
	if !added.HasChallenge() {
		return l, nil
	}
	result := &Location{
		Content: Content{},
	}
	var err error
	result.Container, err = l.Container.AddDescriptionChallenge(added)
	if err != nil {
		return nil, juicemud.WithStack(err)
	}

	for id := range l.Content {
		if result.Content[id], err = l.Content[id].AddDescriptionChallenge(added); err != nil {
			return nil, juicemud.WithStack(err)
		}
	}

	return result, nil
}

func (l *Location) Filter(ctx Context, viewer *Object) (*Location, error) {
	result := &Location{
		Content: Content{},
	}
	for id := range l.Content {
		if id == viewer.GetID() {
			result.Content[id] = l.Content[id]
		} else if cont, err := l.Content[id].Filter(ctx, viewer); err != nil {
			return nil, juicemud.WithStack(err)
		} else if len(cont.GetDescriptions()) > 0 {
			result.Content[id] = cont
		}
	}
	var err error
	if result.Container, err = l.Container.Filter(ctx, viewer); err != nil {
		return nil, juicemud.WithStack(err)
	}
	return result, nil
}

func (l *Location) All() iter.Seq[*Object] {
	return func(yield func(*Object) bool) {
		if !yield(l.Container) {
			return
		}
		for _, v := range l.Content {
			if !yield(v) {
				return
			}
		}
	}
}

// matching returns the container and then the content, in order of ID, whose
// descriptions match pattern.
func (l *Location) matching(pattern string, foldCase bool) []*Object {
	objs := []*Object{}
	if Descriptions(l.Container.GetDescriptions()).matches(pattern, foldCase) {
		objs = append(objs, l.Container)
	}
	for _, cont := range l.Content.Sorted() {
		if Descriptions(cont.GetDescriptions()).matches(pattern, foldCase) {
			objs = append(objs, cont)
		}
	}
	return objs
}

var indexRegexp = regexp.MustCompile(`^((\d+)\.)?(.*)$`)

// Identify finds an object by pattern match. Supports "N.pattern" to select Nth match.
// If nothing matches, it tries again ignoring case.
func (l *Location) Identify(s string) (*Object, error) {
	match := indexRegexp.FindStringSubmatch(s)
	indexString, pattern := match[2], match[3]
	index := -1
	if indexString != "" {
		var err error
		if index, err = strconv.Atoi(indexString); err != nil {
			return nil, errors.Errorf("%q isn't a number", indexString)
		}
	}
	// Case only counts when it tells things apart: "Pip" picks Pip over a
	// pip, but "pip" still finds Pip when nothing is called exactly that.
	objs := l.matching(pattern, false)
	if len(objs) == 0 {
		objs = l.matching(pattern, true)
	}
	if len(objs) == 0 {
		return nil, errors.Errorf("No %q found", pattern)
	} else if len(objs) == 1 && (index == 0 || index == -1) {
		return objs[0], nil
	} else if index == -1 {
		return nil, errors.Errorf("%v %q found, pick one", len(objs), pattern)
	} else if index < len(objs) {
		return objs[index], nil
	}
	return nil, errors.Errorf("Only %v %q found", len(objs), pattern)
}

// Perspective describes a location from an observer's point of view.
// Here=true, Exit=nil: observer's current room
// Here=false, Exit!=nil: via that exit
// Here=false, Exit=nil: from an unknown direction (no return exit found)
type Perspective struct {
	Here bool
	Exit *Exit
}

// LocationEmit is the content of events emitted via emitToLocation.
// It wraps the original data with perspective information.
type LocationEmit struct {
	Data        any
	Perspective Perspective
}

// Observers yields each object in the location that passes the given challenge.
// Objects with the same ID as targetID are excluded (you can't observe yourself).
// It rolls for each of them, see Challenge.Check: caller must hold none.
func (l *Location) Observers(ctx Context, targetID string, challenge Challenge) iter.Seq[*Object] {
	return func(yield func(*Object) bool) {
		for viewer := range l.All() {
			if viewer.GetID() != targetID {
				// No challenge = always pass, or check the challenge
				if !challenge.HasChallenge() || challenge.Check(ctx, viewer, targetID, nil) > 0 {
					if !yield(viewer) {
						return
					}
				}
			}
		}
	}
}

// Observation represents an observer and the challenge they overcame to perceive.
type Observation struct {
	Subject     *Object     // The observer
	Challenge   Challenge   // Combined challenge: baseChallenge merged with TransmitChallenge for neighbours
	Perspective Perspective // Where the event came from (observer's perspective)
}

// Observers yields observations for all objects that can perceive targetID.
// For observers in the same location, Challenge = baseChallenge.
// For observers in neighbouring locations, Challenge = baseChallenge merged with exit.TransmitChallenge.
// Perspective indicates where the observation is from (here, via exit, or unknown).
func (n *DeepNeighbourhood) Observers(ctx Context, targetID string, baseChallenge Challenge) iter.Seq[*Observation] {
	return func(yield func(*Observation) bool) {
		// Observers in the same location - perspective is "here"
		for viewer := range n.Location.Observers(ctx, targetID, baseChallenge) {
			if !yield(&Observation{
				Subject:     viewer,
				Challenge:   baseChallenge,
				Perspective: Perspective{Here: true},
			}) {
				return
			}
		}
		// Observers in neighbouring locations, via exits from source
		for _, exit := range n.Location.Container.GetExits() {
			neighbour, found := n.Neighbours[exit.Destination]
			if !found {
				continue
			}
			// Combine base challenge with exit's TransmitChallenge
			combined := baseChallenge.Merge(exit.TransmitChallenge)
			// Find the return exit (observer→source) for perspective
			returnExit := neighbour.Container.FindExit(n.Location.Container.GetID())
			perspective := Perspective{Here: false, Exit: returnExit}
			for viewer := range neighbour.Observers(ctx, targetID, combined) {
				if !yield(&Observation{
					Subject:     viewer,
					Challenge:   combined,
					Perspective: perspective,
				}) {
					return
				}
			}
		}
	}
}

type Detection struct {
	Subject     *Object     // The observer
	Object      *Object     // What the observer perceives (filtered by challenges)
	Perspective Perspective // Where the event came from (observer's perspective)
}

// Detections yields each object that can perceive the target and how it appears to them.
// The perspective describes where the event came from (from the observer's point of view).
// The target should have all challenges applied via AddDescriptionChallenges before calling.
// Typically this includes TransmitChallenges from exits when observing through an exit.
func (l *Location) Detections(ctx Context, target *Object, perspective Perspective) iter.Seq2[*Detection, error] {
	return func(yield func(*Detection, error) bool) {
		for viewer := range l.All() {
			if viewer.GetID() != target.GetID() {
				if filtered, err := target.Filter(ctx, viewer); err != nil {
					if !yield(nil, juicemud.WithStack(err)) {
						return
					}
				} else if len(filtered.GetDescriptions()) > 0 {
					if !yield(&Detection{Subject: viewer, Object: filtered, Perspective: perspective}, nil) {
						return
					}
				}
			}
		}
	}
}

// Detections yields all objects that can perceive the target, including via exits.
// Sensory events travel from source (n.Location) to observers in neighbours.
// TransmitChallenge on the source→neighbour exit is added to the target's description challenge.
// The perspective is set to the observer→source exit (or unknown if no return exit).
func (n *DeepNeighbourhood) Detections(ctx Context, target *Object) iter.Seq2[*Detection, error] {
	return func(yield func(*Detection, error) bool) {
		// Observers in the same location as target - perspective is "here"
		for det, err := range n.Location.Detections(ctx, target, Perspective{Here: true}) {
			if !yield(det, err) {
				return
			}
		}
		// Observers in neighbouring locations, via exits from source
		for _, exit := range n.Location.Container.GetExits() {
			neighbour, found := n.Neighbours[exit.Destination]
			if !found {
				continue
			}
			// Add source→neighbour exit's TransmitChallenge to target
			challenged, err := target.AddDescriptionChallenge(exit.TransmitChallenge)
			if err != nil {
				if !yield(nil, juicemud.WithStack(err)) {
					return
				}
				continue
			}
			// Perspective: observer→source exit (nil if no return exit found)
			returnExit := neighbour.Container.FindExit(n.Location.Container.GetID())
			perspective := Perspective{Here: false, Exit: returnExit}
			for det, err := range neighbour.Detections(ctx, challenged, perspective) {
				if !yield(det, err) {
					return
				}
			}
		}
	}
}

type Neighbourhood struct {
	Location   *Object
	Neighbours map[string]*Object
}

func (n *Neighbourhood) Describe() string {
	b, _ := goccy.MarshalIndent(n, "", "  ")
	return string(b)
}

type DeepNeighbourhood struct {
	Location   *Location
	Neighbours map[string]*Location
}

func (n *DeepNeighbourhood) Describe() string {
	b, _ := goccy.MarshalIndent(n, "", "  ")
	return string(b)
}

// Filter returns a copy with only what the viewer can perceive.
func (n *DeepNeighbourhood) Filter(ctx Context, viewer *Object) (*DeepNeighbourhood, error) {
	result := &DeepNeighbourhood{
		Neighbours: map[string]*Location{},
	}

	var err error
	if result.Location, err = n.Location.Filter(ctx, viewer); err != nil {
		return nil, err
	}

	for _, exit := range n.Location.Container.GetExits() {
		if neighbour, found := n.Neighbours[exit.Destination]; found {
			if challenged, err := neighbour.AddDescriptionChallenge(exit.TransmitChallenge); err != nil {
				return nil, juicemud.WithStack(err)
			} else if filtered, err := challenged.Filter(ctx, viewer); err != nil {
				return nil, juicemud.WithStack(err)
			} else if len(filtered.Container.GetDescriptions()) > 0 {
				result.Neighbours[exit.Destination] = filtered
			}
		}
	}

	return result, nil
}

func (n *DeepNeighbourhood) All() iter.Seq[*Object] {
	return func(yield func(*Object) bool) {
		for v := range n.Location.All() {
			if !yield(v) {
				return
			}
		}
		for _, loc := range n.Neighbours {
			for v := range loc.All() {
				if !yield(v) {
					return
				}
			}
		}
	}
}

func (c *Call) Call() (*Call, error) {
	return c, nil
}

type Caller interface {
	Call() (*Call, error)
}

type AnyCall struct {
	Name    string
	Tag     string
	Content any
}

func (a *AnyCall) Call() (*Call, error) {
	js, err := goccy.Marshal(a.Content)
	if err != nil {
		return nil, juicemud.WithStack(err)
	}
	return &Call{
		Name:    a.Name,
		Tag:     a.Tag,
		Message: string(js),
	}, nil
}

func (e *Event) Event() (*Event, error) {
	return e, nil
}

type Eventer interface {
	Event() (*Event, error)
}

type AnyEvent struct {
	At     Timestamp
	Object string
	Caller Caller
	Key    string
}

func (a *AnyEvent) Event() (*Event, error) {
	call, err := a.Caller.Call()
	if err != nil {
		return nil, juicemud.WithStack(err)
	}
	return &Event{
		At:     uint64(a.At),
		Object: a.Object,
		Call:   *call,
		Key:    a.Key,
	}, nil
}

type SkillDuration float64

func (s SkillDuration) Nanoseconds() int64 {
	return s.Duration().Nanoseconds()
}

func (s SkillDuration) Duration() time.Duration {
	return time.Duration(float64(time.Second) * float64(s))
}

func Duration(d time.Duration) SkillDuration {
	return SkillDuration(float64(d) / float64(time.Second))
}

type SkillConfig struct {
	// Time for a skill to be fully ready for reuse.
	Recharge SkillDuration
	// Multiplier for success chance when immediately reused.
	Reuse float64
	// Time for the skill to lose half of what can be forgotten: half
	// the theoretical level never is.
	Forget SkillDuration
}

// sinceLastUse is the nanoseconds since the skill was last used. Work
// that is paid for ahead has not ended yet, see Action.work: until it
// has, no time has passed.
func (s *Skill) sinceLastUse(at Timestamp) int64 {
	return max(0, at.Nanoseconds()-Timestamp(s.LastUsedAt).Nanoseconds())
}

// specificRecharge computes the base recharge coefficient (0-1) using a square curve.
func (s *Skill) specificRecharge(at Timestamp, recharge SkillDuration) float64 {
	rechargeFraction := float64(s.sinceLastUse(at)) / float64(recharge.Nanoseconds())
	// Square curve: recharges fast at the end, at 0.5 gives 0.25, at 1.0 gives 1.0
	return math.Min(1, rechargeFraction*rechargeFraction)
}

// learningGains calculates skill improvement split into recovery and growth.
//
// Recovery: Practical catching up to Theoretical ("muscle memory").
// - Always applies when Practical < Theoretical
// - Based on rechargeCoeff and gap size
// - Doesn't depend on challenge difficulty
//
// Growth: Increasing Theoretical ("true learning").
// - Only when Practical ≈ Theoretical (you're at your peak)
// - Only when Theoretical ≈ challengeLevel (appropriate difficulty)
// - Harder at higher levels (diminishing returns)
//
// Returns (recoveryGain, growthGain). Caller should:
// - Add recoveryGain to Practical
// - Add growthGain to both Practical and Theoretical
func (s *Skill) learningGains(ctx Context, recovery SkillDuration, challengeLevel float64) (recoveryGain, growthGain float64) {
	// Use same recharge calculation as skill use (includes cumulative Reuse penalty)
	rechargeCoeff := s.rechargeCoeff(ctx, recovery)

	// Part 1: Recovery (Practical → Theoretical)
	// Recover proportional to gap, modified by recharge
	gap := float64(s.Theoretical - s.Practical)
	if gap > 0 {
		// Recover 5% of gap per fully-recharged use
		recoveryGain = 0.05 * rechargeCoeff * gap
	}

	// Part 2: Growth (Theoretical increases)
	// Condition 1: Practical must be close to Theoretical (you're "up to speed")
	// Smooth coefficient: 1 when gap=0, 0.5 when gap=1, etc.
	// A Practical above Theoretical is as up to speed as it gets: the
	// gap must not go below 0, where this divides by nothing.
	upToSpeedCoeff := 1 / (1 + max(gap, 0))

	// Condition 2: Theoretical must be close to challenge (appropriate difficulty)
	challengeGap := math.Abs(float64(s.Theoretical) - challengeLevel)
	challengeCoeff := 1 / (1 + challengeGap)

	// Diminishing returns at higher levels
	skillCoeff := 0.0355 * math.Pow(0.9, float64(s.Theoretical))

	growthGain = rechargeCoeff * skillCoeff * upToSpeedCoeff * challengeCoeff

	return recoveryGain, growthGain
}

// practicalPostForget returns the practical level after applying forgetting decay.
// If Forget is 0 (disabled) or skill has never been used (LastUsedAt=0), returns Practical unchanged.
func (s *Skill) practicalPostForget(ctx Context) float64 {
	if s.LastUsedAt == 0 {
		return float64(s.Practical) // Never used, no decay
	}
	cfg := ctx.ServerConfig()
	config := cfg.GetSkillConfig(s.Name)
	if config.Forget == 0 {
		return float64(s.Practical)
	}
	forgetFraction := float64(s.sinceLastUse(Stamp(ctx.Now()))) / float64(config.Forget.Nanoseconds())
	forgetCoeff := min(1, 1+(-1/(1+math.Exp(8-8*forgetFraction)))+(1/math.Exp(8)))
	permanentSkill := 0.5 * s.Theoretical
	// A skill set below what is never forgotten has nothing to forget.
	forgettableSkill := max(0, float64(s.Practical-permanentSkill))
	return forgettableSkill*forgetCoeff + float64(min(s.Practical, permanentSkill))
}

// rechargeCoeff returns the amount of skill level useable considering recharge time.
// If Recharge is 0 (no cooldown), returns 1.0 (fully available).
//
// recovery is used in place of the skill's configured Recharge for this use
// if it is the longer of the two. It lets the thing a skill is used with
// set how soon it can be used again: a heavy sword parries slower than a
// dagger with the same skill. The longer one counts, so a quick weapon
// cannot make a skill that tires recover faster.
func (s *Skill) rechargeCoeff(ctx Context, recovery SkillDuration) float64 {
	if s.LastUsedAt == 0 {
		return 1.0
	}

	cfg := ctx.ServerConfig()
	sk := cfg.GetSkillConfig(s.Name)
	recovery = max(recovery, sk.Recharge)
	if recovery == 0 {
		return 1.0
	}
	rechargeCoeff := s.specificRecharge(Stamp(ctx.Now()), recovery)
	return float64(s.LastBase) + (1-float64(s.LastBase))*rechargeCoeff
}

// chargedPracticalLevel returns the skill's practical level with recharge penalty applied.
// effective = Practical + 10 * log10(rechargeCoeff)
// Caller should ensure forgetting has been applied to Practical if needed.
func (s *Skill) chargedPracticalLevel(ctx Context, recovery SkillDuration) float64 {
	rechargeCoeff := math.Max(MinValue, s.rechargeCoeff(ctx, recovery))
	return float64(s.Practical) + 10*math.Log10(rechargeCoeff)
}

// multiSkillRng returns a deterministic RNG seeded by user, skills, target, and time window.
func multiSkillRng(ctx Context, skills map[string]bool, user, target string) *rand.Rand {
	skillKey := SkillsKey(skills)

	h := fnv.New64()
	h.Write([]byte(user))
	h.Write([]byte(skillKey))
	h.Write([]byte(target))

	cfg := ctx.ServerConfig()
	at := ctx.Now()

	// Look up duration for this skill combination
	duration := cfg.GetChallengeDuration(skillKey)

	// Seed the hash with time step based on duration.
	step := uint64(at.UnixNano())
	if duration != 0 {
		step = uint64(at.UnixNano() / duration.Nanoseconds() / 3)
	}
	b := make([]byte, binary.Size(step))
	binary.BigEndian.PutUint64(b, step)
	h.Write(b)

	// Use the hash to seed an rng.
	result := rand.New(rand.NewPCG(h.Sum64(), 0))

	// If there's a duration, reseed with a second step based on a random offset.
	if duration != 0 {
		offset := result.Int64N(duration.Nanoseconds())
		binary.BigEndian.PutUint64(b, uint64((at.UnixNano()+offset)/duration.Nanoseconds()/3))
		h.Write(b)
		result = rand.New(rand.NewPCG(h.Sum64(), 0))
	}

	return result
}

type Objects []*Object

func (o Objects) Len() int {
	return len(o)
}

func (o Objects) Less(i, j int) bool {
	return strings.Compare(o[i].GetID(), o[j].GetID()) < 0
}

func (o Objects) Swap(i, j int) {
	o[i], o[j] = o[j], o[i]
}

// Lock sorts objects by ID then locks them in order to prevent deadlocks.
func (o Objects) Lock() {
	sort.Sort(o)
	for _, obj := range o {
		obj.Lock()
	}
}

func (o Objects) Unlock() {
	for _, obj := range o {
		obj.Unlock()
	}
}

// WithLock locks the given objects in consistent order, runs f, then unlocks.
func WithLock(f func() error, objs ...*Object) error {
	toLock := make(Objects, 0, len(objs))
	seen := map[*Object]bool{}
	for _, obj := range objs {
		if obj == nil {
			return errors.New("can't lock nil object")
		}
		if !seen[obj] {
			toLock = append(toLock, obj)
			seen[obj] = true
		}
	}
	toLock.Lock()
	defer toLock.Unlock()

	return f()
}
