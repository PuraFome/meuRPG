import { type Signal, computed, linkedSignal } from '@angular/core';

import {
  EncounterMode,
  PendingDamageStatus,
  type CombatLogSecondCreature,
  type DiceRoll,
  type Encounter,
  type PendingDamage,
  type SecondCreature,
} from '../../../gen/meurpg/play/v1/combat_pb';
import type { RollField } from '../../shared/multi-roll/multi-roll';
import { metersText } from '../units';
import { damageWords, rollFormula } from './combat-dice';
import { luckyText } from './lucky';

/** The second creature of a cantrip made with a weapon (#868): the question "Quem mais é atingido?" every road that
 * rolls such a damage asks. The list is the server's; nothing is added, hidden or counted here. */

/** The card that picks nobody; no combatant has this id. */
export const NOBODY = 'nobody';

/** The key of the typed field (and of its `TypedPart`) of the second damage. */
export const SECOND_PART_KEY = 'second';

export const SECOND_MISSING = 'Escolha uma criatura ou “Ninguém”.';

/** What the roll sends about the second creature: its id and, with physical dice, the sum of its dice. */
export interface SecondPick {
  readonly targetId: string;
  readonly sum?: number;
}

/** Whether the key is a cantrip made with a weapon ("<spell>@mesa@<weapon>"): its line is a weapon's attack. */
export function isWeaponCantripKey(key: string): boolean {
  return key.includes('@mesa@');
}

/** "Lâmina de Brasa" of the line's name "Lâmina de Brasa com Adaga", and "Adaga". */
export function cantripNames(name: string): { spell: string; weapon: string } {
  const at = name.lastIndexOf(' com ');
  return at < 0
    ? { spell: name, weapon: '' }
    : { spell: name.slice(0, at), weapon: name.slice(at + ' com '.length) };
}

/** The rows of a damage as the damage step names them: the weapon's row of a weapon cantrip is the weapon alone, the
 * spell having its own row. */
export function weaponAlone<
  T extends { readonly key?: string; readonly partKey?: string; readonly labelPt: string },
>(attackKey: string, parts: readonly T[]): readonly T[] {
  if (!isWeaponCantripKey(attackKey)) {
    return parts;
  }
  return parts.map((x) =>
    (x.key ?? x.partKey) === 'weapon'
      ? { ...x, labelPt: cantripNames(x.labelPt).weapon || x.labelPt }
      : x,
  );
}

/** "1d8 + 3", "1d8 − 1", "1d8" or the number alone. */
function amountText(count: number, sides: number, bonus: number): string {
  if (count === 0) {
    return `${bonus}`;
  }
  const flat = bonus === 0 ? '' : ` ${bonus < 0 ? '−' : '+'} ${Math.abs(bonus)}`;
  return `${count}d${sides}${flat}`;
}

/** "de fogo", "de dano cortante". */
function ofType(typePt: string): string {
  return damageWords(0, typePt).slice(2);
}

/** A card of the question, as `app-choice-cards` draws a row. */
interface SecondRow {
  readonly id: string;
  readonly title: string;
  readonly detail: string;
  readonly enabled: boolean;
  readonly reason: string;
}

/** A combat without a map (`theatre.ts` would close a cycle with the log, which imports this file). */
const noMap = (e: Encounter | null | undefined) => e?.mode === EncounterMode.THEATRE;

/** The choice of the second creature of the damage waiting for its roll. */
export class SecondChoice {
  readonly creatures: Signal<readonly SecondCreature[]>;
  /** The question is asked: the server listed somebody. */
  readonly asks: Signal<boolean>;
  /** It was asked of this damage, even if nobody is listed any more: what was typed stays on screen. */
  readonly asked: Signal<boolean>;
  /** The id of the card chosen, `NOBODY`, or `''` for nothing. */
  readonly chosen;

  constructor(
    private readonly pending: Signal<PendingDamage | null | undefined>,
    private readonly encounter: Signal<Encounter | null | undefined>,
  ) {
    this.creatures = computed(() => pending()?.secondCreatures ?? []);
    this.asks = computed(() => this.creatures().length > 0);
    this.asked = linkedSignal<{ id: string; asks: boolean }, boolean>({
      source: () => ({ id: pending()?.id ?? '', asks: this.asks() }),
      computation: (now, before) =>
        now.asks || (before?.source.id === now.id && before.value === true),
    });
    // Chosen from the start: one enemy alone, on a map. A damage read again keeps the choice while the creature is
    // listed, and chooses nothing once it left the list.
    this.chosen = linkedSignal<
      { id: string; creatures: readonly SecondCreature[]; theatre: boolean },
      string
    >({
      source: () => ({
        id: pending()?.id ?? '',
        creatures: this.creatures(),
        theatre: noMap(encounter()),
      }),
      computation: (now, before) => {
        const listed = (id: string) =>
          id === NOBODY || now.creatures.some((c) => c.combatantId === id);
        if (before && before.source.id === now.id && before.source.creatures.length > 0) {
          return listed(before.value) ? before.value : '';
        }
        const [only, ...rest] = now.creatures;
        return only && rest.length === 0 && !only.ally && !now.theatre ? only.combatantId : '';
      },
    });
  }

  readonly creature = computed(
    () => this.creatures().find((c) => c.combatantId === this.chosen()) ?? null,
  );

  /** A question is open with nothing chosen: the roll waits. */
  readonly missing = computed(() => this.asks() && this.chosen() === '');

  /** Why the roll waits, else `''`. */
  readonly reason = computed(() => (this.missing() ? SECOND_MISSING : ''));

  /** The reason's line, which only a damage that lists somebody has. */
  lineId(whyId: string): string {
    return this.asks() ? whyId : '';
  }

  readonly picked = computed(() => (this.chosen() ? [this.chosen()] : []));

  /** The reason line's id while the roll waits for the choice, else `''`. */
  describedBy(whyId: string): string {
    return this.missing() ? whyId : '';
  }

  pick(id: string): void {
    this.chosen.set(id);
  }

  /** "Quem mais é atingido? Uma criatura a até 1,5 m de Goblin 1.", or, with no map, what the master decides. */
  label(target: string): string {
    const within = metersText(this.pending()?.secondWithinFt ?? 0);
    const who = noMap(this.encounter()) ? 'O mestre decide quem está a' : 'Uma criatura a até';
    return `Quem mais é atingido? ${who} ${within} de ${target}.`;
  }

  readonly rows = computed<readonly SecondRow[]>(() => {
    const p = this.pending();
    const dice = p?.secondDice;
    const takes = dice
      ? `${amountText(dice.diceCount, dice.diceSides, dice.bonus)} ${ofType(dice.damageTypePt)}`
      : '';
    const critical = p?.critical ? ' · o crítico não dobra' : '';
    const row = (id: string, title: string, detail: string): SecondRow => ({
      id,
      title,
      detail,
      enabled: true,
      reason: '',
    });
    return [
      ...this.creatures().map((c) =>
        row(c.combatantId, c.label, `${c.player ? 'Jogador · ' : ''}${takes}${critical}`),
      ),
      row(NOBODY, 'Ninguém', ''),
    ];
  });

  /** The typed field of the second damage, the last one; none with nobody, or with no die to roll. */
  field(spell: string): RollField | null {
    const who = this.creature();
    const dice = this.pending()?.secondDice;
    if (!who || !dice || dice.diceCount <= 0) {
      return null;
    }
    const min = dice.diceCount;
    const max = dice.diceCount * dice.diceSides;
    return {
      key: SECOND_PART_KEY,
      label: `${spell} em ${who.label}: ${dice.diceCount}d${dice.diceSides}`,
      hint: min === max ? `Deve ser ${min}.` : `De ${min} a ${max}.`,
      min,
      max,
      apart: true,
    };
  }

  /** "Sem o + 3: o app soma o bônus, em Goblin 1 e em Goblin 2." while a creature is picked; else `otherwise`. */
  note(flat: number, target: string, otherwise: string): string {
    const who = this.creature();
    const bonus = this.pending()?.secondDice?.bonus ?? 0;
    if (!who || bonus === 0) {
      return otherwise;
    }
    const signed = (n: number) => `${n < 0 ? '−' : '+'} ${Math.abs(n)}`;
    if (flat === 0) {
      return `Sem o ${signed(bonus)}: o app soma o bônus, em ${who.label}.`;
    }
    return flat === bonus
      ? `Sem o ${signed(flat)}: o app soma o bônus, em ${target} e em ${who.label}.`
      : `Sem o ${signed(flat)} em ${target} e o ${signed(bonus)} em ${who.label}: o app soma os bônus.`;
  }

  /** What the roll sends: nothing with nobody. `sum` is the typed sum of the second dice. */
  send(sum?: number): SecondPick | undefined {
    const who = this.creature();
    if (!who) {
      return undefined;
    }
    return { targetId: who.combatantId, ...(sum === undefined ? {} : { sum }) };
  }
}

/** What the second creature took, as the result and the log say it: "7 de fogo" and "1d8 (4) + 3". */
export function secondWords(d: {
  readonly amount?: number;
  readonly damageTypePt: string;
  readonly roll?: DiceRoll;
}): { readonly words: string; readonly formula: string } {
  const roll = d.roll;
  const dice = roll && roll.diceCount > 0 ? rollFormula(roll).replace(/ = \d+$/, '') : '';
  // A die a feature rolled again names it; one with no name is Great Weapon Fighting's.
  const again = (roll?.rerolled ?? [])
    .filter((r) => r.sourceKey === '')
    .map((r) => `rolou de novo ${r.from}→${r.to}`);
  return {
    words: damageWords(d.amount ?? 0, d.damageTypePt),
    formula: [dice, ...again, luckyText(roll)].filter(Boolean).join(' · '),
  };
}

/** The second creature in the attack's line of the log: "Também em Goblin 2: 7 de fogo · 1d8 (4) + 3". */
export function secondNote(second: CombatLogSecondCreature | undefined): string {
  const d = second?.damage;
  if (!second || !d) {
    return '';
  }
  const { words, formula } = secondWords(d);
  const target = second.targetLabel || 'alguém';
  let out = `Também em ${target}: ${words}${formula ? ` · ${formula}` : ''}`;
  if (d.status === PendingDamageStatus.ROLLED) {
    out += ', esperando o mestre aplicar';
  } else if (d.status === PendingDamageStatus.DISCARDED) {
    out += ' (descartado)';
  }
  if (d.targetDefeated) {
    out += `. ${target} derrotado`;
  } else if (d.targetDown) {
    out += `. ${target} caiu`;
  }
  return out;
}
