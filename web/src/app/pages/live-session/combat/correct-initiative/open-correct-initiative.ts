// Opens "Corrigir a iniciativa" from the order (#1668); the dialog is loaded at its first use.
import { focusWithRing } from '../../../../core/creatures/focus-ring';
import { openSheet } from '../../../../shared/sheet/sheet-host';
import { type CombatSheetsContext, sameFight } from '../combat-sheets-context';
import type { CorrectInitiativeData } from './correct-initiative';

/** The screens whose dialog is loading: the sheet opens after the load, so a second tap would open a second one. */
const opening = new WeakSet<CombatSheetsContext>();

/** Once corrected, the focus goes to the combatant's row. */
export async function openCorrectInitiative(
  ctx: CombatSheetsContext,
  combatantId: string,
): Promise<void> {
  const e = ctx.encounter();
  const combatant = e?.combatants.find((c) => c.id === combatantId);
  if (!e || !combatant || opening.has(ctx)) {
    return;
  }
  opening.add(ctx);
  const same = sameFight(ctx);
  const { CorrectInitiative } = await import('./correct-initiative').finally(() =>
    opening.delete(ctx),
  );
  if (!same()) {
    return;
  }
  openSheet<InstanceType<typeof CorrectInitiative>, CorrectInitiativeData, boolean>(
    ctx.dialog,
    ctx.bottomSheet,
    CorrectInitiative,
    {
      data: { campaignId: ctx.campaignId(), encounterId: e.id, combatant, state: ctx.state() },
      labelledBy: 'correct-initiative-title',
      titleOnPhone: true,
      width: '480px',
    },
  ).subscribe((corrected) => {
    if (corrected) {
      // After the sheet gave the focus back to its opener.
      setTimeout(() => {
        const row = `[data-combatant="${combatantId}"] .row__head`;
        focusWithRing(document.querySelector<HTMLElement>(row));
      });
    }
  });
}
