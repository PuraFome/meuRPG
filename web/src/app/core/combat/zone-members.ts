import { type Combatant, CombatantState } from '../../../gen/meurpg/play/v1/combat_pb';
import { article } from '../format/article';
import { metersText } from '../units';
import { combatantInitial, isPlayer } from './combat-view';
import { isCreature } from './creature-names';
import { conditionName } from './conditions';
import { stateWord } from './state-word';

/**
 * Who is in the area of a spell zone in a combat without a map (RN-37): the words of the card and of the master's edit,
 * and the pure model of the edit. The master says who is inside; the app asks the saves.
 */

/** A square's side, in feet: the near ring of the sphere and the step Spike Growth hurts by. */
const SQUARE_FT = 5;

/** The sphere asks who is near it, not who is in it: its own words on the card, the map and the log. */
export const SPHERE_SPELL_KEY = 'spell:flaming-sphere';

/** Where a combatant is: out of the area, inside it, or in the second group (near the sphere or the burning side). */
export type Place = 'out' | 'in' | 'near';

/** The zone as the edit reads it. */
export interface ZoneMembersSource {
  readonly zoneId: string;
  readonly spellKey: string;
  readonly spellName: string;
  readonly ownerId: string;
  readonly ownerLabel: string;
  readonly ownerPlayer: boolean;
  readonly sizeFt: number;
  readonly damageDice: string;
  readonly saveAbility: string;
  /** The zone restrains who it catches. */
  readonly restrains: boolean;
  readonly inside: readonly string[];
  readonly near: readonly string[];
  readonly spared: readonly string[];
  readonly caught: readonly string[];
  readonly catches: readonly string[];
}

/** A combatant as the card shows it next to the zone. */
export interface MemberToken {
  readonly initial: string;
  readonly npc: boolean;
  readonly creature: boolean;
  readonly hidden: boolean;
}

export function memberToken(c: Combatant | undefined, label = c?.label ?? ''): MemberToken {
  return {
    initial: combatantInitial(label),
    npc: !!c && !isPlayer(c) && !isCreature(c),
    creature: !!c && isCreature(c),
    hidden: c?.hidden ?? false,
  };
}

interface Sentence {
  readonly strong: string;
  readonly rest: string;
  /** A save or damage is asked now. */
  readonly asks: boolean;
}

/** What a spell words differently; the fields it leaves out read the general words. */
interface SpellWords {
  readonly title?: (z: ZoneMembersSource) => string;
  readonly intro?: string;
  /** The group a checkbox row writes: the sphere's list is who is near it. */
  readonly group?: 'near';
  /** The groups of each row: three choices instead of a checkbox. */
  readonly choices?: readonly { readonly value: Place; readonly label: string }[];
  readonly groupLabel?: (name: string) => string;
  /** The word beside a row that came in. */
  readonly enterTag?: string;
  readonly enterHead?: (name: string) => string;
  readonly enterRest?: (z: ZoneMembersSource) => Omit<Sentence, 'strong'>;
  readonly caughtHead?: (name: string) => string;
  readonly nearHead?: (name: string) => string;
  readonly nearRest?: string;
  /** The card: the chip of who is listed, the button and the line of nobody. */
  readonly here?: string;
  readonly nearHere?: string;
  readonly button?: string;
  readonly nobody?: string;
  /** The line of when the app asks, in place of the one read from the moments. */
  readonly when?: string;
}

const WORDS: Readonly<Record<string, SpellWords>> = {
  'spell:entangle': {
    title: () => 'Quem está na área da Constrição?',
    intro: 'Quem entra depois não faz teste: ela só prende quem estava ali na conjuração.',
    enterRest: () => ({ rest: 'sem teste. O terreno ali é difícil.', asks: false }),
  },
  'spell:grease': { title: () => 'Quem está na Área Escorregadia?' },
  'spell:darkness': { title: () => 'Quem está na área da Escuridão?' },
  'spell:spirit-guardians': {
    title: (z) =>
      `Quem está a até ${metersText(z.sizeFt)} ${
        z.ownerPlayer ? 'de' : article(z.ownerLabel) === 'a' ? 'da' : 'do'
      } ${z.ownerLabel}?`,
  },
  'spell:spike-growth': {
    intro: `Quem anda ali dentro se fere a cada ${metersText(SQUARE_FT)}.`,
    enterRest: (z) => ({
      rest: `sem teste. Cada ${metersText(SQUARE_FT)} que gastar ali dentro fere ${z.damageDice}.`,
      asks: false,
    }),
  },
  'spell:wall-of-fire': {
    title: () => 'Onde está cada um, na Muralha de Fogo?',
    intro: 'Sem mapa, você diz quem está na muralha e quem está perto do lado que queima.',
    choices: [
      { value: 'out', label: 'Fora' },
      { value: 'in', label: 'Na muralha' },
      { value: 'near', label: 'Perto do lado que queima' },
    ],
    groupLabel: (name) => `Onde está ${name}`,
    enterHead: (name) => `${name} entra na muralha:`,
    enterRest: () => ({ rest: 'sofre o dano agora, sem teste.', asks: true }),
    caughtHead: (name) => `${name} já sofreu o dano neste turno:`,
    nearHead: (name) => `${name} fica perto do lado que queima:`,
    nearRest: 'sem dano agora.',
    nearHere: 'Perto do lado que queima',
  },
  [SPHERE_SPELL_KEY]: {
    title: () => `Quem está a até ${metersText(SQUARE_FT)} da esfera?`,
    intro: 'Sem mapa, você diz quem chega perto e quem se afasta.',
    group: 'near',
    enterTag: 'chega',
    nearHead: (name) => `${name} chega perto:`,
    nearRest: 'sem teste agora. Faz o teste se terminar o turno ali.',
    nearHere: 'Perto',
    button: 'Quem está perto',
    nobody: 'Ninguém perto dela.',
    when: `Pega quem termina o turno a até ${metersText(SQUARE_FT)} dela.`,
  },
};

const words = (spellKey: string): SpellWords => WORDS[spellKey] ?? {};

export interface MembersTitle {
  readonly title: string;
  readonly intro: string;
  /** The accessible name of the list. */
  readonly listLabel: string;
}

export function membersTitle(z: ZoneMembersSource): MembersTitle {
  const w = words(z.spellKey);
  const of = `${article(z.spellName) === 'a' ? 'da' : 'do'} ${z.spellName}`;
  const title = w.title?.(z) ?? `Quem está na área ${of}?`;
  return {
    title,
    intro: w.intro ?? 'Sem mapa, você diz quem entra e quem sai.',
    listLabel: title.replace(/\?$/, ''),
  };
}

/** "Pega quem entra e quem começa o turno ali.": when the app asks; empty when the zone sent no moment. */
export function catchesLine(catches: readonly string[], spellKey: string): string {
  const own = words(spellKey).when;
  if (own && catches.length > 0) {
    return own;
  }
  const whom = (
    [
      ['enter', 'quem entra'],
      ['start', 'quem começa o turno'],
      ['turn_end', 'quem termina o turno'],
    ] as const
  ).flatMap(([key, text]) => (catches.includes(key) ? [text] : []));
  if (whom.length === 0) {
    return catches.includes('travel')
      ? `Quem anda ali dentro se fere a cada ${metersText(SQUARE_FT)}.`
      : '';
  }
  const list =
    whom.length === 1 ? whom[0] : `${whom.slice(0, -1).join(', ')} e ${whom[whom.length - 1]}`;
  return `Pega ${list} ali.`;
}

export interface CardWords {
  readonly here: string;
  readonly nearHere: string;
  readonly button: string;
  readonly nobody: string;
}

export function cardWords(spellKey: string): CardWords {
  const w = words(spellKey);
  return {
    here: w.here ?? 'Aqui',
    nearHere: w.nearHere ?? 'Perto',
    button: w.button ?? 'Quem está na área',
    nobody: w.nobody ?? 'Ninguém na área.',
  };
}

/** The master's own changes: where he put each combatant he touched. The rest follows the list of the server. */
export type MembersDraft = ReadonlyMap<string, Place>;

/** The draft with the combatant put there: one put back where the list has it is no change of the master's. */
export function putIn(
  z: ZoneMembersSource,
  draft: MembersDraft,
  id: string,
  at: Place,
): MembersDraft {
  const next = new Map(draft);
  if (listed(z, id) === at) {
    next.delete(id);
  } else {
    next.set(id, at);
  }
  return next;
}

function listed(z: ZoneMembersSource, id: string): Place {
  return z.inside.includes(id) ? 'in' : z.near.includes(id) ? 'near' : 'out';
}

export interface MemberRow extends MemberToken {
  readonly id: string;
  readonly label: string;
  /** "Ileso", "Ferido · Impedido". */
  readonly state: string;
  /** The zone spares it: out, and not markable. */
  readonly spared: boolean;
  readonly place: Place;
  /** "entra", "chega", "perto", "sai" or empty. */
  readonly change: string;
}

export interface MembersChoice {
  readonly value: Place;
  readonly label: string;
}

export interface MembersModel {
  readonly rows: readonly MemberRow[];
  /** The place a marked checkbox means. */
  readonly markedAs: 'in' | 'near';
  /** Three places per row, for a zone that has them; else a checkbox. */
  readonly choices: readonly MembersChoice[] | null;
  readonly groupLabel: (name: string) => string;
  /** One sentence per change, the ones who come first. */
  readonly sentences: readonly { readonly strong: string; readonly rest: string }[];
  readonly asks: boolean;
  readonly dirty: boolean;
  readonly members: readonly { readonly combatantId: string; readonly near: boolean }[];
  /** The list of the server as the edit reads it. */
  readonly seen: readonly { readonly combatantId: string; readonly near: boolean }[];
}

/** The state word of the row. A character whose hit points the reader sees comes with the numbers alone. */
export function healthWord(c: Combatant): string {
  const word = stateWord(c.state, isPlayer(c) ? c.label : '');
  const { hitPointsCurrent: now, hitPointsMax: max } = c;
  if (word || now === undefined || !max) {
    return word;
  }
  return stateWord(
    now >= max
      ? CombatantState.UNHURT
      : now * 2 > max
        ? CombatantState.HURT
        : CombatantState.BADLY_HURT,
  );
}

function enterSentence(z: ZoneMembersSource, c: Combatant): Sentence {
  const w = words(z.spellKey);
  const enters = z.catches.includes('enter');
  if (enters && z.caught.includes(c.id)) {
    const head = w.caughtHead?.(c.label) ?? `${c.label} já fez o teste neste turno:`;
    return { strong: head, rest: 'entra sem outro.', asks: false };
  }
  const general = !enters
    ? { rest: 'sem teste.', asks: false }
    : z.saveAbility === ''
      ? { rest: 'sofre o dano agora, sem teste.', asks: true }
      : { rest: 'faz o teste agora.', asks: true };
  return {
    strong: w.enterHead?.(c.label) ?? `${c.label} entra:`,
    ...(w.enterRest?.(z) ?? general),
  };
}

export function membersModel(
  z: ZoneMembersSource,
  combatants: readonly Combatant[],
  draft: MembersDraft,
): MembersModel {
  const w = words(z.spellKey);
  const markedAs = w.group === 'near' ? 'near' : 'in';
  const standing = combatants.filter((c) => !c.defeated);
  const rows = standing.map((c): MemberRow & { readonly was: Place } => {
    const spared = z.spared.includes(c.id);
    const was = listed(z, c.id);
    const place = spared ? 'out' : (draft.get(c.id) ?? was);
    const restrained = z.restrains && c.conditions.includes('condition:restrained');
    let change = '';
    if (!spared && place !== was) {
      change = place === 'out' ? 'sai' : (w.enterTag ?? (place === 'near' ? 'perto' : 'entra'));
    }
    return {
      ...memberToken(c),
      id: c.id,
      label: c.label,
      state: [healthWord(c), restrained ? conditionName('condition:restrained') : '']
        .filter(Boolean)
        .join(' · '),
      spared,
      place,
      was,
      change,
    };
  });
  const ordered = [...rows.filter((r) => !r.spared), ...rows.filter((r) => r.spared)];
  const changed = ordered.filter((r) => r.change !== '');
  const byId = new Map(standing.map((c) => [c.id, c]));
  const entering = changed
    .filter((r) => r.place === 'in')
    .map((r) => enterSentence(z, byId.get(r.id)!));
  const nearing = changed
    .filter((r) => r.place === 'near')
    .map((r) => ({
      strong: w.nearHead?.(r.label) ?? `${r.label} fica perto:`,
      rest: w.nearRest ?? 'sem teste agora.',
      asks: false,
    }));
  const leaving = changed
    .filter((r) => r.place === 'out')
    .map((r) => ({ strong: `${r.label} sai.`, rest: '', asks: false }));
  const sentences = [...entering, ...nearing, ...leaving];
  return {
    rows: ordered,
    markedAs,
    choices: w.choices ?? null,
    groupLabel: w.groupLabel ?? ((name) => `Onde está ${name}`),
    sentences,
    asks: sentences.some((s) => s.asks),
    dirty: changed.length > 0,
    members: rows
      .filter((r) => r.place !== 'out')
      .map((r) => ({ combatantId: r.id, near: r.place === 'near' })),
    seen: [
      ...z.inside.map((id) => ({ combatantId: id, near: false })),
      ...z.near.map((id) => ({ combatantId: id, near: true })),
    ],
  };
}
