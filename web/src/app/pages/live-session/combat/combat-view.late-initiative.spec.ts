// A character without initiative in a running fight: the roll card on its player's page, and the line after the roll.
import { Code, ConnectError } from '@connectrpc/connect';

import {
  CombatantKind,
  CombatantState,
  EncounterBlockedReason,
  EncounterBlockedSchema,
  EncounterMode,
  EncounterStatus,
  FirstTurn,
  HeldRollKind,
  PendingDamageSchema,
  PendingDamageStatus,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { TurnOptionsSchema } from '../../../../gen/meurpg/rules/v1/rules_pb';
import { create } from '@bufbuild/protobuf';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { heldLucky } from '../../../core/held-rolls/held-roll-testing';
import { settle } from '../../../../test-settle';
import { mountCombatView, type MountOptions } from './combat-view-testing';

const LAPTOP = '(min-width: 1024px)';
const plain = (t: string | null | undefined) =>
  (t ?? '')
    .replace(/\u00a0/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();

const tor = (over: object = {}) =>
  combatant({
    id: 't',
    label: 'Tor',
    kind: CombatantKind.PLAYER,
    mine: true,
    controlledByMe: true,
    initiativeBonus: 3,
    hitPointsCurrent: 20,
    hitPointsMax: 20,
    ...over,
  });
const goblin = combatant({ id: 'g', label: 'Goblin 2', initiative: 19 });
const owl = combatant({
  id: 'w',
  label: 'Coruja',
  kind: CombatantKind.CREATURE,
  controlledByMe: true,
  ownerCharacterId: 'char-t',
  initiativeBonus: 1,
});

const fight = (me = tor(), over: object = {}, others = [goblin]) =>
  encounter({ combatants: [...others, me], currentCombatantId: 'g', ...over });

const card = (el: HTMLElement) => el.querySelector<HTMLElement>('app-player-initiative .roll');
const title = (el: HTMLElement) => el.querySelector<HTMLElement>('#roll-title');
const button = (el: HTMLElement, text: string) =>
  [...el.querySelectorAll<HTMLButtonElement>('app-player-initiative button')].find((b) =>
    plain(b.textContent).includes(text),
  )!;
const filled = (el: HTMLElement) =>
  [...el.querySelectorAll('button.mat-mdc-unelevated-button')].filter(
    (b) => !b.classList.contains('roll__main--quiet'),
  );
const before = (a: Node, b: Node) =>
  !!(a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING);
const region = (el: HTMLElement) =>
  el.querySelector<HTMLElement>('app-turn-panel [data-testid="owed-damages"]')!;
const joined = (el: HTMLElement) => el.querySelector<HTMLElement>('[data-testid="first-turn"]');

async function mount(opts: Partial<MountOptions> = {}) {
  const view = mountCombatView({ enc: fight(), ...opts });
  await settle(view.fixture);
  return view;
}

describe('CombatView, a character without initiative in a running fight', () => {
  it('draws the roll card with its own kicker and lead, and no list of who rolled', async () => {
    const { el } = await mount();
    const c = card(el)!;
    expect(plain(c.querySelector('.roll__kicker')?.textContent)).toBe(
      'swordsVocê entrou no combate',
    );
    expect(plain(title(el)?.textContent)).toBe('Role a iniciativa');
    expect(plain(c.querySelector('.roll__lead')?.textContent)).toBe(
      'A luta continua enquanto você rola.',
    );
    expect(plain(c.querySelector('.roll__dice')?.textContent)).toBe('1d20 + 3');
    expect(plain(c.querySelector('.roll__cap')?.textContent)).toBe(
      'Bônus de iniciativa de Tor: +3',
    );
    expect(button(el, 'Rolar no app')).toBeTruthy();
    expect(button(el, 'Digitar o resultado')).toBeTruthy();
    expect(plain(c.querySelector('.roll__way')?.textContent)).toContain(
      'Seus dados nesta campanha: No app.',
    );
    expect(button(el, 'Mudar')).toBeTruthy();
    expect(el.textContent).not.toContain('Quem já rolou');
  });

  it('keeps the creatures under the card, with outlined buttons', async () => {
    const { el } = await mount({ enc: fight(tor(), {}, [goblin, owl]) });
    expect(plain(el.querySelector('.creatures')?.textContent)).toContain('Iniciativa de Coruja');
    expect(filled(el).map((b) => plain(b.textContent))).toEqual(['casinoRolar no app']);
  });

  it('on a phone puts the card first on the page, before the map', async () => {
    const { el } = await mount();
    const c = card(el)!;
    expect(c.closest('app-session-rail')).toBeNull();
    expect(el.querySelector('.stack--player')!.firstElementChild!.contains(c)).toBe(true);
    expect(before(c, el.querySelector('app-combat-player-board .player__map')!)).toBe(true);
  });

  it('from 1024 px puts the card first in the actions rail, above the reaction', async () => {
    const { el } = await mount({ matches: [LAPTOP] });
    const rail = el.querySelector('app-session-rail')!;
    expect(el.querySelectorAll('app-player-initiative')).toHaveLength(1);
    const c = card(el)!;
    expect(rail.contains(c)).toBe(true);
    const actions = rail.querySelector('app-combat-actions')!;
    expect(before(c, actions)).toBe(true);
    expect(el.querySelector('.player')!.classList).toContain('player--mine');
  });

  it('keeps the rail and the card for a character at 0 hit points, with or without a map', async () => {
    const down = tor({ hitPointsCurrent: 0, state: CombatantState.DYING });
    for (const over of [{}, { mode: EncounterMode.THEATRE, mapId: '' }]) {
      const { el } = await mount({ enc: fight(down, over), matches: [LAPTOP] });
      expect(el.querySelector('app-session-rail')!.contains(card(el)!)).toBe(true);
    }
    const phone = await mount({ enc: fight(down, { mode: EncounterMode.THEATRE, mapId: '' }) });
    expect(card(phone.el)).not.toBeNull();
  });

  it('holds the only filled button, with the turn card and its reaction line working', async () => {
    const { el } = await mount();
    expect(filled(el).map((b) => plain(b.textContent))).toEqual(['casinoRolar no app']);
    expect(plain(el.querySelector('app-turn-panel .turn__title')?.textContent)).toBe(
      'Vez do Goblin 2',
    );
    expect(plain(el.querySelector('app-turn-panel .turn__react')?.textContent)).toContain(
      'Sua reação: Disponível.',
    );
  });

  it('does not call a character without initiative the next one', async () => {
    const { el } = await mount();
    expect(el.textContent).not.toContain('Você é o próximo');
  });

  it('sends the same calls as the setup', async () => {
    const app = await mount();
    button(app.el, 'Rolar no app').click();
    await settle(app.fixture);
    expect(app.callsOf('submitInitiative')[0].args).toEqual(['c', 'enc', 't', { inApp: true }]);
    const typed = await mount();
    button(typed.el, 'Digitar o resultado').click();
    typed.fixture.detectChanges();
    const field = typed.el.querySelector<HTMLInputElement>('#face')!;
    field.value = '15';
    field.dispatchEvent(new Event('input'));
    typed.fixture.detectChanges();
    button(typed.el, 'Confirmar').click();
    await settle(typed.fixture);
    expect(typed.callsOf('submitInitiative')[0].args).toEqual(['c', 'enc', 't', { face: 15 }]);
  });

  it('focuses the title when the card arrives on an open page, once', async () => {
    const view = await mount({ enc: fight(tor({ initiative: 12 })) });
    expect(card(view.el)).toBeNull();
    view.state.apply(fight(tor(), { revision: 2 }));
    await settle(view.fixture, 2);
    expect(title(view.el)!.getAttribute('tabindex')).toBe('-1');
    expect(document.activeElement).toBe(title(view.el));
    title(view.el)!.blur();
    view.state.apply(fight(tor(), { revision: 3 }));
    await settle(view.fixture, 2);
    expect(document.activeElement).not.toBe(title(view.el));
  });

  it.each([
    [FirstTurn.THIS_ROUND, 'Iniciativa 18. Você age nesta rodada.'],
    [FirstTurn.NEXT_ROUND, 'Iniciativa 18. Você age na próxima rodada.'],
  ])('says in the turn card when the character acts (%s)', async (firstTurn, text) => {
    const view = await mount();
    view.state.apply(fight(tor({ initiative: 18, firstTurn }), { revision: 2 }));
    await settle(view.fixture);
    expect(card(view.el)).toBeNull();
    const notice = joined(view.el)!;
    expect(region(view.el).contains(notice)).toBe(true);
    expect(region(view.el).getAttribute('role')).toBe('status');
    expect(notice.classList).toContain('mr-notice--neutral');
    expect(plain(notice.querySelector('mat-icon')?.textContent)).toBe('check_circle');
    expect(plain(notice.querySelector('p')?.textContent)).toBe(text);
    expect(plain(notice.querySelector('strong')?.textContent)).toBe('Iniciativa 18.');
  });

  it('says nothing when the server says nothing of the first turn', async () => {
    const { el } = await mount({ enc: fight(tor({ initiative: 18 })) });
    expect(card(el)).toBeNull();
    expect(joined(el)).toBeNull();
    expect(plain(region(el).textContent)).toBe('');
  });

  it('shows a damage that waits first, then the line of the first turn', async () => {
    const damage = create(PendingDamageSchema, {
      id: 'a',
      attackerId: 't',
      targetId: 'g',
      attackKey: 'attack:longbow',
      status: PendingDamageStatus.AWAITING_ROLL,
      diceCount: 1,
      diceSides: 8,
    });
    const { el } = await mount({
      enc: fight(tor({ initiative: 18, firstTurn: FirstTurn.THIS_ROUND })),
      turnOptions: () => ({
        options: create(TurnOptionsSchema, {}),
        pendingDamages: [damage],
      }),
    });
    const owed = el.querySelector('[data-testid="owed-damage"]')!;
    expect(before(owed, joined(el)!)).toBe(true);
  });

  it('says a refusal in the card, and leaves when the initiative is read', async () => {
    const view = await mount({
      api: {
        submitInitiative: () => {
          throw new ConnectError('refused', Code.FailedPrecondition, undefined, [
            {
              desc: EncounterBlockedSchema,
              value: { reason: EncounterBlockedReason.INITIATIVE_ALREADY_SET },
            },
          ]);
        },
      },
    });
    button(view.el, 'Rolar no app').click();
    await settle(view.fixture, 2);
    const alert = card(view.el)!.querySelector('[role="alert"]');
    expect(plain(alert?.textContent)).toBe('errorSua iniciativa já foi rolada.');
    view.state.apply(fight(tor({ initiative: 9 }), { revision: 2 }));
    await settle(view.fixture);
    expect(card(view.el)).toBeNull();
  });

  it('keeps the question of a kept d20 in the card', async () => {
    const offer = heldLucky([1], 3, {
      holdId: 'h1',
      combatantId: 't',
      kind: HeldRollKind.INITIATIVE,
    });
    const { el } = await mount({ enc: fight(tor({ heldRollOffer: offer })) });
    expect(card(el)!.querySelector('app-held-roll-prompt')).not.toBeNull();
    expect(button(el, 'Ficar com o 1')).toBeTruthy();
    expect(button(el, 'Rolar no app')).toBeUndefined();
  });

  it('leaves the setup page as it was', async () => {
    const { el } = await mount({
      enc: fight(tor(), { status: EncounterStatus.SETUP, currentCombatantId: '' }),
    });
    const c = card(el)!;
    expect(plain(c.querySelector('.roll__kicker')?.textContent)).toBe(
      'swordsCombate: Emboscada na estrada',
    );
    expect(plain(c.querySelector('.roll__lead')?.textContent)).toBe(
      'Ela decide a ordem dos turnos: um d20 mais o seu bônus.',
    );
    expect(title(el)!.hasAttribute('tabindex')).toBe(false);
    expect(el.textContent).toContain('Quem já rolou');
    expect(el.querySelector('app-combat-player-board')).toBeNull();
  });
});
