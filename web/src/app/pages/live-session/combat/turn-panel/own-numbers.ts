import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  input,
  linkedSignal,
  untracked,
  type WritableSignal,
} from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import type { Combatant } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { freeText } from '../../../../core/combat/cast-flow';
import { combatPool } from '../../../../core/combat/form-pool';
import type { Hurt, SaidElsewhere } from '../../../../core/combat/hit-news';
import { hitShort, hitSentence } from '../../../../core/combat/own-hit';
import type { PactSlotsVm, SlotUsageVm } from '../../../../core/play/resource-usage.types';
import { SlotDots } from '../../../../shared/slot-dots/slot-dots';
import { armorClassNow } from '../../../../core/combat/combat-effects';

/** The player's slots as the turn card reads them. */
export interface OwnSlots {
  readonly usage: readonly SlotUsageVm[];
  readonly pact: PactSlotsVm | null;
}

/** The player's hit points as the vitals hold them. */
export interface OwnHitPoints {
  readonly current: number;
  readonly max: number;
  readonly temporary?: number;
}

/**
 * "PV 23 de 23 · CA 12 · 1º ○○○● 2º ○○" (C4-03): the character's own numbers under the turn's title, so the hit points, the armor
 * class and the slots are on the first screen. The line stays one line on a phone: from 440px each circle has its rings and "3 de 4";
 * below, the count "3/4" takes the place of the rings (and below 320px the icons go), the words still being the circle's accessible name. Only the player's own numbers are here (RN-20); an open ring is a free slot, a
 * crossed disc a used one, and each circle's words ("3 livres de 4") are its accessible name.
 */
@Component({
  selector: 'app-own-numbers',
  host: {
    '[class.block]': 'block()',
    '[class.hurt]': '!!hit()',
  },
  imports: [MatIconModule, SlotDots],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (pvText(); as pv) {
      <span class="num num--pv">
        <mat-icon aria-hidden="true">favorite_border</mat-icon><b>PV {{ pv }}</b>
        @if (hit() && !block()) {
          <span class="num--hit">
            <span class="short" aria-hidden="true">{{ short() }}</span>
            <span class="mr-visually-hidden">{{ hit() }}</span>
          </span>
        }
      </span>
    }
    @if (temporary() !== null && (temporary() || !block())) {
      <span class="num num--temp">+{{ temporary() }} temporários</span>
    }
    @if (hit() && block()) {
      <span class="num num--hit">{{ hit() }}</span>
    } @else {
    @if (shownArmorClass() !== null) {
      <span class="num"><mat-icon aria-hidden="true">shield</mat-icon>CA {{ shownArmorClass() }}</span>
    }
    @if (rows().length) {
      <span class="num" role="group" aria-label="Espaços de magia">
        <mat-icon aria-hidden="true">auto_fix_high</mat-icon>
        @for (r of rows(); track r.name) {
          <span class="slot" role="img" [attr.aria-label]="r.name + ': ' + r.text">
            <span aria-hidden="true">{{ r.short }}</span>
            <app-slot-dots size="small" [total]="r.total" [used]="r.used" />
            <span class="slot__free slot__free--long" aria-hidden="true">{{ r.total - r.used }} de {{ r.total }}</span>
            <span class="slot__free slot__free--short" aria-hidden="true">{{ r.total - r.used }}/{{ r.total }}</span>
          </span>
        }
      </span>
    }
    }
  `,
  styleUrl: './own-numbers.scss',
})
export class OwnNumbers {
  readonly own = input.required<Combatant>();
  readonly armorClass = input<number | null>(null);
  readonly slots = input<OwnSlots>({ usage: [], pact: null });
  /** Where the numbers come from when the combatant has none: the player's vitals. */
  readonly hitPoints = input<OwnHitPoints | null>(null);

  /** What hurt the character a moment ago: its sentence takes the place of the armor class and the slots. */
  readonly hurt = input<Hurt | null>(null);
  /** Told that this line says the character's numbers, by a line that stands without the turn's card. */
  readonly says = input<WritableSignal<SaidElsewhere> | null>(null);
  /** The card's own block off the turn: the hit points large, the rest beside them, one height in every state. */
  readonly block = input(false);

  /** `null` until there are some: the one row then keeps the tag, as "+0", so that it loses no line. */
  protected readonly temporary = linkedSignal<number, number | null>({
    source: () => this.hitPoints()?.temporary ?? 0,
    computation: (now, before) => now || (before?.value == null ? null : 0),
  });

  protected readonly hit = computed(() => {
    const hurt = this.hurt();
    return hurt ? hitSentence(hurt, this.temporary() ?? 0) : '';
  });
  protected readonly short = computed(() => {
    const hurt = this.hurt();
    return hurt ? hitShort(hurt) : '';
  });

  constructor() {
    effect((onCleanup) => {
      const says = this.says();
      untracked(() => says?.set('card'));
      onCleanup(() => says?.set(false));
    });
  }

  /** `armorClass` is without the bonus and the floor, which are the combatant's. */
  protected readonly shownArmorClass = computed(() => {
    const base = this.armorClass();
    const own = this.own();
    return base === null ? null : armorClassNow(base, own.armorClassBonus, own.armorClassMin);
  });
  protected readonly pvText = computed(() => {
    const pool = combatPool(this.own()) ?? this.hitPoints();
    return pool ? `${pool.current} de ${pool.max}` : '';
  });

  protected readonly rows = computed(() => {
    const { usage, pact } = this.slots();
    const rows = usage
      .filter((u) => u.total > 0)
      .map((u) => ({
        name: `${u.level}º nível`,
        short: `${u.level}º`,
        total: u.total,
        used: u.used,
        text: freeText(u.total - u.used, u.total),
      }));
    if (pact && pact.total > 0) {
      rows.push({
        name: `${pact.slotLevel}º nível (pacto)`,
        short: `${pact.slotLevel}º pacto`,
        total: pact.total,
        used: pact.used,
        text: freeText(pact.total - pact.used, pact.total),
      });
    }
    return rows;
  });
}
