// The wiring of #1668 on the combat screen: the order's two calls for the master, and the player's notice on their own turn.
import { CombatantKind } from '../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { settle } from '../../../../test-settle';
import { mountCombatView } from './combat-view-testing';
import { CorrectInitiative } from './correct-initiative/correct-initiative';
import { openAllRows } from './order-list/order-list-testing';

const toren = (over: object = {}) =>
  combatant({
    id: 't',
    label: 'Toren',
    kind: CombatantKind.PLAYER,
    characterId: 'toren-c',
    initiative: 9,
    canCorrectInitiative: true,
    placed: false,
    ...over,
  });
const goblin = combatant({ id: 'g', label: 'Goblin 1', initiative: 18, placed: false });
const waiting = { initiativeNext: 19, initiativeNextRound: 3 };

async function master(me: ReturnType<typeof toren>) {
  const enc = encounter({ id: 'e1', currentCombatantId: 'g', combatants: [goblin, me] });
  // The client's correction answers with the combat itself.
  const view = mountCombatView({
    enc,
    master: true,
    matches: ['(min-width: 1024px)'],
    api: { correctInitiative: () => enc },
  });
  await settle(view.fixture);
  openAllRows(view.fixture);
  await settle(view.fixture);
  const button = (text: string) =>
    [...view.el.querySelectorAll<HTMLButtonElement>('app-row-foot button')].find((b) =>
      b.textContent!.includes(text),
    )!;
  return { ...view, button };
}

describe('CombatView, correcting an initiative', () => {
  it('takes the waiting correction back from the order, with no total', async () => {
    const view = await master(toren(waiting));
    view.button('Desistir da correção').click();
    await settle(view.fixture);
    expect(view.callsOf('correctInitiative').map((c) => c.args)).toEqual([
      ['c', 'e1', 't', undefined, undefined],
    ]);
  });

  it('opens the dialog from the order', async () => {
    const view = await master(toren());
    view.button('Corrigir iniciativa').click();
    await vi.waitFor(() =>
      expect(view.opened.map((o) => o.component)).toEqual([CorrectInitiative]),
    );
  });

  it("says it on the player's own turn", async () => {
    const me = toren({ mine: true, initiativeCorrected: true, ...waiting });
    const view = mountCombatView({
      enc: encounter({ id: 'e1', currentCombatantId: 't', combatants: [goblin, me] }),
    });
    await settle(view.fixture);
    expect(view.el.querySelector('[data-testid="initiative-corrected"]')?.textContent).toContain(
      'para 19',
    );
  });
});
