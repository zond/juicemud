# Combat issues

Open questions about the [combat system](combat-system.md), to be settled
one at a time. An issue is removed from this file when it is settled: the
decision goes into the design, not here. What the numbers are tuned
towards is in [combat-targets.md](combat-targets.md). A few entries are decisions
that may play wrong, kept to be looked at again; they say so.

Every issue and every fix is held to the two tests in the
[design goals](combat-system.md#design-goals): every rule serves a purpose,
and simple and logical comes first. Few of the issues are decided: an
entry says so when it is.

The whole rule system was last reviewed on 2027-01-01, before step 61
was accepted. What the reviews found and was not fixed at once is
below, marked (review).

The issues are sorted by the question that would settle them, so that
each section can be taken as one piece of work. An issue keeps its
letter and number, which the design doc refers to. Issues with no
number were found as notes.

Three questions run through most of what is open in the rules:

- **How does a fighter get out of reach, and what keeps them in?**
  Sections 1 and 3. Getting away has one rule since step 56, with
  edges left. Footwork and pace hold a fighter, and since step 58 an
  attack that holds.
- **Whom does a fighter have to do with?** Section 2. A fighter moves
  for one opponent, faces that one, and has their weapon in that one's
  way only.
- **What lowers which roll?** Sections 4 to 8. Hurt parts, tiredness,
  wear, missing hands, the opening, a blow from behind and being held
  each lower their own set of rolls, and work is paid for and trained
  by rules with edges of their own.

The rest is settings, the server wiring, tuning and what is not
tested.

## 1. Getting out of reach

Since step 56 there is one rule for it: out of a reach by footwork, a
stride at a time, then run, along one way. These are its edges.

**B41. The closing pace is not a pace (review).** It scales how far a
won struggle gets, where the backing pace beside it scales a speed. Two
rules for "moving this way is harder", and a name left from before.

**B35. A pursuer with a long weapon backs away from one who flees
(review).** One who flees from 0.4 m wants away, and the spear after
them wants 2.5 m. Both want more distance, so no footwork is rolled
and both back off until the spear has its distance. Measured at step
56 and left: in "flee: from a spear, from arm's length" 44.1% get
away so and 45.2% with a pursuer who stands instead, inside the noise.
It lasts about a third of a second, and footwork decides from there
either way.

**B39. The footwork holds both for a whole step.** The winner gets to
where they won, the loser gives ground until then, and both then wait
until the 1.5 seconds are up, also when it took a tenth of a second,
unless the winner won their way out of reach. Two things were tried
and not kept. Both move for the step, each at a share of their pace
set by the roll, half each when it is even: footwork then decides
little and speed much, a spear won 41% against a sword where it wins
69%. And looking again the moment the two pass the edge of the reach:
a quicker pursuer is back at the edge a millionth of a second later,
and footwork was rolled up to 20 times in one instant. That version
let 11 points fewer get away from a sword.

**B42. With several pursuers footwork is still rolled more often than
once a step (review).** Since step 54 one who flees keeps the pursuer
they run from for a whole step. Against three swords,
with 5 better footwork, about four in ten of the footwork rolls still
come less than a step after the fighter's last, where about two in ten
do against one sword (counted in 300 fights at the review before step
54 was accepted). About four in ten of those are against another
opponent than the last roll: when
the time for one pursuer is up the next one can be another. The rest
are between the same two, after one won their way out of reach, as
step 47 has it.

**B37. Some flights and chases never finish (review).** In "flee: in
mail from a sword" with stamina, about 1% of fights reach the 30
minute limit. The distance swings: the pursuer catches up to 1.2 m and
gets a few blows in, and the runner breaks away again, as far as 7 to
19 m, but never as far as the simulator lets them go. Why is not
known. In "A bow that backs away, B sword, from 30 m" 7% of fights
reach the limit, down from 18% since hurt legs take a share of the
speed (step 61): two arrows in a leg and the swordsman
no longer gets in reach, while the archer's shots on the move do
nothing. Neither gives up. Giving up is a choice for a script in a
game, so the simulation is left as it is; see also B24. In the table
these fights are the "no result" column less the "escaped" column.

**A change of speed can shift what a struggle won (step 61).** A
change of speed rolls no footwork, so when one of two in a struggle is
slowed, stopped or quicker again, the other goes on as the footwork
set them going until its time is up, at most 1.5 s. The one slowed
still goes to where they were going, but may not be there when the
time is up, and the distance then ends off what was won: a winner who
closes on a loser who no longer gives ground ends nearer than they
won, by what the loser would have gone. Also, the speed scaled is the
one the fighter had, and a loser who gave ground slower than they
could is slowed all the same. Outside a struggle neither holds: the
movement is worked out again.

## 2. Whom a fighter has to do with

Since step 54 fighters stand on a plane, but a fighter still has to
do with one opponent at a time: the one they move for. They contest
the distance with that one, face that one, and have their weapon in
that one's way only. The entries here are what that leaves out. The
duties it leaves to the caller are in A32.

**A33. Reach counts against one opponent only (review).** When the
defender's target is someone else, the attacker walks to their distance
and the defender's spear does not slow them.

**The weapon of one who cannot move is in nobody's way (review, step
50).** Getting inside a spear takes footwork because the spear is in
the way. Against a spearman with no feet a sword walks in from 3 m with
no roll and at full pace, though one who can move and has no footwork
skill still contests at level 0. The spear wins 9% on one foot and
never on none. Proposed: one who cannot move still rolls footwork for
keeping the other out, and only cannot move themselves.

**A ring of fighters who each move for the next is worked out over and
over (review, step 54).** A chases B3, who backs away from A3, who
chases B, who backs away from A: none is the one the other moves for,
so each only follows, and each is looked at again whenever the one
before them is set moving anew. Paces are rolled each time, so they
never settle, and the looks come microseconds apart for a while. It is
rare and heavy: in "three against three" and "three against two" a
few fights in a thousand hold nearly all of it, about one event in a
hundred overall. It is older than the plane, and was several times
worse on the line. The simulation also works out the first of such a
ring before the one they move for and does not go back, against what
`Plane.Move` asks of its caller. Fights come out the same; it costs
time. To settle with A33: who contests a distance with whom when it
is not mutual.

**One who moves for nobody cannot be got round (review, step 55).** A
fighter faces the one they move for, so one who attacks nobody faces
no way, and no blow at them is lowered by the behind penalty. One
who is surrounded and stops hitting back then defends up to 3 levels
better against all but one. In the simulator it is rare, 48 of about
4,600 blows in "one against three". On a server scripts say who hits
back, and it would be common. A fighter could keep facing the one they
last moved for, or the caller could say which way anybody faces.

**B26. One who has turned to run still parries, dodges and blocks.**
Since step 55 they do so up to 3 levels worse against a blow from
behind, like anybody. Whether a back turned should parry at all is
open.

**One who flees may still want to strike (idea).** Today one who flees
does not attack, and their weapon keeps nobody off. Asked for: they
strike when they can, but plan their movement for getting away only.

**Getting round is rough at the edges (step 54).**

- One goes for their place along the straight way, which cuts nearer
  to the opponent than the round way and can lead through them. That
  can take them over the edge of a reach, and so to a look.
- Those at the same bearing from the opponent get the same place: the
  order they stand in does not tell them apart. Whoever places
  fighters has to avoid it.
- One who has their place goes with an opponent who moves for somebody
  else, but only along the way between them with one who moves for
  them. Otherwise two who went with each other would never get round
  one another.
- The way to run from several is picked anew each time movement is
  worked out. Keeping it for a step was built with step 56 and taken
  out: it changed no outcome, and saved about one in seven of the
  workings out that come within a millisecond of the last when
  fleeing from three.
- The simulation puts team mates a metre apart round the enemy by how
  many are there, which at a start of 2 m is a wide angle, and does
  not look at where those already there have walked to.

## 3. What keeps a fighter where they are

Footwork and pace hold a fighter, and an attack that holds: a net
since step 58, a grab since step 59. Being surrounded makes a fighter
easier to hit since step 55, but hardly harder to lose: one who gets
out of reach of the first pursuer runs through the rest, unless one of
them takes hold.

**What is left of the attacks that hold (step 58).** An attack can
hold since step 58, tested with a thrown net. Still to build or
decide:

- Both hands grabbing with wrestling 5 levels better wins 98.5%
  against one who punches with both hands, see
  [where the numbers miss the targets](#12-tuning-against-the-guesses).
- One who flees and is held in place turns and fights back; one who
  is only slowed still counts as fleeing and does not. Since step 59
  the built-in hold holds in place from half strength, so the step
  between the two is at a hold of a half: 63% of the nets that took
  hold in the runs of step 59 held in place. Since step 60 the one
  held strikes worse, and no longer does better for it than one who is
  only slowed. Whether they should strike at all belongs with "one who
  flees may still want to strike". For the user.
- There is no breaking free. A loose grab taken again keeps a firm
  hold at its full strength for the whole time of the new one, a grab
  that fails costs the hold nothing, and the one held is free only
  when its time is up or the hand strikes. Whether a grab that is
  taken again and warded off should break the hold, breaking free by
  warding, is for the user.
- A hand that holds somebody still parries with its fist.
- A hold is ended by the fight, see Holds in the design document.
  Outside a fight nothing lets go: a hold whose holder is dead or
  gone then stays until its time is up. The ID of the holder is in
  the key of the hold, but the one held does not know the holder's
  object, so the engine cannot ask.
- What holding does to the holder is ended by letting go. If a script
  takes the hold off the one held some other way, the holder stays
  exposed until its time is up.
- The hand that strikes lets go when its blow lands, not when it
  begins.
- One who has turned to run and is held quite still faces no way, so
  no blow comes from behind them.
- A shield does not stop a net.
- The pace and the distances of the test net are placeholders.

**A58. Nobody is in anybody's way (step 54).** The plane has places
and no bodies. A fighter walks through another to get round a third,
an ally does not shield an ally, and nothing limits how many can reach
one fighter, so "more attackers help less after three or four", which
has evidence behind it, cannot be tested. It has no walls either:
nobody can hold a doorway or be backed into a corner.

**An attack with neither damage nor a hold is only half an attack
(review, step 57).** It lands on a part and stops there: armour on the
part, power, how critical it was and wear are all skipped.

**What an effect on a fighter cannot say (review, step 57).** Nothing
says when an effect that does not slow ends, so a caller cannot make
an event of it.

**An effect makes attacks and defences worse in two ways (step 60).**
An effect type can list skills to lower, and since step 60 it has a
number for attacks and one for defences. The numbers are needed
because a skill modifier cannot say "every attack" or "against
everybody but the one it spares", but a wizard who wants one who is
held to dodge worse now has two places to say it. The two are also
written with different signs: a skill is lowered by a number below 0,
and the two numbers are losses, where below 0 is read as 0.

**Cover is not modelled (idea).** A missile holds nobody in place, so
one under arrows just leaves. Something to stay behind would give a
reason not to, and would let an archer pin somebody.

## 4. Paying for work

Since step 39 work tires a skill by its seconds, and since step 40 a
skill keeps one time that it has paid up to. These are the edges of
those rules.

**A54, A56, A46. One time paid up to (review).** All time before it
counts as paid, and it can be in the future.

- Moving is paid for ahead, for as long as the movement worked out is
  to last. One who is set moving anew before that has paid for work
  they did not do, and their next work is free for as long. So has one
  whose blow is given up for a new target. Warding off is paid for from
  when the blow lands, though the work was before it.
- The wizard's `/skills` table shows the time as "last used", and
  scripts that read a skill see it. A skill named for effort, with or
  without a recharge time of its own, and for a defence is busy for the
  defence until then.
- A skill named for the effort and for the attack can tire less. A
  sword skill with its own recharge time is one use a blow. Named in
  the effort too, it tires by the seconds not paid for already: a
  second blow in the same instant is free.

**A44. Any use restarts the rest of a skill (review).** How much of a
skill has come back grows with the square of the time since its last
use. So a use of a hundredth, halfway through a rest, leaves less at
the end of the rest than no use would: 0.72 where it would have been
1, from 0.5. A roll for work that took no time does the same. Work
that tires by its seconds makes small uses common.

**A57. Work is not rest for effort skills only (review).** Only the
effort skills are told how long work took. A running or footwork skill
with a recharge time of its own comes back during the seconds it is
used: with 3 s of recharge, runs of 3 s back to back find it rested
every time, where stamina set alike sinks to nothing. No reason is
written for the difference.

**A52. A roll that says nothing of its time is a second of work
(review).** Combat says how long its work took. Every other roll of a
skill is one use, which since step 39 is what a second of work costs:
a script that rolls stamina for an hour's march tires it as a second
of fighting does, also in time that work has paid for ahead. Scripts
cannot say how long their work took: that comes with the server
wiring.

**A55. Warding off a missile is a second of work (review).** A blow
warded off is work for the time the blow took, but an arrow's time is
the shooter's own, for reloading. So it is at most the last second, a
number of its own.

**A49. Two ways to be more work (review).** A load of 1 makes the
effort roll 3 levels harder and tires the skill no faster. A missing
hand adds the time of the blow in uses and makes the roll no harder.
Both are called more work.

**Load is relative to the body**: the same sword is as much work for a
giant as for a person.

**A53. Many at once tire a fighter no faster than one (review).**
Since step 39 a fighter pays for the seconds they work, not for each
blow they ward off. Three attackers at once kill sooner through their
blows, and a line wears a fighter down by leaving no pause, but
warding off three blows in a second is one second of work. Decided
with step 39; here in case it plays wrong.

## 5. What trains a skill

**A50. Training does not go by the second (review).** A skill is
trained once in an action, however long the work. A dagger blow of a
second and a half trains stamina as much as a greatsword blow of four
and a half, and a fighter with no time in a struggle trains it for no
work.

**The first roll in an action trains (review).** In an action the
first roll that names a skill trains it, against what that roll is up
against. A hard handicap that names the weapon skill is rolled before
the attack, and then a blow trains the weapon skill 30 times less. The
move comes first too: a skill named for both footwork and a defence or
an attack is trained by the struggle over the distance and not by the
blow. Should the attack roll train its skills whatever came first?

**A35. Should a side roll train its skill? (review)** The handicaps
of an attack are rolled each time a blow begins, which trains their
skills: multi wielding trains from each blow of the off hand. And a
part that is out of reach still counts as attacking when the handicaps
of the others are worked out, since the kit knows no distance.

**Rolling a skill over and over trains it.** The skill doc says it
does not. With the default recharge of 0 it does: 100 rolls in one
instant raised a skill from 10 to 10.83.

## 6. When a weapon is ready again

Recovery is kept by skill and the opening by item or part. Both say
whether a weapon is ready.

**A15. Recovery belongs to the skill, the opening to the item
(review).** Recovery reads when the parry skill was last used, so
parrying with a sword also slows the dagger in the other hand. The
opening after a parry marks the sword alone. The test shield bashes
with the block skill, so a bash weakens the next block. Two defences
that share a skill and have different recovery times store the
tiredness of the first only, which matters only with a reuse above 0.
Recommendation: decide whether recovery should be counted per item.

**A16. Uneven edges of the opening (review).** Being open costs dodge
but not footwork. The marks on items are never removed, only
overwritten. A mark does not follow the hand: a sword drawn into a
parried fist's hand parries unopened.

## 7. Picking the best attack or defence

One rule is wanted for what a blow or a parry can be expected to do.

**A21. The main attack is not picked by what a blow can be expected to
do (review).** It adds all the critical damage whatever the critical
share, so a pen knife with 1 damage and 8 critical leads over a sword
with 6, even with a share that never lets it be critical. Pace is left
out, and so are the power skills: a strong fighter may lead with the
wrong attack. An attack with critical damage and no written damage
does nothing when it lands and can still lead over a sword. One with
no damage at all never leads beside one that has any, and a hold
counts as none: a grab or a net beside a fist or a sword is made at
the other's distance, and on a body with a challenge for a second
weapon it always pays that handicap. Belongs with letting a fighter
choose their lead, see A23.

**A23 (review), B13. Two ways to pick the best, and no way to
choose.** The main attack is picked by learnt skill and ignores
condition and the opening. The weapon to parry or block with is picked
by bonus, condition and opening, and ignores skill: a fighter with 30
in the sword's parry skill and none in the stick's parried with the
stick. Ties go by order: with two equal weapons the left hand leads,
because its name sorts first, and natural weapons parry first, so a
free fist parries before a greatsword held in one hand when the two
come to the same total. A fighter cannot choose their main attack: it
is the one they can expect the most damage from. And
should aiming at a second target cost the leading attack too?

**A22. A hurt hand can move the lead (review).** The main attack leaves
out wear and tiredness so that the lead holds still, but a hurt hand
raises the penalty for too few hands, which is counted. Since step 49
this holds for fists too: a scratch on the leading hand moves the lead
to the other. The simulation finishes the blow under way first. Hurt
legs do the same between weapons with different penalties for them.

## 8. What lowers which roll

Condition, too few hands, tiredness and handicaps each lower a
different set of rolls, with no written reason. Wear and bleeding have
gaps of the same kind. For load see A49.

**Critical damage ignores what armour did to its own damage type
(review, step 55).** How critical a hit is comes from all the force
left, and all the critical damage is then added whatever its type. A
blade of 2 slashing and 8 fire with 10 critical slashing and a
critical share of 0.7, against armour that stops all slashing, still
does slashing damage in 98% of the hits that hurt one who does not
dodge, and in 16% against a dodge as good as the attack. No weapon
built in or simulated mixes types. Either each critical type goes by the share of that type that got
through, or the design says critical damage gets past type
protection.

**A17, B40. Which rolls each thing lowers (review).**

- Bad condition lowers attack, parry and block but not speed, power or
  aim.
- Too few hands lowers all six. Of these four it is the only one that
  lowers power. Both decided so, with no reason written down.
- Tiredness slows running but not striking. It comes off the speed
  roll of one who moves. For a blow it comes off the attack roll only,
  though it is now rolled when the blow begins, beside its time.
- What the handicaps cost lowers the attack and its time, not its
  power.
- Being held lowers attack, parry, block and dodge, and the warding
  off of a hold of another effect type, but not speed of the blow,
  power or aim. Holding somebody lowers parry, block, dodge and the
  warding off of a hold by anybody but the one held. A blow from
  behind lowers parry, block and dodge. A reason is written only for
  a hold not counting against its own type.
- What a defender loses to tiredness, an opening, a blow from behind
  and an effect takes no more than the skill gives since step 62. A
  stance, what protecting costs, the defence penalty, what the weapon
  of the attacker takes off and what the defender's own gear costs
  are outside that, and can take from a bonus. They are choices or
  properties of the things, not the defender doing less, but no test
  says a stance may eat a size bonus on purpose.
- If the skill of a defence is below nothing before it is lowered, as
  a parry deep in recovery, nothing is taken from it, and that
  includes what lowered the skill itself: such a parry is rolled as if
  its fighter were not lame.

**The rules for hurt parts do not share a shape (review, step 51).**
Four rules lower rolls for a hurt body, each its own way:

| Rule | Counts | Its levels are | A loss is written | Extra work |
|---|---|---|---|---|
| Hand penalty of a weapon | missing hands, summed | for each hand | positive | yes |
| Hurt-legs penalty of a weapon | share of moving about lost | for all lost | positive | no |
| Movement skills of the server | share of moving about lost | for all lost | positive | no |
| Skills a part impairs | the parts, summed | for each part | negative | no |

- A wizard who copies a number from the movement skills to a part's
  list makes the hurt character better. Nothing warns.
- No built-in or simulated body uses a part's own list since step 51;
  only tests do. Step 14 brought it in so that one rule covered legs,
  hands and curses, and step 51 took the legs out again. Keep it for
  parts like a wing, or remove it until something needs it?
- A carrying part with a natural weapon is charged twice for one
  wound: a paw at half health loses its share of the hand penalty and
  its share of the hurt-legs penalty, and is more work.
- A body type with no carrying part, which stands rooted (see the
  defaults that surprise in section 9), dodges and strikes at full
  strength, where a person who lost both feet dodges six levels worse.

**A weapon's penalty for hurt legs lowers six rolls at once (step
51).** Like the hand penalty it comes off attack, speed, power, aim,
parry and block. At 1.5 levels it is most of what no feet cost a
swordsman: 12% against an equal with it, 38% without. Should it lower
power and aim?

**A body's speed falls in a straight line with its legs (step 61).**
A person on one foot keeps half their speed, which is generous for
hopping. The number a body type needs to move can make it steeper, but
then the second foot no longer matters: a person who needs one foot's
worth stops when one is gone. A curve would say it better and is one
more number per body type, so it is left until somebody misses it.

**A31. The move penalty knows nothing of standing still (review).** It
is per metre since the last attack. An archer who ran 10 m and then
stood for 4 s pays for all 10 m. The metres are also cleared by the
other hand's attack. They are summed by the caller from the places on
the plane: a caller who forgets has no move penalty.

**B43. A natural weapon takes no wear (review).** Since step 49 a
natural weapon is held by the part it is on, for grip and for the
opening after a parry. Wear is still left out: a punch that lands wears
nothing, where a sword that lands is worn, and a natural weapon that
blocks would take no harm. By the same rule the wear would be damage to
the part. The built-in fist has no block and no wear setting, so
nothing shows today.

**A26. A body's damage multiplier does not change the bleeding
(review).** A thick hide bleeds like bare skin from the same blow. The
bleed multiplier may be meant for that; the design doc does not say.

**Power does not help against armour (review).** Power makes the blow that gets
through stronger, and wears the attacker's weapon more. It does not
help against armour or wear a shield that blocks.

**A worn weapon wears faster**, because its blows have less force.
Over a line of 20 that costs the fighter four points. Accepted as one
rule with no exception; say if the weapon's condition should be left
out.

## 9. Settings that surprise or hang

One pass should give each setting here a default or refuse it. Those
that hang must be done before the server is wired.

**A body whose parts add up to too little cannot be killed by blows
alone (review, step 55).** A part takes damage down to minus its full
health and the body loses no more than its parts do. If the health
shares of the parts that can be hit add up to less than half, blows
bring the body down to some health above 0 and no further. Only
bleeding or the loss of a vital part then kills it: one part with a
share of 0.4 and no bleeding took 1,000 blows and stayed unconscious
at 2 health of 10. An item, which does not bleed, never breaks with
such a body. The planned checks refuse only shares of 0 or less.

**Settings that hang or break (review).**

- A weapon type with no pace lands its blows as they begin, without
  end if the target is in reach. A blow with no pace is also no work,
  even in too few hands, and neither is warding it off. A pace below 0
  lands a blow before it began.
- A step of 0 or less in the combat rules has movement worked out
  without end: no time passes (seen with a step of 0).
- A closing pace of 0 lets nobody win their way closer and a backing
  pace of 0 lets nobody back away. With a pace below 0 in the speed
  setting two who both want to close walk apart.
- A default outer band of 0 is documented as turning that side off. It
  gives every attack endless reach, so everyone is always pressed and
  nobody outruns anybody: no one got away in 1,000 fights.
- A reuse below 0 is not refused when a skill is configured, and with
  work that is not a whole number of seconds it stores a skill that is
  not a number.
- A stride below 0 on a body type has every struggle it wins move the
  two apart, also when it wanted to close (read from the code).
- A body with a healing challenge and no heal time never heals, and
  with no wound duration no wound opens (read from the code).

**A18. A weapon type that names no default attack cannot attack
(review).** It still fills the hand, so the fighter cannot punch either.
Recommendation: use the only attack when there is one, or refuse the
config.

**A27. Defaults that surprise (review).**

- A stored skill config with only a recharge time never fades, while
  partly stored combat rules keep their defaults.
- An attack with no best distance is best at 0 m and reaches 0.5 m,
  out of reach of anyone holding a sword. An attack that names no band
  gets the sword's, so a wizard who makes a bow has to write a long
  reach.
- A weapon that wants two hands costs nothing in one unless a hand
  penalty is written or the body has an effort challenge.
- A weapon type with no penalty for hurt legs loses nothing on them,
  which is most of what no feet cost (section 8).
- A stored list of movement skills replaces the built-in one whole,
  where stored combat rules are laid over the defaults: storing only
  climbing drops footwork and dodge.
- An unset handling level makes speed and aim easy and spares the
  weapon. An unset load is free.
- An effort challenge whose skill has no recharge time costs levels
  but never tires anyone. The built-in person has no effort challenge
  at all, so nobody tires unless a wizard sets one. Should they?
- The built-in fist names no power skills.
- A body type with no part marked as carrying it stands rooted, even
  when it names footwork skills (review, step 50). Two such with fists
  stand 3 m apart for the whole fight. Nothing warns. A check when the
  setting is stored could refuse footwork skills without such a part.

**A34. A speed setting stored with only a pace rolls no skill
(review).** It drops the built-in `running`, so everyone runs alike.

**Reading a skill walks the whole body (review, step 51).** Every
skill read of an object with a body checks each part for what it
impairs and each carrying part for lameness, hurt or not, in sorted
order so that two identical reads give the same last digit: about
1,100 ns for a person. Looking pays it too. A shortcut for "nothing
hurt" is not safe as is, since a part with a missing parent gives no
use with nothing recorded. The sum over the skills of one roll is
still added in map order.

**Limits.** Movement speed has no top below ten times the pace: 90
levels better than the challenge runs at 42 m/s. Two attacks of one
weapon cannot be paced differently.

**The `/skills` table shows a skill's "Base"** as what its last use
left of it. With no reuse set that is 0 after any use, which says
little (review).

## 10. Looking and challenges, outside combat

**A getter's copy goes one level deep.** The locked getters of an
object return copies of its maps and lists, because the caller reads
them after the lock is let go while others write: skill rolls write
the skill map, moving, creating and removing objects write the content
map, and script setters write descriptions, exits and skills. The copy
is of the map or list itself. What its entries point to is still
shared: the descriptions of an exit, the tags of a callback. That is
safe only as long as nobody writes to such inner memory in place. Today
nobody does: a script setter decodes into a new value and swaps it in,
and rolls and moves store whole entries. Code that is added later and
writes `object.Unsafe.Exits[0].Descriptions[0].Short` under the lock
would bring the fault back, and a read that is torn so can crash, not
only show a wrong name. The rule is not checked by anything but the
race detector.

**Each getter call copies.** `GetContent` of a room with a thousand
things in it copies a thousand entries on every call. Nothing measured
says it matters yet. Code that needs one entry in a loop should get the
map once.

**A script that looks around as it loads hangs (review).** A script
that calls `emitToLocation(getLocation(), 'x', {})` at top level, outside
a callback, never finishes its first run: loading the neighbourhood
refreshes the same object, and `run` takes the object's script lock a
second time. The same call inside a callback works.

**Two saves at once can store the older state (review).** `Flush` in
`storage/dbm/dbm.go` takes its list of changed objects under a lock but
copies and writes them after letting go. Two calls that overlap can
write in either order, so the older copy can be the one that stays.

**A save that fails is not tried again (review).** `Flush` empties its
list of changed objects before it writes. If the write fails, the list
is gone: those objects are saved only when something changes them
again.

**Looking is many uses of a skill, not one action (review).** Each
hidden description is its own check. With a recharge on perception the
first one checked gets the rested roll and the rest get nothing, and
which is first is random. One look also trains once for each hidden
thing. It should be one action, as a blow is.

**Challenge durations do not do what the skill doc says (review).**
Only the random number is held and the level is read anew, so with a
recharge a thing seen is not seen a second later. An answer holds for
two to three times the duration set, and the next for what is left
of a third. Two descriptions of one object with the same skills
share their random numbers. Nothing but a test can set a duration.

## 11. Server wiring

To do when the server is wired, which comes last.

**Where a thrown weapon ends up (step 58).** An attack can say the
weapon itself is thrown, and whoever runs the fight must then take it
out of the hand. Where the item goes is not decided: on the ground,
or on the one it holds. Picking a net up again, and whether one in a
net carries it away, belong here too.

**A32. What is left of the caller's duties (review).** What whoever
runs a fight must do is now written on `Fight` and `Fighter` in
`structs/fight.go`, and the engine does the rest. Still the caller's
and easy to miss: a blow under way is finished before the lead changes
hands, which the simulator does when it says whom each part aims at;
a hand that holds somebody lets go before it picks something up; and
the condition a worn item loses when it covers both sides of a cut,
which the simulator leaves out.

**Healing is not worked out before a part is read.** A part's use and
its skill modifiers are read from stored damage without first working
out the healing since the last hit. The simulator settles every body
at each event. Either a server does the same, or the engine settles a
body whenever it reads it, which needs write access for what is now a
read.

**A12. Set values and filled-in values share one struct (review).** An
attack holds what a wizard writes next to what the kit overwrites for the
fighter, and the comments that say which is which are incomplete. A stance
or a handicap written on an attack survives the kit, unlike the rest.

**A25. A two-handed weapon's attack is stored under another part than
the one aimed (review).** Aim it with the right hand and the attack comes
back under the left; if the left hand is disabled the key changes. A
server that stores the blow under way per part would lose it, and the
simulator does: one who loses the first hand on a greatsword gives up
the blow under way.

**A28. Scripts are not planned to reach stances or the combat rules
(review).** The list of configs in the design doc leaves them out,
though the doc says a wizard can set the rules. The function
table also has nothing for fleeing, saying which way a fighter turns,
aiming, protecting, a
second target or adding effects, and the config list no speed
setting. For getting away see "What scripts do with one who is free to
go". The speed roll
that scripts are planned to get for travel has no function named.
Nothing tells a script or the fight text how much power a blow had.
The setting for the movement skills has no function. Nor has naming
the attack a hand makes, or letting go of somebody, see
"What is left of the attacks that hold" in section 3.

**An effect stored without a strength does nothing (review, step
58).** Everywhere else a number that is not set means the ordinary
case. Whatever puts an effect on an object from a script must settle
it, by reading no strength as full strength or by refusing one
without, before the script function for effects exists.

**What scripts do with one who is free to go (step 53).** The engine
says when one who flees is clear of an opponent by the margin asked
for. To build at wiring: trying to leave a room in a fight starts the
flight, the margin comes from the size of the room, with a default for
a room that has none, and the exit is taken when the fighter is clear
of everyone who aims at them. Also to decide there: what a pursuer's
script does when it cannot catch or reach its target, and whether
anything follows one who ran on rather than left.

**Whether one who cannot move can use an exit is not decided (review,
step 50).** The design says the unconscious cannot. If the wiring asks
`Mobile`, anything without a body type stops too. To settle before
movement is wired.

**B44. Repair by adding health does not work (review).** The design
says repair is a script adding health. A blow to an item is also
written on its one part, and nothing takes that off: a shield mended
after each blow stops taking wear after a few. Adding health to a
person leaves the hurt parts hurt in the same way. Scripts need one
call that mends the body and its parts together, and settles the body
first, or one brought back pays for the time they were dead. To settle
before the script functions are built.

**What a server stores.** It stores body and damage types but no
weapon types, so bare hands have no attack there, and it copies the
built-in types into storage once, so later improvements never reach an
existing server: its person has no dodge, no effort and no part that
carries it, so it gets no lameness and no weapon penalty for hurt
legs, and its feet still list footwork and running. A person stored
after step 50 has both, and loses twice. Only the test setup is such a
server today. The built-in types reach a server in three ways:
effect types are looked up when a server has none of the name, body
and damage types are copied into storage at the first start, and
weapon types are neither. A fresh server config finds `held` but not
`fist`, `humanoid` or `slashing`. To come: all four by the lookup
that effect types have. Stored settings
with the old reach and penalties per metre are ignored when read; no
server has any yet.

## 12. Tuning against the guesses

Worth one pass when the rules above have stopped moving, not before.

**B2. Footwork decides a fight between weapons of different length.** A
long spear beats a sword 70% of the time, and 4% when the sword has 5
levels more footwork. A dagger goes from 17% to 50% against a sword with
5 levels more footwork. Three levels are a doubling, so some of this is
right, but no source says how much.

**B14. Sword against dagger is 83%, above the guess of 75% to 80%.** The
test dagger's parry is 3 levels worse than the sword's; at 2 it was near
the guess. The guess is opinion, so this may not matter.

**B16. The invariant on the two spears does not single out the band.**
The long spear also hits harder and is longer. With the same damage it
still does better against a sword, 68% to 53%.

**B17. The short spear is not clearly the better choice beside a shield
(review).** Step 23 asked for that. Short spear and shield against sword
and shield is 50%, above the guess of 40% to 45% for the spear, and
51% with stamina. The guess is opinion, so this
may not matter. With stamina a lone dagger wins 38% against short spear
and shield but 9% against sword and shield.

**B4. The dagger gains more from gradual impairment than heavy weapons
do**, because many light wounds now each slow the opponent. Not verified:
it is the best explanation of the numbers.

**B19. Plate stops nearly every arrow.** The archer wins 6.5% against
plate, for a guess of 10% to 15%, which counted on a sidearm.

**B7. Aiming at what armour leaves bare pays only for a trained aimer.**
Against a mail shirt, where not aiming wins 40%, aiming at the head wins
40% for an aimer 5 better, 52% for one 10 better and 34% for one of
equal skill. Aiming at head and legs together wins 41% for one 5
better. Since step 51 a blow that finds a foot counts for more, so not
aiming gained. Without armour, aiming at the head with 10 better aim
gains 1 to 5 points over five seeds, which the test for it passes
narrowly. In the mass graves of Visby (1361) and Towton
(1461) the wounds are on heads and limbs where the torso was armoured.
Looked at in step 22 and left: it is a trade that takes training.

**B10. Arms and hands are hit in 18% of blows that land.** The table
does not show this number; it is counted from the fight logs. Defence wounds,
mostly on hands and forearms, are found on 38% to 61% of people killed
with blades, in forensic studies from Quebec and Istanbul. The two numbers do not measure the same thing, but ours may
be low. Part of the real number comes from warding off blows with the
arms, which we do not model.

**B38. Two daggers win 46% against a sword at 10 better multi
wielding.** It was 51% until step 44, when the off hand stopped moving
the fighter. Whether 10 levels of using both hands should make up for
the sword's reach is a guess either way.

**Where holds miss the targets (step 62).** The numbers and how each
is counted are in step 62 of the design document, the targets in
[combat-targets.md](combat-targets.md).

- Unarmed against a sword: 12.2% with fists and 18.4% with a grab and
  a fist, for a target of 3 to 10%. A hold helps more against a sword
  than it should. The fists alone are above the target too, so this is
  also about reach and bare hands against a blade.
- Getting away from one who grabs is as likely as from one who
  punches, 40.4% against 37.0%, where the target is half as likely.
  The grab reaches no further than a punch, so one who has a step's
  lead is out of reach of both. A net does it: 46.9% against 56.5%
  from a sword alone.
- One who is held does 56% less harm with each blow, for a target of
  60 to 80% less. The attack levels `held` takes, 6, were not tuned in
  step 62: more would also move who wins, which is on target. It also
  gets there another way than the research: there being held cuts the
  number and the power of a fighter's blows more than their accuracy,
  and as built one who is held strikes as often and as hard but less
  surely.
- A grab takes hold of one who knows no wrestling in 44% of tries on
  one who is free, for a target of 50 to 65%. On a trained defender it
  is 34%, for 35 to 40%.
- A blow lands 1.36 times as often on one who is held, for a target of
  about 1.5 times.
- A grab takes in 50% of tries on one who is already held, against 34%
  on one who is free. No rule says so: the held one's blows are warded
  off more, and each leaves them open. Whether that is wanted is for
  the user.
- Two unarmed against one equal won 99.9% in a trial, where the
  target is 85 to 95%. No fight in the table measures it: there the
  one is 3 levels better, and the two win 71 to 76%.
- Both hands that grab with wrestling 5 better win 98.5%, above the 85
  to 95% of a grab and a fist.
- A wrestler whose grab never takes loses more than the research says,
  because a hand that grabs never punches in the simulator. Choosing
  the attack of a hand by what it would do is not built.
- Both hands that grab lose to fists, 45.1%. No figure was found for
  it; the research only says that holding and striking together is
  what wins.
- The bow from 30 m is above its targets since step 61: 73.8% against
  a sword for 50 to 70%, 50.1% against sword and shield for 25 to
  40%, and 57.0% against mail for 30 to 45%. Against plate it is below,
  see B19. Sword against dagger is B14 above.

`held` takes 9 levels off the defences and `holding` 6. The first was
set so that a grab and a fist beats fists by what the research says.
The second was set so that a lone holder among two enemies wins a
quarter less often than one who strikes, which is a judgement with no
figure behind it. The built-in grab and the test net are set to the
same targets: see Holds in the design document.

**Numbers to look at again.**

- Stamina's reuse in the simulations, 0.97 for a second of work, was
  set so that fighters tire as fast as before step 39. Small changes
  count: at 0.98 a fighter lasts half as long again.
- The effort penalty, 10 levels in the simulations, and every load.
- The built-in person's multi-wielding and multi-targeting: level 15,
  penalty 8.
- The bands: half a metre of reach beyond the best distance for every
  test weapon and the built-in fist, the inner band of each weapon, and
  the edge penalty of 6 levels. The results are sensitive to the inner
  band of a spear.
- Speed: 5.3 m/s for an even roll, to match a measured sprint.
- The stretch, 100 levels for ten times the speed, was picked to change
  nothing much. Should speed count for more?
- The power stretch, 40 levels for ten times the damage, was picked so
  that ten levels of strength are worth about ten of speed. It makes
  blows vary more, and the average blow 7% stronger.
- Parry and block recover in two thirds of a pace, because that is what
  they did before the pace changed meaning.
- Healing and the time to take a stance still use the rate rule, between
  two ends. Should they stretch too, so that there is one rule for "how
  fast"?
- The test bow: every number, and the arrow's penalties above all. It
  gained 11 to 13 points from 30 m in step 51.
- The penalties for hurt legs, 1.5 for a sword and the rest by guess,
  and the movement skills' 6 and 6.
- How well plate protects.
- Damage, critical damage and critical share of weapons were set for
  unarmoured fighters.

## 13. Not simulated or tested

**A20. Settings nothing uses (review).** No body type sets a recovery
time for its dodge, and nothing but tests reads the time a stance
takes. No weapon, built in or simulated, has penetration, and no body
has a damage multiplier: both are tested and never simulated.

**B24. A simulated archer has two tactics only.** They stand, or they
stand until the runner is nearer than 15 m and then back away. Others
are not simulated.

- Mixed teams are simulated for holds only since step 62. A spear and
  a dagger against one fighter are not.
- The time it takes to get into a stance is not simulated.
- No simulated fight has a skill with a recharge time, other than for
  effort, named for both moving and fighting, so step 32 is tested by
  unit tests only (review). A sword whose attack names footwork,
  against a spear, would do it.
- There is no scenario for a fighter who starts wounded in the body.
- Claims in the results of steps 19 to 21 that no test checks: reuse 0
  makes being outnumbered worse, and losing a hand costs the weapon
  (review).
- No fight-level test yet for protecting, multi targeting, a shield's
  load, or gear lasting a sensible number of fights (review).

## 14. How the fight is run

The engine has run the fight since the `Fight` was built, see
[The fight](combat-system.md#the-fight). That was a move of what the
simulator did, with no change to any fight: the whole table came out
the same. What was known to be wrong or clumsy was moved as it was,
and is listed here.

**A change of speed the fight did not make is seen late.** The fight
acts on a change of speed when it makes it: a blow, a hold let go, an
effect that runs out. A script that slows a fighter, or heals a leg
at one stroke, is not seen until the caller says that something has
changed, or the fighter's movement is next worked out, at most a step
later. Whether they can move at all is looked at each time the fight
is settled, and not in between. When the caller does say so, a
fighter with a healing leg is worked out anew once, since what healed
cannot be told from what was changed.

**A body that needs several legs is not waited for.** The rule is
that what changes smoothly with time is read when it is needed, and
the moment it crosses a limit is worked out ahead and checked when it
comes. The fight does so for a blow that lands, a target that comes
into reach, a hold that no longer reaches, an effect that slows
running out, wounds that kill, and one who cannot move getting the use
of a part back: so one who passed out comes to, and a person gets up.
One limit is left out. A body type that needs more than none of its
carrying parts to move (a horse) moves again when the use of its legs
adds up to enough, with no part coming back from nothing at that
moment. The use of a part is the least of its own and of what it
hangs on, so that time is not one sum, and it is not worked out. Such
a body is set moving the next time the fight is settled for another
reason.

**Healing of less than the stored number can show is lost.** The
damage of a part and the health of a body are stored in 32 bits. A
body that is settled twice with very little time between heals by less
than the last digit of the number, and that is rounded away, while the
time counts as healed. A part with 30 damage that heals 0.0005 a second
loses what it heals in any look a millisecond or less after the one
before. In a fight, looks are far enough apart that this is well below
noise, and the time one who is out comes to is aimed two digits past
the limit so that it cannot stall. But how much a body heals does go,
a little, by how often it is looked at. Storing the numbers in 64
bits would end it, and is a change to the stored format.

**What footwork decided stands against a change of mind, and it cost
the runner among three.** A struggle is not worked out anew before its
time is up, a step at the most, unless one of the two leaves, passes
out or is set down elsewhere. That is what keeps a hold on one who
flees from rolling footwork twice. Before, a runner among several
pursuers had the footwork rolled again each time another pursuer
became the nearest in the middle of a step, and one with better
footwork gained by it. "Flee: from three swords, 5 better footwork"
fell from 36.3% to 29.9% got away; allowing the change of pursuer
again gives 35.2%. No other row moved by more than noise. Two
oddities come with the rule:

- One who decides to flee stops attacking at once, but goes on as the
  footwork had them going, which can be towards the opponent, until
  the step is up.
- The time for which one who flees keeps the pursuer they run from
  (step 48) now only matters outside a struggle, and may no longer be
  needed: not looked into.

**Everything is made ready at every event.** Each time the fight is
settled, every fighter's kit is worked out anew and every distance is
asked several times, and the next time is found by going through every
fighter and every attack. The fight knows what an event changed and
could redo only that. A queue of its own for blows and looks was
considered and dropped: the next time is read from what the fight
remembers, which cannot go stale, and a fight is a handful of fighters.

**The order movement is worked out in is two loops with flags.**
Pairs first, then each after the one they move for, with a second pass
for those in a ring. It works and is hard to follow.

**Where a newcomer stands is asked of a function.** A fighter comes
onto the plane when the fight is settled with them aiming at somebody,
or somebody at them. Where they come in is asked of a function the
caller gives, `Fight.Enter`, because it goes by whom they are to fight
and who is there already, which is known only then. It is the one
thing in a fight that is not plain data. A record that says who is
about to come in, returned from settling like one who got clear, would
do the same with plain data.

**Holds are found by text (step 62).** The ID of a hold is built from
its type, holder and hand or item in three places, and the fight reads
which it is from what the hand holds at the time it lets go.

**Distances are compared exactly.** Two distances a rounding error
apart are told apart in some places and taken for the same in others,
see `Within`.

**Four calls are exported ahead of the server wiring.**
`Fight.Distance`, `Fight.Holding`, `Fight.Partner` and `Fight.Put` are
exported, and so far only tests call them. The server is expected to:
to tell how far apart two are, who keeps one who flees from leaving
and whom a fighter faces, and to set a fighter down at a place. Close
each that the wiring does not use.

**The fight is stored nowhere yet.** What it remembers names fighters
by ID and is plain data, and what is worked out anew each time is
kept apart from it, see [Restarts](combat-system.md#restarts). No code
stores or loads it: that comes with the server wiring. Two things are
lost by a restart as it stands, and cost little. A blow that landed in
the instant the server stopped does not lend its action to the next
blow with that weapon. And a hand that holds somebody who is out of
its reach lets go one event late, because letting go reads the attacks
that were worked out the time before.

**One who leaves without their object keeps their item holds.** A
fighter whose object is gone can be taken out of the fight, but a hold
they had with an item cannot be found without knowing the item. It
stays on the one held until its time is up. The server wiring should
take such effects off, or holds should be stored in the fight, see
"Holds are found by text".
