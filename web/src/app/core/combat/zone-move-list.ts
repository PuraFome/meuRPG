import type { Combatant, SpellZone } from '../../../gen/meurpg/play/v1/combat_pb';
import type { CastTargetRow, TargetRule } from './cast-flow';
import { isPlayer } from './combat-view';
import { isCreature } from './creature-names';
import { sphereListSpec } from './sphere-move';
import { healthWord, SPHERE_SPELL_KEY } from './zone-members';

/**
 * The caster's move of an area in a combat without a map (RN-37): there is no square to pick, so the sheet lists
 * combatants. What each spell asks and says is data here; a spell with no entry reads the general words.
 */

interface Sentence {
  readonly strong: string;
  readonly rest: string;
}

export interface ZoneMoveListSpec {
  /** Check boxes, or a choice of one. */
  readonly pick: 'several' | 'one';
  readonly caption: string;
  /** The row that means nobody, first in a choice of one and chosen at the start. */
  readonly none?: { readonly label: string; readonly sub: string };
  readonly note: string;
  /** The filled button's words for this pick. */
  readonly button: (names: readonly string[]) => string;
  /** What moving with this pick does; `names` are the marked combatants. */
  readonly status: (names: readonly string[]) => Sentence;
}

function newArea(names: readonly string[]): Sentence {
  const n = names.length;
  if (n === 0) {
    return { strong: 'Ninguém na nova área.', rest: '' };
  }
  return n === 1
    ? {
        strong: '1 criatura na nova área.',
        rest: 'Faz o teste na primeira vez que estiver ali num turno.',
      }
    : {
        strong: `${n} criaturas na nova área.`,
        rest: 'Fazem o teste na primeira vez que estiverem ali num turno.',
      };
}

const GENERAL: ZoneMoveListSpec = {
  pick: 'several',
  caption: 'Quem fica na nova área? Marque todos.',
  note: 'O mestre confere quem está na área.',
  button: () => 'Mover a zona',
  status: newArea,
};

const SPECS: Readonly<Record<string, ZoneMoveListSpec>> = {
  'spell:moonbeam': { ...GENERAL, button: () => 'Mover o raio' },
};

/** `ability` is the save's name in Portuguese, which the sphere's words carry. */
export function zoneMoveListSpec(spellKey: string, ability = ''): ZoneMoveListSpec {
  return spellKey === SPHERE_SPELL_KEY ? sphereListSpec(ability) : (SPECS[spellKey] ?? GENERAL);
}

export interface ZoneMoveList {
  readonly rows: readonly CastTargetRow[];
  readonly rule: TargetRule;
  /** Marked when the sheet opens. */
  readonly start: readonly string[];
}

/** Who moves: the caster's player, the master acting for the caster ("Agir por"), or the master on his own. */
export type ZoneMover = 'player' | 'actFor' | 'master';

const row = (id: string, label: string, sub: string, blocked = ''): CastTargetRow => ({
  id,
  label,
  sub,
  blocked,
  cover: '',
  coverMark: null,
});

/**
 * The standing combatants whoever moves the area sees, in the order of the turns. A player's encounter already carries
 * only those; the master acting for a player's character leaves the hidden ones out, as the server refuses them.
 */
export function zoneMoveList(
  zone: SpellZone,
  combatants: readonly Combatant[],
  mover: ZoneMover,
  spec = zoneMoveListSpec(zone.spellKey),
): ZoneMoveList {
  const owner = combatants.find((c) => c.id === zone.ownerCombatantId);
  const playerEyes = mover === 'actFor' && !!owner && isPlayer(owner);
  const listed = combatants.filter(
    (c) => !c.defeated && !(playerEyes && c.hidden && c.id !== owner?.id),
  );
  const spared = new Set(zone.sparedIds ?? []);
  const rows = listed.map((c) =>
    row(
      c.id,
      mover === 'player' && c.id === zone.ownerCombatantId ? `${c.label} (você)` : c.label,
      isPlayer(c) && !isCreature(c) ? 'Jogador' : healthWord(c),
      spared.has(c.id) ? 'A magia poupa este lado.' : '',
    ),
  );
  const none = spec.none ? [row('', spec.none.label, spec.none.sub)] : [];
  const inside = rows.filter((r) => !r.blocked && zone.occupantIds.includes(r.id)).map((r) => r.id);
  return {
    rows: [...none, ...rows],
    rule:
      spec.pick === 'one'
        ? { kind: 'single', max: 1, min: 0 }
        : { kind: 'multi', max: rows.length, min: 0 },
    start: spec.pick === 'one' ? (spec.none ? [''] : []) : inside,
  };
}
