import type { Combatant, Encounter } from '../../../gen/meurpg/play/v1/combat_pb';
import {
  type ActionOption,
  DisabledReasonCode as Code,
  type TurnOptions,
} from '../../../gen/meurpg/rules/v1/rules_pb';
import { article } from '../format/article';
import { tight } from '../format/text';
import { metersText } from '../units';
import { ownerOf } from './creature-names';
import { acts } from './joint-turn';

/**
 * A creature that acts with its owner's bonus action (#874): it has no initiative and no turn. The one place that
 * turns the server's facts (`acts_on_owner_bonus`, `commanded`, `command_block`, `command_range_ft`, the owner's
 * bonus action) into the words of its owner's page. Nothing else decides them. Pure functions.
 */

export interface CommandLine {
  readonly icon: 'info' | 'block';
  readonly text: string;
}

export interface CommandView {
  /** The tab's word, and whether it has the accent. */
  readonly tab: string;
  readonly accent: boolean;
  /** The first tile: "Bônus de Brasa" and its word; dashed when it is not "Disponível". */
  readonly tileName: string;
  readonly tile: string;
  readonly tileUsed: boolean;
  /** The line over the block; `null` once it is commanded and may still act. */
  readonly line: CommandLine | null;
  /** Every control of the block is off. */
  readonly off: boolean;
}

/** The fixed words of the block. */
export const TEXT_ACTION_SENTENCE = 'O app não rola esta ação: leia e resolva na mesa.';
export const OWNER_ROW_DETAIL = 'Anda e ataca com a sua ação bônus.';
export const OWED_SENTENCE = 'Role para poder encerrar o turno.';

const feminine = (c: Combatant): boolean => article(c.label) === 'a';
/** "O Canhão", "A Torre". */
const theCreature = (c: Combatant): string => `${feminine(c) ? 'A' : 'O'} ${c.label}`;
const ofCreature = (c: Combatant): string => `${feminine(c) ? 'da' : 'do'} ${c.label}`;
const onCreature = (c: Combatant): string => `${feminine(c) ? 'na' : 'no'} ${c.label}`;

export const heroTitle = (c: Combatant): string => `${theCreature(c)} age com a sua ação bônus`;
export const moveLabel = (c: Combatant): string => `Mover ${feminine(c) ? 'a' : 'o'} ${c.label}`;

/** A row's own reason once it acted and may still walk; "atacou" when the app knows it was an attack. */
export const actedReason = (c: Combatant, attacked: boolean): string =>
  `${theCreature(c)} já ${attacked ? 'atacou' : 'agiu'} neste turno.`;

export const downText = (c: Combatant): string =>
  `${theCreature(c)} chegou a 0 PV e saiu do combate.`;

export type CommandKind = 'attack' | 'walk' | 'action';
const UNDONE: Readonly<Record<CommandKind, string>> = {
  attack: 'o ataque',
  walk: 'o movimento',
  action: 'a ação',
};

export const undoText = (c: Combatant, kind: CommandKind): string =>
  `O mestre desfez ${UNDONE[kind]} ${ofCreature(c)}: a sua ação bônus voltou.`;

const blockOf = (c: Combatant): Code => c.commandBlock || Code.UNSPECIFIED;

/** Whether the player may order it now: walk it, attack with it, use a text action. */
export const commandable = (c: Combatant): boolean =>
  c.actsOnOwnerBonus && c.controlledByMe && !c.defeated && blockOf(c) === Code.UNSPECIFIED;

/** Whether it may walk now: its part of the turn runs, or its owner may order it. */
export const mayMove = (e: Encounter, c: Combatant): boolean => acts(e, c) || commandable(c);

/** A commanded creature has no Disengage, nor one that spent its action or already took it. */
export const noDisengage = (c: Combatant): boolean =>
  c.actsOnOwnerBonus || c.actionUsed || c.disengaged;

interface Facts {
  readonly c: Combatant;
  readonly owner: string;
  /** The word of the owner's bonus action as it is, and the word once it went to the creature. */
  readonly bonus: string;
  readonly given: string;
}

interface Words {
  readonly tab: string;
  readonly accent?: boolean;
  readonly tile: string;
  readonly line: CommandLine | null;
}

const blocked = (text: string): CommandLine => ({ icon: 'block', text });

/** By `command_block`; `''` for `UNSPECIFIED` is handled apart (free or commanded). */
const BY_BLOCK: Partial<Record<Code, (f: Facts) => Words>> = {
  [Code.COMMAND_DONE]: (f) => ({
    tab: 'Já agiu',
    tile: f.given,
    line: blocked(`${theCreature(f.c)} já andou e atacou neste turno.`),
  }),
  [Code.BONUS_ACTION_USED]: () => ({
    tab: 'Sem ação bônus',
    tile: 'Usada',
    line: blocked('Ação bônus já usada'),
  }),
  [Code.COMMAND_OWNER_CANNOT_ACT]: (f) => ({
    tab: 'Sem ação bônus',
    tile: 'Indisponível',
    line: blocked(
      `${f.owner} não pode agir: ${feminine(f.c) ? 'a' : 'o'} ${f.c.label} não recebe ordem.`,
    ),
  }),
  [Code.COMMAND_OUT_OF_RANGE]: (f) => ({
    tab: 'Longe demais',
    tile: f.c.commanded ? f.given : 'Disponível',
    line: blocked(
      tight(
        `Longe demais: ${feminine(f.c) ? 'ela' : 'ele'} obedece a até ${metersText(f.c.commandRangeFt)} de ${f.owner}.`,
      ),
    ),
  }),
  [Code.NOT_YOUR_TURN]: (f) => ({
    tab: 'Espera a sua vez',
    tile: f.bonus,
    line: blocked('Só na sua vez.'),
  }),
};

function words(f: Facts): Words {
  const code = blockOf(f.c);
  if (code === Code.UNSPECIFIED) {
    return f.c.commanded
      ? { tab: 'Age agora', accent: true, tile: f.given, line: null }
      : {
          tab: 'Com o seu bônus',
          accent: true,
          tile: 'Disponível',
          line: { icon: 'info', text: 'Andar ou atacar gasta a sua ação bônus.' },
        };
  }
  const known = BY_BLOCK[code];
  // The creature's own state (a condition, an effect): the board has no word of its own for it.
  return known
    ? known(f)
    : {
        tab: 'Não pode agir',
        tile: f.bonus,
        line: blocked(`${theCreature(f.c)} não pode agir.`),
      };
}

/** What the owner's page says of a commanded creature. `locked` (the wait for the master) comes before every reason. */
export function commandView(e: Encounter, c: Combatant, locked = ''): CommandView {
  const owner = ownerOf(e, c);
  const name = owner?.label ?? '';
  const out = words({
    c,
    owner: name,
    bonus: owner?.bonusActionUsed ? 'Usada' : 'Disponível',
    given: `Gasta ${onCreature(c)}`,
  });
  return {
    tab: out.tab,
    accent: out.accent ?? false,
    tileName: `Bônus de ${name}`,
    tile: out.tile,
    tileUsed: out.tile !== 'Disponível',
    line: locked ? blocked(locked) : out.line,
    off: !!locked || blockOf(c) !== Code.UNSPECIFIED,
  };
}

/** The rows the app does not roll: an action with the table's own text, in whichever list the server put it. */
export function textActions(options: TurnOptions | undefined): ActionOption[] {
  return [...(options?.standardActions ?? []), ...(options?.featureActions ?? [])].filter(
    (a) => !!a.textPt,
  );
}

/** The one row of each commanded creature on its owner's own tab: it only opens the creature's. Off in the block's cases. */
export interface OwnerRow {
  readonly tabId: string;
  readonly name: string;
  readonly off: boolean;
  readonly reason: string;
}

export function ownerRows(
  tabs: readonly { readonly id: string; readonly label: string; readonly command?: CommandView }[],
): OwnerRow[] {
  return tabs.flatMap(({ id, label, command }) =>
    command
      ? [
          {
            tabId: id,
            name: label,
            off: command.off,
            reason: command.off ? command.line!.text : '',
          },
        ]
      : [],
  );
}

/**
 * In the order (the column, the strip, the master's list, the setup of the initiative) a commanded creature stands
 * under its owner, with no number and no turn; at 0 hit points it leaves. These say which, whose it is and who is told.
 */
const standsUnder = (e: Encounter, c: Combatant): Combatant | null =>
  c.actsOnOwnerBonus ? ownerOf(e, c) : null;

/** The creatures that stand under this combatant's row. */
export const commandedOf = (e: Encounter, owner: Combatant): Combatant[] =>
  e.combatants.filter((c) => !c.defeated && standsUnder(e, c)?.id === owner.id);

/** A combatant and the creatures under it: one list item when there is more than it. */
export const withCommanded = (e: Encounter, c: Combatant): Combatant[] => [c, ...commandedOf(e, c)];

/** The order's own rows: everyone but the commanded creatures whose owner the reader has, and the fallen ones. */
export const orderWithoutCommanded = (e: Encounter): Combatant[] =>
  e.combatants.filter((c) => !c.actsOnOwnerBonus || (!c.defeated && !ownerOf(e, c)));

/** "Age com a ação bônus de Brasa"; with no owner in the list only the master is told, anyone else reads nothing. */
export function commandedLine(e: Encounter, c: Combatant, master: boolean): string {
  if (!c.actsOnOwnerBonus) {
    return '';
  }
  const owner = ownerOf(e, c)?.label ?? (master ? 'quem comanda' : '');
  return owner ? `Age com a ação bônus de ${owner}` : '';
}
