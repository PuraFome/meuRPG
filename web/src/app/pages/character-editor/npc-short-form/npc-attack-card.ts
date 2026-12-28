import { Component, computed, input, output } from '@angular/core';
import { toObservable, toSignal } from '@angular/core/rxjs-interop';
import { ReactiveFormsModule } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';
import { startWith, switchMap } from 'rxjs';

import {
  DAMAGE_TYPE_OPTIONS,
  damageTypeLabel,
  formatDamageDice,
} from '../../../core/characters/character-labels';
import { metersText } from '../../../core/units';
import { BasicAttackFormGroup, distanceFeet, parseDice, parseSigned } from './basic-form';

/** "150 pés." under a distance, or nothing while it is empty or unreadable. */
function feetHint(text: string | undefined, tail: string): string {
  const ft = distanceFeet(text ?? '');
  return ft > 0 ? `${ft} pés${tail}.` : '';
}

/** What the sheet line says of the distances: "" for the 1,5 m melee attack. */
function rangeSaid(rangeFt: number, longFt: number): string {
  if (longFt > 0) {
    return `, alcance ${metersText(rangeFt)}; até ${metersText(longFt)} com desvantagem`;
  }
  if (rangeFt === 0) return '';
  return rangeFt <= 10
    ? `, corpo a corpo, ${metersText(rangeFt)}`
    : `, alcance ${metersText(rangeFt)}`;
}

/**
 * One attack of the NPC short form (E6-26): name, attack bonus, damage dice,
 * damage bonus and type, a remove button, and the "Na ficha:" line that
 * shows how the player will read it.
 */
@Component({
  selector: 'app-npc-attack-card',
  imports: [
    MatButtonModule,
    MatFormFieldModule,
    MatInputModule,
    MatSelectModule,
    ReactiveFormsModule,
  ],
  templateUrl: './npc-attack-card.html',
  styleUrl: './npc-attack-card.scss',
})
export class NpcAttackCard {
  readonly group = input.required<BasicAttackFormGroup>();
  /** 1-based, as the heading and the labels say it. */
  readonly number = input.required<number>();
  readonly remove = output<void>();

  protected readonly damageTypes = DAMAGE_TYPE_OPTIONS;

  /** The card's fields, again on every change (the summary reads them). */
  private readonly value = toSignal(
    toObservable(this.group).pipe(
      switchMap((group) => group.valueChanges.pipe(startWith(group.getRawValue()))),
    ),
    { initialValue: {} as Partial<ReturnType<BasicAttackFormGroup['getRawValue']>> },
  );

  protected readonly rangeHint = computed(() =>
    this.value().rangeM?.trim()
      ? feetHint(this.value().rangeM, '')
      : 'Vazio: corpo a corpo de 1,5 m.',
  );
  protected readonly longRangeHint = computed(() =>
    feetHint(this.value().longRangeM, ': até lá, com desvantagem'),
  );

  /** "Cimitarra, +4 para acertar, 1d6 + 2 de dano cortante", or nothing
   * while a field is still invalid. */
  protected readonly summary = computed(() => {
    const v = this.value();
    const dice = parseDice(v.dice ?? '');
    const attackBonus = parseSigned(v.attackBonus ?? '');
    const damageBonus = parseSigned(v.damageBonus ?? '');
    const rangeFt = distanceFeet(v.rangeM ?? '');
    const longFt = distanceFeet(v.longRangeM ?? '');
    const unread =
      !dice || attackBonus === null || damageBonus === null || Number.isNaN(rangeFt + longFt);
    if (unread || !v.name?.trim() || !v.damageType) {
      return null;
    }
    const to = (n: number) => (n >= 0 ? `+${n}` : `−${Math.abs(n)}`);
    return (
      `${v.name.trim()}, ${to(attackBonus)} para acertar, ` +
      `${formatDamageDice(dice.count, dice.sides, damageBonus)} de dano ${damageTypeLabel(v.damageType)}` +
      rangeSaid(rangeFt, longFt)
    );
  });
}
