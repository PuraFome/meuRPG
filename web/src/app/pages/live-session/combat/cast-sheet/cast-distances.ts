import { type Signal, computed, effect, untracked } from '@angular/core';

import type { AttackDistance } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { SpellRangeKind } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { type DistanceList, followDistances } from '../../../../core/combat/live-distances';
import { type DistanceRow, distanceLineId, distanceRow } from '../../../../core/combat/reach-mark';
import type { CastState } from './cast-state';

/** Without a map, a spell that rolls to hit: how far each target is. A plain class `CastChoices` builds, in its
 * constructor (it follows the fight with an effect). */
export class CastDistances {
  /** The spell's targets and distances, as the fight has them now. */
  readonly far: Signal<DistanceList>;
  readonly rows: Signal<ReadonlyMap<string, DistanceRow>> = computed(() => {
    const rows = new Map<string, DistanceRow>();
    const targets = this.far();
    if (this.host.kind() !== 'attack') {
      return rows;
    }
    for (const t of targets.targets) {
      const row = distanceRow({
        distances: targets.distances,
        target: t,
        attack: {
          ranged: this.s.details()?.range?.kind === SpellRangeKind.RANGED,
          thrownMelee: false,
        },
        master: !!this.s.data.master,
        picked: this.s.distances()[t.combatantId],
      });
      if (row) {
        rows.set(t.combatantId, row);
      }
    }
    return rows;
  });
  /** The rows of the targets the cast goes to (ticked, or given a ray). */
  private readonly aimedRows = computed(() =>
    [...this.rows()].filter(([id]) => this.host.aimed(id)),
  );
  /** The line the roll buttons are described by: a choice beyond the range, the player's or the master's; `''` for none. */
  readonly beyondLineId = computed(() => {
    const found =
      this.aimedRows().find(([, r]) => r.refused) ?? this.aimedRows().find(([, r]) => r.mark);
    return found ? distanceLineId(found[0]) : '';
  });
  /** A player's choice does not reach: nothing is rolled. */
  readonly refused = computed(() => this.aimedRows().some(([, r]) => r.refused));
  /** The distance last drawn for each target. */
  private drawn = new Map<string, AttackDistance>();

  constructor(
    private readonly s: CastState,
    private readonly host: {
      readonly kind: () => string;
      /** The cast goes to this target. */
      readonly aimed: (id: string) => boolean;
      /** A choice the cast rolls with changed under the person. */
      readonly changed: () => void;
    },
  ) {
    this.far = followDistances(
      { targets: s.data.targets?.targets ?? [], distances: s.data.targets?.distances ?? [] },
      () => (s.sent() || s.done() ? undefined : s.data.liveTargets?.()),
    );
    effect(() => {
      const rows = this.rows();
      untracked(() => this.follow(rows));
    });
  }

  pick(m: { id: string; distance: AttackDistance }): void {
    this.s.distances.update((d) => ({ ...d, [m.id]: m.distance }));
    this.drawn.set(m.id, m.distance);
  }

  /** A target left out of the cast opens its choice anew when it comes back. */
  forget(): void {
    this.s.distances.update((d) =>
      Object.fromEntries(Object.entries(d).filter(([id]) => this.host.aimed(id))),
    );
  }

  /** The fight changed a choice under the person: another cast, and a pick whose entry went is forgotten. What is typed
   * stays: a roll whose number of d20 changes is drawn by another picker. Once the cast is rolled, nothing changes. */
  private follow(rows: ReadonlyMap<string, DistanceRow>): void {
    if (this.s.done()) {
      return;
    }
    const moved = [...this.drawn].filter(([id, value]) => rows.get(id)?.value !== value);
    this.drawn = new Map([...rows].map(([id, row]) => [id, row.value]));
    if (moved.length === 0) {
      return;
    }
    const gone = new Set(moved.map(([id]) => id));
    this.s.distances.update((d) =>
      Object.fromEntries(
        Object.entries(d).filter(([id, value]) => !gone.has(id) || rows.get(id)?.value === value),
      ),
    );
    if (moved.some(([id]) => this.host.aimed(id))) {
      this.host.changed();
    }
  }
}
