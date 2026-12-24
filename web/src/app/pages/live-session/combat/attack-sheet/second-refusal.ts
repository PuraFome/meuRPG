import { ElementRef, Injector, afterNextRender, effect, inject, untracked } from '@angular/core';
import { Code, ConnectError } from '@connectrpc/connect';

import type { CombatClient } from '../../../../core/combat/combat-client';
import type { PendingDamage, SecondCreature } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { GENERIC_FAILURE } from '../../../../core/connect/connect-errors';
import type { AttackState } from './attack-state';

/** The one "not found" of a roll with a second creature: it left the list between the choice and the roll. */
export function secondLeft(err: unknown): boolean {
  return ConnectError.from(err, Code.Unavailable).code === Code.NotFound;
}

/** What the screen says of the creature that left: with somebody still to pick, it asks to choose again. */
export function secondLeftText(now: PendingDamage, label: string): string {
  return now.secondCreatures.length > 0
    ? 'Essa criatura não está mais na lista. Nada foi rolado. Escolha de novo quem mais é atingido.'
    : `${label} não está mais ao alcance. Nada foi rolado.`;
}

/** The damage as it is now, when the creature picked is no longer on its list; `'unsure'` when the list could not be
 * read or still has it; `null` when the refusal was about something else. The server says both as "not found", so the
 * list itself is what tells them apart. */
export async function secondGone(
  api: Pick<CombatClient, 'moves'>,
  where: { campaignId: string; encounterId: string; attackerId: string },
  pendingId: string,
  targetId: string,
  err: unknown,
): Promise<PendingDamage | 'unsure' | null> {
  if (!secondLeft(err)) {
    return null;
  }
  try {
    const { campaignId, encounterId, attackerId } = where;
    const res = await api.moves.turnOptions(campaignId, encounterId, attackerId);
    const now = res.pendingDamages.find((p) => p.id === pendingId);
    if (!now) {
      return null;
    }
    return now.secondCreatures.some((c) => c.combatantId === targetId) ? 'unsure' : now;
  } catch {
    return 'unsure';
  }
}

/** Nothing was rolled: says so and takes the list as it is now, the marks and the typed sums kept; any other refusal
 * keeps its own words (`otherwise`). An answer that comes after the sheet moved on changes nothing. */
export async function refuseSecond(
  s: AttackState,
  api: Pick<CombatClient, 'moves'>,
  who: SecondCreature,
  err: unknown,
  otherwise: () => void,
): Promise<void> {
  const waiting = s.pending();
  if (!waiting) {
    otherwise();
    return;
  }
  const stage = s.stage();
  const now = await secondGone(api, s.data, waiting.id, who.combatantId, err);
  if (s.pending()?.id !== waiting.id || s.stage() !== stage) {
    return;
  }
  if (now === null) {
    otherwise();
  } else if (now === 'unsure') {
    s.error.set(GENERIC_FAILURE);
  } else {
    s.error.set(secondLeftText(now, who.label));
    s.pending.set({ ...now, parts: waiting.parts });
    s.lostFocus.set(true);
  }
}

/** After a refusal that took away the field the player was in, the focus goes to the question, or to the roll button
 * when no question is left. Without scrolling, which would move the whole sheet. Called in the sheet's constructor. */
export function watchLostFocus(s: AttackState): void {
  const sheet = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  const injector = inject(Injector);
  effect(() => {
    if (s.lostFocus() && !s.busy()) {
      untracked(() => s.lostFocus.set(false));
      afterNextRender(() => focusInStep(sheet), { injector });
    }
  });
}

function focusInStep(sheet: HTMLElement): void {
  const now = document.activeElement;
  if (now && now !== document.body && now.isConnected) {
    return;
  }
  const to =
    sheet.querySelector<HTMLElement>('app-second-question input') ??
    sheet.querySelector<HTMLElement>('app-multi-roll button.pick__main');
  to?.focus({ preventScroll: true });
}
