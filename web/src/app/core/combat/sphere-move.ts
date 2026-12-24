import type {
  Combatant,
  PreviewSpellZoneMoveResponse,
  SpellZone,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { abilityName } from '../effects/ability-choice';
import { distanceText, metersText } from '../units';
import type { Square } from './combat-grid';
import { sameSquare, rangeFt as distanceFtOf } from './spell-area';
import { opposed } from './theatre';
import { zoneOutOfReach } from './zone-move';
import type { ZoneMoveListSpec } from './zone-move-list';
import { SPHERE_SPELL_KEY } from './zone-members';
import { NEAR_FT } from './zone-pattern';

/**
 * The words and rules of the move of Flaming Sphere: it rolls to the square picked, stops before a wall and rams the creature
 * on that square. On a map the server says where it stops and whom it hits (`PreviewSpellZoneMove`); this reads that answer
 * and nothing else, so a creature the answer does not name is never guessed. Without a map the caster names the creature hit.
 */

export function movesAsSphere(zone: Pick<SpellZone, 'spellKey'> | null): boolean {
  return zone?.spellKey === SPHERE_SPELL_KEY;
}

export interface Sentence {
  readonly strong: string;
  readonly rest: string;
}

/** "A esfera bate em Goblin 2 e para ao lado." and the save it asks. */
export function ramSentence(name: string, ability: string): Sentence {
  const test = ability ? `teste de ${ability}` : 'teste';
  return {
    strong: `A esfera bate em ${name} e para ao lado.`,
    rest: `${name} faz o ${test} agora.`,
  };
}

export function sphereAbility(zone: Pick<SpellZone, 'saveAbility' | 'saveAbilityNamePt'>): string {
  return abilityName(zone.saveAbility, zone.saveAbilityNamePt);
}

/** The list without a map: one creature or nobody. */
export function sphereListSpec(ability: string): ZoneMoveListSpec {
  return {
    pick: 'one',
    caption: 'A esfera bate em alguém? Escolha um.',
    none: { label: 'Em ninguém', sub: 'A esfera só muda de lugar' },
    note: 'O mestre confere quem está perto da esfera.',
    button: (names) => (names.length === 0 ? 'Mover a esfera' : 'Mover e bater'),
    status: (names) =>
      names.length === 0
        ? { strong: '', rest: 'A esfera muda de lugar e não bate em ninguém.' }
        : ramSentence(names[0], ability),
  };
}

export interface SphereMoveInput {
  readonly zone: SpellZone;
  readonly picked: Square | null;
  /** The server's answer for `picked`; `null` while there is none. */
  readonly answer: PreviewSpellZoneMoveResponse | null;
  readonly combatants: readonly Combatant[];
  /** The range that holds whoever moves, in feet; 0 for the master's own move. */
  readonly rangeFt: number;
  /** The master acting for the caster goes past the range, and the server warns him. */
  readonly warnsBeyond: boolean;
}

export interface SphereMoveView {
  /** The summary; empty with nothing to say. */
  readonly strong: string;
  readonly lines: readonly string[];
  /** The ally on the picked square. */
  readonly warning: Sentence | null;
  /** The server's answer is past the range for whoever it holds (the screen was old). */
  readonly refusal: string;
  readonly rammed: boolean;
  /** The sphere moves or hits, and the move can be sent. */
  readonly ready: boolean;
}

const SILENT: SphereMoveView = {
  strong: '',
  lines: [],
  warning: null,
  refusal: '',
  rammed: false,
  ready: false,
};

/** A creature on the caster's side, the caster itself aside, as the area picker reads "aliado". */
function allyWarning(owner: Combatant | undefined, hit: Combatant | undefined): Sentence | null {
  if (!owner || !hit || hit.id === owner.id || opposed(owner, hit)) {
    return null;
  }
  return {
    strong: `${hit.label} está nesse espaço.`,
    rest: 'A esfera atinge aliados também. Escolha outro espaço se não for isso.',
  };
}

function ramView(input: SphereMoveInput, rammedId: string): SphereMoveView {
  const { zone, combatants } = input;
  const hit = combatants.find((c) => c.id === rammedId);
  const words = ramSentence(hit?.label ?? 'uma criatura', sphereAbility(zone));
  const owner = combatants.find((c) => c.id === zone.ownerCombatantId);
  return {
    ...SILENT,
    strong: words.strong,
    lines: [words.rest],
    warning: allyWarning(owner, hit),
    rammed: true,
    ready: true,
  };
}

/** Where the sphere goes when it hits nobody: the distance, the wall or the range, and what the squares near it mean. */
function rollView(
  input: SphereMoveInput,
  from: Square,
  answer: PreviewSpellZoneMoveResponse,
): SphereMoveView {
  const stop = answer.origin ?? from;
  const distanceFt = distanceFtOf(from, stop);
  const lines: string[] = [];
  if (answer.stoppedByWall) {
    lines.push(`Há uma parede no caminho: a esfera para a ${metersText(distanceFt)}.`);
  } else if (input.rangeFt > 0 && answer.missingFt === 0) {
    lines.push(`Dentro do alcance, até ${metersText(input.rangeFt)}.`);
  }
  lines.push(`Quem terminar o turno a até ${metersText(NEAR_FT)} da esfera faz o teste.`);
  return { ...SILENT, strong: distanceText(distanceFt), lines, ready: !sameSquare(from, stop) };
}

export function sphereMoveView(input: SphereMoveInput): SphereMoveView {
  const { zone, picked, answer, rangeFt, warnsBeyond } = input;
  const from = zone.origin;
  if (!from || !picked || !answer || sameSquare(from, picked)) {
    return SILENT;
  }
  if (rangeFt > 0 && answer.missingFt > 0 && !warnsBeyond) {
    return { ...SILENT, refusal: zoneOutOfReach(answer.missingFt, rangeFt, 'a esfera') };
  }
  return answer.rammedId ? ramView(input, answer.rammedId) : rollView(input, from, answer);
}
