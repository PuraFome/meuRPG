import type { MatBottomSheet } from '@angular/material/bottom-sheet';
import type { MatDialog } from '@angular/material/dialog';
import type { Observable } from 'rxjs';

import type { resourceFlow } from '../../../core/resources/resource-actions';
import { openSheet } from '../../../shared/sheet/sheet-host';
import {
  BardicInspirationSheet,
  type BardicInspirationSheetData,
} from './bardic-inspiration-sheet/bardic-inspiration-sheet';
import {
  FlexibleCastingSheet,
  type FlexibleCastingSheetData,
} from './flexible-casting-sheet/flexible-casting-sheet';
import { LayOnHandsSheet, type LayOnHandsSheetData } from './lay-on-hands-sheet/lay-on-hands-sheet';
import { type CombatSheetsContext, liveOptionsOf, readingOptionsOf } from './combat-sheets-context';

export type ResourceFlow = NonNullable<ReturnType<typeof resourceFlow>>;

/** "Cura pelas Mãos": a bottom sheet on a phone, a dialog from a tablet up. Answers `true` when the touch was made. */
export function openLayOnHands(
  dialog: MatDialog,
  bottomSheet: MatBottomSheet,
  data: LayOnHandsSheetData,
): Observable<boolean | undefined> {
  return openSheet<LayOnHandsSheet, LayOnHandsSheetData, boolean>(
    dialog,
    bottomSheet,
    LayOnHandsSheet,
    { data, ariaLabel: 'Cura pelas Mãos', labelledBy: 'sheet-t', width: '480px' },
  );
}

/** "Conjuração Flexível": answers `true` when a slot was created or converted. */
export function openFlexibleCasting(
  dialog: MatDialog,
  bottomSheet: MatBottomSheet,
  data: FlexibleCastingSheetData,
): Observable<boolean | undefined> {
  return openSheet<FlexibleCastingSheet, FlexibleCastingSheetData, boolean>(
    dialog,
    bottomSheet,
    FlexibleCastingSheet,
    { data, ariaLabel: 'Conjuração Flexível', labelledBy: 'sheet-t', width: '480px' },
  );
}

/** "Inspiração de Bardo": answers `true` when the die was given. */
export function openBardicInspiration(
  dialog: MatDialog,
  bottomSheet: MatBottomSheet,
  data: BardicInspirationSheetData,
): Observable<boolean | undefined> {
  return openSheet<BardicInspirationSheet, BardicInspirationSheetData, boolean>(
    dialog,
    bottomSheet,
    BardicInspirationSheet,
    { data, ariaLabel: 'Inspiração de Bardo', labelledBy: 'sheet-t', width: '480px' },
  );
}

/** The dialog of a class resource (Cura pelas Mãos, Conjuração Flexível, Inspiração de Bardo), with its targets as the
 * actor's options have them. */
export function openResource(
  ctx: CombatSheetsContext,
  flow: ResourceFlow,
  key: string,
  actorId: string,
  encounterId: string,
): void {
  const base = {
    campaignId: ctx.campaignId(),
    encounterId,
    actorId,
    vitals: ctx.ownVitals,
    state: ctx.state(),
  };
  const options = liveOptionsOf(ctx, actorId, false);
  const listed = {
    targets: () => options()?.resourceTargets.find((t) => t.actionKey === key)?.targets ?? [],
    reading: readingOptionsOf(ctx, actorId, false),
  };
  switch (flow) {
    case 'lay-on-hands':
      openLayOnHands(ctx.dialog, ctx.bottomSheet, { ...base, ...listed }).subscribe();
      break;
    case 'bardic-give':
      openBardicInspiration(ctx.dialog, ctx.bottomSheet, {
        ...base,
        ...listed,
      }).subscribe();
      break;
    default:
      openFlexibleCasting(ctx.dialog, ctx.bottomSheet, {
        ...base,
        direction: flow === 'flexible-create' ? 'create' : 'convert',
      }).subscribe();
  }
}
