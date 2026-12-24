import { type MessageInitShape, create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';

import {
  CombatantKind,
  CombatantSide,
  CombatLogEntrySchema,
  CombatLogKind,
  EncounterMode,
  EncounterStatus,
  HitRiderChoice,
  HitRiderKind,
  HitRiderLogResult,
  HitRiderOfferSchema,
  EncounterBlockedReason,
  EncounterBlockedSchema,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { settle } from '../../../../test-settle';
import { mountCombatView } from './combat-view-testing';

// The push or the pull a hit offers (#869): the card on the player's page, its answers and its ends.

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

const mirela = combatant({
  id: 'm',
  label: 'Mirela',
  kind: CombatantKind.PLAYER,
  side: CombatantSide.PARTY,
  characterId: 'mc',
  mine: true,
});
const g1 = combatant({ id: 'g1', label: 'Goblin 1' });
const g2 = combatant({ id: 'g2', label: 'Goblin 2' });

type Offer = ReturnType<typeof create<typeof HitRiderOfferSchema>>;

const offer = (over: MessageInitShape<typeof HitRiderOfferSchema> = {}): Offer =>
  create(HitRiderOfferSchema, {
    id: 'r1',
    kind: HitRiderKind.FEATURE,
    attackerId: 'm',
    targetId: 'g2',
    actionKey: 'invocation:repelling-blast',
    actionNamePt: 'Explosão Repulsiva',
    hitId: 'h1',
    hitNumber: 1,
    choice: HitRiderChoice.PUSH,
    maxFt: 10,
    ...over,
  });

const pull = (over: MessageInitShape<typeof HitRiderOfferSchema> = {}) =>
  offer({
    id: 'r2',
    actionKey: 'feature:puxao-sombrio@mesa',
    actionNamePt: 'Puxão Sombrio',
    choice: HitRiderChoice.PULL,
    ...over,
  });

const fight = (hitRiders: Offer[], over: object = {}) =>
  encounter({
    combatants: [mirela, g1, g2],
    currentCombatantId: 'm',
    hitRiders,
    ...over,
  });

/** A log line of an answered offer of a feature. */
const line = (id: string, rider: object = {}, targetId = 'g2') =>
  create(CombatLogEntrySchema, {
    id,
    kind: CombatLogKind.HIT_RIDER,
    key: 'feature',
    actorId: 'm',
    actorLabel: 'Mirela',
    targetId,
    targetLabel: targetId === 'g2' ? 'Goblin 2' : 'Goblin 1',
    hitRider: {
      choice: HitRiderChoice.PUSH,
      result: HitRiderLogResult.APPLIED,
      sourceNamePt: 'Explosão Repulsiva',
      pushedFt: 10,
      ...rider,
    },
  });

type Line = ReturnType<typeof line>;

async function open(
  hitRiders: Offer[],
  opts: {
    over?: object;
    lines?: () => Line[];
    use?: (...args: unknown[]) => unknown;
    master?: boolean;
  } = {},
) {
  const view = mountCombatView({
    master: opts.master,
    enc: fight(hitRiders, opts.over),
    api: {
      log: () => ({ rounds: [{ round: 2, entries: opts.lines?.() ?? [] }], undoableEventId: '' }),
      useHitRider: opts.use ?? (() => fight([], opts.over)),
    },
  });
  const { el, fixture, state } = view;
  await settle(fixture, 3);
  const cards = () => [...el.querySelectorAll<HTMLElement>('[data-testid="hit-rider"]')];
  const button = (name: string, within: ParentNode = el) =>
    [...within.querySelectorAll('button')].find((b) => plain(b.textContent) === name)!;
  const tap = async (b: HTMLElement) => {
    b.click();
    await settle(fixture, 4);
  };
  const next = async (riders: Offer[], over: object = {}) => {
    state.apply(fight(riders, { ...opts.over, revision: 2, ...over }));
    await settle(fixture, 4);
  };
  const text = () => plain(el.textContent);
  /** The sent requests: rider id, choice and distance. */
  const sent = () => view.callsOf('useHitRider').map((c) => (c.args as unknown[]).slice(2, 5));
  return { ...view, cards, button, tap, next, text, sent };
}

describe('CombatView: the card of a push or a pull (#869)', () => {
  it('draws its own neutral card, with the push sentence and the longest distance chosen', async () => {
    const { cards, button, tap, sent } = await open([offer()]);
    const [card] = cards();
    expect(card.classList).toContain('mr-notice--neutral');
    expect(card.getAttribute('aria-label')).toBe('Explosão Repulsiva em Goblin 2');
    expect(plain(card.textContent)).toContain('Explosão Repulsiva em Goblin 2');
    expect(plain(card.textContent)).toContain('Empurra em linha reta, para longe de você.');
    expect(plain(card.textContent)).not.toContain('Atordoante');
    expect(plain(card.textContent)).not.toContain('Da mesa');
    expect(card.querySelector('[role="radiogroup"]')!.getAttribute('aria-label')).toBe(
      'Distância do empurrão',
    );
    expect(card.querySelector<HTMLInputElement>('input[type="radio"]:checked')!.value).toBe('10');
    await tap(button('Empurrar 3 m', card));
    expect(sent()).toEqual([['r1', HitRiderChoice.PUSH, 10]]);
  });

  it('pulls, with the tag of a table feature, and the button repeats the choice', async () => {
    const { cards, button, tap, sent, fixture } = await open([pull()]);
    const [card] = cards();
    expect(plain(card.textContent)).toContain('Da mesa');
    expect(plain(card.textContent)).toContain('Puxa em linha reta, na sua direção.');
    expect(plain(card.querySelector(':scope > mat-icon')!.textContent)).toBe('arrow_back');
    card.querySelector<HTMLInputElement>('input[value="5"]')!.click();
    await settle(fixture);
    await tap(button('Puxar 1,5 m', card));
    expect(sent()).toEqual([['r2', HitRiderChoice.PULL, 5]]);
  });

  it('has no distance to choose when the longest is 1,5 m', async () => {
    const { cards, button } = await open([offer({ maxFt: 5 })]);
    expect(cards()[0].querySelector('[role="radiogroup"]')).toBeNull();
    expect(button('Empurrar 1,5 m', cards()[0])).toBeDefined();
  });

  it('says the save and its DC, and that it only tries', async () => {
    const { cards, button } = await open([offer({ saveAbility: 'str', saveDc: 14 })]);
    expect(plain(cards()[0].textContent)).toContain(
      'Teste de Força CD 14. Se falhar, é empurrado até 3 m.',
    );
    expect(button('Tentar empurrar 3 m', cards()[0])).toBeDefined();
  });

  it('leaves the DC out when none is sent', async () => {
    const { cards } = await open([offer({ saveAbility: 'str' })]);
    expect(plain(cards()[0].textContent)).toContain(
      'Teste de Força. Se falhar, é empurrado até 3 m.',
    );
  });

  it('with no map says the master places the creature, with no distance', async () => {
    const { cards, button, tap, sent } = await open([offer()], {
      over: { mode: EncounterMode.THEATRE },
    });
    const [card] = cards();
    expect(plain(card.textContent)).toContain(
      'O combate não tem mapa: o mestre posiciona a criatura.',
    );
    expect(card.querySelector('[role="radiogroup"]')).toBeNull();
    await tap(button('Empurrar', card));
    expect(sent()).toEqual([['r1', HitRiderChoice.PUSH, undefined]]);
  });

  it('has the second sentence of a wide screen beside the first', async () => {
    const { cards } = await open([offer()]);
    expect(plain(cards()[0].querySelector('.rider__wide')!.textContent)).toBe(
      'Para antes de uma parede ou de uma criatura.',
    );
  });

  it('declines with "Dispensar"', async () => {
    const { cards, button, tap, sent, text } = await open([offer()]);
    await tap(button('Dispensar', cards()[0]));
    expect(sent()).toEqual([['r1', HitRiderChoice.DECLINE, undefined]]);
    expect(text()).not.toContain('não vale mais');
  });

  it('puts the effects of one hit on one card and sends each by itself', async () => {
    const both = [offer(), pull()];
    const { cards, button, tap, sent } = await open(both, {
      use: (_c, _e, id) => fight(id === 'r1' ? [pull()] : []),
    });
    expect(cards()).toHaveLength(1);
    const [card] = cards();
    expect(card.getAttribute('aria-label')).toBe('Acerto em Goblin 2: 2 efeitos');
    expect(plain(card.textContent)).toContain('Acerto em Goblin 2 · 2 efeitos');
    expect(card.querySelectorAll('app-check-row input:checked')).toHaveLength(2);
    await tap(button('Aplicar os dois', card));
    expect(sent()).toEqual([
      ['r1', HitRiderChoice.PUSH, 10],
      ['r2', HitRiderChoice.PULL, 10],
    ]);
  });

  it('says what is left with one unchecked, and why it is off with none', async () => {
    const { cards, button, tap, sent, fixture } = await open([offer(), pull()]);
    const [card] = cards();
    const boxes = () => [...card.querySelectorAll<HTMLInputElement>('app-check-row input')];
    boxes()[1].click();
    await settle(fixture);
    expect(button('Empurrar 3 m', card)).toBeDefined();
    boxes()[0].click();
    await settle(fixture);
    const off = button('Aplicar', card);
    expect(off.classList).toContain('mr-button--off');
    expect(plain(card.textContent)).toContain('Marque um efeito ou dispense.');
    await tap(off);
    expect(sent()).toEqual([]);
  });

  it("keeps the other effect's answer when one is refused, and says which", async () => {
    const { cards, button, tap, sent, el } = await open([offer(), pull()], {
      use: (_c, _e, id) => {
        if (id === 'r1') {
          throw new ConnectError('boom', Code.Internal);
        }
        return fight([offer()]);
      },
    });
    await tap(button('Aplicar os dois', cards()[0]));
    expect(sent()).toHaveLength(2);
    const alert = el.querySelector('[data-testid="rider-error"]')!;
    expect(alert.getAttribute('role')).toBe('alert');
    expect(plain(alert.textContent)).toContain('Explosão Repulsiva');
    expect(plain(alert.textContent)).not.toContain('Puxão Sombrio');
    expect(cards()).toHaveLength(1);
  });

  it('draws two hits as two cards, the oldest first', async () => {
    const { cards } = await open([offer(), offer({ id: 'r3', targetId: 'g1', hitId: 'h2' })]);
    expect(cards().map((c) => c.getAttribute('aria-label'))).toEqual([
      'Explosão Repulsiva em Goblin 2',
      'Explosão Repulsiva em Goblin 1',
    ]);
  });

  it('says which hit when the same effect and target are open twice', async () => {
    const { cards, next } = await open([offer(), offer({ id: 'r3', hitId: 'h2', hitNumber: 2 })]);
    expect(cards().map((c) => c.getAttribute('aria-label'))).toEqual([
      'Explosão Repulsiva em Goblin 2, 1º acerto',
      'Explosão Repulsiva em Goblin 2, 2º acerto',
    ]);
    expect(plain(cards()[1].textContent)).toContain('em Goblin 2 · 2º acerto');
    await next([offer({ id: 'r3', hitId: 'h2', hitNumber: 2 })]);
    expect(cards()[0].getAttribute('aria-label')).toBe('Explosão Repulsiva em Goblin 2');
  });

  it('waits busy for the server, the card marked', async () => {
    const { cards, button, tap } = await open([offer()], {
      use: () => new Promise(() => undefined),
    });
    await tap(button('Empurrar 3 m', cards()[0]));
    const [card] = cards();
    expect(card.getAttribute('aria-busy')).toBe('true');
    expect(button('Empurrar 3 m', card).disabled).toBe(true);
    expect(button('Dispensar', card).disabled).toBe(true);
    expect(card.querySelector<HTMLInputElement>('input[type="radio"]')!.disabled).toBe(true);
  });

  it('keeps the card and says why when the answer is refused', async () => {
    const { cards, button, tap, el } = await open([offer()], {
      use: () => {
        throw new ConnectError('boom', Code.Internal);
      },
    });
    await tap(button('Empurrar 3 m', cards()[0]));
    expect(el.querySelector('[data-testid="rider-error"]')!.getAttribute('role')).toBe('alert');
    expect(cards()).toHaveLength(1);
    expect(cards()[0].getAttribute('aria-busy')).toBeNull();
  });

  it.each([
    [{}, 'Goblin 2: empurrão de 3 m · 2 quadrados.'],
    [
      { pushedFt: 5, pushStopped: true },
      'Goblin 2: empurrão de 1,5 m · 1 quadrado, que parou antes: parede, porta, borda do mapa ou criatura.',
    ],
    [{ pulled: true }, 'Goblin 2: puxão de 3 m · 2 quadrados.'],
    [
      { pushedFt: 0, pushNoMap: true },
      'Goblin 2: o mestre posiciona a criatura, porque o combate não tem mapa.',
    ],
    [{ pushedFt: 0 }, 'Goblin 2: não saiu do lugar.'],
    [
      { pushedFt: 0, result: HitRiderLogResult.SAVED },
      'Explosão Repulsiva: Goblin 2 passou no teste e não saiu do lugar.',
    ],
  ])('says what the answer did (%o)', async (rider, note) => {
    let lines: Line[] = [];
    const { cards, button, tap, text, el } = await open([offer()], {
      lines: () => lines,
      use: () => {
        lines = [line('l1', rider)];
        return fight([]);
      },
    });
    await tap(button('Empurrar 3 m', cards()[0]));
    expect(cards()).toHaveLength(0);
    expect(plain(el.querySelector('.groups__note')!.textContent)).toBe(`check_circle${note}`);
    expect(text()).not.toContain('não vale mais');
    expect(text()).not.toContain('imune');
  });

  it('says it is not valid any more when it goes within the turn, until "Entendi"', async () => {
    const { next, text, button, tap, el } = await open([offer()]);
    await next([]);
    expect(text()).toContain('Explosão Repulsiva em Goblin 2 não vale mais.');
    expect(el.querySelector('.view-notices')!.getAttribute('role')).toBe('status');
    await tap(button('Entendi'));
    expect(text()).not.toContain('não vale mais');
  });

  it('says the turn passed when it goes with the turn', async () => {
    const { next, text } = await open([offer()]);
    await next([], { currentCombatantId: 'g1' });
    expect(text()).toContain('A vez passou: Explosão Repulsiva em Goblin 2 ficou sem resposta.');
  });

  it('says nothing when the combat ends, nor on a page that opens later', async () => {
    const ended = await open([offer()]);
    await ended.next([], { status: EncounterStatus.ENDED });
    expect(ended.text()).not.toContain('vale mais');
    expect(ended.text()).not.toContain('sem resposta');
    const later = await open([]);
    await later.next([]);
    expect(later.text()).not.toContain('vale mais');
  });

  it("says the log's sentence when somebody else answered it", async () => {
    let lines: Line[] = [];
    const { next, text } = await open([offer()], { lines: () => lines });
    lines = [line('l1')];
    await next([]);
    expect(text()).toContain('Mirela usou Explosão Repulsiva em Goblin 2: empurrão de 3 m');
    expect(text()).not.toContain('não vale mais');
  });

  it('says nothing of the other offers a once-a-turn answer closed', async () => {
    const two = [offer(), offer({ id: 'r3', targetId: 'g1', hitId: 'h2' })];
    let lines: Line[] = [];
    const { cards, button, tap, text } = await open(two, {
      lines: () => lines,
      use: () => {
        lines = [line('l1')];
        return fight([]);
      },
    });
    await tap(button('Empurrar 3 m', cards()[0]));
    expect(cards()).toHaveLength(0);
    expect(text()).not.toContain('não vale mais');
  });

  it('reads "the offer no longer counts" as gone, not as a failure to try again', async () => {
    const over = new ConnectError('over', Code.FailedPrecondition, undefined, [
      {
        desc: EncounterBlockedSchema,
        value: { reason: EncounterBlockedReason.HIT_RIDER_OVER },
      },
    ]);
    const { cards, button, tap, text, el } = await open([offer()], {
      use: () => {
        throw over;
      },
    });
    await tap(button('Empurrar 3 m', cards()[0]));
    expect(el.querySelector('[data-testid="rider-error"]')).toBeNull();
    expect(cards()).toHaveLength(0);
    expect(text()).toContain('Explosão Repulsiva em Goblin 2 não vale mais.');
  });
});

describe("CombatView: the master's card of a push or a pull (#869)", () => {
  const brute = combatant({ id: 'n', label: 'Ogro', kind: CombatantKind.NPC });
  const others = { combatants: [{ ...mirela, mine: false }, g1, g2, brute] };
  const master = (riders: Offer[]) => open(riders, { master: true, over: others });

  it('names the player in the title and the sentence, and says she decides', async () => {
    const { cards, button, tap, sent } = await master([offer()]);
    const [card] = cards();
    expect(card.getAttribute('aria-label')).toBe('Mirela: Explosão Repulsiva em Goblin 2');
    expect(plain(card.querySelector('.rider__text strong')!.textContent)).toBe(
      'Mirela: Explosão Repulsiva',
    );
    expect(plain(card.textContent)).toContain('Empurra em linha reta, para longe de Mirela.');
    expect(plain(card.textContent)).toContain('Mirela decide. Você pode responder por Mirela.');
    await tap(button('Empurrar 3 m', card));
    expect(sent()).toEqual([['r1', HitRiderChoice.PUSH, 10]]);
  });

  it('pulls toward the player', async () => {
    const { cards } = await master([pull()]);
    expect(plain(cards()[0].textContent)).toContain('Puxa em linha reta, na direção de Mirela.');
  });

  it('names the player once over the effects of one hit', async () => {
    const { cards } = await master([offer(), pull()]);
    const [card] = cards();
    expect(card.getAttribute('aria-label')).toBe('Mirela: Acerto em Goblin 2: 2 efeitos');
    expect(plain(card.textContent)).toContain('Mirela: Acerto em Goblin 2 · 2 efeitos');
    expect(plain(card.textContent)).toContain('para longe de Mirela.');
    expect(plain(card.textContent)).toContain('Mirela decide. Você pode responder por Mirela.');
  });

  it("is the card of whoever answers for an NPC of the master's own", async () => {
    const { cards } = await master([offer({ attackerId: 'n' })]);
    const [card] = cards();
    expect(card.getAttribute('aria-label')).toBe('Explosão Repulsiva em Goblin 2');
    expect(plain(card.textContent)).toContain('para longe de você.');
    expect(plain(card.textContent)).not.toContain('decide');
  });
});
