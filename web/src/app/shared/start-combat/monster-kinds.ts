import { CombatantSide } from '../../../gen/meurpg/play/v1/combat_pb';
import type { CreatureSummary } from '../../../gen/meurpg/rules/v1/rules_pb';
import type { MonsterGroupSpec } from '../../core/combat/combat-client-types';
import { becomesText } from '../../core/combat/monsters';
import type { SavedStart } from './start-combat.types';

/** One kind of monster as the dialog holds it, of the saved encounter or picked from the bestiary. */
export interface MonsterKind {
  readonly key: string;
  readonly namePt: string;
  /** The base name the battle point kept (empty: the creature's Portuguese name). */
  readonly name: string;
  /** How many enter; 0 leaves the kind out. */
  readonly count: number;
  readonly hidden: boolean;
  /** The kind fights on the party's side. */
  readonly ally?: boolean;
  /** The master set "Escondido no início" himself: "Aliado" no longer moves it. */
  readonly chose?: boolean;
  /** How many the encounter keeps, or `null` for a creature picked in the dialog. */
  readonly kept: number | null;
}

/** The kinds a saved encounter opens with: the kept numbers, hidden as the point says. */
export function savedKinds(saved: SavedStart | null): readonly MonsterKind[] {
  return (saved?.groups ?? []).map((g) => ({
    key: g.key,
    namePt: g.namePt,
    name: g.name ?? '',
    count: g.count,
    hidden: saved!.hidden,
    kept: g.count,
  }));
}

/** The creature picked once more (up to `max`), or listed with one, hidden. */
export function withPicked(
  list: readonly MonsterKind[],
  c: CreatureSummary,
  max: number,
): readonly MonsterKind[] {
  return list.some((k) => k.key === c.key)
    ? list.map((k) => (k.key === c.key && k.count < max ? { ...k, count: k.count + 1 } : k))
    : [...list, { key: c.key, namePt: c.namePt, name: '', count: 1, hidden: true, kept: null }];
}

/** The second line of a kind's row: the names its copies take, and the kept number once the master changed it. */
export function kindSub(k: MonsterKind): string {
  return [
    k.count > 0 ? `Vira ${becomesText(k.name || k.namePt, k.count)}` : '',
    k.kept !== null && k.kept !== k.count ? `No encontro: ${k.kept}` : '',
  ]
    .filter(Boolean)
    .join(' · ');
}

/** An ally starts shown, unless the master set the switch himself. */
export function kindHidden(k: MonsterKind): boolean {
  return k.ally && !k.chose ? false : k.hidden;
}

/** The side a request names: only an ally's, an enemy's is the default. */
export function allySide(ally: boolean | undefined) {
  return ally ? { side: CombatantSide.PARTY } : {};
}

/** The groups a start sends: each kind with its own hidden, and none at 0. */
export function monsterGroups(kinds: readonly MonsterKind[]): MonsterGroupSpec[] {
  return kinds
    .filter((k) => k.count > 0)
    .map((k) => ({
      creatureKey: k.key,
      count: k.count,
      name: k.name,
      hidden: kindHidden(k),
      ...allySide(k.ally),
    }));
}
