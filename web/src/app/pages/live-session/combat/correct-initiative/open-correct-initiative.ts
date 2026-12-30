// Opens "Corrigir a iniciativa" from the order (#1668); the dialog is loaded at its first use.
import { focusWithRing } from '../../../../core/creatures/focus-ring';
import { openSheet } from '../../../../shared/sheet/sheet-host';
import { type CombatSheetsContext, sameFight } from '../combat-sheets-context';
import type { CorrectInitiativeData } from './correct-initiative';

export class CorrectionOpener {
  private opening = false;

  constructor(private readonly ctx: CombatSheetsContext) {}

  /** Once corrected, the focus goes to the combatant's row. */
  async open(combatantId: string): Promise<void> {
    const e = this.ctx.encounter();
    const combatant = e?.combatants.find((c) => c.id === combatantId);
    if (!e || !combatant || this.opening) {
      return;
    }
    // The sheet opens after the load, so a second tap before it ends would open a second one.
    this.opening = true;
    const same = sameFight(this.ctx);
    const { CorrectInitiative } = await import('./correct-initiative').finally(
      () => (this.opening = false),
    );
    if (!same()) {
      return;
    }
    const data: CorrectInitiativeData = {
      campaignId: this.ctx.campaignId(),
      encounterId: e.id,
      combatant,
      state: this.ctx.state(),
    };
    openSheet<InstanceType<typeof CorrectInitiative>, CorrectInitiativeData, boolean>(
      this.ctx.dialog,
      this.ctx.bottomSheet,
      CorrectInitiative,
      {
        data,
        ariaLabel: `Corrigir a iniciativa de ${combatant.label}`,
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
}
