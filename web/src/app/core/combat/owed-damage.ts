// The damages of the player's that wait while it is not their turn (#948, #1624): what the turn card says of each.
// Only what the server sent: a damage whose target the page does not have is not mentioned.
import {
  type Combatant,
  type Encounter,
  type GetTurnOptionsResponse,
  type PendingDamage,
  PendingDamageStatus,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { awaitsRoll } from './combat-derived';
import { isPlayer, ownCombatant } from './combat-view';
import { rollFormula } from './damage-parts';
import { ownCreatures } from './mine';

/** `roll`: the dice are owed; `sum`: the master took a part out and the sum is typed again; `wait`: rolled, the master applies it. */
export type OwedKind = 'roll' | 'sum' | 'wait';

export interface OwedDamage {
  readonly kind: OwedKind;
  /** The damage the button opens the sheet at (the oldest of a cast's). */
  readonly damage: PendingDamage;
  /** One line for each target. */
  readonly lines: readonly string[];
  /** The attack, spell or action by name; `''` when nothing on the page names it. */
  readonly name: string;
  /** The creature's label, or `''` for the character's own. */
  readonly creature: string;
  /** Of a `wait`: what was rolled and the master has yet to apply. */
  readonly amount: number;
}

/** The kind of notice a damage asks for, or `null` when it waits for nobody at this player's end. */
function kindOf(p: PendingDamage, target: Combatant): OwedKind | null {
  switch (p.status) {
    case PendingDamageStatus.AWAITING_ROLL:
      return 'roll';
    case PendingDamageStatus.AWAITING_GROUP_SUM:
      return 'sum';
    case PendingDamageStatus.ROLLED:
      // An NPC takes it as it is rolled; only a player's character waits for the master.
      return isPlayer(target) ? 'wait' : null;
    default:
      return null;
  }
}

/** The attack's or the spell's name in the options of who attacks, or `''`. */
function optionName(opts: GetTurnOptionsResponse, key: string): string {
  const attack = opts.options?.attacks.find((a) => a.attack?.key === key)?.attack;
  const spell = opts.options?.spells.find((s) => s.spell?.key === key)?.spell;
  return attack?.namePt || attack?.name || spell?.namePt || spell?.name || '';
}

function nameOf(e: Encounter, opts: GetTurnOptionsResponse, p: PendingDamage): string {
  const zone = e.zones.find((z) => z.spellKey === p.attackKey);
  return p.actionNamePt || optionName(opts, p.attackKey) || zone?.spellNamePt || '';
}

/** The dice as the sheet asks for them: "6d4", "8 + 3d4 + 3". */
function diceText(p: PendingDamage): string {
  if (p.parts.length > 0) {
    return rollFormula(p.parts, []);
  }
  const max = p.criticalMax > 0 ? `${p.criticalMax} + ` : '';
  const bonus = p.bonus === 0 ? '' : ` ${p.bonus < 0 ? '−' : '+'} ${Math.abs(p.bonus)}`;
  return `${max}${p.diceCount + p.extraDiceCount}d${p.diceSides}${bonus}`;
}

function lineOf(kind: OwedKind, p: PendingDamage, who: string, name: string, target: string) {
  const what = name ? `${name} em ${target}` : `Em ${target}`;
  const line = who ? `${who}: ${what}` : what;
  if (kind === 'sum') {
    return `${line}. O mestre tirou uma parte.`;
  }
  // A spell says what has gathered (a zone grows with the movement); a weapon or an action does not.
  return kind === 'roll' && p.attackKey.startsWith('spell:') ? `${line}: ${diceText(p)}` : line;
}

/** The notices of one combatant of the player's: the damages of one cast are one notice. */
function ofAttacker(
  e: Encounter,
  attacker: Combatant,
  creature: string,
  opts: GetTurnOptionsResponse | null | undefined,
): OwedDamage[] {
  const out: (OwedDamage & { lines: string[] })[] = [];
  const casts = new Map<string, number>();
  for (const p of opts?.pendingDamages ?? []) {
    const target = e.combatants.find((c) => c.id === p.targetId);
    const kind = target && p.attackerId === attacker.id ? kindOf(p, target) : null;
    if (!opts || !target || !kind) {
      continue;
    }
    const name = nameOf(e, opts, p);
    const line = lineOf(kind, p, creature, name, target.label);
    // A rolled damage has its own amount, so it never shares a notice.
    const cast = kind !== 'wait' && p.castId ? `${kind}:${p.castId}` : '';
    const at = cast ? casts.get(cast) : undefined;
    if (at !== undefined) {
      out[at].lines.push(line);
      continue;
    }
    if (cast) {
      casts.set(cast, out.length);
    }
    const amount = p.amountAfterSteps ?? p.amount;
    out.push({ kind, damage: p, lines: [line], name, creature, amount });
  }
  return out;
}

/**
 * The character's notices and then each creature's, each list in the server's order (oldest first). The options of a
 * combatant list its own damages only.
 */
export function owedDamages(
  e: Encounter,
  own: GetTurnOptionsResponse | null,
  creatures: ReadonlyMap<string, GetTurnOptionsResponse>,
): OwedDamage[] {
  const me = ownCombatant(e);
  if (!me) {
    return [];
  }
  return [
    ...ofAttacker(e, me, '', own),
    ...ownCreatures(e).flatMap((c) => ofAttacker(e, c, c.label, creatures.get(c.id))),
  ];
}

/**
 * The damages the cast sheet rolls for a spell of the player's that wait: every one of the key, or, when `only` names
 * one damage of the turn card, those of its cast.
 */
export function sheetDamages(
  opts: GetTurnOptionsResponse | null,
  ownId: string | undefined,
  key: string,
  only?: PendingDamage,
): PendingDamage[] {
  const sameCast = (p: PendingDamage) =>
    !only || (only.castId ? p.castId === only.castId : p.id === only.id);
  return (opts?.pendingDamages ?? []).filter(
    (p) => awaitsRoll(p) && p.attackerId === ownId && p.attackKey === key && sameCast(p),
  );
}
