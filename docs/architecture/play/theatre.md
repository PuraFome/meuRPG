# Theatre of the mind

A combat has a mode, chosen when it starts and never changing (`encounters.mode`: `grid` or `theatre`; MR-025, RN-25, ADR-0017).
In `grid` the server knows where everyone is.
In `theatre`, the "teatro da mente", no combatant has a square and the combat has no map or grid (0 by 0).
The server measures no distance there: it keeps [who stands beside whom](#who-stands-beside-whom), each attack roll says [how far its target is](#how-far-the-target-is), a spell with no attack roll takes a "beyond reach" mark ([casting.md](casting.md)), movement is a number and the opportunity attack is an offer from the master.
The code is `combat_theatre.go`, `combat_beside.go` and `combat_distance.go`, with the pure rules in `play/beside` and `play/distance`.

```mermaid
flowchart TD
    Inicio["StartEncounter(mode)"] --> Modo{"request's mode?"}
    Modo -->|"GRID"| Grid["combat on the map: the grid and the combatants on the tokens' squares"]
    Modo -->|"THEATRE"| Teatro["combat without a map: grid 0 x 0, nobody has a square"]
    Modo -->|"not said"| Regra{"table rule<br/>combat with a map (RN-24)"}
    Regra -->|"on, the default"| Grid
    Regra -->|"off"| Teatro
    Teatro --> Ponto{"map_point_id?"}
    Ponto -->|yes| Recusa["failed_precondition: THEATRE_HAS_NO_MAP"]
    Ponto -->|no| Roda["the combat runs; the mode never changes again"]
    Grid --> Roda
```

**The choice.** `StartEncounter` carries `mode`.
A `map_point_id` without a mode is a combat on the map, whatever the table rule.
Without a mode (`UNSPECIFIED`), the table rule "combat with a map" (RN-24) holds, read in the start's own transaction (`campaigns.Service.CombatWithoutMap`, wired to `play` in `Config.Defaults`; without it every combat is on the map).
`theatre` asks for no map and leaves the session's current map as it is; it refuses a `map_point_id` (`THEATRE_HAS_NO_MAP`).
Combat reads the mode from `Encounter.mode`, and the `encounter_changed` hint carries it too.

## What `theatre` does on each path

| Path | In `theatre` |
| --- | --- |
| Initiative, turns, `BeginCombat`, `EndTurn`, `SetInitiativeOrder`, reinforcements, `EndEncounter` | The same. Nobody is put on a square on entering, and the end returns no token anywhere. Defeated NPCs' XP counts as always |
| `MoveCombatant` (walking, jumping, putting a combatant on the map) | Refused, `failed_precondition` `NEEDS_A_MAP`, for the master and the player |
| `GetMoveOptions` | A valid, empty response: no square reachable or refused, and `movement_left_dft` with what can still be spent; a player's `LONG` for a prone creature is `STAND_UP_FIRST` |
| `SpendMovement(distance_ft)` or `(jump, jump_dft)` | The player spends movement by number, in whole feet (the screen steps 5 ft, 1.5 m), in `combatants.movement_used_dft`, never beyond the turn's movement (the better of walking and flying, doubled after Dash). A crawling combatant (Prone and not flying) pays twice the distance, the master's spend too, and the log carries `spent_dft` and `move_crawling`. On the combatant's own turn (or a character creature's); the master spends for any combatant, off turn too, with the same limit. Past what is left: `TOO_FAR` (with `missing_ft` and `missing_dft`); a waiting opportunity offer stops the player (`OPPORTUNITY_PENDING`). In `grid`: `THEATRE_ONLY`. The response says what is left (`movement_left_dft`: "Restam 3,0 m" is 100) and, in `left_ids`, whom the mover is beside no more. It writes a `combatant_moved` without a square, which the log shows as "gastou 6,0 m de movimento" and the master's undo restores. A spell's area that slows (Spirit Guardians) halves what a member of its list may spend, and Spike Growth opens a damage for the distance of the spend ([spell zones](spell-zones.md#without-a-grid)). With `jump` (`LONG` or `HIGH`) the movement is `jump_dft` in tenths of a foot: a player is held to the jump's limit with the running start they declare (`jump_running_start`; `TOO_FAR` with `jump_limit_dft`), and their prone creature does not jump (`STAND_UP_FIRST`); the master is held only to the movement left. The line is a jump's, and `landing_difficult` (long jump) is read by the master alone. `GetTurnOptions` sends `options.jumps` here too, with `running_start` false |
| `StandUp` | The controller of a prone combatant on its turn (the player for their character and creatures; the master for any), on a map or in theatre. Spends half the turn's speed without the Dash (`standUpCostDFt`, `Combatant.stand_up_cost_dft`) from `movement_used_dft` and takes `condition:prone` off in the same transaction. `NOT_PRONE`, `CANNOT_STAND_UP` (speed 0, or an effect that gives Prone) and `TOO_FAR` (less movement left than the cost) refuse it. It writes a `combatant_moved` event with the movement before (`From`), the conditions before (`CondBefore`) and the line `stood_up`; the master's undo puts both back |
| An attack's targets and reach (`GetTurnOptions`, `RollAttack`) | The list has every combatant the rules let attack (not themselves, not a defeated one, not one hidden from the player), without `distance_ft` and `too_far`, with `beside` and, where there is something to choose, `at_distance` ([distances](#how-far-the-target-is)). `RollAttack` checks no position (in `grid`, `NOT_PLACED`); a distance of `BEYOND` refuses a player (`TARGET_OUT_OF_REACH`, with no `missing_ft`) and warns the master |
| Spells (`CastSpell`, the target list) | No `distance_ft` and no `too_far`; an area spell is "any number of targets". A spell that rolls to hit takes a [distance](#how-far-the-target-is) on each target; a spell with none takes the `beyond_reach` mark where [casting.md](casting.md) says, and `distance` on it is `invalid_argument`. A spell that keeps an area lays it with the listed creatures inside ([Spell zones](spell-zones.md#without-a-grid)). The darts are still checked; the number of targets and total cover (the master's mark) refuse a player and warn the master. A teleport and a touch spell attack change [who stands beside whom](#who-stands-beside-whom) |
| An area a spell keeps | It is a list of who is in it: the master sets it (`SetSpellZoneMembers`), and the caster's `MoveSpellZone` takes `combatant_ids` in place of a square ([Spell zones](spell-zones.md#without-a-grid)) |
| Help, Dash, Dodge, Disengage | The same. Dash doubles what `SpendMovement` can spend |
| Cover (`SetCombatantCover`) | The master sets the four degrees (none, half +2, three-quarters +5, total = cannot be aimed at); it holds until they change it, and `SpendMovement` leaves it. Map cover does not exist. With `set_beside` the same call also says [who stands beside](#who-stands-beside-whom) the combatant |
| Opportunity attack | The server never decides that someone left reach. The master offers (`OfferOpportunity(mover, reactor)`, also on a grid, where it looks at no reach, light or walls, though the range of a sense counts when both are on the map, and the reactor's player must still see the mover under fog): the mover is whoever is on turn, the reactor whoever they left the reach of. The offer is the usual (`opportunity_offers`, no square, `by_hand`): the reactor's player attacks with `RollAttack` (`opportunity_offer_id`, no reach check and no distance) or declines; the NPC's reaction is the master attacking by hand; one reaction per round holds (`REACTION_USED`). The server refuses (`NO_OPPORTUNITY`) a defeated, down, surprised or incapacitated reactor, one that does not sense the mover (`refuseUnsensed`; see [Who sees whom](reactions.md#who-sees-whom)), one on the mover's side or without a melee attack, and a mover who is defeated, hidden or after Disengage (the mover's Flyby is not a refusal). The master also withdraws the offer (`WithdrawOpportunity`, "Retirar a oferta"; `THEATRE_ONLY` for a move's offer) or continues without waiting (`SkipOpportunity`). The mover's turn, if a player, waits for the answer; only the reactor's player, the mover's and the master hear the offer (RN-10). The offer is a log line (`OPPORTUNITY_OFFERED`: "Goblin 1 saiu do alcance de Toren"; the master, the reactor's player and the mover's player receive it, and a hidden combatant in it removes it from every player); the answer belongs to that line, which stays undoable for the master. The offer itself closes the undo chain (it is withdrawn, not undone); withdrawing it can be undone |
| Summoned creatures, Wild Shape, character creatures | The same, without a square: the creature enters the order, plays on the group's turn, attacks as anyone else and spends movement by number |
| The familiar's eyes | Refused in combat, `FAMILIAR_SIGHT_BLOCKED` with reason `NO_MAP`; stopping still works |
| Fog, light, doors | They do not exist: with no map, `fogSightOf` is nil and no player receives anything of the map |
| Traps (`FireTrap`, `SearchForTraps`, triggering on entry, the warning) | They do not exist: with a theatre combat open in the session, `FireTrap` and `SearchForTraps` answer `NEEDS_A_MAP`, and dropping a token or a creature triggers none. The order of errors is the usual (a trap that does not exist is `not_found` first), and the repeat of a trigger or search made before the combat receives the stored response |
| Conditions without speed (both modes) | the speed (`speedsOf`) is 0 for grappled and restrained and for paralyzed, petrified, stunned and unconscious, so the movement left is 0 in `GetMoveOptions`, the player's `MoveCombatant` and `SpendMovement`. Prone does not set the speed to 0: `StandUp` costs half of it, and a prone creature crawls |
| Death saves, highlights, the log, undo, XP | The same |

- **Areas and light.** With no map a zone has no squares and there is no light to read: the master picks the mode, which wins over every source. A map without fog is another case: its combat reads the zones ([Spell zones](spell-zones.md#what-a-zone-does-in-an-attack-and-a-reaction)).
- **RN-10 continues.** A hidden NPC is never in a player's target list, log, order or offers, in `theatre` as in `grid` (`TestRN25_AttacksAndCoverWithoutReach` reads the player's JSON).
- **In the code.** `combat_theatre.go` has the mode, the refusals, `SpendMovement`, `OfferOpportunity` and `WithdrawOpportunity`; each path that read position asks `isTheatre(enc)` in the places that already checked `placed(...)`: `RollAttack` and `checkTargets` (reach), `targetsFor` and `spellTargetList` (distance), `MoveCombatant`, `GetMoveOptions`, the traps and the familiar's eyes.
  An offer made by hand has null `left_col` and `left_row`, and whoever read them handles null (`seesAtOffer`, the cover calculation, and the 0 HP rule, which takes no one anywhere).

## Who stands beside whom

The server keeps which combatants of opposite sides stand within 5 ft of each other, in the events of the combat and in no table.
An event's payload may carry `beside`: the pairs put on (`on`), the pairs taken off (`off`), which characters dropped to 0 hit points (`fell`, which takes every pair of theirs) and whether an attack or a cast made a pair that was not on (`new`).
`play/beside` folds them, oldest first, leaving out what an undo or a damage part taken out took back; a pair is "new" until the next `turn_ended`.
The query (`ListBesideEvents`) reads those fields alone, never the whole payload.
The reading keeps only pairs of two combatants still in the combat, not defeated and on opposite sides.
An event with no `beside` says nothing.

| What writes it | What it says |
| --- | --- |
| `attack_rolled`, `spell_cast` | `on` for each target of the other side taken from beside; `off` for one the master says is farther. Not for an opportunity attack, a reaction by hand or a Deflect Missiles throw back; a readied attack, a legendary one and the familiar's (Pact of the Chain) do |
| `combatant_moved` of `SpendMovement` | `off` with every pair of the mover, for a walk, a crawl and a long jump. Not a high jump, not `StandUp` |
| `spell_cast` of a teleport (Misty Step) | `off` with every pair of the caster; a countered or waiting cast says nothing |
| `beside_set` | The master's list (`SetCombatantCover` with `set_beside`): `on` for those listed, `off` for the rest of the other side, save a defeated one, which it says nothing of. Secret, no log line, not undoable, and the undo's walk goes past it |
| Any change that takes a character's own hit points from above 0 to 0 (`fallOnDrop`) | `fell`, in the change's own event, or in a `beside_set` when that kind cannot say it (the master's correction and a trap's damage included). An undo says none |

A push and a beast form keep the pairs.
The undo of an action takes back what its event said.
A creature the master runs, or one a player summoned, says no fall: at 0 it is defeated, its pairs are out of the reading while it is, and they are there when it stands again.

**What the pairs do.**
In the mode of an attack, a pair is a distance of 5 ft (`modeFacts.near`): a prone target, a paralyzed or unconscious one (the hit is critical), the enemy beside a shooter and the ally beside the target (Pack Tactics).

**Who reads it (RN-10).**
`Combatant.beside_ids` is every pair for the master; a player has it only on the combatants they play, with only the ids they see; the table screen has none.
`beside_new_ids` is the master's.
`TargetInReach.beside` marks a listed target beside the attacker, `RollAttackResponse.now_beside` an attack that made a new pair, and `SpendMovementResponse.left_ids` the pairs a movement broke, among what the caller sees.
With a map or without, a source that rests on a creature the player does not see counts in the mode (`advantage.UnnamedBeside` adds it to what the list must agree with) and goes through the same gate as who perceives whom ([Attacks and damage](attacks-and-damage.md), `advantage.ReaderList`): the player reads "Outra fonte" for it, and no line when it changes no mode.
The master's list alone tells the master and sends the players whose view changed a hint to read the combat again, which names nothing.
`set_beside` is `invalid_argument` on a map, and so is a list with the combatant itself, one of its side, a defeated one or one twice; it works during initiative and not in an ended combat.

## How far the target is

Each attack roll says how far its target is (`AttackDistance`: beside, in reach, long, beyond), and `play/distance` turns the choice into the feet the rules read.
`BESIDE` is 5 ft, `IN_REACH` the reach or normal range (at least 10 ft), `LONG` the long range and `BEYOND` past the longest.
The choices a caller may say depend on the attack (`distance.Attack.Options`, listed in [RN-25](../../product/rules.md#rn-25-distance)), and come in `AttackTargets.distances` and `SpellTargets.distances`, with each target's roll at each in `TargetInReach.at_distance`.
Nothing said is `BESIDE` for a pair already beside, a melee attack of 5 ft and a thrown melee weapon of that reach, and `IN_REACH` otherwise.
A player's `IN_REACH` or `LONG` on a target beside them is taken as `BESIDE`; a `BESIDE` they may not say is `permission_denied`.
A value the attack does not take, one on a map and one on an opportunity attack or a reaction by hand are `invalid_argument`.

| Road | What the person chooses | Taken when nothing is said |
| --- | --- | --- |
| `RollAttack`: attack sheet, attack cantrip, NPC card, legendary action | `distance` of the request | as above |
| `CastSpell` of a spell that rolls to hit | `SpellTarget.distance`, one per target, for all its rays; the caster as its own target is asked nothing | as above |
| Twinned Spell's second target | nothing | as above |
| The attack a warlock gives up to its familiar (`as_reaction`) | `distance` of the request | as above |
| Readied attack | `AnswerReactionRequest.distance` | as above |
| Readied spell | `SpellTarget.distance` on each target | as above |
| Opportunity attack | nothing | `BESIDE` with a reach of 5 ft, else `IN_REACH` unless the two are beside |
| An attack as a reaction by hand | nothing | as above |
| Deflect Missiles' throw back | nothing | as above |
| `RequestRollMode` | `distance` of the request | as above |
| A held roll or a reaction window | nothing: the answer repeats no distance | the one the held request was taken at |

A request that waits (a held roll, a reaction window) keeps the distance taken in its own `distance` field as a negative number, which no call may send (`distance.Keep`, `Sent`, `Held`), and it is not judged again.
The `roll_mode_requested` event keeps the distance taken, and a roll from another one is refused (`roll_mode_request_id is for another attack`).

## On screen

The theatre screen only draws what the server sends: it branches on `Encounter.mode` (`core/combat/theatre.ts`: `isTheatre`), never reads `col`, `row` or `placed` in that mode and does no dice, reach or cover arithmetic.

| Piece | What it does |
| --- | --- |
| `core/combat/theatre.ts` | The mode (`isTheatre`) and the lines that say why it exists, the step and the limit of a spend (`SPEND_STEP_FT`: 5 ft, 1.5 m; `clampSpend`), the turn's movement (`spendPlan`, from the server's `*_dft` numbers; "Restam 3,0 m" comes from `movement_left_dft`), the rows whoever offers the opportunity attack picks (`reactorRows`: the other side from whoever is on turn, standing; the server still decides with `NO_OPPORTUNITY` and `REACTION_USED`), the cover targets and its four rows |
| `core/combat/theatre-jump.ts` | The number of "Gastar movimento" with its crawl and its "Saltar": what is picked (`SpendPick`), what the sheet and the master's card show of it (`spendView`: the amount, its cost, where it stops and why), one step up or down (`stepPick`) and the button's words (`spendGoLabel`). The jump's limits and the movement left are the server's |
| `core/combat/combat-client-move.ts`, `combat-client-turn.ts` | `moves.spendMovement`, `moves.offerOpportunity`, `moves.withdrawOpportunity` and `turn.start(..., mode)`; the refusals `THEATRE_ONLY`, `NEEDS_A_MAP`, `THEATRE_HAS_NO_MAP` and `NO_OPPORTUNITY` in Portuguese |
| `core/combat/beside.ts`, `moved-away.ts`, `reach-mark.ts` | The names and sentences of who stands beside whom; the sentence of a movement that parted a pair; the distance row (chips and line) and the "beyond reach" mark |
| `pages/live-session/combat/distance-row`, `cast-sheet/ray-mode`, `npc-card/melee-mark` | "Distância de …" under a target, "Como rolar o d20" of each target of a spell, and the NPC card's line for a melee attack that will mark a pair ([design](../../design/combat.md#gridless-combat-teatro-da-mente)) |
| `pages/live-session/combat/theatre/` | `spend-sheet` (the player's number, "Depois restam", "Gastar 6,0 m", "Cancelar"), `master-spend`, `spend-stepper`, `offer-panel` ("Saiu do alcance de"), `cover-panel` ("Onde cada um está") with its `where-editor` ("Onde está"), `beside-note`, `hidden-tag`, `no-map-panel` (takes the player's map place and the "Reação" card) and `theatre-pill` ("Teatro da mente") |
| `start-combat-dialog` | "Como este combate é jogado": the default comes from `GetTableRules` (`combat_starts_with_map`, read separately: if it fails the default is "Com mapa"); without a current map, "Com mapa" is dashed with the reason; in "Sem mapa" the dialog shows no map and the button asks for no grid |
| `combat-master-page`, `combat-player-board` | For the master, `theatre()` puts the NPC's card, its offer and the cover panel in the map's place (the log stays in the rail's "Mais do combate" and the order stays where it is); for the player, the "Combate sem mapa" panel (with who is beside their characters and creatures) and "Gastar movimento" in place of "Mover" (also for a player's creature). The session shows neither fog nor traps in a combat without a map. `CombatState.applyMove` does not apply `combatant_moved` (no square): the screen reads the combat again |
| `opportunity-card` | For an offer made by hand (`by_hand`) it says nothing about a square and gives "Seguir sem esperar" and "Retirar a oferta". "Seguir sem esperar" takes no one's reaction |

- A "Gastar movimento" refusal that means "the screen is stale" reads the combat again before speaking, and `TOO_FAR` uses the already-updated number.
- The log (`combat-log.ts`) knows the mode: a move is "gastou 6,0 m de movimento", a crawl "anda 1,5 m, gasta 3,0 m de movimento (rastejando)", the start says "sem mapa (teatro da mente)" and the master's offer is "Goblin saiu do alcance de Toren".
- Tests: Vitest (`theatre.spec.ts`, `critical.spec.ts`, `start-combat-dialog.spec.ts`, `hidden-death-saves.spec.ts`, `opportunity-card.spec.ts`, `action-groups.spec.ts`, `pending-damages.spec.ts`); e2e `theatre.spec.ts`, `theatre-beside.spec.ts` and the screens in `a11y-live-session.spec.ts`.
- Server tests: `play`'s `combat_beside*_test.go` and `combat_distance*_test.go`, `leaktest`'s `beside_test.go` and `distance_test.go`, and the unit tests of `play/beside` and `play/distance`.
