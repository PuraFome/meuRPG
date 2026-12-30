// How the dialog of #1668 opens from the order, and where the focus goes when it closes.
import { TestBed } from '@angular/core/testing';
import { of } from 'rxjs';

import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { ActionSheets } from '../action-sheets';
import type { CombatSheetsContext } from '../combat-sheets-context';
import { nextTurn } from '../../../../../test-settle';

afterEach(() => document.body.replaceChildren());

describe('ActionSheets.correctInitiative', () => {
  function open(corrected: boolean) {
    const e = encounter({ id: 'e1', combatants: [combatant({ id: 't', label: 'Toren' })] });
    const state = {};
    const dialog = { open: vi.fn(() => ({ afterClosed: () => of(corrected) })) };
    const ctx = {
      dialog,
      campaignId: () => 'c1',
      encounter: () => e,
      state: () => state,
    } as unknown as CombatSheetsContext;
    document.body.innerHTML = '<li data-combatant="t"><button class="row__head"></button></li>';
    const sheets = TestBed.runInInjectionContext(() => new ActionSheets(ctx));
    return { sheets, dialog, e, state, head: document.querySelector('.row__head') };
  }

  it('loads the dialog and, once corrected, focuses the row', async () => {
    const { sheets, dialog, e, state, head } = open(true);
    await sheets.correctInitiative('t');
    expect(dialog.open).toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({
        ariaLabelledBy: 'correct-initiative-title',
        data: { campaignId: 'c1', encounterId: 'e1', combatant: e.combatants[0], state },
      }),
    );
    await nextTurn();
    expect(document.activeElement).toBe(head);
  });

  it('leaves the focus alone when nothing was corrected', async () => {
    const { sheets, head } = open(false);
    await sheets.correctInitiative('t');
    await nextTurn();
    expect(document.activeElement).not.toBe(head);
  });
});
