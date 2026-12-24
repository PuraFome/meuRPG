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
  let revision = 1;
  const next = async (riders: Offer[], over: object = {}) => {
    state.apply(fight(riders, { ...opts.over, revision: ++revision, ...over }));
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

/** A card's answer that takes its offers away and writes the line `l` in the log. */
const answering =
  (lines: Line[], l: Line, left: Offer[] = []) =>
  () => {
    lines.unshift(l);
    return fight(left);
  };

const dismissedLine = (id: string, targetId = 'g2') =>
  line(id, { choice: HitRiderChoice.DECLINE, pushedFt: 0 }, targetId);

const boom = () => {
  throw new ConnectError('boom', Code.Internal);
};

const noteOf = (el: HTMLElement, at = '[data-testid="rider-note"]') =>
  plain(el.querySelector(at)?.textContent).replace('check_circle', '');

describe('CombatView: which log line answers which offer (#869)', () => {
  const first = offer();
  const second = offer({ id: 'r3', hitId: 'h2', hitNumber: 2 });

  it.each([
    [
      'the turn passes',
      { currentCombatantId: 'g1' },
      'A vez passou: Explosão Repulsiva em Goblin 2 ficou sem resposta.',
    ],
    ['its hit is undone', {}, 'Explosão Repulsiva em Goblin 2 não vale mais.'],
  ])("does not give a dismissal's line to the second beam when %s", async (_why, over, said) => {
    const lines: Line[] = [];
    const view = await open([first, second], {
      lines: () => lines,
      use: answering(lines, dismissedLine('l1'), [second]),
    });
    await view.tap(view.button('Dispensar', view.cards()[0]));
    await view.next([], over);
    expect(view.text()).toContain(said);
    expect(view.text()).not.toContain('dispensou');
  });

  it('does not give the line of an answer whose log read failed to another offer', async () => {
    const lines: Line[] = [];
    let down = false;
    const view = await open([first, second], {
      lines: () => (down ? boom() : lines),
      use: () => {
        lines.unshift(line('l1'));
        down = true;
        return fight([second]);
      },
    });
    await view.tap(view.button('Empurrar 3 m', view.cards()[0]));
    down = false;
    await view.next([]);
    expect(view.text()).toContain('Explosão Repulsiva em Goblin 2 não vale mais.');
    expect(view.text()).not.toContain('Mirela usou');
  });

  it('takes no old line as the answer when the first read of the log failed', async () => {
    let down = true;
    const view = await open([first], { lines: () => (down ? boom() : [line('old')]) });
    down = false;
    await view.next([]);
    expect(view.text()).toContain('Explosão Repulsiva em Goblin 2 não vale mais.');
    expect(view.text()).not.toContain('Mirela usou');
  });

  it('tells the end of an offer that came back after its answer was undone', async () => {
    const lines: Line[] = [];
    const view = await open([first], {
      lines: () => lines,
      use: answering(lines, dismissedLine('l1')),
    });
    await view.tap(view.button('Dispensar', view.cards()[0]));
    await view.next([first]);
    await view.next([]);
    expect(view.text()).toContain('Explosão Repulsiva em Goblin 2 não vale mais.');
  });

  it('notes a held answer when its offer closes, not before', async () => {
    const lines: Line[] = [];
    const view = await open([first], { lines: () => lines, use: () => fight([first]) });
    await view.tap(view.button('Empurrar 3 m', view.cards()[0]));
    expect(view.el.querySelector('.groups__note')).toBeNull();
    expect(view.text()).not.toContain('mestre');
    lines.unshift(line('l1'));
    await view.next([]);
    expect(noteOf(view.el, '.groups__note')).toBe('Goblin 2: empurrão de 3 m · 2 quadrados.');
    expect(view.text()).not.toContain('Mirela usou');
    expect(view.text()).not.toContain('não vale mais');
  });

  it('closes the other offers of a once-a-turn rider with no notice when a held answer closes', async () => {
    const lines: Line[] = [];
    const other = offer({ id: 'r3', targetId: 'g1', hitId: 'h2' });
    const view = await open([first, other], {
      lines: () => lines,
      use: () => fight([first, other]),
    });
    await view.tap(view.button('Empurrar 3 m', view.cards()[0]));
    lines.unshift(line('l1'));
    await view.next([]);
    expect(view.text()).not.toContain('não vale mais');
  });

  it('keeps the notice of another offer of a rider that answers on each hit', async () => {
    const lines: Line[] = [];
    const g = (id: string, hitId: string, targetId: string) => offer({ id, hitId, targetId });
    const [a, b, c] = [g('r1', 'h1', 'g2'), g('r3', 'h2', 'g1'), g('r4', 'h3', 'g2')];
    const view = await open([a, b, c], { lines: () => lines });
    lines.unshift(line('l1'));
    await view.next([b, c]);
    lines.unshift(line('l2', {}, 'g1'));
    await view.next([]);
    expect(view.text()).toContain('Explosão Repulsiva em Goblin 2 não vale mais.');
  });

  it('says the turn passed for the other offer when the turn went with the answer', async () => {
    const lines: Line[] = [];
    const other = offer({ id: 'r3', targetId: 'g1', hitId: 'h2' });
    const view = await open([first, other], { lines: () => lines });
    lines.unshift(line('l1'));
    await view.next([], { currentCombatantId: 'g1' });
    expect(view.text()).toContain(
      'A vez passou: Explosão Repulsiva em Goblin 1 ficou sem resposta.',
    );
  });

  it('adds nothing when the log is read after the combat ended', async () => {
    const held: ((v: unknown) => void)[] = [];
    let slow = false;
    const view = mountCombatView({
      enc: fight([first]),
      api: {
        log: () => (slow ? new Promise((r) => held.push(r)) : { rounds: [], undoableEventId: '' }),
      },
    });
    await settle(view.fixture, 3);
    slow = true;
    view.state.apply(fight([], { revision: 2 }));
    await settle(view.fixture, 3);
    view.state.apply(fight([], { revision: 3, status: EncounterStatus.ENDED }));
    await settle(view.fixture, 3);
    held.forEach((r) => r({ rounds: [], undoableEventId: '' }));
    await settle(view.fixture, 4);
    expect(view.el.textContent).not.toContain('vale mais');
  });
});

describe('CombatView: the note, the words and the focus of a push or a pull (#869)', () => {
  const ogre = combatant({ id: 'n', label: 'Ogro', kind: CombatantKind.NPC });
  const theirs = { combatants: [{ ...mirela, mine: false }, g1, g2, ogre] };

  it('notes a reaction answered off the turn where the card was, until the turn passes', async () => {
    const lines: Line[] = [];
    const view = await open([offer()], {
      over: { currentCombatantId: 'g1' },
      lines: () => lines,
      use: () => {
        lines.unshift(line('l1'));
        return fight([], { currentCombatantId: 'g1' });
      },
    });
    await view.tap(view.button('Empurrar 3 m', view.cards()[0]));
    expect(noteOf(view.el)).toBe('Goblin 2: empurrão de 3 m · 2 quadrados.');
    expect(
      view.el.querySelector('[data-testid="rider-note"]')!.closest('[role="status"]'),
    ).not.toBeNull();
    await view.next([], { currentCombatantId: 'g2' });
    expect(view.el.querySelector('[data-testid="rider-note"]')).toBeNull();
  });

  it("notes the master's answer for a player where the card was", async () => {
    const lines: Line[] = [];
    const view = await open([offer()], {
      master: true,
      over: theirs,
      lines: () => lines,
      use: () => {
        lines.unshift(line('l1'));
        return fight([], theirs);
      },
    });
    await view.tap(view.button('Empurrar 3 m', view.cards()[0]));
    expect(noteOf(view.el)).toBe('Goblin 2: empurrão de 3 m · 2 quadrados.');
    await view.next([], { currentCombatantId: 'g2' });
    expect(view.el.querySelector('[data-testid="rider-note"]')).toBeNull();
  });

  it('says that the target failed the save', async () => {
    const lines: Line[] = [];
    const view = await open([offer({ saveAbility: 'str' })], {
      lines: () => lines,
      use: answering(lines, line('l1', { result: HitRiderLogResult.FAILED })),
    });
    await view.tap(view.button('Tentar empurrar 3 m', view.cards()[0]));
    expect(noteOf(view.el, '.groups__note')).toBe(
      'Explosão Repulsiva: Goblin 2 falhou no teste; empurrão de 3 m · 2 quadrados.',
    );
  });

  it.each([
    [offer(), 'Empurrar 3 m', 'Não foi possível empurrar Goblin 2. Nada mudou: tente de novo.'],
    [pull(), 'Puxar 3 m', 'Não foi possível puxar Goblin 2. Nada mudou: tente de novo.'],
  ])('says a refusal in the words of the board (%#)', async (o, name, said) => {
    const view = await open([o], { use: boom });
    await view.tap(view.button(name, view.cards()[0]));
    const alert = view.el.querySelector('[data-testid="rider-error"]')!;
    expect(plain(alert.textContent)).toBe(`error${said}`);
  });

  it('puts "Da mesa" right after the name, in a title and in a check row', async () => {
    const one = await open([pull()]);
    expect(one.cards()[0].querySelector('.rider__text')!.textContent).toMatch(
      /Puxão Sombrio\s+menu_bookDa mesa\s+em Goblin 2/,
    );
    const two = await open([offer(), pull()]);
    const mark = two.cards()[0].querySelector('app-check-row app-table-mark .mr-tag')!;
    expect(mark.closest('app-table-mark')!.previousElementSibling!.textContent!.trim()).toBe(
      'Puxão Sombrio',
    );
  });

  it('keeps "Da mesa" on the second rider of a table feature', async () => {
    const view = await open([pull({ actionKey: 'feature:puxao-sombrio@mesa#2' })]);
    expect(view.text()).toContain('Da mesa');
  });

  it("asks the player who owns the attacker, not only a player's character", async () => {
    const beast = combatant({
      id: 'b',
      label: 'Coruja',
      kind: CombatantKind.CREATURE,
      ownerCharacterId: 'mc',
    });
    const view = await open([offer({ attackerId: 'b' })], {
      master: true,
      over: { combatants: [{ ...mirela, mine: false }, g1, g2, beast] },
    });
    expect(view.text()).toContain('Mirela decide. Você pode responder por Mirela.');
    expect(view.text()).not.toContain('para longe de você');
  });

  const focusButton = (view: Awaited<ReturnType<typeof open>>, name: string, i = 0) => {
    const b = view.button(name, view.cards()[i]);
    b.focus();
    return b;
  };

  it('moves the focus to the note after an answer', async () => {
    const lines: Line[] = [];
    const view = await open([offer()], {
      lines: () => lines,
      use: answering(lines, line('l1')),
    });
    await view.tap(focusButton(view, 'Empurrar 3 m'));
    expect(document.activeElement).toBe(view.el.querySelector('.groups__note'));
  });

  it('moves the focus to the next open card when the one that had it leaves', async () => {
    const other = offer({ id: 'r3', targetId: 'g1', hitId: 'h2' });
    const view = await open([offer(), other]);
    focusButton(view, 'Dispensar');
    await view.next([other]);
    expect(view.cards()[0].contains(document.activeElement)).toBe(true);
  });

  it('does not leave the focus on the page after "Entendi"', async () => {
    const view = await open([offer()]);
    await view.next([]);
    const ok = view.button('Entendi');
    ok.focus();
    await view.tap(ok);
    expect(document.activeElement).not.toBe(document.body);
  });

  it('keeps the unchecked effect open after "Aplicar"', async () => {
    const view = await open([offer(), pull()], { use: () => fight([pull()]) });
    view.cards()[0].querySelectorAll<HTMLInputElement>('app-check-row input')[1].click();
    await settle(view.fixture);
    await view.tap(view.button('Empurrar 3 m', view.cards()[0]));
    expect(view.sent()).toEqual([['r1', HitRiderChoice.PUSH, 10]]);
    expect(view.cards()[0].getAttribute('aria-label')).toBe('Puxão Sombrio em Goblin 2');
  });

  it('declines both effects of a hit', async () => {
    const view = await open([offer(), pull()], {
      use: (_c, _e, id) => fight(id === 'r1' ? [pull()] : []),
    });
    await view.tap(view.button('Dispensar', view.cards()[0]));
    expect(view.sent()).toEqual([
      ['r1', HitRiderChoice.DECLINE, undefined],
      ['r2', HitRiderChoice.DECLINE, undefined],
    ]);
  });

  it('answers one of two cards and leaves the other', async () => {
    const other = offer({ id: 'r3', targetId: 'g1', hitId: 'h2' });
    const view = await open([offer(), other], { use: () => fight([other]) });
    await view.tap(view.button('Empurrar 3 m', view.cards()[0]));
    expect(view.cards().map((c) => c.getAttribute('aria-label'))).toEqual([
      'Explosão Repulsiva em Goblin 1',
    ]);
  });

  it('pulls with a save', async () => {
    const view = await open([pull({ saveAbility: 'str' })]);
    expect(view.text()).toContain('Teste de Força. Se falhar, é puxado até 3 m.');
    await view.tap(view.button('Tentar puxar 3 m', view.cards()[0]));
    expect(view.sent()).toEqual([['r2', HitRiderChoice.PULL, 10]]);
  });
});
