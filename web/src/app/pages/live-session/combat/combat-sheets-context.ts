import type { RollDie } from '../../../../gen/meurpg/rules/v1/rules_pb';
import { type Signal } from '@angular/core';
import type { MatBottomSheet } from '@angular/material/bottom-sheet';
import type { MatDialog } from '@angular/material/dialog';
import type { DiceMode, DicePreference } from '../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  AreaPlacement,
  type Combatant,
  type Encounter,
  type GetTurnOptionsResponse,
  type HeldRollOffer,
  type PendingDamage,
  type SpellTargets,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import type { CombatClient } from '../../../core/combat/combat-client';
import type { CombatCalls } from '../../../core/combat/combat-calls';
import type { CombatState } from '../../../core/combat/combat-state';
import type { UndoneLog } from '../../../core/combat/undone-watch';
import type { SpellCatalog } from '../../../core/combat/spell-catalog';
import type { CreaturesClient } from '../../../core/creatures/creatures-client';
import type { MapState } from '../../../core/maps/map-state';
import type { MapLayers } from '../../../core/maps/layers';
import type { VitalsVm } from '../../../core/play/live-session.types';
import type { SearchSkills } from '../../../core/traps/trap-search';
import { type ThrownAttack } from './attack-sheet/attack-sheet-data';
import type { AttackSheetData } from './attack-sheet/attack-sheet-types';
import { type CastMapData } from './cast-sheet/cast-sheet';
import { fightOn } from '../../../shared/sheet/fight-sheets';
import type { TargetFlow } from './target-mode/target-flow';
import type { ZoneMoveSheetData } from './zone-move/zone-move-sheet';
import { OPTIONS_READING, TURN_PASSED } from '../../../shared/sheet/options-reading';

/** The sheet for a combatant of the Attack action: which attack, and what turns it into a reaction, a resume or a held roll. */
export interface AttackOpen {
  readonly key: string;
  /** A hit whose damage was never rolled: the sheet opens at the damage. */
  readonly resume?: PendingDamage;
  readonly asReaction?: boolean;
  /** One of the player's creatures (or the master's NPC) attacks, with its own `GetTurnOptions`. */
  readonly who?: Combatant;
  readonly creatureOpts?: GetTurnOptionsResponse | null;
  readonly held?: HeldRollOffer;
  readonly catchWindowId?: string;
  readonly useExtraAction?: boolean;
  readonly thrown?: ThrownAttack;
  /** The master's legendary attack of a creature off its turn: see `AttackSheetData.legendary`. */
  readonly legendary?: AttackSheetData['legendary'];
}

/** What `CombatSheets` reads from the screen it serves. */
export interface CombatSheetsContext {
  readonly dialog: MatDialog;
  readonly bottomSheet: MatBottomSheet;
  readonly api: Pick<CombatClient, 'attacks' | 'moves' | 'features' | 'ready'>;
  readonly creatures: Pick<CreaturesClient, 'summonOptions'>;
  readonly catalog: Pick<SpellCatalog, 'details'>;
  readonly campaignId: () => string;
  readonly encounter: () => Encounter | null;
  readonly own: () => Combatant | null;
  /** The combatant in the spotlight, whose `options()` these are and whose card the master reads: in a joint turn the NPC
   * that still acts, not the group's first (`currentCombatantId`). */
  readonly subject: () => Combatant | null;
  readonly isMaster: () => boolean;
  readonly state: () => CombatState;
  /** The page's combat log (a player's sheet reads there that its roll was undone). */
  readonly log?: UndoneLog;
  /** The words of a refused end of turn, or `''` for the usual ones. */
  readonly endTurnWords: (err: unknown) => string;
  readonly diceMode: () => DiceMode;
  readonly preference: () => DicePreference;
  /** The player's `GetTurnOptions`. */
  readonly options: () => GetTurnOptionsResponse | null;
  /** The `GetTurnOptions` of each creature the player plays. */
  readonly creatureOptions: () => ReadonlyMap<string, GetTurnOptionsResponse>;
  /** The options of the one in the spotlight, or of the creatures, are being read again. */
  readonly optionsSettling: (creature: boolean) => boolean;
  readonly vitals: () => readonly VitalsVm[];
  readonly ownVitals: Signal<VitalsVm | null>;
  readonly casterClasses: () => string;
  /** The table dice the character may add to a save (`DerivedSheet.roll_dice`). */
  readonly rollDice?: () => readonly RollDie[];
  readonly armorClass: () => number | null;
  readonly trapSkills: () => SearchSkills | null;
  readonly mapState: () => MapState;
  /** The battle map: the picture, the grid and the layers an area spell is placed on; `null` for the theatre of the mind. */
  readonly image: () => CastMapData['image'] | null;
  readonly theatre: () => boolean;
  readonly mapName: () => string;
  readonly layers: () => MapLayers;
  readonly fogVision: () => CastMapData['fog'];
  /** The player's choice of a target on the map (C7-04); absent where the sheets keep their own list. */
  readonly target?: () => TargetFlow;
  /** "Mover agora" and "Mover por Tor" (#856): the Mover page of the readied move the window holds. */
  readonly releaseMove?: (windowId: string) => void;
  /** The "Gastar movimento" sheet closed: the move note it replaced goes. */
  readonly spendClosed: () => void;
  /** The calls that answer with the combat (a use of a feature that asks nothing is made at once) and the note of the turn it leaves. */
  readonly calls: Pick<CombatCalls, 'run'>;
  readonly note: (text: string) => void;
}

/** For a sheet that reads before it opens: whether the fight it was asked in is still on screen (#2012). */
export function sameFight(ctx: Pick<CombatSheetsContext, 'encounter'>): () => boolean {
  const asked = fightOn(ctx.encounter());
  return () => fightOn(ctx.encounter()) === asked;
}

/** The NPC of the card that casts from its card, and what runs when its sheet closes. */
export interface NpcCaster {
  readonly who: Combatant;
  readonly closed: () => void;
}

/** The spell is put on the map: an area, not creatures picked from a list. */
export function isPlaced(targets: SpellTargets | undefined): boolean {
  return !!targets && targets.placement !== AreaPlacement.UNSPECIFIED;
}

/** The player's own attack of a turn, which has a target to tap on the map: not a creature's, a reaction, a damage or a held roll's. */
export function aimsOnMap(req: AttackOpen): boolean {
  return !req.who && !req.asReaction && !req.resume && !req.held && !req.thrown;
}

/** Whose options the screen holds. */
type OptionsOwners = Pick<
  CombatSheetsContext,
  'own' | 'subject' | 'isMaster' | 'options' | 'creatureOptions'
>;

/** The options of one combatant as they are when read: a creature's own, else the character's while the screen acts for them,
 * or the NPC's on turn for the master. Once the screen holds another's, the last ones read stay. */
export function liveOptionsOf(
  ctx: OptionsOwners,
  id: string,
  creature: boolean,
): () => GetTurnOptionsResponse | null {
  let last: GetTurnOptionsResponse | null = null;
  return () => {
    if (creature) {
      return ctx.creatureOptions().get(id) ?? null;
    }
    const acts = ctx.own()?.id === id || (ctx.isMaster() && ctx.subject()?.id === id);
    return (last = acts ? ctx.options() : last);
  };
}

/** Why nothing is sent by the options `liveOptionsOf` gives: they are being read again, or are not the screen's now. `''`
 * when they can be. */
export function readingOptionsOf(
  ctx: OptionsOwners & Pick<CombatSheetsContext, 'optionsSettling'>,
  id: string,
  creature: boolean,
): () => string {
  return () => {
    const read = creature || ctx.own()?.id === id || (ctx.isMaster() && ctx.subject()?.id === id);
    if (!read) {
      return TURN_PASSED;
    }
    return ctx.optionsSettling(creature) ? OPTIONS_READING : '';
  };
}

/** Who moves a zone: the player, the master for himself, or the master with the economy of the character he acts for. */
export function zoneMoverOf(
  ctx: CombatSheetsContext,
  byCaster: boolean,
): ZoneMoveSheetData['mover'] {
  if (!ctx.isMaster()) {
    return 'player';
  }
  return byCaster ? 'actFor' : 'master';
}
