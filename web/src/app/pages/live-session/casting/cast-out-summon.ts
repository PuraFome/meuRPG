import type { MatBottomSheet } from '@angular/material/bottom-sheet';
import type { MatDialog } from '@angular/material/dialog';

import { openSheet } from '../../../shared/sheet/sheet-host';
import {
  SummonSheet,
  type SummonSheetData,
  type SummonSheetResult,
} from '../../../shared/summon-sheet/summon-sheet';

/** The creature sheet over "Conjurar", for a summoning spell; it answers what was cast. */
export function openSummonSheet(
  dialog: MatDialog,
  bottomSheet: MatBottomSheet,
  spellName: string,
  data: SummonSheetData,
) {
  return openSheet<SummonSheet, SummonSheetData, SummonSheetResult>(
    dialog,
    bottomSheet,
    SummonSheet,
    { data, ariaLabel: spellName, labelledBy: 'summon-t', width: '520px' },
  );
}
