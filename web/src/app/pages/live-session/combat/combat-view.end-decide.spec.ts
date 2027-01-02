import { create } from '@bufbuild/protobuf';
import { onTestFinished, vi } from 'vitest';

import { HitRiderKind, ReactionWaitSchema } from '../../../../gen/meurpg/play/v1/combat_pb';
import { TurnOptionsSchema } from '../../../../gen/meurpg/rules/v1/rules_pb';
import { encounter } from '../../../core/combat/combat-testing';
import { settle } from '../../../../test-settle';
import { mountCombatView } from './combat-view-testing';
import { brisa, fight, g1, g2, type Offer, offer, plain } from './combat-view-riders-testing';

// "Encerrar turno" with an offer still to decide (#1917): the question names it, "Decidir" goes to its card.

const push = (id = 'r1', targetId = 'g1', over: object = {}) =>
  offer({ id, hitId: `h-${id}`, targetId, ...over });

async function mount(
  riders: Offer[],
  opts: { matches?: string[]; over?: object; options?: object; attacks?: object[] } = {},
) {
  const view = mountCombatView({
    enc: fight(riders, opts.over),
    matches: opts.matches,
    api: { endTurn: () => fight(riders, opts.over), endTurnPart: () => fight(riders, opts.over) },
    turnOptions: () => ({
      options: create(TurnOptionsSchema, {
        attacks: opts.attacks ?? [
          { attack: { key: 'attack:eldritch-blast', namePt: 'Rajada Mística' }, enabled: true },
        ],
      }),
      pendingDamages: [],
      attackTargets: [],
      ...opts.options,
    }),
  });
  view.fixture.autoDetectChanges();
  await settle(view.fixture, 3);
  const button = (name: string, scope = 'app-turn-bar') =>
    [...view.el.querySelectorAll<HTMLButtonElement>(`${scope} button`)].find((b) =>
      plain(b.textContent).endsWith(name),
    )!;
  const tap = async (b: HTMLElement) => {
    b.click();
    await settle(view.fixture, 3);
  };
  const question = (scope = 'app-turn-bar') =>
    plain(view.el.querySelector(`${scope} [role="alertdialog"] p`)?.textContent);
  const cardButton = () =>
    view.el.querySelector<HTMLButtonElement>('[data-testid="hit-rider"] button:not([disabled])')!;
  // The button the page last sent the focus to.
  const focus = vi.spyOn(HTMLElement.prototype, 'focus');
  onTestFinished(() => focus.mockRestore());
  const focused = () => focus.mock.contexts.at(-1);
  return { ...view, button, tap, question, cardButton, focused };
}

const beam = [
  {
    attack: { key: 'attack:eldritch-blast', namePt: 'Rajada Mística' },
    beamsLeft: 1,
    enabled: true,
  },
];
const spent = { ...brisa, actionUsed: true };
const used = { over: { combatants: [spent, g1, g2] }, attacks: [] as object[] };

describe('CombatView, "Encerrar turno" with an offer undecided (#1917)', () => {
  it.each([
    ['one', [push()], 'Falta decidir: Explosão Repulsiva em Goblin 1. Encerrar mesmo?'],
    [
      'two of one name',
      [push(), push('r2', 'g2')],
      'Falta decidir: Explosão Repulsiva em Goblin 1 e em Goblin 2. Encerrar mesmo?',
    ],
    [
      'two names',
      [push(), push('r2', 'g2', { kind: HitRiderKind.STUNNING_STRIKE })],
      'Falta decidir: Explosão Repulsiva em Goblin 1 e Golpe Atordoante em Goblin 2. Encerrar mesmo?',
    ],
  ])('asks and names %s, with nothing else left', async (_, riders, words) => {
    const v = await mount(riders, used);
    await v.tap(v.button('Encerrar turno'));
    expect(v.question()).toBe(words);
    expect(v.callsOf('endTurn')).toHaveLength(0);
    expect(v.focused()).toBe(v.button('Decidir'));
    expect(v.button('Voltar')).toBeUndefined();
  });

  it('says the beam left first', async () => {
    const v = await mount([push()], { ...used, attacks: beam });
    await v.tap(v.button('Encerrar turno'));
    expect(v.question()).toBe(
      'Ainda falta 1 raio de Rajada Mística. Falta decidir: Explosão Repulsiva em Goblin 1. Encerrar mesmo?',
    );
  });

  it('asks the same in the turn’s bar of a computer', async () => {
    const v = await mount([push()], { ...used, matches: ['(min-width: 1024px)'] });
    await v.tap(v.button('Encerrar turno', '.banner'));
    expect(v.question('.banner')).toContain('Falta decidir: Explosão Repulsiva em Goblin 1.');
  });

  it('"Decidir" closes the question and puts the focus in the card', async () => {
    const v = await mount([push()], used);
    await v.tap(v.button('Encerrar turno'));
    await v.tap(v.button('Decidir'));
    expect(v.question()).toBe('');
    expect(document.activeElement).toBe(v.cardButton());
  });

  it('ends the turn from the question: an offer does not hold it', async () => {
    const v = await mount([push()], used);
    await v.tap(v.button('Encerrar turno'));
    await v.tap(v.button('Encerrar turno'));
    expect(v.callsOf('endTurn')).toHaveLength(1);
  });

  it('names it in the question of a joint turn’s part', async () => {
    const v = await mount([push()], {
      over: {
        turnGroupIds: ['m', 't'],
        combatants: [
          spent,
          { ...brisa, id: 't', label: 'Toren', characterId: 'tc', mine: false },
          g1,
          g2,
        ],
      },
    });
    await v.tap(v.button('Encerrar a minha parte'));
    expect(v.question()).toContain('Falta decidir: Explosão Repulsiva em Goblin 1.');
    await v.tap(v.button('Decidir'));
    expect(document.activeElement).toBe(v.cardButton());
  });

  it('stands the card after the turn card', async () => {
    const v = await mount([push()]);
    const card = v.el.querySelector('app-hit-rider-card')!;
    const turn = v.el.querySelector('.player__turn')!;
    expect(turn.compareDocumentPosition(card) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('puts the focus in the card when the attack sheet closes with an offer open', async () => {
    const v = await mount([push()]);
    (v.view as unknown as { sheets: { attack(r: { key: string }): void } }).sheets.attack({
      key: 'attack:eldritch-blast',
    });
    v.opened.at(-1)!.close();
    await settle(v.fixture, 3);
    expect(document.activeElement).toBe(v.cardButton());
  });

  it('a hold that closes the open question leaves the focus on the end button', async () => {
    const v = await mount([]);
    await v.tap(v.button('Encerrar turno'));
    // The question had the focus (jsdom does not move it there, so it is said).
    const had = vi.spyOn(document, 'activeElement', 'get').mockReturnValue(v.button('Voltar'));
    onTestFinished(() => had.mockRestore());
    v.state.apply(
      encounter({
        combatants: [brisa, g1, g2],
        currentCombatantId: 'm',
        revision: 2,
        reactionWait: create(ReactionWaitSchema, { titlePt: 'Esperando o mestre' }),
      }),
    );
    await settle(v.fixture, 3);
    expect(v.question()).toBe('');
    expect(v.focused()).toBe(v.button('Encerrar turno'));
  });
});
