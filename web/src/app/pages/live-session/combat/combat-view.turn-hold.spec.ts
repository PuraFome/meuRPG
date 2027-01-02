// The reason the turn cannot end stands by the button, before the press (#1917).
import { create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';

import {
  CombatantKind,
  type Encounter,
  EncounterBlockedReason,
  EncounterBlockedSchema,
  type PendingDamage,
  PendingDamageSchema,
  PendingDamageStatus,
  ReactionWaitSchema,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { TurnOptionsSchema } from '../../../../gen/meurpg/rules/v1/rules_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { settle } from '../../../../test-settle';
import { mountCombatView } from './combat-view-testing';

const plain = (t: string | null | undefined) =>
  (t ?? '')
    .replace(/\u00a0/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();

const pen = combatant({
  id: 'p',
  label: 'Pensantus',
  kind: CombatantKind.PLAYER,
  characterId: 'pen-c',
  mine: true,
  placed: false,
  actionUsed: true,
  bonusActionUsed: true,
});
const toren = combatant({ id: 't', label: 'Toren', kind: CombatantKind.PLAYER, placed: false });
const cannon = combatant({
  id: 'c',
  label: 'Canhão',
  kind: CombatantKind.CREATURE,
  controlledByMe: true,
  ownerCharacterId: 'pen-c',
  actsOnOwnerBonus: true,
  placed: false,
});
const goblin = combatant({ id: 'g', label: 'Goblin 1', placed: false });
const wolf = combatant({
  id: 'w',
  label: 'Lobo 1',
  kind: CombatantKind.CREATURE,
  controlledByMe: true,
  ownerCharacterId: 'pen-c',
  monsterKey: 'monster:wolf',
  placed: false,
});

function damage(over: Partial<PendingDamage> = {}): PendingDamage {
  const base = create(PendingDamageSchema, {
    id: 'a',
    attackerId: 'p',
    targetId: 'g',
    attackKey: 'attack:eldritch-blast',
    status: PendingDamageStatus.AWAITING_ROLL,
    diceCount: 1,
    diceSides: 10,
  });
  return Object.assign(base, over);
}

interface Setup {
  readonly mine?: PendingDamage[];
  readonly creature?: PendingDamage[];
  readonly over?: Partial<Encounter>;
  readonly matches?: readonly string[];
  readonly api?: Readonly<Record<string, (...args: unknown[]) => unknown>>;
}

const WIDE = ['(min-width: 1024px)'];

async function mount({ mine = [], creature = [], over, matches, api }: Setup = {}) {
  const view = mountCombatView({
    enc: encounter({
      combatants: [pen, toren, goblin, wolf, cannon],
      currentCombatantId: 'p',
      ...over,
    }),
    matches,
    api,
    creatures: { statBlock: async () => ({ armorClass: 13 }) },
    turnOptions: (id) => ({
      options: create(TurnOptionsSchema, {
        attacks: [{ attack: { key: 'attack:eldritch-blast', namePt: 'Rajada Mística' } }],
      }),
      pendingDamages: id === 'w' || id === 'c' ? creature : mine,
    }),
  });
  await settle(view.fixture);
  return view;
}

type View = Awaited<ReturnType<typeof mount>>;

const bar = (el: HTMLElement, scope = 'app-turn-bar') => el.querySelector<HTMLElement>(scope)!;
const why = (el: HTMLElement, scope?: string) =>
  plain(bar(el, scope).querySelector('app-end-hold [role="status"]')?.textContent).replace(
    /^(warning|hourglass_top) ?/,
    '',
  );
const end = (el: HTMLElement, scope?: string, label = 'Encerrar turno') =>
  [...bar(el, scope).querySelectorAll('button')].find((b) => plain(b.textContent).endsWith(label))!;
const roll = (el: HTMLElement, verb = 'Rolar o dano', scope?: string) =>
  [...bar(el, scope).querySelectorAll('button')].find((b) => plain(b.textContent).endsWith(verb));
const off = (b: HTMLButtonElement) => b.getAttribute('aria-disabled') === 'true';
const describes = (el: HTMLElement, b: HTMLButtonElement) =>
  plain(el.querySelector(`#${b.getAttribute('aria-describedby')}`)?.textContent);

const master = create(ReactionWaitSchema, {
  titlePt: 'Esperando o mestre',
  detailPt: 'O resultado do seu ataque sai quando ele responder.',
});

describe('CombatView, why the turn cannot end (#1917)', () => {
  it.each([
    ['the pinned bar of a phone', [], 'app-turn-bar'],
    ['the turn’s bar of a computer', WIDE, '.banner'],
  ])('says a damage to roll by the button, in %s', async (_, matches, scope) => {
    const view = await mount({ mine: [damage()], matches });
    expect(why(view.el, scope)).toBe('Falta rolar o dano: Rajada Mística em Goblin 1.');
    const button = end(view.el, scope);
    expect(off(button)).toBe(true);
    expect(describes(view.el, button)).toContain('Falta rolar o dano');
    roll(view.el, 'Rolar o dano', scope)!.click();
    expect((view.opened[0].config.data['resume'] as { pending: PendingDamage }).pending.id).toBe(
      'a',
    );
    expect(view.el.querySelector('.groups__pending')).toBeNull();
  });

  it('asks for the sum again', async () => {
    const view = await mount({
      mine: [damage({ status: PendingDamageStatus.AWAITING_GROUP_SUM })],
    });
    expect(why(view.el)).toBe('Falta digitar de novo a soma do dano: Rajada Mística em Goblin 1.');
    expect(roll(view.el, 'Digitar a soma')).toBeDefined();
  });

  it('says a healing to roll', async () => {
    const view = await mount({ mine: [damage({ healing: true, targetId: 't' })] });
    expect(why(view.el)).toBe('Falta rolar a cura: Rajada Mística em Toren.');
    expect(roll(view.el, 'Rolar a cura')).toBeDefined();
  });

  it('says a damage the master has yet to apply, with no button', async () => {
    const view = await mount({
      mine: [damage({ status: PendingDamageStatus.ROLLED, targetId: 't', amount: 9 })],
    });
    expect(why(view.el)).toBe('Esperando o mestre aplicar 9 de dano: Rajada Mística em Toren.');
    expect(off(end(view.el))).toBe(true);
    expect(roll(view.el)).toBeUndefined();
  });

  it.each([
    ['a phone', [], 'app-turn-bar'],
    ['a computer', WIDE, '.banner'],
  ])('moves the master’s other wait to the button on %s, with the one id', async (_, m, scope) => {
    const view = await mount({ over: { reactionWait: master }, matches: m });
    expect(why(view.el, scope)).toBe(
      'Esperando o mestre. O resultado do seu ataque sai quando ele responder.',
    );
    const marked = view.el.querySelectorAll('#master-wait-note');
    expect(marked).toHaveLength(1);
    expect(marked[0].closest('app-end-hold')).not.toBeNull();
    expect(view.el.querySelector('app-turn-panel app-master-wait')).toBeNull();
    expect(end(view.el, scope).getAttribute('aria-describedby')).toBe('master-wait-note');
  });

  it('keeps the player’s own reaction wait’s sentence', async () => {
    const view = await mount({
      over: {
        reactionWait: create(ReactionWaitSchema, { titlePt: 'Esperando a reação de Toren' }),
      },
    });
    expect(why(view.el)).toBe('Esperando a reação de Toren.');
    expect(view.el.querySelector('[data-testid="reaction-wait"]')).toBeNull();
  });

  it('does not hold the character for a wolf’s damage', async () => {
    const view = await mount({ creature: [damage({ id: 'c', attackerId: 'w' })] });
    expect(why(view.el)).toBe('');
    expect(off(end(view.el))).toBe(false);
  });

  it('says the damage by the button and leaves the master’s wait to the card', async () => {
    const view = await mount({ mine: [damage()], over: { reactionWait: master } });
    expect(why(view.el)).toContain('Falta rolar o dano:');
    expect(view.el.querySelectorAll('#master-wait-note')).toHaveLength(1);
    expect(view.el.querySelector('app-turn-panel app-master-wait')).not.toBeNull();
  });

  it('holds the owner’s turn for the damage of a commanded creature', async () => {
    const view = await mount({
      creature: [damage({ id: 'd', attackerId: 'c', actionNamePt: 'Canhão de força' })],
    });
    expect(why(view.el)).toBe('Falta rolar o dano: Canhão, Canhão de força em Goblin 1.');
    expect(off(end(view.el))).toBe(true);
    expect(roll(view.el)).toBeDefined();
  });

  it('holds the creature’s own button', async () => {
    const view = await mount({
      creature: [damage({ id: 'c', attackerId: 'w', actionNamePt: 'Mordida' })],
      over: { currentCombatantId: 'w' },
    });
    expect(why(view.el, 'app-creature-bar')).toBe(
      'Falta rolar o dano: Lobo 1, Mordida em Goblin 1.',
    );
    expect(off(end(view.el, 'app-creature-bar', 'Encerrar a vez do Lobo 1'))).toBe(true);
    // The creature's block and the page's notices have the button (one control, one place).
    expect(roll(view.el, 'Rolar o dano', 'app-creature-bar')).toBeUndefined();
  });

  it('holds the part of a joint turn', async () => {
    const view = await mount({ mine: [damage()], over: { turnGroupIds: ['p', 't'] } });
    expect(why(view.el)).toContain('Falta rolar o dano:');
    const button = end(view.el, undefined, 'Encerrar a minha parte');
    expect(off(button)).toBe(true);
    button.click();
    await settle(view.fixture);
    expect(view.el.querySelector('[role="alertdialog"]')).toBeNull();
  });

  it('drops the reason and gives the button back once the damage is applied, with no press', async () => {
    let pending = [damage()];
    const view = mountCombatView({
      enc: encounter({ combatants: [pen, goblin], currentCombatantId: 'p' }),
      turnOptions: () => ({ pendingDamages: pending }),
    });
    await settle(view.fixture);
    expect(off(end(view.el))).toBe(true);
    pending = [];
    view.state.apply(
      encounter({ combatants: [pen, goblin], currentCombatantId: 'p', revision: 2 }),
    );
    await settle(view.fixture);
    expect(why(view.el)).toBe('');
    expect(off(end(view.el))).toBe(false);
  });

  it('does not say the reason at the top too when the refusal arrives by a race', async () => {
    let pending: PendingDamage[] = [];
    const view = await mountRaced(
      () => pending,
      () => {
        pending = [damage()];
        throw new ConnectError('refused', Code.FailedPrecondition, undefined, [
          {
            desc: EncounterBlockedSchema,
            value: { reason: EncounterBlockedReason.PENDING_DAMAGE },
          },
        ]);
      },
    );
    end(view.el).click();
    await settle(view.fixture);
    await settle(view.fixture);
    expect(why(view.el)).toContain('Falta rolar o dano:');
    expect(plain(view.el.querySelector('[role="alert"]')?.textContent)).toBe('');
  });
});

/** A view whose refused end of turn reads the combat again, with the options then showing what held it. */
async function mountRaced(pending: () => PendingDamage[], endTurn: () => never) {
  const enc = (revision: number) =>
    encounter({ combatants: [pen, goblin], currentCombatantId: 'p', revision });
  const view = mountCombatView({
    enc: enc(1),
    api: {
      endTurn,
      get: () => enc(2),
    },
    turnOptions: () => ({ pendingDamages: pending() }),
  }) as View;
  await settle(view.fixture);
  return view;
}
