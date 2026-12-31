// "Remover do combate" of a player's character (#1662) through the whole view: the damages it waits for, and a refusal.
import { create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';

import {
  CombatantKind,
  EncounterBlockedReason,
  EncounterBlockedSchema,
  PendingDamageSchema,
  PendingDamageStatus,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { TurnOptionsSchema } from '../../../../gen/meurpg/rules/v1/rules_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { textOf } from '../../../core/format/text-testing';
import { settle } from '../../../../test-settle';
import { mountCombatView } from './combat-view-testing';
import { openAllRows } from './order-list/order-list-testing';

const combatants = [
  combatant({ id: 't', label: 'Toren', kind: CombatantKind.PLAYER, initiative: 15 }),
  combatant({ id: 'g', label: 'Goblin 1', initiative: 10 }),
  combatant({ id: 'h', label: 'Goblin 2', initiative: 5 }),
];
const fight = (current: string, revision: number) =>
  encounter({ combatants, currentCombatantId: current, revision });

describe("CombatView, a player's character leaves the fight (#1662)", () => {
  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((n) => n.remove()));

  async function ask(api: Parameters<typeof mountCombatView>[0]['api']) {
    const view = mountCombatView({ enc: fight('g', 1), master: true, api });
    await settle(view.fixture);
    openAllRows(view.fixture);
    view.el.querySelector<HTMLButtonElement>('[data-more="t"]')!.click();
    view.fixture.detectChanges();
    Array.from(document.querySelectorAll<HTMLButtonElement>('[role="menuitem"]'))
      .find((i) => textOf(i).includes('Remover do combate'))!
      .click();
    await settle(view.fixture);
    const remove = () =>
      Array.from(view.el.querySelectorAll<HTMLButtonElement>('app-lose-question button')).find(
        (b) => textOf(b) === 'Remover',
      )!;
    return { ...view, remove };
  }

  it('keeps "Remover" off while the options of the next turn are being read', async () => {
    const waiting = create(PendingDamageSchema, {
      id: 'd',
      attackerId: 'g',
      targetId: 't',
      status: PendingDamageStatus.AWAITING_ROLL,
    });
    const view = await ask({
      turnOptions: (_c, _e, id) =>
        id === 'g'
          ? {
              options: create(TurnOptionsSchema),
              attackTargets: [],
              spellTargets: [],
              resourceTargets: [],
              pendingDamages: [waiting],
            }
          : new Promise(() => undefined),
    });
    expect(view.remove().getAttribute('aria-disabled')).toBe('true');
    view.state.apply(fight('h', 2));
    await settle(view.fixture);
    expect(view.calls.some((c) => c.name === 'turnOptions' && c.args[2] === 'h')).toBe(true);
    expect(view.remove().getAttribute('aria-disabled')).toBe('true');
  });

  it('says its own sentence when the server refuses for a damage that waits', async () => {
    const view = await ask({
      remove: () => {
        throw new ConnectError('x', Code.FailedPrecondition, undefined, [
          {
            desc: EncounterBlockedSchema,
            value: { reason: EncounterBlockedReason.PENDING_DAMAGE },
          },
        ]);
      },
      get: () => fight('g', 1),
    });
    view.remove().click();
    await settle(view.fixture);
    expect(view.view.error()).toBe(
      'Um dano ainda cita quem sai. Aplique ou descarte em “Turno” antes de remover. Nada mudou.',
    );
  });
});
