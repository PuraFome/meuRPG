# The play scenarios' vocabulary (H2)

The format of the play scenarios under `backend/internal/play/testdata/scenarios/`, and how the runner answers each part of it, written from the code at a8b399f3. It is the specification of `chore/h2-play-harness`; it lives only on the fork and never enters a train.

A row that needs a read, an act, an input or a rule outside this page leaves its batch.

## A play scenario

- **The file:** JSON, one file a row, in `backend/internal/play/testdata/scenarios/<family>/`, named by the key's slug. The families, one folder and one top-level test each, are `combat`, `spells`, `rules`, `creatures`, `map` and `outside-combat`.
- **Fields:** `row`, `rule`, `setup`, `before`, `act`, `dice`, `expect`, `contrast`, and `unread` and `notes` where needed. A row with several cases holds them in `cases`, each a scenario without `row`; the row's `unread` and `notes` stand beside `cases`.
- **One thing is done.** `before` is a list of steps that set the situation up, each an act of this page. `act` is the one act the rule is about. `dice` lists every die the `before` steps and the `act` roll. `expect` lists the reads taken after the `act`, with their exact values.
- **The contrast:** `{"setup": {…}, "before": […], "act": {…}, "dice": […], "expect": […], "why": "…"}`. It is the same scenario with only the rule's condition changed, so it names only the fields that differ.
  - A top-level field the contrast names replaces the scenario's whole. Inside `setup`, each key the contrast names replaces that key's whole value and the keys it does not name stay. So `party` and `creatures` are given whole when one entry changes.
  - A field set to `null` is removed, as `"armor": null` inside a `party` entry that the contrast restates.
  - The contrast carries its own `expect`. At least one read of it must differ from the case's, unless the contrast is marked `"same": true`.
  - A rule that says something does not change carries `"same": true`: the reads are equal on both sides, and the strict dice are the proof (a third d20 would be a die past the list).
- **Only the reads listed are checked.** There is no full compare of every read, as on the sheet. The dice list is checked whole (see "Strict dice").
- **Numbers:** the writer computes every number from the SRD, the setup and the dice.

A play scenario (a natural 20 is a critical hit; the forms are this page's):

```json
{
  "row": "rule:combat-attack-natural-20",
  "rule": "A natural 20 on an attack roll hits whatever the target's armor class, and the hit is critical: its damage dice are rolled twice.",
  "setup": {
    "combat": true,
    "map": {"columns": 20, "rows": 10},
    "order": ["hero", "foe"],
    "party": [{"label": "hero", "classes": [{"class": "class:fighter", "level": 1}], "race": "race:human",
      "scores": {"str": 15, "dex": 13, "con": 14, "int": 8, "wis": 12, "cha": 10},
      "choices": {"features": ["feature:fighter-fighting-style-defense"]},
      "weapons": ["equipment:longsword"], "at": [2, 2]}],
    "creatures": [{"label": "foe", "basic": {"hp": 40, "ac": 25, "speed_ft": 30,
      "attacks": [{"name": "Claw", "bonus": 4, "dice": "1d6", "damage_bonus": 2, "type": "damage-type:slashing", "range_ft": 5}]}, "at": [3, 2]}]
  },
  "act": {"attack": {"who": "hero", "target": "foe", "weapon": "equipment:longsword"}},
  "dice": ["d20:20", "d10:6", "d10:5"],
  "expect": [
    {"read": "roll", "who": "hero", "kind": "attack", "outcome": "critical_hit"},
    {"read": "damage", "target": "foe", "amount": 14},
    {"read": "hit_points", "who": "foe", "which": "current", "change": -14}
  ],
  "contrast": {"dice": ["d20:19"], "expect": [{"read": "roll", "who": "hero", "kind": "attack", "outcome": "miss"}], "why": "a natural 19 plus 5 does not reach armor class 25"}
}
```

The hero holds the longsword alone, with no shield, so the app holds it in both hands and rolls its versatile die, a d10. Defense adds nothing without armor. A critical hit rolls the d10 twice under the table's default rule. 6 + 5 + 3 is 14. The foe is a basic creature, so its damage lands at once.

## The setup

| Field | What it holds | Unnamed |
| --- | --- | --- |
| `combat` | `true`: an encounter with an initiative order. `false`: an open game session with no encounter ("Play outside a combat") | required |
| `map` | absent: a combat without a map (no squares). An object: the grid and its layers ("The map") | absent |
| `order` | the labels of every combatant, in turn order: the first one acts first. Only with `combat: true` | required with `combat: true` |
| `party` | the player's characters, a list of characters ("A character") | at least one is required |
| `creatures` | the creatures of the master, a list ("A creature"). Only with `combat: true` | none |
| `table_rules` | the table's rules that a scenario may change ("Table rules") | the SRD's defaults |
| `surprised` | labels of the combatants marked surprised before the combat begins. Only with `combat: true` | none |

- **Labels** are unique across the party and the creatures. A label is the name the combatant has in the combat, and every `who`, `target`, `mover`, `reactor`, `caster`, `ally` and `anchor` of a scenario names one. A label is at most 36 characters, and at most 30 for a bestiary creature's (a longer one makes the scenario invalid). No label is another label followed by a space and a number (`orc` beside `orc 1`): the app numbers such a label itself.
- **A scenario about a combat** names the combat's setup whole. A combat is never left half set: no combatant is added after it begins, so the setup lists everybody.
- **No spent counts on a creature.** A character's spent counts are a `party` field (below).
- **Effects have no setup field.** A lasting effect on a combatant before the act goes in `before` as an `add_effect` step. Conditions, exhaustion, hit points and spent counts are fields of the combatant.

### A character

A `party` entry is a player's character with a full sheet. Its inputs are the sheet scenarios', in the same forms and with the same defaults. What stays open differs: the sheet runner leaves every unnamed choice open, and play fills the choices the server refuses when open (see "Defaults"):

| Field | What it holds |
| --- | --- |
| `label` | the name |
| `classes`, `race`, `subrace`, `scores`, `background`, `choices`, `armor`, `shield`, `weapons`, `weapon_marks`, `item_bonuses`, `magic_items`, `feats` | as in the sheet scenarios (`backend/internal/rules/testdata/scenarios/sheet/`, read by `TestSheetScenarios`; `docs/testing.md`) |
| `at` | the square, `[column, row]`, counted from 0 at the top left. Required on a map, forbidden without one |
| `hp` | current hit points. Unnamed: the maximum |
| `temp_hp` | temporary hit points. Unnamed: 0 |
| `conditions` | condition keys the character has when the act starts, such as `condition:prone`. Unnamed: none. The keys the list takes are `condition:blinded`, `charmed`, `deafened`, `frightened`, `grappled`, `incapacitated`, `invisible`, `paralyzed`, `petrified`, `poisoned`, `prone`, `restrained`, `stunned` and `unconscious`. The 15th key, `condition:exhaustion`, is set by the `exhaustion` field and never listed here |
| `exhaustion` | the exhaustion level, 0 to 6. Unnamed: 0 |
| `spent` | counts already spent: `{"spell_slots": {"1": 2}, "pact_slots": 1, "hit_dice": {"d10": 1}, "resources": {"resource:ki": 1}}`. Unnamed: none |
| `carries` | the light the character carries, a light preset key. Needs a map. Unnamed: none. The keys, each with the radius of its bright light and how much further its dim light goes (both in feet), are `light:candle` (5, 5), `light:torch` (20, 20), `light:lamp` (15, 30), `light:hooded-lantern` (30, 30), `light:light-spell` (20, 20), `light:continual-flame` (20, 20) and `light:daylight` (60, 60) |

- **Hit points** at creation take the SRD's fixed value, as on the sheet. `hp` is a correction made when the situation is set up.
- **A weapon key is the attack key.** A character with no weapon has the unarmed strike, `attack:unarmed-strike`. A cantrip's attack key is its spell key, such as `spell:fire-bolt`.
- **Grip:** a versatile weapon's grip is derived from the gear and the style. The weapon is held in one hand when the character has a shield (with no two-handed weapon on the sheet), when another weapon is on the sheet, or when it has the Dueling style. Otherwise it is held in both hands. The attack's damage dice follow the grip: the one-handed die in one hand, the versatile die in both.
- **Every choice the class or race asks** is named in `choices` when a read can see it. A fighting style changes a number in play (attack, damage or armor class), so a scenario names it. See "Defaults" for what the runner does with the rest.
- **A multiclass character** meets SRD 5.1's multiclass prerequisites: a player's save refuses a sheet that misses them.

### A creature

A `creatures` entry is a creature of the master, in one of two forms.

| Form | Fields |
| --- | --- |
| a bestiary creature | `label`, `monster`: the creature's key, `monster:` and the SRD name in lower case with hyphens (`monster:azer`, `monster:adult-black-dragon`, `monster:zombie`), `at`, and optionally `hidden`, `side`. Its hit points are the creature's average. Every number comes from its stat block. The same `monster` key may appear in more than one entry, each with its own `label` |
| a basic creature | `label`, `basic`: all its numbers (below), `at`, and optionally `hidden`, `side` |

A `basic` object holds:

| Field | What it holds | Range |
| --- | --- | --- |
| `hp` | maximum hit points; it starts at the maximum | 1 to 9,999 |
| `ac` | armor class | 1 to 40 |
| `speed_ft` | walking speed in feet | 0 to 300 |
| `size` | `tiny`, `small`, `medium`, `large`, `huge` or `gargantuan`. Unnamed: `medium` | |
| `initiative_bonus` | the number added to its initiative d20. Unnamed: 0 | -10 to 20 |
| `attacks` | its attacks, 0 to 3 | |

An attack of a basic creature holds `name`, `bonus` (the attack bonus, -10 to 20), `dice` (the damage dice, such as `"1d8"`: 1 to 20 dice of 4, 6, 8, 10 or 12 sides), `damage_bonus` (-20 to 40), `type` (a damage type key) and `range_ft` (0 to 600, in feet); all six are required. The damage type keys are `damage-type:acid`, `bludgeoning`, `cold`, `fire`, `force`, `lightning`, `necrotic`, `piercing`, `poison`, `psychic`, `radiant`, `slashing` and `thunder`. A `range_ft` of 0 to 5 is a melee attack at 5 ft reach. Above 5 it is a ranged attack with that range, which makes no opportunity attack. A melee attack with a longer reach needs a bestiary creature.

- **A basic creature has no ability scores, no saving throw or skill bonuses, no resistances and no senses.** A check or a save it rolls is a d20 plus 0. A row that needs more uses a bestiary creature.
- **A creature starts visible to the players.** `hidden: true` makes the master's token flag on; unnamed is `false`, and the runner always sends it (the API's own default for a creature is hidden). A creature the party cannot see is also left out of a player's view by the fog (M3).
- **`side`:** `enemy` (unnamed) or `party` (an ally). It decides who may pass whom and who provokes an opportunity attack.
- **An attack is named by its key.** A basic creature's attacks are `basic:0`, `basic:1` and `basic:2`, by their place in `attacks`. A bestiary creature's attacks are `basic:<n>` too: n counts from 0 the first three attacks of its stat block, in the order the stat block lists them, that are a weapon or a spell attack with damage dice of 1 to 20 dice of 4, 6, 8, 10 or 12 sides (the azer's Warhammer is `basic:0`). An attack whose die is another (a d20, a flat number) or a fourth attack is not on the sheet and is no act of this page. A stat block's second damage type on an attack (a plus fire damage) is a second part of the same damage, rolled with it.
- **A character's own creatures** (a familiar, a summoned creature, a steed) and Wild Shape are outside this page.

### The map

`"map": {"columns": 20, "rows": 10, ...layers}`. It makes a combat on a grid (a square is 5 ft; a diagonal move costs 7.1 ft). With no `map`, the combat has no squares, no reach check and no fog.

| Key | What it holds |
| --- | --- |
| `columns`, `rows` | the grid, 4 to 200 columns and 1 to 400 rows |
| `difficult` | squares of difficult terrain, a list of `[column, row]` |
| `walls` | squares of walls: they block movement, sight and light |
| `no_pass` | squares nobody walks into that block neither sight nor light |
| `cover` | `[{"at": [c, r], "degree": "half"}]`, `degree` being `half` or `three_quarters` |
| `surface` | `[{"at": [c, r], "kind": "water"}]`, `kind` being `water` or `climbable` |
| `doors` | `[{"at": [c, r], "state": "closed"}]`, `state` being `open`, `closed`, `locked`, `barred` or `secret` |
| `light` | `{"base": "dark", "squares": [{"at": [c, r], "level": "bright"}]}`, `base` and `level` being `dark`, `dim` or `bright`. A square not painted takes the base. Unnamed `base`: `dark` |
| `lights` | light sources: `[{"at": [c, r], "bright_ft": 20, "dim_ft": 20}]`. `bright_ft` is the radius of the bright light and `dim_ft` how much further the dim light goes beyond it. Each is 0 to 120 ft in multiples of 5, not both 0 |
| `fog` | `{"on": true, "group_vision": false}`. The fog needs a grid. Unnamed: off |
| `sunlight` | `{"scope": "map"}` or `{"scope": "squares", "squares": [[c, r], …]}`. It works in a combat with no map too, where the scope is always `map`. Unnamed: none |

- **Walls and shut doors block sight and light.** A closed door blocks sight and light but not movement: a move into it opens it. A locked or secret door blocks sight, light and movement. A barred door blocks movement only.
- **`"map": "open"`** is a shorthand for a 20 by 10 grid with nothing painted and the fog off.
- **The light** is the setup's input, as the master painted it. A scenario never reads it back (M3).
- **A column** is a `cover` of `three_quarters`. A combatant cannot enter it or stand on it. A move whose line crosses a wall, a column or a squeeze between two of them is refused `move_blocked`. An attack across a column is not blocked: it gives the target three-quarters cover (+5 armor class). A wall on the line of an attack is total cover, and the attack is refused `target_cover_total`.

### Combat on or off

- **`combat: true`** starts an encounter. The runner starts it, sets every combatant's initiative so that the turns fall in `order`, and begins it. The first of `order` is on turn when the `before` steps start. A combatant acts only on its turn, so a `before` step that is an `end_turn` of the combatants before it is how a scenario reaches a later turn.
- **`combat: false`** opens a game session with no encounter and no map. Only the acts outside a combat apply.
- **Initiative is the runner's.** The runner queues the creatures' initiative d20s itself, then sets each combatant's initiative with a typed face. The scenario's `dice` never holds an initiative die. A scenario cannot ask for an initiative roll as its act.
- **A halfling's initiative face of 1** opens a held roll (a question about Lucky) instead of setting the initiative. The runner picks faces that avoid it.
- **`order`:** each combatant's total is its face plus its bonus. The runner picks the faces. An order the modifiers make impossible with faces 1 to 20 (totals that cannot be distinct and falling) is a setup error the runner reports, so the writer picks an order the bonuses allow.

### Table rules

`table_rules` changes the table's rules for the scenario; a rule it does not name keeps the SRD's default.

| Key | Members |
| --- | --- |
| `critical` | `doubled_dice` (the default: every damage die is rolled twice) or `max_plus_roll` (the dice count as their maximum, plus one normal roll of them) |
| `death_saves` | `visible_to_all` (the default) or `owner_and_master` |
| `enemy_reactions` | `only_when_possible` (the default) or `always` |
| `hidden_area_hits` | `reveal` (the default), `keep_hidden` or `ask` |
| `feats_allowed` | `true` or `false` (the default) |
| `show_save_dc` | `true` or `false` (the default) |

### Defaults

- **The sheet scenarios' defaults hold** for scores (15, 14, 13, 12, 10, 8), the background (Acolyte) and hit points (fixed).
- **Stay open, because the server accepts them open:** skills, expertise, cantrips, spells known and prepared, and the languages and tools a race, trait, background or feature lets the player pick. An open one adds nothing to the sheet. A scenario names every one a read can see (a cast needs its spell named).
- **Filled by the runner, because the server refuses a sheet that leaves them open:** every other choice the class or race asks. A scenario names one when a read can see what it changes; a choice it leaves unnamed takes the default below.
- **The rule of a default.** The choices are taken in the order the sheet lists them: first the race's, then the background's, then the feats' (these have no class), then each class in the order of `classes`, a level before the next and, within a level, the class's own before its subclass's. For each choice with picks missing, the runner takes the first option, in the order the choice lists its options, that has no reason against it (no unmet prerequisite, not already taken), takes no free text and is not already picked. It repeats until no choice is open, because a pick can open another.
- **The order of the options** is the content's own order for the feature, which the table below gives for each choice; the invocations' order is written out after it. A favored enemy's type and its language, a bonus cantrip and every spell pick go by the Portuguese name without accents.
- **The defaults, and what each changes:**

| Choice | Default | What it changes |
| --- | --- | --- |
| a fighter's fighting style | `feature:fighter-fighting-style-archery` | +2 to attack rolls with ranged weapons |
| a champion's additional style | the first style not already taken: archery, or defense when archery is taken | as the style |
| a paladin's style | `feature:fighting-style-defense` | +1 armor class while wearing armor |
| a ranger's style | `feature:ranger-fighting-style-archery` | +2 to attack rolls with ranged weapons |
| a favored enemy's type, and its language | `creature-type:aberration`, `language:abyssal` | advantage on the checks the feature names, against that type |
| a favored terrain | `terrain:arctic` | checks in that terrain |
| the Circle of the Land's land | `feature:circle-of-the-land-arctic` | the circle's spells |
| the dragonborn's draconic ancestry | `trait:draconic-ancestry-black` (the first of the ten: black, blue, brass, bronze, copper, gold, green, red, silver, white) | the breath weapon's damage type and the draconic resistance: acid |
| the draconic sorcerer's dragon ancestor | `feature:dragon-ancestor-black---acid-damage` (the first of the ten, in the same colour order) | no number: the app shows a reminder only. With Elemental Affinity the reminder names acid |
| a hunter's prey | `feature:hunters-prey-colossus-slayer` | nothing, unless the attack names the `colossus-slayer` extra ("Extras" below): then a d8 is added to a weapon hit on a target below its maximum hit points, once a turn |
| defensive tactics, multiattack, superior defense | `feature:defensive-tactics-escape-the-horde`, `feature:multiattack-volley`, `feature:superior-hunters-defense-evasion` | Evasion for a ranger of the Hunter subclass at level 15 or higher: against a spell with a Dexterity save that halves the damage, a passed save takes none and a failed one takes half. That changes `damage` of such a cast. The other two change no read |
| the warlock's boon | `feature:pact-of-the-chain` | the familiar |
| the warlock's invocations | the first ones, in the content's order, whose prerequisites hold, as many as the level knows (the table after this one) | Agonizing Blast adds the Charisma modifier to Eldritch Blast damage, which changes `damage`. Devil's Sight lets the warlock see in darkness up to 120 ft, which changes `sees` on a dark map. Devil's Sight is in the default list at the 4th place without Eldritch Blast and the 5th place with it. The other defaults change no read |
| the warlock's Mystic Arcanum, one spell for each level of 6th to 9th (warlock levels 11, 13, 15 and 17) | the first spell of that level on the warlock's list: `spell:eyebite`, `spell:finger-of-death`, `spell:dominate-monster`, `spell:imprisonment` | a spell the character casts once after a long rest |
| the Book of Ancient Secrets' two rituals (only when the scenario names that invocation and the tome pact) | `spell:alarm`, `spell:comprehend-languages` | two rituals the character knows |
| the wizard's Spell Mastery (level 18): a 1st-level and a 2nd-level spell | the wizard spell of that level the scenario names in `spells_known`. The scenario names exactly one wizard spell of each of the two levels; otherwise a row at that level leaves its batch | a spell cast at its lowest level with no slot |
| the wizard's Signature Spells (level 20): two 3rd-level spells | the two 3rd-level wizard spells the scenario names in `spells_known`. The scenario names exactly two wizard spells of the 3rd level; otherwise a row at that level leaves its batch | spells cast once a rest with no slot |
| the sorcerer's metamagic | level 3: `feature:metamagic-careful-spell` and `feature:metamagic-distant-spell`; level 10: `feature:metamagic-empowered-spell`; level 17: `feature:metamagic-extended-spell` | what a cast may spend points on |
| the half-elf's two +1 | strength and dexterity | the scores |
| the high elf's bonus cantrip | `spell:true-strike` | a cantrip the character knows |
| the Land druid's bonus cantrip | `spell:shillelagh` | a cantrip the character knows |
| the warlock's tome cantrips (only when the scenario names the tome pact) | `spell:true-strike`, `spell:shillelagh`, `spell:sacred-flame` | cantrips the character knows |

- **The warlock's invocations.** The content lists them in this order, each as `feature:eldritch-invocation-<name>`: `agonizing-blast`, `armor-of-shadows`, `beast-speech`, `beguiling-influence`, `book-of-ancient-secrets`, `devils-sight`, `eldritch-sight`, `eldritch-spear`, `eyes-of-the-rune-keeper`, `fiendish-vigor`, `gaze-of-two-minds`, `mask-of-many-faces`, `misty-visions`, `repelling-blast`, `thief-of-five-fates`, `voice-of-the-chain-master`, `mire-the-mind`, `one-with-shadows`, `sign-of-ill-omen`, `thirsting-blade`, `bewitching-whispers`, `dreadful-word`, `sculptor-of-flesh`, `ascendant-step`, `minions-of-chaos`, `otherworldly-leap`, `whispers-of-the-grave`, `lifedrinker`, `chains-of-carceri`, `master-of-myriad-forms`, `visions-of-distant-realms`, `witch-sight`. Agonizing Blast, Eldritch Spear and Repelling Blast need the eldritch blast cantrip named. The Book of Ancient Secrets needs the tome pact, Voice of the Chain Master the chain pact. A pact the runner fills by default does not unlock them: a scenario that names a pact names its invocations too.
- **The invocations by warlock level**, with no pact named. A warlock knows 2 invocations at levels 2 to 4, 3 at 5 and 6, 4 at 7 and 8, 5 at 9 to 11, 6 at 12 to 14, 7 at 15 to 17 and 8 at 18 to 20. The default takes the first ones of this list, as many as the level knows:

| Eldritch blast named | Invocations, first to eighth |
| --- | --- |
| yes | `agonizing-blast`, `armor-of-shadows`, `beast-speech`, `beguiling-influence`, `devils-sight`, `eldritch-sight`, `eldritch-spear`, `eyes-of-the-rune-keeper` |
| no | `armor-of-shadows`, `beast-speech`, `beguiling-influence`, `devils-sight`, `eldritch-sight`, `eyes-of-the-rune-keeper`, `fiendish-vigor`, `gaze-of-two-minds` |

- **A choice this page cannot name** (a favored enemy, a terrain, the half-elf's +1, a bonus cantrip, the tome cantrips, the Mystic Arcanum, the Book's rituals, Spell Mastery and Signature Spells) always takes its default. For Spell Mastery and Signature Spells the default depends on the spells the scenario names, as their rows say. A row that needs another value leaves its batch.
- **A subclass** left unnamed is none.
- **The campaign** is a new one with its master, one player for each character, and the SRD's table rules. Every player rolls in the app.

## Strict dice

- **Where strictness starts.** It covers the `before` steps and the `act`. The runner's own setup (the creatures' initiative d20s, set again by typed faces) is not on the list.
- **The dice list.** Each die is named with its sides (`"d20:20"`), in the order the act rolls it. A die asked with other sides, a die past the list or a die left over fails the scenario. A roll the engine makes beyond what this page lists is a die past the list.
- **Every die is rolled in the app.** The runner gives the engine the faces of the list, in order, as the scripted roller's. A player's choice of physical dice is outside this page.
- **The order of the dice of each act:**

| Act | Dice, in order |
| --- | --- |
| attack | the attack's d20; with advantage or disadvantage, the two d20 in the order rolled (the higher counts with advantage). Then the dice an effect adds to the roll, in the order the effects were added (Bless's d4). Then, on a hit and only then, the damage: the parts in the order the part list gives them, each part's dice one after another. A part's dice are doubled on a critical hit under the default rule |
| the parts of a hit | the weapon first (a reroll of a 1 or a 2 by Great Weapon Fighting is made after all the weapon's dice, in order of the dice), then the extras the player may mark, then the automatic lines (Rage), then a power attack's part, then the damage a stat block adds after its first part, then maneuvers, then the damage the table's features and a spell's hit effect add |
| a creature's second damage type | one part of its own, rolled right after the weapon part; its dice double on a critical hit |
| stand up, a standard action that rolls nothing, a master's step | none |
| `move` | none, unless the combatant enters or crosses a square of a spell zone that catches creatures when they move (M4). Then, for each zone that catches it, the saving throw d20 of the creature caught (two with a mode), then the zone's damage dice (the damage is halved when the save is passed) |
| Second Wind and an action that rolls | its dice |
| Hide | the Dexterity (Stealth) check's d20 (two with advantage or disadvantage) |
| death save | one d20 |
| `end_turn` | none, unless the turn that starts has a creature with a spent Recharge action: it rolls one d6 for each such action, in the order of its stat block, at the start of its turn. A spell zone or a lasting effect that acts at a turn's edge rolls its own dice then (a trigger's damage dice) |
| a spent hit die | the die of the sides spent; then, when a bard's Song of Rest applies, the song's die |
| a cast with one target | a spell with an attack roll: the attack's d20 (two with advantage or disadvantage). A spell with a saving throw: the target's save d20 (two with a mode), then the dice an effect adds to a save (Bless's d4), in the order the effects were added. After the cast, the damage: one damage roll for each damage the cast opened (a spell with two damage types opens two), its dice in the order the part list gives them. A cast with several targets leaves its batch ("Outside this page") |
| `dawn` | each item that regains charges at dawn rolls its regain dice, one item after another: the characters in order, and each character's items in the order of its sheet |
| `roll_last_charge` | one d20. Only on a 20, and only for an item that gives charges back on a 20: the item's regain dice |
| `use_consumable` | a healing potion rolls its healing dice. Any other consumable rolls nothing |
| `cast` and `confirm_cast` outside a combat | a healing spell that has dice, or a spell that gives temporary hit points with dice (False Life): the spell's dice, rolled once for the whole cast. A spell whose casting takes time rolls them at `confirm_cast`, not at `cast`. Any other spell rolls nothing |
| `rest`, `spend_charges`, `arcane_recovery`, `natural_recovery`, `inspire`, `attune`, and the master's steps outside a combat | none (a rest rolls only for a rest rule of table content, which a scenario of this page never has) |

## The acts

Each act is `{"<act>": {…}}`. A scenario's `before` is a list of acts; its `act` is one.

- **Who calls.** An act of a player's character is made as that character's player, with the character's own limits (its turn, its economy, its reach). An act of a creature, and every master's step, is made as the master. The master's call skips the limits of a player's character (the attacks of an Attack action among them), so an act of a character is never made as the master.
- **The chain of an act** runs whole, as the app does it. Damage to a creature lands at once. Damage to a player's character waits for the master, so the attack act includes that step (the master's applying of the damage).
- **Prompts.** A prompt an act opens (a reaction such as Shield, an opportunity offer, a held roll such as Lucky or Bardic Inspiration) is declined unless a step answers it.

### In a combat

| Act | Inputs | What it does |
| --- | --- | --- |
| `attack` | `who`, `target`, `weapon` (an attack key); optionally `as_reaction` (an opportunity attack), `answers_offer` (the mover's label: the attack answers the offer that mover's move made to `who`; it implies `as_reaction`), `extras` (the damage extras to mark, below), `roll_mode` (`normal`, `advantage` or `disadvantage`) and `reason` (the reason for a `roll_mode` that is not the app's own: 1 to 120 characters on one line) | the attack roll; on a hit, the damage roll and its landing. A cantrip's attack is an `attack` with the spell key. A character may roll with disadvantage freely; a mode better than the app's own is refused with `roll_mode_needs_approval`. A creature's attack, made as the master, takes any mode |
| `cast` | `who`, `spell`, `slot` (`{"level": 1}` or `{"level": 1, "pact": true}`; none for a cantrip), `targets` (each a label, or `{"label": "foe", "darts": 2}`), `origin` (`[c, r]`) for an area | the spell's cast, then the damage roll and landing for each hit. `darts` is for Magic Missile (the darts this target gets, at least 1) and Scorching Ray (the rays this target gets; none counts as one) |
| `move` | `who`, `to` (`[c, r]`; none for a high jump); optionally `jump`: `long`, or `high` with `height_dft` (the height in tenths of a foot) | a walk, a long jump to a square, or a high jump, which stays on its square and costs its height in movement, as the character's player, paying its way. An opportunity offer it makes is declined |
| `place` | `who`, `to` | the master puts a combatant on a square: free, out of turn, never provoking |
| `stand_up` | `who` | "Levantar-se": the Prone combatant stands up |
| `action` | `who`, `key`: `standard:dash`, `standard:disengage` or `standard:dodge`, or a feature action key: `feature:second-wind`, `feature:cunning-action:dash`, `feature:cunning-action:disengage`, `feature:step-of-the-wind:dash`, `feature:step-of-the-wind:disengage` or `feature:patient-defense`. A row that needs another feature action leaves its batch | a standard or feature action that spends the economy. `standard:search` and `standard:use-an-object` are accepted too and spend the action and do nothing else |
| `hide` | `who`; optionally `key`: `feature:cunning-action:hide`, the rogue's Cunning Action (a bonus action). Unnamed: the Hide action | the Dexterity (Stealth) check; the master then applies it (the hider is hidden from every creature that does not notice it) |
| `help` | `who`, `kind`: `check` or `attack`, with `ally` and `task` for a check or `target` for an attack. A `task` is `skill:<name>` (`skill:perception`, `skill:sleight-of-hand`) or `ability:<ability>` (`ability:str` to `ability:cha`), never a saving throw; the helper must be able to attempt it alone | the Help action |
| `ready` | `who`, `trigger` (text, 1 to 200 characters), `kind`: `attack`, `spell`, `move` or `other`, and `action`, `target`, `spell`, `slot` as the kind needs: for `attack`, `action` is an attack key (a cantrip's attack key is refused: a cantrip is readied as a `spell`); for `other`, a standard action's key other than attack, cast a spell, ready, hide, help, dash and disengage (`standard:dodge`, `standard:search`, `standard:use-an-object`); for `spell`, `spell` and `slot` (`{"level": n}`; none for a cantrip); `target` is the creature the trigger names, if any | a readied action |
| `fire_readied`, `cancel_readied` | `who` | releases or cancels the combatant's waiting readied action |
| `end_turn` | `who` | ends the combatant's part of the turn |
| `death_save` | `who` | a death save of a player's character at 0 hit points; the master may roll it |

- **Extras.** The `extras` of an attack is the whole choice of the damage extras the player marks: `"sneak-attack"`, `"hunters-mark"`, `"colossus-slayer"` or `{"key": "divine-smite", "slot": {"level": 1}}` (a Divine Smite also rolls an extra d8 with it, which counts only against an undead or a fiend). An extra the app would mark by itself (Hunter's Mark, Colossus Slayer, a Sneak Attack that is available) is rolled only when `extras` names it. Unnamed `extras`: none.

The master's steps, in a combat:

| Step | Inputs | What it does |
| --- | --- | --- |
| `adjust_hit_points` | `who` (a creature), one of `damage`, `heal`, `set`; optionally `temp`: the new temporary hit points, 0 to 999, set after the change | the master's change of a creature's hit points. A character's are `adjust_vitals` |
| `adjust_vitals` | `who` (a character), any of `hp`, `temp_hp`, `spent` | the master's correction of a character's vitals |
| `apply_damage` | `target`, optionally `amount` | applies a rolled damage that waits (a character's), the rolled amount or the master's number |
| `discard_damage` | `target` | drops a pending damage |
| `set_conditions` | `who`, `conditions` (the whole new list of condition keys) | the combatant's conditions; the list replaces the old one |
| `set_exhaustion` | `who`, `level` | the exhaustion level |
| `add_effect` | `targets`, `key` (a condition key, a spell key from the effect catalog or `effect:web-fire`), optionally `caster`, and `duration`, one of the forms below. Unnamed: the effect's own default | a lasting effect. The catalog's spell keys are `spell:bless`, `bane`, `haste`, `mage-armor`, `shield-of-faith`, `pass-without-trace`, `longstrider`, `guidance`, `resistance`, `enhance-ability`, `heroism`, `hold-person`, `faerie-fire`, `hideous-laughter`, `web`, `acid-arrow` and `vicious-mockery`. The only effect key is `effect:web-fire`; every other effect of the content is refused to the master. The duration forms, in a combat: `{"kind": "rounds", "rounds": 10}` (1 to 600 rounds, counted to the start of the turn of the `anchor`, a label; unnamed: the caster, or each target itself when there is no caster); `{"kind": "until_start_of_turn_of", "anchor": "<label>"}` and `{"kind": "until_end_of_turn_of", "anchor": "<label>"}` (the anchor is required); `{"kind": "concentration"}`, `{"kind": "until_dismissed"}` and `{"kind": "long_rest"}`. Outside a combat the effect is on characters and has no caster: `{"kind": "rounds", "seconds": 600}` (1 second to 24 hours of game time), `{"kind": "until_dismissed"}` and `{"kind": "long_rest"}` |
| `end_effect` | `key` and `targets` | ends a lasting effect |
| `set_door` | `at`, `state` (`open`, `closed`, `locked`, `barred`, `secret`, or `none` to clear) | paints the door's square; the master's way to open or lock a door |
| `set_hidden` | `who`, `hidden` | the master's token flag of a creature |
| `set_cover` | `who`, `degree` (`none`, `half`, `three_quarters`, `total`) | the master's manual cover mark |
| `offer_opportunity` | `mover`, `reactor` | an opportunity offer by hand; answered by `decline_opportunity`, `skip_opportunity` or an `attack` with `as_reaction` |
| `decline_opportunity`, `skip_opportunity` | `mover`, `reactor`: the offer the mover's move made to the reactor | answers that offer: the reactor's player declines it, the master skips it |
| `reveal_hider` | `who` | ends a combatant's hiding |
| `confirm_death` | `who` | the master's word that a character with three failed death saves is dead |
| `set_side` | `who`, `side` | `enemy` or `party` |
| `undo` | | takes back the last action |

### Outside a combat

| Act | Inputs | What it does |
| --- | --- | --- |
| `cast` | `who`, `spell`, `slot` (as in a combat), `targets` (labels of characters), `as_ritual` (`true`: a ritual, with no slot), optionally `label` (a name for this cast, needed only when a later `confirm_cast` names it) | a cast with no combat; a spell whose casting takes time waits for `confirm_cast` |
| `confirm_cast` | `cast`: the `label` of the earlier cast | the casting time has passed |
| `rest` | `kind`: `short` or `long`; optionally, for a long rest, `hit_dice` (the dice a long rest gives back: `{"<label>": {"d10": 1}}`; unnamed: the largest dice first), `without_food` (`true`: the table had no food or drink, so exhaustion stays) and `restore_dawn` (`true`: the dawn that ends the rest also restores the party's items' charges, as `dawn` does) | the master's rest for the whole party |
| `spend_hit_die` | `who`, `sides` (the die's sides: 6 for a d6, 8, 10 or 12) | one hit die of the character on a short rest |
| `arcane_recovery`, `natural_recovery` | `who`, `slots` (`{"1": 1}`) | the slots recovered after a short rest |
| `dawn` | | the party's items regain charges |
| `spend_charges` | `who`, `item` (the item's key as the `magic_items` setup names it, `item:<key>`), `amount` (at least 1) | charges of a magic item spent |
| `roll_last_charge` | `who`, `item` | the d20 of an item whose last charge is spent |
| `use_consumable` | `who`, `item`, optionally `target` (the character that receives the effect; unnamed: `who`) | a consumable on the sheet used up |
| `inspire` | `who` (the bard), `target` | a bard gives Bardic Inspiration outside a combat |
| `advance_time` | `seconds` (1 second to 24 hours) | game time passes: timed effects run out |
| `add_effect`, `end_effect`, `set_exhaustion`, `adjust_vitals`, `attune` | as above, with `add_effect` on characters and with no `caster`; `attune` takes `who`, `item`, `attuned` | the master's steps |

## The action's result

The result of an act is `accepted`, or `refused` with a reason, never the Portuguese text. The reason is the name of the refusal's member, without its prefix and in lower case: `attacks_used`, `not_prone`, `too_far`. An attack made after the Attack action's attacks are all spent, with no bonus action attack available, is refused `attacks_used` when the character has more than one attack per action, and `action_used` when it has one. A cantrip's attack made once the action is spent is refused `action_used`. The refusal names one of these sets, whichever service sent it:

| The set of reasons | Acts that use it |
| --- | --- |
| combat refusals | every act of a combat: attack, cast, move, stand up, actions, end turn, the master's steps, and the refusals of Hide and Help for the turn (not your turn, action used, bonus action used) |
| contest refusals | `hide`, `help`, `reveal_hider`, and the master's surprise step |
| casting refusals | `cast` and `confirm_cast` outside a combat (a cast in a beast form is refused with a combat refusal) |
| resource refusals | `rest`, `spend_hit_die`, `arcane_recovery`, `natural_recovery`, `inspire` |
| charges refusals | `dawn`, `spend_charges`, `roll_last_charge`, `use_consumable` |
| character refusals | `attune` |
| session refusals | any act with no open session |

- **A move is refused with a combat refusal.** The refusals of a square (`wall`, `enemy`, `occupied`, `too_costly`, `no_room_to_drag`) are no result: they are what M2 reads.
- **A refusal with no reason set** (the call is invalid, not blocked: a standard action that has its own call, a creature's hit points adjusted on a character) is `refused` with the Connect code's name in lower case as the reason. The codes an act of this page meets are `invalid_argument`, `permission_denied`, `not_found`, `failed_precondition` and `aborted` (an `end_turn` of a combatant whose part of the turn is not the one running).
- **A move whose first square is a locked door** is refused with `door_locked`. **A move that reaches a locked door later on its line** is accepted and stops before it: M1 reads where it stopped and N3 the door.
- **A move that provokes is accepted.** The mover's turn then waits for the offer's answer, which the runner declines.
- **The members of each enum** are in "The closed sets".

## The reads

A read names itself, its selectors, and then what it checks: `"value": …`, `"change": n` for a number's change over the act (after minus before), or the named fields of the read's own row (`roll`, `damage`, `hit_die`). A read takes the value the app returns after the act. The test never adds a value up, so a read is never written for a value that exists only as a sum of several (see `damage` with `type`). Every combatant is named by its `label`. Distances are in tenths of a foot (`dft`: 5 ft is 50) wherever the engine holds them so.

### Combat: P1 to P5

| Id | Read | Selectors | Value |
| --- | --- | --- | --- |
| P1 | `hit_points` | `who`; `which`: `current`, `max` or `temporary` | a number; `change` is allowed |
| P1 | `defeated` | `who` | `true` or `false`: a creature out of the fight at 0 hit points. A character at 0 is read by `state` (N2) |
| P2 | `conditions` | `who` | the combatant's condition keys, sorted, a list. It holds `condition:exhaustion` while the exhaustion level is above 0 |
| P2 | `condition_source` | `who`, `condition` | `{"from": "<label of the source combatant>", "ends": "start_of_turn" or "end_of_turn", "of": "<label>"}`; absent for a condition set by hand |
| P2 | `exhaustion` | `who` | the level, 0 to 6 |
| P3 | `effects` | `who` | a list of `{"source": "<key>", "caster": "<label>", "duration": "<kind>", "rounds_left": n, "conditions": […]}`, sorted by `source`. `duration` is one of `rounds`, `until_start_of_turn_of`, `until_end_of_turn_of`, `concentration`, `until_dismissed`, `long_rest` |
| P3 | `concentration` | `who` | the spell key the combatant concentrates on, or `""` |
| P4 | `roll` | `who`, `kind`, optionally `index` (the Nth roll of that kind the act made, from 0; unnamed: 0; no `index` for `initiative`, which no act rolls) | `faces` (the dice's faces, in the order rolled), `modifier`, `total`, `mode`, `outcome` as the kind has them (below) |
| P4 | `damage` | `target`, optionally `type` (a damage type key) | `rolled` (all the dice and the flat numbers, before resistance), `amount` (what the target takes after resistance, vulnerability and immunity). With `type`: that damage type's own `rolled` (its dice alone), `flat` (its fixed number) and the `step` it went through, one of `resistance`, `vulnerability`, `immunity` or `reduction` with `before` and `after`, or no `step` when none applied. A damage of one part (a basic creature's hit, a weapon hit with nothing added) has one damage type: its `type` read gives that part, and a `type` the damage does not hold is read as `absent` (`"absent": true`). A `type` read is written only for a damage type that exactly one part holds. When two parts hold the same type (a weapon hit with Sneak Attack, Hunter's Mark, Colossus Slayer or a raging barbarian's Rage bonus, all of which take the weapon's type), the scenario reads `damage` without `type` |
| P5 | `result` | none | `"accepted"`, or `"refused"` with `"reason": "<member>"` |

The `roll` reads, by kind:

| `kind` | `outcome` | `mode` | What `who` and the roll are |
| --- | --- | --- | --- |
| `attack` | `hit`, `critical_hit` or `miss` | `normal`, `advantage` or `disadvantage` | the attacker's d20: `faces` has one die, or two when the mode is not normal |
| `saving_throw` | `saved` or `failed`, with `dc` | as above | the target's save against a spell; `who` is the target |
| `ability_check` | none (the total is the read) | as above | the Dexterity (Stealth) check of a Hide |
| `initiative` | none | none | the combatant's initiative bonus: a scenario reads `modifier` only, for any `who` and with no `index`. The face and the total are the runner's pick from `order`, so a scenario never reads them |
| `death_save` | `success`, `failure`, `critical_failure` or `revived` | none | the character's death save d20, with `successes` and `failures` counted after it |

- **Damage is read as the master reads it.** A player who does not own the target gets the damage as rolled, with no steps, so the runner reads every `damage` as the master. That holds for a creature's damage and a character's alike.
- **A saving throw read** exists for a spell's target. The saves a lasting effect asks and the concentration save are outside this page until a row names them.
- **The attack's mode** is the mode the roll had. It is read from the attack's own response, not from the log: the log lists a mode only when someone changed it.

### Map: M1 to M4

| Id | Read | Selectors | Value |
| --- | --- | --- | --- |
| M1 | `position` | `who` | `[column, row]` |
| M1 | `movement` | `who`; `which`: `used`, `left` or `speed` (the speed this turn, doubled after the Dash action, of the surface the combatant stands on: on the floor its walking speed, or its fly speed for a flier; in water its swim speed; on a climbable surface its climb speed; its walking speed where it has no swim or climb speed) | dft |
| M1 | `speed` | `who`; `kind`: `walk`, `fly`, `swim`, `climb` or `burrow` | feet |
| M2 | `terrain` | `at` | `{"difficult": bool, "wall": bool, "no_pass": bool, "cover": "none"/"half"/"three_quarters", "surface": "floor"/"water"/"climbable", "door": a member of the doors' set}` |
| M2 | `move_cost` | `who`, `to` | `{"cost": dft, "path": dft, "swim": dft, "climb": dft, "crawl": dft, "left_after": dft}` for a square it can reach, or `{"refused": "wall"/"enemy"/"occupied"/"too_costly"/"no_room_to_drag"}` for a square inside its circle it cannot |
| M3 | `sees` | `who` (a character), `target` (a creature) | `true` when the creature is in the encounter as `who`'s player receives it, `false` when it is absent |
| M4 | `zone` | `spell`, optionally `owner` | `{"shape": "cone"/"cube"/"cylinder"/"line"/"sphere", "size_ft": n, "squares": [[c, r], …], "occupants": [labels]}`; absent when there is no such zone |

- **M3 reads whether a character sees a creature.** Nothing reads whether a creature sees a character: a player's characters are never left out of a view. The light at a cell is the setup's, never a read.
- **Move cost** is the length of the straight line (50 for a square straight on, 71 for a diagonal one), plus 50 for each square of difficult terrain or holding another creature, plus the swim, climb and crawl extras the line adds. A square the combatant cannot reach with its movement is `too_costly`.

### Creatures: C1 and C2

| Id | Read | Selectors | Value |
| --- | --- | --- | --- |
| C1 | `creature` | `monster` (a key); `which`: `armor_class`, `hit_points`, `speed` (with `kind`), `sense` (with `key`: `darkvision`, `blindsight`, `tremorsense` or `truesight`; giving feet), `saving_throw` (with `ability`: `str`, `dex`, `con`, `int`, `wis` or `cha`), `skill` (with `key`, such as `skill:stealth`), `resistances`, `immunities`, `vulnerabilities` (lists of damage type keys), `condition_immunities` (a list of condition keys) or `attack` (with `name`: `bonus`, `damage` as the stat block's dice, `type`) | as the app derives the stat block |
| C2 | the creature's traits in combat | through P1 to P5 and M1 to M4 | |

- **C1 is the stat block as the app returns it.** For a basic creature, the setup is the stat block.
- **A trait that changes a roll or a number** (a creature's weapon dealing extra damage) is read by P4 as the damage parts of the hit.

### The numbers: N1 to N5

| Id | Read | Selectors | Value |
| --- | --- | --- | --- |
| N1 | `count` | `who`; `count`: `spell_slots:<1-9>`, `pact_slots`, `resource:<key>`, `hit_dice:d<N>`, `legendary_actions`, `legendary_resistance`, `charges:<item key>`, `quantity:<item key>`, `ammunition:<key>` or `coins:<copper, silver, electrum, gold, platinum>`; `which`: `left` or `total` | a number. A burn time has no read |
| N2 | `state` | `who` | `unhurt`, `hurt`, `badly_hurt`, `defeated`, `down`, `dying`, `stable` or `dead` |
| N2 | `death_saves` | `who`; `which`: `successes` or `failures` | 0 to 3 |
| N3 | `door` | `at` | `none`, `open`, `closed`, `locked`, `barred` or `secret`, as the master sees it |
| N4 | `hidden` | `who` | `true` when the combatant is hidden from at least one creature after a Hide. It is not the master's token flag, which is the `hidden` field of a creature in the setup |
| N5 | `armor_class` | `who` (the target of the attack), `which`: `compared`; optionally `index` (the Nth attack against it in the act, from 0) | the armor class the attack's total was compared with, a number. It is the master's read: a player never gets it |
| N5 | `economy` | `who`; `which`: `action`, `bonus_action`, `reaction` or `object_interaction` | `true` when it is used this turn |
| N5 | `attacks_left` | `who` | the attacks left in its Attack action this turn (all of them while the action is free, the rest after the first attack, 0 when something else spent the action) |

- **N2 `state` for a creature** is the state word of its hit points: `unhurt` (full), `hurt` (above half), `badly_hurt` (half or fewer), `defeated` (0).
- **N2 `state` for a character** is `down` at 0 hit points while it rolls death saves, `stable` after three successes, `dying` after three failures until the master confirms (read as the master), and `dead` once confirmed.
- **N1 on a character's sheet** (items, coins, ammunition) is the sheet's own count. `charges` is the item's charges left, `quantity` its quantity.
- **The keys of N1 `count`.** `resource:<key>` is a resource of the character's class or race, as `spent` names it: `resource:action_surge`, `arcane_recovery`, `bardic_inspiration`, `breath_weapon`, `channel_divinity`, `cleansing_touch`, `dark_ones_own_luck`, `divine_sense`, `hurl_through_hell`, `indomitable`, `infernal_legacy`, `ki`, `lay_on_hands`, `natural_recovery`, `rage`, `relentless_endurance`, `second_wind`, `sorcery_points`, `stroke_of_luck`, `wholeness_of_body` and `wild_shape`. `charges:<item key>` and `quantity:<item key>` take the item's key as the setup or `spend_charges` names it. `ammunition:<key>` takes the ammunition's catalog key, such as `ammunition:equipment:arrow`.
- **N5 `armor_class`** is the number the attack's roll line carries as the master reads it. It includes the target's cover: the target's armor class, plus its armor class bonuses and the bonuses of its effects, plus 2 for half cover or 5 for three-quarters cover on the line between the attacker and the target.
- **N2 `state` of a character with hit points above 0** is unset: a scenario does not read it then.

### The closed sets

- **Combat refusals** (the members, lower case): `encounter_already_open`, `no_current_map`, `map_has_no_grid`, `not_in_setup`, `not_active`, `encounter_ended`, `initiative_missing`, `initiative_already_set`, `wrong_dice_mode`, `not_your_turn`, `not_placed`, `too_far`, `square_occupied`, `player_in_combat`, `action_used`, `target_out_of_reach`, `target_defeated`, `pending_damage`, `damage_already_rolled`, `damage_not_rolled`, `damage_resolved`, `nothing_to_undo`, `combatant_down`, `reaction_pending`, `no_slot`, `bonus_action_used`, `reaction_used`, `attacks_used`, `death_save_due`, `death_save_not_due`, `not_dying`, `not_awaiting_reaction`, `no_uses`, `not_ended`, `move_blocked`, `enemy_in_the_way`, `target_cover_total`, `casting_time_too_long`, `summon_choice_invalid`, `summon_needs_initiative`, `creature_cannot_attack`, `summon_in_combat`, `too_many_combatants`, `opportunity_pending`, `hidden_reveal_pending`, `trap_not_on_map`, `trap_not_armed`, `trap_search_not_now`, `search_needs_two_dice`, `wild_shape_beast_not_allowed`, `already_in_wild_shape`, `not_in_wild_shape`, `wild_shape_no_spells`, `familiar_sight_blocked`, `door_locked`, `theatre_only`, `needs_a_map`, `theatre_has_no_map`, `no_opportunity`, `already_used_this_turn`, `bonus_action_spell_limit`, `attack_action_first`, `wall_on_square`, `target_dead`, `no_free_square`, `concentration_save_pending`, `not_your_turn_to_answer`, `reaction_needs_roll`, `roll_mode_needs_approval`, `roll_mode_request_pending`, `roll_mode_request_closed`, `rage_end_pending`, `rage_end_not_pending`, `raging_cannot_cast`, `not_raging`, `extra_not_available`, `damage_part_not_removable`, `reckless_too_late`, `character_reserved`, `cannot_act`, `extra_action_unavailable`, `not_prone`, `cannot_stand_up`, `frenzy_unavailable`, `no_melee_hit`, `teleport_too_far`, `destination_unavailable`, `destination_required`, `channel_divinity_target`, `channel_divinity_too_much`, `armor_not_proficient`, `reaction_already_answered`, `creature_action_unavailable`, `state_already_on`, `state_not_on`, `legendary_own_turn`, `legendary_none_left`, `legendary_option_unknown`, `legendary_wrong_kind`, `legendary_unavailable`, `legendary_resistance_none_left`, `legendary_resistance_unavailable`, `creature_action_recharging`, `creature_action_no_uses_left`, `wall_placement_required`, `undo_target_changed`, `armor_in_combat`, `feature_target`, `feature_choice`, `wild_shape_ended`, `ready_trigger`, `ready_action`, `ready_spell_time`, `ready_own_turn`, `already_mounted`, `mount_taken`, `not_a_mount`, `mount_too_small`, `mount_too_far`, `mount_move_used`, `mounted`, `no_room_to_dismount`, `mount_action_limited`, `mount_save_pending`, `ammunition_empty`, `target_not_adjacent`, `item_gone`, `ready_spell_not_releasable`.
- **Contest refusals:** `target_too_big`, `not_awaiting`, `contest_open`, `not_grappled`, `push_blocked`, `no_room_to_drag`, `surprised`, `not_available`, `not_an_ally`, `task_not_available`, `hide_not_pending`, `group_check_open`, `group_check_closed`, `not_in_group_check`, `already_answered`, `combat_begun`, `not_hidden`, `no_free_hand`.
- **Casting refusals:** `in_combat`, `cast_in_progress`, `no_slot`, `target_wears_armor`, `cast_not_going`, `cast_not_active`, `target_out_of_reach`, `class_cannot_ritual`, `not_a_ritual`, `armor_not_proficient`, `no_uses`.
- **Resource refusals:** `combat_open`, `no_hit_dice_left`, `not_enough_points`, `slot_level_too_high`, `no_free_slot`, `sorcery_points_full`, `sorcery_points_over`, `no_uses_left`, `target_refused`, `not_available`, `inspiration_pending`, `no_short_rest`, `slot_not_expended`, `over_allowance`, `song_of_rest_face_needed`, `lucky_pending`, `player_first`, `indomitable_pending`, `stroke_of_luck_pending`, `reroll_pending`.
- **Charges refusals:** `regain_face_needed`, `combat_running`, `already_recovered`.
- **Character refusals:** `sheet_locked`, `character_dead`, `living_character_exists`, `story_locked`, `not_pending`, `awaiting_approval`, `cannot_level_up`, `dice_forced_physical`, `dice_forced_in_app`, `creature_in_combat`, `creature_limit`, `hit_points_average_only`, `archived_content`, `table_content_stays`, `switched_off_content`, `not_reserved`, `claim_link_used`, `not_claimed`, `character_in_combat`, `claim_own_link`, `reserved`, `no_changes_requested`, `not_dead`, `attunement_limit`, `attunement_restricted`, `attunement_needs_rest`, `attunement_same_item`, `charges_not_enough`, `item_destroyed`, `item_no_charges`.
- **Session refusals:** `no_open_session`, `session_already_open`, `session_not_ended`.
- **Square refusals** (M2 only): `wall`, `enemy`, `occupied`, `too_costly`, `no_room_to_drag`.
- **Attack outcomes:** `hit`, `critical_hit`, `miss`. **Roll modes:** `normal`, `advantage`, `disadvantage`.
- **Damage steps:** `resistance`, `vulnerability`, `immunity`, `reduction`.
- **Combatant states:** `unhurt`, `hurt`, `badly_hurt`, `defeated`, `down`, `dying`, `stable`, `dead`.
- **Death save outcomes:** `success`, `failure`, `critical_failure`, `revived`.
- **Doors:** `none`, `open`, `closed`, `locked`, `barred`, `secret`.
- **Cover degrees:** `none`, `half`, `three_quarters`, `total`.
- **Effect durations:** `rounds`, `until_start_of_turn_of`, `until_end_of_turn_of`, `concentration`, `until_dismissed`, `long_rest`.
- **Creature sizes:** `tiny`, `small`, `medium`, `large`, `huge`, `gargantuan`.
- **The standard actions' keys:** `standard:attack`, `cast-a-spell`, `dash`, `disengage`, `dodge`, `help`, `hide`, `ready`, `search` and `use-an-object`. `dash`, `disengage` and `dodge` are acts of `action`; `hide`, `help` and `ready` have their own acts; the others are the attack and cast acts.

## Play outside a combat

`"combat": false` sets up an open game session with no encounter. The acts are the second table of "The acts". The reads are:

| Id | Read | Source |
| --- | --- | --- |
| P1 | `hit_points` of a character | the character's vitals: current, maximum and temporary hit points |
| P2 | `exhaustion`; `conditions` through the effects | the character's vitals and the effects on it. A condition outside a combat is read as the effect that carries it: `effects` with `source` the condition's key |
| P3 | `effects` | the character's effects: `source` (the key the master added), `seconds_left` (game time left; absent for one that lasts until dismissed) and `concentration` |
| P4 | `hit_die` | the act's own roll: a spent hit die (`face`, the Constitution modifier and the hit points regained) |
| P5 | `result` | the act's result |
| N1 | `count` | the vitals: spell slots, pact slots, resources, hit dice; the sheet's items, coins and ammunition |

- **A rest** gives back what the SRD says each kind restores, for the whole party. Its answer lists the vitals of every character it touched.
- **A hit die** spent heals the die's roll plus the Constitution modifier, up to the maximum. The act's own roll is the P4 read `{"read": "hit_die", "who": …, "face": n, "constitution_modifier": n, "healed": n}` (and, when a bard's Song of Rest applies, `song_of_rest_sides` and `song_of_rest_face`).
- **A short rest** is needed before `arcane_recovery` and `natural_recovery` (`no_short_rest` otherwise), and no combat may be open for a rest (`combat_open`).

## The three seed rows

Each row a writer gets comes with its family folder; for these three: the family, the acts and reads each may use, and the setup facts the rule text does not give. The writer works out every value from the rule text, the setup and the dice.

**`feature:barbarian-extra-attack`:** a second attack in the same Attack action.

- Family: `combat`.
- Acts: `attack`, in `before` and as the `act`.
- Reads: `result`, `attacks_left`, `economy`.
- Setup facts: `combat: true` with the barbarian first in `order`. The barbarian holds one melee weapon that is not light, in the case and in the contrast: two light weapons give an attack of the bonus action, which a row about the Attack action's attacks avoids. The setup has a map; the target is a basic creature `at` a square next to the barbarian's, with enough hit points that no attack drops it.

**`rule:combat-prone-stand-up`:** standing up from prone costs movement.

- Family: `map`.
- Acts: `stand_up`.
- Reads: `conditions`, `movement`, `result`.
- Setup facts: a character with `conditions: ["condition:prone"]`, first in `order`, `combat: true`. The speed is the walking speed on the character's sheet (a barbarian's Fast Movement adds to it). The setup has a map, and the character is `at` a square of it.

**`monster-trait:heated-weapons`:** a creature's weapon hit deals extra fire damage.

- Family: `creatures`.
- Acts: `attack`, made by the creature.
- Reads: `roll`, `damage` (with and without `type`).
- Setup facts: a bestiary creature with the trait, `monster:azer`, first in `order`. `combat: true`. The setup has a map, and the azer is `at` a square next to a character or a basic creature. The azer's attack is `basic:0`, its Warhammer.

## Outside this page

A row that needs one of these leaves its batch:

- a cast with several targets, and a spell that reads hit points (Sleep, Color Spray, the Power Words, Spare the Dying, Heal);
- an initiative roll as the act, advantage on initiative, and a halfling's Lucky answered;
- the opportunity offers beyond the Disengage case (the offer the master makes by hand and the engine refuses, read by P5), and the forced-move and teleport cases;
- the grapple and the shove (the contest calls were not traced);
- a character's creatures, a steed and a mount, Wild Shape, a summoned creature, Familiar Sight;
- a spell's lasting effect's saving throws, a concentration save, a counterspell, a reaction window other than declined;
- traps, puzzles, scenes and their checks (no act of this page opens a scene), a lasting effect that rolls while game time passes, a `place` onto a square of a spell zone, the table screen;
- physical dice;
- an item used in a combat (a charge spent, a potion drunk): the item acts of "Outside a combat" refuse or spend the economy differently in a combat;
- a burn time, an item's loss after its last charge, and a steed's creature type, Intelligence and language.

## For the runner (not given to the writer)

The writer gets the sections before this one; the runner implements the whole page. Where this page and any older description of the play harness differ, this page holds.

**The runner:** `TestPlayScenarios…`, in `backend/internal/play/`, one top-level test for each family folder, each spread by test-name hash. It needs the test database. It builds on `newHarness` (`harness_test.go:200`), which serves the campaigns, characters and play services through the API's real HTTP stack, and on the fog cave's `mapsService` (`combat_fog_test.go:54`), which `newHarness` does not wire (it leaves terrain, fog and doors unset). It does not use the fixture characters of `combat_actions_test.go` (`hero` :58, `npc` :91). `h.clients` wraps the characters client in `choicetest.Interceptor` (`harness_test.go:315`), which fills open choices of every player's character create and every update (`platform/choicetest/choicetest.go:36-50`): the runner builds its own characters client without it (`charactersv1connect.NewCharacterServiceClient(c, url)` on the same transport), so an open choice fails with `CHOICES_MISSING` unless the runner filled it. H1's runner is `rules/sheetscenarios_test.go`; the shared format is `platform/scenariotest` (`scenariotest.go:67`, the `Setup` of a sheet character; `Class`, `Choices`, `Expect` :27-111).

**The strict roller.** `scriptedRoller` (`harness_test.go:468`) gives the faces queued and `min(10, sides)` when none is left (`:487-497`). H2 makes it strict: it records the sides asked, fails on other sides, on a die past the list and on a die left over. The runner queues the creatures' initiative d20s by itself, one for each NPC copy that `StartEncounter` rolls (`combat_join.go:290`, `rollInitiative` :393), and their values do not matter because `SubmitInitiative` sets them again. The characters service has a roller of its own, `dicetest.New()` (`harness_test.go:219`), not `h.roller`: it rolls a rest hook's heal dice (`characters/rests.go:260-262`), a level-up hit die (`levelup.go:730`) and 4d6 ability scores (`abilityscores.go:398`). H2 makes it strict too, on the same list, so a die rolled there is never unseen. The `rest` act reaches the rest hook (`planRestWith(…, s.rollHookDice)`, `characters/rests.go:392`), which rolls only for a rest hook of table content: with SRD content no die is rolled there.

**The campaign.** `h.newUser` (:293), `h.newCampaign` (:336), `user.start` (:382, `StartGameSession`, `play/rpc.go:33`). A character is created with `CreateCharacter` (`characters/rpc.go:45`) as its player; a basic creature as the master with kind `CHARACTER_KIND_MINION` and a `BasicSheet`. The server refuses a player's sheet with an open choice group (`CHOICES_MISSING`, `characters/choices.go:264`, :606; `refuseChoices` :275 checks only a player's own save, and `ChoiceProblems` counts only a choice with picks missing that is not `Advisory`, `rules/choicegroups.go:312-322`, :353). Skills, expertise, cantrips, spells and the advisory language and tool picks are not choice groups or are advisory, so they stay open. The runner fills the rest ("Defaults") before it creates the sheet, and leaves every choice marked `advisory` open (`Choice.advisory`, `characters.proto:3989`).

**The defaults.** The runner loops as `choicetest.fill` does (`choicetest.go:54-74`, at most `maxRounds` = 12, :31): `PreviewChoices` (`characters.proto:746`), then for each choice with `missing` above 0 and `advisory` false (`PreviewChoices` returns the advisory language and tool picks with `missing` above 0, and `choicetest.take` would fill them, `choicetest.go:78-98`; the runner skips them), in the order of `groups` and `choices`, the options in the order of `Choice.options`, taking the first with no `reason_pt`, no `needs_text`, not already picked and not in `feature_choice_keys` (`take`, :78-98; `rank` :100, which puts the combat-number options last, is not used). The groups come sorted by class index, level and origin (`rules/choicegroups.go:450`, `sortedGroups` :526). The options come in the feature's data order (`rules/choicegroups_pools.go:209-226`, `srd51/data/features.json`); a race's abilities in the order of its `from` list (`choicegroups_sources.go:89-93`: strength, dexterity, constitution, intelligence, wisdom); a favored enemy's types and languages by `foldPT` of their Portuguese names (`choicegroups_sources.go:219-220` for the types, :243 for the languages; `foldPT` `abilities.go:517`), a terrain in `choices.json` order (:262); spells by `foldPT` of the Portuguese name (`spellOptions`, :333-356; the bonus cantrip :271, the tome's :358). A round takes every choice from one preview (`choicetest.go:61-71`), so a pact boon taken in a round does not unlock an invocation in the same round. The invocations: `invocations` (`choicegroups_sources.go:170`) asks `invocationsKnown` picks of the options in the data order of `srd51/data/features.json:1684-1717` (the first 16 have no level prerequisite, then the others in the order the page's writer part lists). Their prerequisites are `invocationPrerequisites` (`choicegroups_pools.go:361`: the warlock's level, a cantrip the sheet knows, the pact boon on the sheet, `pactBoon` :421), from `invocation_prerequisites` of `srd51/effects/choices.json`. The numbers known are the corrected ones of `srd51/effects/corrections.json:6-33` (2 at levels 2 to 4, 3 at 5 and 6, 4 at 7 and 8, 5 at 9 to 11, 6 at 12 to 14, 7 at 15 to 17, 8 at 18 to 20), not the snapshot's `levels.json`. The Mystic Arcanum is `arcanum` (:394: the spells of the level on the warlock's list, `onWarlockList` :417), the Book's rituals `bookRituals` (:377: 1st-level ritual spells of any class), Spell Mastery `spellMastery` (:434) and Signature Spells `signatureSpells` (:448), whose options are the wizard spells of the level among `SpellsKnown` (`spellbookSpells` :458). The metamagic is `feature:metamagic-1`, `-2` and `-3` (`features.json:2429`; `options_choose` 2, 1 and 1 at sorcerer levels 3, 10 and 17): `take` skips an option appended in the same round, so the later choices take the next. The values in the page's tables are what that rule gives for the content at a8b399f3 (names from `srd51/effects/names_pt.json` under `names`).

| Setup field | Where it goes (a8b399f3) |
| --- | --- |
| `classes`, `race`, `subrace`, `scores`, `background`, `choices`, `armor`, `shield`, `weapons`, `weapon_marks`, `item_bonuses`, `magic_items`, `feats` | `FullSheet` (`characters.proto:1733` for `SheetMagicItem`; `ClassLevel` :1982): `classes`, `race_key`, `subrace_key`, `base_scores`, `background_key`, `feature_choice_keys`/`skill_proficiency_keys`/…, `armor_key`, `shield`, `weapon_keys`, `weapon_marks`, `item_bonuses`, `magic_items`, `feat_keys`. The sheet runner's mapping (`rules/sheetscenarios_test.go:29`) is the same. A weapon key is the attack key |
| a basic creature | `BasicSheet` (`characters.proto:2094`) and `BasicAttack` (:2152): `hit_points_max`, `armor_class`, `speed_ft`, `initiative_bonus`, `size`, `attacks`. Its attacks get the keys `basic:<i>` (`characters/combatturn.go:157`); it has no saves, skills or abilities (`combatturn.go:133-143` reads them from its monster key only). `range_ft` 5 or less is a melee attack (`combatturn.go:160`); a reach above 5 is recovered only from a stat block (`:162-167`), so a basic attack above 5 is a ranged one, and an opportunity attack must be melee (`combat_attack.go:434-435`). It joins as a `Participant` (`combat.proto:3388`, `count` 1) of a `CHARACTER_KIND_MINION` character whose name is the scenario's label. The label goes through `copyLabels` (`combat_rules.go:181-212`, via `participantLabels`, `combat_join.go:219-228`): a single copy is numbered when another label is that name followed by a space and a number (`isNumberedCopy` :167-174), so `orc` joining after `orc 1` becomes `orc 2`; a label is cut at 36 characters (`maxLabelLength` 40 minus 4) |
| a bestiary creature | `StartEncounterRequest.monsters` (`combat.proto:3422`, `MonsterGroup.creature_key` :3433, `name` = the label) with `monster_hit_points` AVERAGE (:3424) and `monsters_hidden` (:3426); or `AddMonsters` (`combat_monsters.go:79`). `MonsterHitPoints` is at `combat.proto:4032`. A name the scenario gives goes through `names.Clean(name, maxMonsterName)` (`combat_monsters.go:220-223`, `maxMonsterName` :33), which refuses one over 30 characters with `invalid_argument` (`platform/names/names.go:82-84`); only the default Portuguese name, which the runner never sends, is cut at 30 (`combat_monsters.go:217-218`). The name then goes through `copyLabels` too. `StartEncounter` refuses a second group with the same creature (`combat_monsters.go:336-337`, `combat.proto:3419-3421`): the runner sends the first entry of each `monster` key in the start's `monsters` and each further entry of that key with `AddMonsters` (`combat_monsters.go:79`, allowed while the combat is in SETUP: `combat.proto:686`), each with its own label and `count` 1 |
| `hidden` of a creature | `Participant.hidden` (`combat.proto:3396`) or `monsters_hidden` (:3426): unset means hidden (:3394-3396), so the runner always sends it. `monsters_hidden` is one flag for every group of the start (`combat_monsters.go:305`, `planMonsters` :239): bestiary creatures with different `hidden` values start with one flag and the runner sets the others with `SetCombatantHidden` after the start. The fixture reveals with `SetCombatantHidden(false)` (`combat_actions_test.go:204-209`; `combat_setup.go:432`) |
| `side` | `SetCombatantSide` (`combat_move.go:1373`) |
| `combat: true` | `StartEncounter` (`combat_start.go:51`, `combat.proto:166`), `SubmitInitiative` (`combat_setup.go:39`, `d20_face` `combat.proto:3496`), `BeginCombat` (`combat_setup.go:351`). The mode is GRID with a `map` and THEATRE without (`StartEncounterRequest.mode`, `combat.proto:3414`). Initiative is the face plus the combatant's bonus (`combat_setup.go:104-151`); a tie of totals is one joint turn, so the runner picks distinct totals. `SetInitiativeOrder` is not used |
| `combat: false` | `StartGameSession` only. No map, no encounter |
| `map` | the harness inserts a gallery image and a map row (`combat_test.go:47`; `combat_move_test.go:131` with a size). The rows follow the image's proportions (`grid.RowsFor`, `rules/grid/grid.go:35`: `(columns * height + width/2) / width`), so an image of 50 px a square gives exact columns and rows. `SetCurrentMap` (`play/onscreen.go:43`) before the start. The layers go through `PaintMapCells` (`maps/layers.go:149`; `PaintMapCellsRequest` :1937 of `maps.proto`; `MapLayer` `maps.proto:825`: terrain 1, wall 2, cover 3 (0 none, 1 half, 2 three-quarters), light 4 (`LightLevel` :878: dark 1, dim 2, bright 3), doors 5 (`DoorState` :857), no pass 6, surface 7). `SetMapFog` (`maps/layers.go:660`) carries `fog.on` (`fog_enabled`), `light.base` (`base_light`, `maps.proto:2031`; unset is DARK, `maps.proto:994-995`) and `fog.group_vision` (`group_vision` :2033). `SetCarriedLight` (`maps/carriedlight.go:26`). A light source is `CreateMapPoint` kind LIGHT with `LightSpec` (`maps.proto:1207`). `SetSunlight` (`combat.proto:666`) |
| `at` | `MoveCombatant` with `forced: true` (`combat.proto:3585`), as the master, in SETUP before `BeginCombat` (the fixtures place in SETUP, `combat_actions_test.go:186`; a master's move spends no movement, a forced one provokes nothing). `SetCarriedLight` needs the character to have a token on the map (`maps.proto:780-790`: `not_found` without one), so for `carries` the runner first calls `placeToken` (`combat_test.go:70`) at the character's own `at` square (`atBP`, `combat_fog_test.go:46`), as the fog cave puts Toren's token on his combatant's square (`combat_fog_test.go:116-118`). A combat move does not move the token (the token takes the combatant's square only when the combat ends: `moveTokensToTheirSquares`, `play/combat.go:202`, through `SetTokenPositions`, `maps/sessionmaps.go:386`), so the token stays on the `at` square through the scenario |
| `hp`, `temp_hp`, `spent`, `exhaustion` of a character (the vitals' resource keys are bare, `ki`; the runner drops the `resource:` prefix, as `rules/sheetreads_test.go:138` adds it) | `AdjustCharacterVitals` (`play/vitals.go:72`, `play.proto:2125`: `hit_points_current` :2132, `hit_points_temporary`, `spell_slots_used`, `pact_slots_used`, `hit_dice_used_by_die`, `resources_used`). It needs the vitals' `expected_revision` (:2168): read `GetLiveSession` first (`play/live.go:99`). Exhaustion: `SetExhaustion` (`play/lasting_exhaustion.go:37`) |
| `conditions` of a combatant | `SetCombatantConditions` (`play/combat_conditions.go:40`, `combat.proto:6053`, `ConditionList` :6046): the whole list replaces the combatant's conditions, each a plain condition key with no source and no duration (so `condition_source` is absent). It needs an encounter, so with `combat: false` the runner calls `AddCharacterEffect` instead (`play/lasting_effects_charadd.go:107`), once with every character that has the condition, the key as `catalog_key` and `duration_kind` UNTIL_DISMISSED |
| `table_rules` | `GetTableRules` (`campaigns/tablerules.go:253`) then `SetTableRules` (:381) with the whole `TableRules` (`campaigns.proto:668`): it replaces all of it |
| `surprised` | `SetSurprised` (`play/combat_surprise.go:138`), before `BeginCombat` |

**The order of the setup.** For `combat: true`:

1. `h.newUser`, `h.newCampaign`, `user.start`.
2. `SetTableRules`, when the scenario names `table_rules`.
3. `CreateCharacter` for each party character as its player, and for each basic creature as the master.
4. The map: the image and map row, `PaintMapCells`, `SetMapFog`, the light points, then `SetCurrentMap`. With no `map`, none of these.
5. `StartEncounter`, with the basic creatures and the first entry of each bestiary key. The runner lists the party's characters in `participants` too: a start that names no player's character brings the whole party (`play/combat_join.go:52-56`), and a start with no participants and no monsters is `invalid_argument` "participants must list who fights" (`combat_join.go:77-79`), which is what a setup with no creature would send. `AddMonsters` for each further entry of a bestiary key. Each creature that joins, at the start or by `AddMonsters`, rolls its initiative d20 in the app (`addParticipants`, `combat_monsters.go:179`; `joinRow` and `npcRow`, `combat_join.go:262`, :283), so the runner queues one d20 for each before the call.
6. In SETUP, before the initiatives, in this order (the conditions, side, sunlight and surprise calls need only that the combat has not ended: `combat_conditions.go:89`, `combat_move.go:1402`, `combat_sunlight.go:46`, `combat_surprise.go:179`): `SetCombatantHidden` and `SetCombatantSide` where they differ from the start, `SetCombatantConditions`, `SetSurprised`, `SetSunlight`, `AdjustCharacterVitals` and `SetExhaustion` (after a `GetLiveSession` read for the revision), `placeToken` and `SetCarriedLight`.
7. `SubmitInitiative` for each combatant, then `MoveCombatant` with `forced: true` for each `at`.
8. `BeginCombat`.

For `combat: false`, steps 1 to 3, then `AdjustCharacterVitals`, `SetExhaustion` and, for each character's `conditions`, `AddCharacterEffect`.

### The acts

| Act | The call (a8b399f3) |
| --- | --- |
| `attack` | `RollAttack` (`combat_attack.go:134`, `RollAttackRequest` `combat.proto:4527`; `roll_in_app` :4540, `attack_key` :4533, `as_reaction`, `opportunity_offer_id`, `roll_mode` :4574 for `roll_mode`, `mode_reason` :4575 for `reason`), then `RollDamage` (`combat_damage.go:84`, `combat.proto:4966`) on `RollAttackResponse.pending_damage` (:4943) when it is set, then `ApplyPendingDamage` (`combat_apply_damage.go:83`) when `PendingDamage.status` is `ROLLED` (a character's target). `RollDamage` always carries `selected_extras` (:4987) and `extras_chosen` true (:4989): the runner sends the scenario's `extras` list, empty when it is absent. With no choice sent the app marks by itself Hunter's Mark, Colossus Slayer and an available Sneak Attack (`combat_parts.go:680-685`, `rules/combat/extras.go:236-250`), so an extra is rolled only when the scenario names it. A `SelectedExtra` has `key` and, for `divine-smite`, `slot_level` and `pact` (`combat_rolls.proto:315`); the keys are `sneak-attack`, `divine-smite`, `hunters-mark` and `colossus-slayer` (`extras.go:19-26`). A held roll or a reaction prompt is declined (`AnswerHeldRoll` `held_rpc.go:137`, a false `reroll`/`use`/`cut`; `DeclineReaction` `combat_reactions.go:451`) |
| `cast` | `CastSpell` (`combat_spells.go:270`, `CastSpellRequest` `combat.proto:5268`: `spell_key` :5275, `slot` :5277, `targets` :5280, `origin` :5321; a `SpellTarget` (:5251) is `combatant_id` and `darts` :5257), then `RollDamage` on each `SpellCast.pending_damages` (:5878); an area spell's damage is one roll for the cast (`RollDamageResponse.cast_pending_damages`). A cast with several targets loops them in request order (`combat_spells.go:306`) and is outside the page |
| `move` | `MoveCombatant` (`combat_move.go:401`; `jump` `combat.proto:3577`, `jump_height_dft` :3580, and `col`, `row` ignored for a high jump :3573); each offer it makes (`Encounter.opportunity_offers` :2394) is declined with `DeclineOpportunity` (`combat_opportunity.go:303`) |
| `stand_up` | `StandUp` (`combat_standup.go:74`; the cost `standUpCostDFt` :52, the refusals `standUpCostOf` :173) |
| `action` | `TakeAction` (`combat_take_action.go:115`; `standard:dash`, `disengage`, `dodge` :33-35). It refuses `standard:hide`/`help` with `INVALID_ARGUMENT` (:323) and `standard:ready` (:236) |
| `use_feature` | not an act of this page: `UseFeature` (`play/features.go:83`) takes a feature action that declares a `use` (`rules/featureuse.go:44-149`, `ActionOption.via_use_feature`), which only table content does, and no SRD feature has one (no `use` in `srd51/effects/*.json`) |
| `hide` | `Hide` (`combat_hide.go:77`, `contests.proto:359`: `roll` a `CheckRollInput` with `roll_in_app`), then `ResolveHide` (`combat_hide.go:398`, `contests.proto:389`) with `refuse: false` and no `sees_clearly_ids` |
| `help` | `Help` (`combat_help.go:158`; `HelpRequest.task_key` `contests.proto:435`, checked by `mustBeATask` `combat_help.go:336`: `skill:` or `ability:` and a key `SceneCheckName` knows, `rules/progression.go:194`) |
| `ready` | `ReadyAction` (`ready.go:114`, `ready.proto:47`; `action_key` `ready.proto:91`: an attack key for ATTACK, a standard action's key for OTHER; `slot_level` for a SPELL, no pact), `FireReadied`, `CancelReadied` |
| `end_turn` | `EndTurn` (`combat.go:37`) with `expected_combatant_id` |
| `death_save`, `confirm_death` | `RollDeathSave` (`combat_death.go:79`, `roll_in_app` `combat.proto:5992`), `ConfirmDeath` (`combat_death.go:314`) |
| `adjust_hit_points` | `AdjustCombatantHitPoints` (`combat_hit_points.go:82`; refuses a player's character) |
| `adjust_vitals` | `AdjustCharacterVitals` (above) |
| `apply_damage`, `discard_damage` | `ApplyPendingDamage`, `DiscardPendingDamage` (`combat_apply_damage.go:412`) |
| `set_conditions`, `set_exhaustion` | above |
| `add_effect`, `end_effect` | `AddLastingEffect` (`lasting_effects_rpc.go:128`; `duration` is an `EffectDurationChoice`, `lasting_effects_service.proto:152`: `rounds` 1 to 600, `anchor_combatant_id` the label's combatant, required for the two `until_*` kinds, `lastingDurationOf` `lasting_effects_rpc.go:38`; `catalog_key`; the master's own effects are the one key of kind "master" in `srd51/effects/combat_effects.json`, `effect:web-fire`: `masterEffectOfCatalog` refuses any other key without a `condition:` or `spell:` prefix with `invalid_argument` (`lasting_effects_add.go:74-80`, :24-25); the six "feature" effects and the three "spell" effects of its `effects` are refused. The spell keys are those `AddLastingEffect` accepts, the `spells` of that file (`CombatSpellEffect`, `rules/combateffects.go:970-980`), 17 of them: not the 15 that `ListLastingEffects` lists (`lasting_effects_table.go:24`), which has no `spell:acid-arrow` and no `spell:vicious-mockery`), `EndLastingEffect`. Outside a combat `AddCharacterEffect` (`lasting_effects_charadd.go:107`; `duration_kind` and `seconds`, 1 second to 24 hours, `lasting_effects_service.proto:396-398`; no caster) and, for `end_effect`, `EndLastingEffect` with an empty `encounter_id` and scope THIS (`lasting_effects_rpc.go:726`, `endCharacterEffect` `lasting_effects_chars.go:141`), once for each target, with the effect id that `AddCharacterEffect` returned for that character and key (or that `ListCharacterEffects` lists under the key) |
| `set_door` | `PaintMapCells` with layer `MAP_LAYER_DOORS` and a `DoorState` value (0 clears) |
| `set_hidden`, `set_cover`, `set_side`, `offer_opportunity`, `skip_opportunity`, `reveal_hider`, `undo` | `SetCombatantHidden`, `SetCombatantCover` (`combat_move.go:1440`), `SetCombatantSide`, `OfferOpportunity` (`combat_theatre.go:304`), `SkipOpportunity` (`combat_opportunity.go:319`), `RevealHider` (`combat_hide_reveal.go:22`), `UndoLastAction` |
| `place` | `MoveCombatant` with `forced: true` |
| outside a combat | `CastSpellOutsideCombat` (`play/casting.go:313`; the runner keeps the cast id of the response under the act's `label`), `ConfirmCastTimePassed` (`casting_end.go:157`, `cast_id`), `TakeRest` (`resources.go:318`, `TakeRestRequest` `resources.proto:449`: `hit_dice_choices` :456, `without_food_or_drink` :459, `restore_dawn` :463), `SpendHitDice` (`resources.go:596`, `faces` `resources.proto:481`, `roll_in_app` `resources.proto:486`), `UseArcaneRecovery` / `UseNaturalRecovery` (`resources_slot_recovery.go:129`, :149), `Dawn` (`dawn.go:81`), `SpendCharges` (`charges.go:292`), `RollLastCharge` (:397), `UseConsumable` (`consumables.go:59`), each by the `entry_id` of the sheet's `SheetMagicItem` whose key is the act's `item` (`charges.proto:159`, :173, :264; `UseConsumableRequest.target_character_id` :266), `GiveBardicInspirationOutside` (`inspiration_outside.go:52`), `AdvanceGameTime` (`lasting_effects_time.go:30`), `SetAttunement` (`characters/attunement.go:243`: the owner needs the window a rest opens, the master does not) |

**Who calls.** `RollAttack` by the master skips a player's character's economy (`combat_attack.go:443`, `checkEconomy`; the master's branch :450 returns `f.routineLeft()`), and `routineLeft` (:463) limits only an NPC's Multiattack. So the runner calls an act of a character with that character's player's client and an act of a creature with the master's. The default campaign dice mode is `players_choose` (`backend/migrations/00036_add_campaigns_dice_mode.sql:15`), which lets a player roll in the app: `mustRollThisWay` (`combat_rollmode.go:562`) binds a player only to a mode the master forced.

### The reads

| Read | The code that answers it (a8b399f3) |
| --- | --- |
| P1 `hit_points`, `defeated`; N2 `state`; N2 `death_saves`; M1 `position`, `movement`, `speed`; N5 `economy`; P2 `conditions`, `condition_source`, `exhaustion`; P3 `effects`, `concentration`; N1 `legendary_*` | `GetEncounter` as the master (`combat_view.go:897`; `viewFor` :743), `Combatant` (`combat.proto:2931`): `hit_points_current` :2988, `hit_points_max` :2989, `hit_points_temporary` :2990, `defeated` :2992, `state` :2983, `death_successes` :2998, `death_failures` :2999, `col` :2964, `row` :2965, `speed_ft` :2970, `movement_used_dft` :3059, `movement_left_dft` :3060, `speed_dft` :3058, `speed_fly_ft` :3068, `speed_swim_ft` :3221, `speed_climb_ft` :3222, `speed_burrow_ft` :3223, `action_used` :2978, `bonus_action_used` :2979, `reaction_used` :2980, `object_interaction_used` :3217, `conditions` :3004 (it holds `condition:exhaustion` while the level is above 0, `play/lasting_effects.go:448-456`), `condition_sources` :3152 (`ConditionSource` `combat_rolls.proto:390`), `exhaustion_level` :3167, `effects` :3161 (`LastingEffect` `lasting_effects.proto:187`: `source_key` :198, `caster_id` :202, `duration_kind` :210, `rounds_left` :213, `condition_keys` :207), `concentration_spell` :3005, `legendary` :3185 (`LegendaryState` :3342). A character's hit points are in the master's copy (:2984-2987). The condition keys are the `condition:` keys (`combat_contests_core.go:79`, `condProne`) |
| P1, N1 outside a combat | `GetLiveSession` (`live.go:99`, `play.proto:1336`): `CharacterVitals` (:1409): `hit_points_current` :1419, `hit_points_max`, `hit_points_temporary`, `spell_slots` :1426 (`SpellSlotUsage` :1576: `total`, `used`), `pact_slots` :1428 (`PactSlotUsage` :1590), `hit_dice_total` :1433, `hit_dice_used` :1436, `hit_dice_used_by_die` :1468, `resources` :1447 (`ResourceUsage` :1562: `total`, `used`), `exhaustion_level` :1472 |
| P3 outside a combat | `ListCharacterEffects` (`lasting_effects_chars.go:27`): `CharacterEffect` (`lasting_effects.proto:437`): `source_key` :442, `seconds_left` :446, `concentration`. Its `condition_names_pt` is Portuguese only: a condition is read by its `source_key` |
| P4 `roll` attack | `RollAttackResponse.roll` (`combat.proto:4940`): `AttackRoll` (:4640): `d20` :4645 (`DiceRoll` :4099: `faces` :4106, `modifier` :4108, `total` :4110, `counted_index` :4128), `outcome` :4646, `mode` :4669 (the master and the attacker's player only). The log carries the same roll (`CombatLogEntry.attack_roll` :6415, `ListCombatLog` `combat_log.go:176`) and `CombatLogModeChange` (:6330, :6498) only when the mode was changed |
| P4 `roll` spell attack, saving throw | `CastSpellResponse.cast` (:5824): `SpellCast.targets` (:5871): `SpellTargetResult` (:5677): `attack_roll` :5684, `outcome` :5682, `attack_mode` :5704, `save` :5686 (`SaveResult` :5644: `outcome` :5645, `roll` :5649, `dc` :5654, `mode` :5659) |
| P4 `roll` ability check | `Hide`'s `HideAttemptView.roll` (`contest_types.proto:457`): `CheckRoll` (:105): `faces`, `modifier`, `total` :114, `mode` (`RollModeKind` :84) |
| P4 `roll` initiative | `Combatant.initiative` (:2949), `initiative_face` (:2953), `initiative_bonus` |
| P4 `roll` death save | `RollDeathSaveResponse.death_save` (:6024): `DeathSave` (:5999): `roll` :6002, `outcome` :6003, successes and failures |
| P4 `damage` | `ListCombatLog` as the master (`combat_log.go:176`): the entry of the damage roll, `CombatLogEntry.damage` (`combat.proto:6417`; `CombatLogDamage` :6916): `roll` :6921 (`DiceRoll` :4099: `total` is `rolled`), `amount` :6924 (after the steps), `damage_type_key` :6925, `parts` :6960 (`DamagePartRoll` `combat_rolls.proto:284`: `part_key` :285, `faces` :290, `flat` :291, `sum` :293, the dice alone, `damage_type_key` :298) and `steps` :6961 (`DamageStep` `combat_rolls.proto:179`: `kind` :180, `before` :186, `after` :187, `damage_type_key` :188; dressed for the master at `combat_log_rolls.go:143-153`). The damage the attacker's own `RollDamageResponse.pending_damage` (`combat.proto:5001`, `PendingDamage` :4202) gives a player who does not own the target is the damage as rolled with no steps (`combat_parts.go:1434-1443`), so it is not read. A one-part damage has no `parts`: a basic creature's hit, or a weapon hit with no extra, no automatic line and no rerolling style (`buildParts` returns nil, `combat_parts.go:295-297`; one roll at `combat_damage.go:354-374`). Its `type` read is answered from `roll` (`rolled` its faces' sum, `flat` the modifier), `damage_type_key` and `steps`, and a `type` other than `damage_type_key` is `absent`. A `type` read of a type that two parts hold (a weapon hit with Sneak Attack, Hunter's Mark, Colossus Slayer or the Rage line, each a part of the weapon's type: `fromExtra`, `combat_parts.go:445-452`) is not defined here: the writer is told to read `damage` without `type` then. A creature's second damage type is a part with the key `plan-damage-<n>` (`combat_creature_plan.go:187-206`) |
| P4 `hit_die` (outside a combat) | `SpendHitDiceResponse` (`resources.proto:499`) of the `spend_hit_die` act: `face` :503, `constitution_modifier` :504, `healed` :506, `song_of_rest_sides` :509, `song_of_rest_face` :510 |
| P5 `result` | the error: `connect.CodeFailedPrecondition` with the detail `EncounterBlocked` (`combat_write.go:1085`, `combat.proto:2295`), `ContestBlocked` (`contest_types.proto:303`), `CastingBlocked` (`casting.proto:312`), `ResourceBlocked` (`resources.proto:301`), `ChargesBlocked` (`charges.proto:149`), `CharacterBlocked` (`characters.proto:1387`), or `GameSessionBlocked` (`play.proto:1234`). The enums: `EncounterBlockedReason` `combat.proto:1860`, `ContestBlockedReason` `contest_types.proto:258`, `CastingBlockedReason` `casting.proto:284`, `ResourceBlockedReason` `resources.proto:312`, `ChargesBlockedReason` `charges.proto:137`, `CharacterBlockedReason` `characters.proto:1287`, `GameSessionBlockedReason` `play.proto:1221`. The first design's `MoveRefusal (a move)` is not an error detail: `MoveRefusal` (`combat.proto:1808`) is only `RefusedSquare.reason` (`combat_move.go:1327`, `combat_drag.go:129`) |
| M2 `terrain` | `GetMapLayers` as the master (`maps/layers.go:563`; `GetMapLayersResponse` `maps.proto:1978`: `difficult_terrain` (field 4), `wall` (5), `cover` (6), `light` (7), `doors` (9), `no_pass` (10), `surface` (11)). Decode with `grid` (`rules/grid/layer.go`, `door.go`) |
| M2 `move_cost` | `GetMoveOptions` (`combat_move.go:1083`, `combat.proto:3716`): `reachable[]` (`ReachableSquare` :3757: `cost_dft` :3764, `path_dft` :3804, `extra_dft`, `swim_extra_dft`, `climb_extra_dft`, `crawl_extra_dft`, `left_after_dft` :3809), `refused[]` (`RefusedSquare` :3813: `reason`) |
| M3 `sees` | `GetEncounter` called as that character's player (`combat_view.go:897`); the fog filter is `fogSight` (`combat_fog.go:183`, `seesNPC`; :189, `unseenFor`). A creature the character does not see is absent from `Encounter.combatants` |
| M4 `zone` | `Encounter.zones` (`combat.proto:2444`): `SpellZone` (:2492): `spell_key` :2496, `shape` :2502, `size_ft` :2504, `squares` :2508, `occupant_ids` :2546 |
| C1 `creature` | `ContentService.GetCreature` (`characters/creatures.go:148`, `rules.proto:180`): `Creature` (:2943): `armor_class` :2952, `hit_points` :2957, `speed_*`, `saving_throws`, `skills` (each a `CreatureBonus` :3014: `saving_throw` by `ability` :3017 as the `Ability` of the scenario's `str` to `cha`, `skill` by `key` :3019), `vulnerabilities`, `resistances`, `immunities`, `condition_immunities`, `senses` (`Sense` :1253: `sense` by `Sense.sense` :1263, one of `darkvision`, `blindsight`, `tremorsense`, `truesight`, never `Sense.key`), `actions` :2990 (`CreatureAction` :3056: `attack_bonus`, `damage`). The same stat block derived for combat is `MonsterDerived` (`rules/creatures.go:708`) |
| N1 `count` on the sheet | `GetCharacter` (`characters.proto:226`): `SheetMagicItem.charges_left` (:1733, field 10), `FullSheet.coins` (`Coins` :2054), `Item.quantity` (:2045), `SheetAmmunition.quantity` (:1872). A consumable's units are its entries on the sheet |
| N3 `door` | `GetMapLayersResponse.doors` (`maps/layers.go:640`, `maps.proto` field 9), decoded with `grid.DecodeDoorLayer` (`rules/grid/door.go:60`) then `DoorLayer.Get(col, row)` (:97): `DoorNone`, `DoorOpen`, `DoorClosed`, `DoorLocked`, `DoorBarred`, `DoorSecret` (:13-27) |
| N4 `hidden` | `GetTurnOptionsResponse.contest_state` (`combat_turn_options.go:109`, `combat.proto:4316`): `ContestTurnState.hidden` (`contest_types.proto:403`; set at `combat_contests_options.go:124`). `GetContestStateResponse.hidden_ids` (`contests.proto:218`) is the same fact for the whole combat. It is not `Combatant.hidden` (:2946), the master's token flag |
| N5 `armor_class` | `CombatLogEntry.target_armor_class` (`combat.proto:6450`) from `ListCombatLog` as the master; `AttackRoll.target_armor_class` (:4649) goes to the master only, and a character's attack is made with its player's client. The number is the target's sheet armor class plus its armor class bonuses plus the cover bonus (`combat_attack_stroke.go:41`), so the cover is in it. The combatant's own armor class is `Combatant.armor_class` (:3009) plus `armor_class_bonus` |
| N5 `attacks_left` | `GetTurnOptions` (`combat_turn_options.go:44`): `options.economy` (`rules.proto:2345`; `TurnEconomy`): `attacks_left` :2428 (`attacks_per_action` :2424 is not a read). Built at `characters/combatturn.go:477` from `combat.Options` (`rules/combat/turn.go:240`; `AttacksLeft` :395). `AttacksPerAction` is the largest `extra_attack` count (`rules/actions.go:189-194`) or a creature's Multiattack (`rules/creatures.go:830`) |

**The proof.** A removal run (each scenario run again on the content without its row's effects, recording whether a read moved) needs a second harness on the content without the row: `newHarness` builds every service on one shared content (`harness_test.go:211`, `testRules`).

## Open points

What is still open, and what the page holds as decided.

- **Not for writers until traced:**
  - a cast with several targets, and who rolls a player's character's save in a cast and when (`combat_spells.go:306` loops the targets in request order; `rollSpellSave` :722);
  - a spell that reads hit points (`combat_spells_hp.go`);
  - the contests, `StartContest`, `RespondContest` (`contests.proto:67`) and `ResolveShove` (:79), so `grapple` and `shove` are no acts;
  - the dice a lasting effect rolls while `advance_time` passes (`lasting_effects_clock.go:250` is traced from `end_turn` only);
  - whether `place` onto a square of a spell zone catches the creature (`combat_forced.go:206` and `zones_hooks.go:91` run the same hook as a move; the case is not traced).
- **Feature actions of `action`.** The page names six keys (`feature:second-wind`, the Cunning Action and Step of the Wind routes by `featureStandards`, `rules/actions.go:99`, `routes` :275, and `feature:patient-defense`). Any other feature action of a character (`TakeAction` accepts every key in `sheet.FeatureActions`, `combat_take_action.go:535`) is not traced for its dice and its effect, so a row that needs one leaves its batch.
- **A `type` read of a damage type that two parts share.** How the damage steps of the parts add up under one type is not traced (`combat_parts.go:447-452`); the writer reads `damage` without `type` then.
- **Fog sight.** `carries` needs a token (settled). That the fog sees from a combatant's square, with no token, is a comment of the fixture (`combat_fog_test.go:116`) and is not traced in the fog code (`fogSightOf`, `combat_fog.go:106`, reaches the maps service's `CombatSight` through `fogSightOfMap`, :122-131).
- **The disabled reason of an option** (`DisabledReasonCode`, `rules.proto:2501`, in `GetTurnOptions`) is a read on no list. P5 is the result of the act itself.
- **Decided:** the defaults are fixed ("Defaults"); a contrast list replaces the setup's whole list; the family folders are fixed; an impossible initiative order is a setup error; the item acts in a combat are outside the page; the characters service's roller is made strict by H2; the runner always sends the scenario's own list of damage extras.
- **Decided against the first design.**
  - A refused `MoveCombatant` carries a combat refusal; the first design's `MoveRefusal (a move)` is only the refusal of a square in `GetMoveOptions` (`combat.proto:327-342`, `:1808`).
  - "An action by key (Dash, Disengage, Dodge, Hide, Help, Ready)" is three calls: `TakeAction` takes dash, disengage and dodge (and accepts search and use-an-object without effect); Hide and Help refuse in `TakeAction` (`combat_take_action.go:323`) and have `ContestService.Hide` and `Help`; Ready is `ReadyService.ReadyAction`.
  - The Hide and Help refusals come as contest refusals and as combat refusals.
  - "Adjusting hit points" as a master's step is `AdjustCombatantHitPoints` for a creature only (`combat_hit_points.go:165`); a character's are `AdjustCharacterVitals`.
  - The play example's setup forms (`class`, `level`, `choices.fighting_style`) are not the landed shared format (`classes`, `choices.features`).
  - The mode of an attack is read from the attack's response; the log carries a mode only when it was changed (`combat.proto:6329`, :6496-6498).
  - The master's `RollAttack` skips a player's character's economy (`combat_attack.go:450-451`, :463-467), so a character's act uses its player's client.
  - The first design's setup lists "conditions, effects" as setup fields; this page has no `effects` field: an effect goes in `before` as `add_effect`.
  - The first design lists no in-combat item act (`SpendCharges` works in a combat, `charges.proto:28-30`; a potion drunk in a combat is an action, :95-118); this page leaves them out.
  - The first design lists using a feature: `use_feature` is not an act of this page, because no SRD feature declares a use (`rules/featureuse.go:44-149`). The first design lists a scene check: `scene_check` is not an act of this page, because no act opens a scene.
  - The first design's defaults paragraph names defaults for skills, languages and cantrips ("the human's extra language among them"): this page leaves them open, since the server accepts them open (`rules/proficiency_picks.go:284`, :329, `Advisory`; `rules/choicegroups.go:353`).
  - The first design's "an item's charges" as a spent count: `spent` has no charges. An item's charges are read by `count` (`charges:<item key>`) and spent by `spend_charges`.
  - The first design's example reads are `damage` with `type` and `amount` and `hit_points` without `which`; this page's `damage` read names `target` and takes `type` as a selector, and its `hit_points` read always names `which`.
  - The first design's frozen P4 list says "the log's rolls"; this page's `hit_die` read is the act's own roll (`SpendHitDiceResponse`).
  - The first design names the play service's roller only: this page makes the characters service's roller strict too (`harness_test.go:219`), so a die rolled there is never unseen.
  - The first design does not say how `RollDamage` is asked for extras: this page always sends `extras_chosen` true with the scenario's list (`combat.proto:4989`), empty when absent.
  - The first design does not say what an impossible initiative order is: this page makes it a setup error the runner reports (`d20_face` takes 1 to 20, `combat.proto:3496`).
  - **Read fields beyond the frozen lists** (no seed uses them): P3 `effects` carries `conditions`; the P4 `saving_throw` roll carries `dc`; M2 `move_cost` carries `left_after` and `refused`; N1 `count` takes `legendary_resistance`; N2 `state` takes `unhurt`, `hurt`, `badly_hurt`, `defeated` and `down` besides stable, dying and dead.
