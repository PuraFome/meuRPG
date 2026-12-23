import { computed } from '@angular/core';

import type { CastTargetRow } from '../../../../core/combat/cast-flow';
import { isPlayer } from '../../../../core/combat/combat-view';
import { isCreature } from '../../../../core/combat/creature-names';
import {
  NO_WEAPON_NEAR,
  WEAPON_MISSING,
  pickedWeapon,
  weaponBlock,
  weaponLine,
} from '../../../../core/combat/weapon-choice';
import { idsWhere } from './cast-sheet-view';
import type { CastState } from './cast-state';

/** What the cast sheet asks of a spell cast on a weapon; nothing changes for any other spell. */
export class CastWeapon {
  /** The server lists a bonus at each slot only for a spell cast on a weapon. */
  readonly asks: boolean;
  private readonly bearer = computed(() =>
    this.s.data.targets?.targets.find((t) => t.combatantId === this.s.chosen()[0]),
  );
  readonly bearerId = computed(() => this.bearer()?.combatantId ?? '');
  readonly choices = computed(() => (this.asks ? (this.bearer()?.weaponChoices ?? []) : []));
  private readonly weapon = computed(() => pickedWeapon(this.choices(), this.s.weapon()));
  /** The weapon the cast sends; `''` when none is chosen. */
  readonly key = computed(() => this.weapon()?.key ?? '');
  readonly line = computed(() =>
    weaponLine(
      this.weapon(),
      this.bearer()?.label ?? '',
      this.s.data.targets?.weaponBonuses ?? [],
      this.s.slotLevel(),
    ),
  );
  readonly missing = computed(() => (this.asks && !this.key() ? WEAPON_MISSING : ''));
  private readonly npcs = computed(() =>
    idsWhere(
      this.s.data.state.encounter()?.combatants ?? [],
      (c) => !isPlayer(c) && !isCreature(c),
    ),
  );

  constructor(private readonly s: CastState) {
    this.asks = !!s.data.targets?.weaponBonuses.length;
  }

  /** The rows with the ones that cannot bear the spell off, after today's reasons (too far, cover); none at all, with its
   * sentence, when somebody is there and no weapon of theirs can take it. */
  list(rows: readonly CastTargetRow[]): { rows: readonly CastTargetRow[]; empty: string } {
    if (!this.asks) {
      return { rows, empty: '' };
    }
    const off = rows.map((r) => ({ ...r, blocked: r.blocked || this.why(r.id) }));
    const none = off.length > 0 && off.every((r) => r.blocked) && rows.some((r) => !r.blocked);
    return none ? { rows: [], empty: NO_WEAPON_NEAR } : { rows: off, empty: '' };
  }

  private why(id: string): string {
    const t = this.s.data.targets?.targets.find((x) => x.combatantId === id);
    return weaponBlock(t?.weaponChoices ?? [], !this.s.data.master && this.npcs().has(id));
  }
}
