// A notice goes when the page has caught up or its turn is long past (#1918).
import { Code, ConnectError } from '@connectrpc/connect';
import { create } from '@bufbuild/protobuf';

import {
  EncounterBlockedReason,
  EncounterBlockedSchema,
  PendingDamageSchema,
  PendingDamageStatus,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { TurnOptionsSchema } from '../../../../gen/meurpg/rules/v1/rules_pb';
import { settle } from '../../../../test-settle';
import { brisa, fight, g1, g2, offer, open, plain } from './combat-view-riders-testing';
import { mountCombatView, type ViewApi } from './combat-view-testing';

const blocked = (reason: EncounterBlockedReason) =>
  new ConnectError('no', Code.FailedPrecondition, undefined, [
    { desc: EncounterBlockedSchema, value: { reason } },
  ]);

const alertOf = (el: HTMLElement) =>
  plain(el.querySelector('.mr-live[role="alert"]')?.textContent).replace('error', '');

type View = ReturnType<typeof mountCombatView>;

/** A read of the combat, as the stream's: no call of this page answered it. */
async function read(view: View, over: object, revision: number) {
  view.state.applyRead(view.state.beginRead(), fight([], { revision, ...over }));
  await settle(view.fixture, 4);
}

const calls = (view: View) => (view.fixture.componentInstance as ViewApi).calls;

async function refused(view: View) {
  await calls(view).run(async () => {
    throw blocked(EncounterBlockedReason.TARGET_DEFEATED);
  });
  await settle(view.fixture, 3);
  expect(alertOf(view.el)).not.toBe('');
}

describe('CombatView: how long a refusal stays (#1918)', () => {
  const mount = async (master = false) => {
    const view = mountCombatView({ master, enc: fight([]) });
    await settle(view.fixture, 3);
    return view;
  };

  it.each([false, true])('goes when the turn passes (master: %s)', async (master) => {
    const view = await mount(master);
    await refused(view);
    await read(view, { currentCombatantId: 'g1' }, 5);
    expect(alertOf(view.el)).toBe('');
  });

  it('goes when a sheet or a card applies an answer', async () => {
    const view = await mount();
    await refused(view);
    view.state.apply(fight([], { revision: 2 }));
    await settle(view.fixture, 3);
    expect(alertOf(view.el)).toBe('');
  });

  it('about a damage that waits goes when the read no longer has it', async () => {
    let waits = true;
    const damage = create(PendingDamageSchema, {
      id: 'd',
      attackerId: 'g1',
      targetId: 'm',
      status: PendingDamageStatus.ROLLED,
      amount: 5,
    });
    const view = mountCombatView({
      master: true,
      enc: fight([], { currentCombatantId: 'g1' }),
      turnOptions: () => ({
        options: create(TurnOptionsSchema, {}),
        pendingDamages: waits ? [damage] : [],
      }),
    });
    await settle(view.fixture, 3);
    await calls(view).run(async () => {
      throw blocked(EncounterBlockedReason.PENDING_DAMAGE);
    });
    await settle(view.fixture, 3);
    expect(alertOf(view.el)).toContain('Ainda falta rolar ou aplicar');
    waits = false;
    await read(view, { currentCombatantId: 'g1' }, 5);
    expect(alertOf(view.el)).toBe('');
  });
});

describe('CombatView: what left without an answer (#1918)', () => {
  const two = () => [offer(), offer({ id: 'r3', targetId: 'g1', hitId: 'h2' })];
  const notices = (el: HTMLElement) => [...el.querySelectorAll('[data-testid="rider-gone"]')];
  const pass = async (view: View, who: string, revision: number) =>
    read(view, { currentCombatantId: who }, revision);

  it('is one notice, with one "Entendi" that closes it all', async () => {
    const view = await open(two());
    await view.next([], { currentCombatantId: 'g1' });
    expect(notices(view.el)).toHaveLength(1);
    expect(plain(notices(view.el)[0].textContent)).toContain('e mais 1.');
    await view.tap(view.button('Entendi', notices(view.el)[0]));
    expect(notices(view.el)).toHaveLength(0);
  });

  it('stays on the turn after and goes with the one after it', async () => {
    const view = await open(two());
    await view.next([], { currentCombatantId: 'g1' });
    await pass(view, g2.id, 10);
    expect(notices(view.el)).toHaveLength(1);
    await pass(view, brisa.id, 11);
    expect(notices(view.el)).toHaveLength(0);
    await pass(view, g1.id, 12);
    expect(notices(view.el)).toHaveLength(0);
  });
});
