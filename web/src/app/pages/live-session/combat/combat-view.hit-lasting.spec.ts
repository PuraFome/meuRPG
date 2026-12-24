import { Code, ConnectError } from '@connectrpc/connect';

import {
  CombatantKind,
  EncounterMode,
  HitRiderChoice,
  HitRiderLogResult,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { combatant } from '../../../core/combat/combat-testing';
import { settle } from '../../../../test-settle';
import {
  fight,
  g1,
  g2,
  line,
  type Line,
  mirela,
  type Offer,
  offer,
  open,
  plain,
  pull,
} from './combat-view-riders-testing';
import { mountCombatView } from './combat-view-testing';

// The card of a lasting effect a hit offers (#869, board nc-02 cards 2, 3 and 6), its answers and its ends.

const SENTENCE = 'O deslocamento de Goblin 2 cai 3 m até o fim do seu próximo turno.';

const chill = (over: Parameters<typeof offer>[0] = {}) =>
  offer({
    id: 'r5',
    actionKey: 'feature:frio-nos-ossos@mesa',
    actionNamePt: 'Frio nos Ossos',
    choice: HitRiderChoice.APPLY,
    maxFt: 0,
    effectTextPt: SENTENCE,
    ...over,
  });

const chillLine = (id: string, rider: object = {}) =>
  line(id, {
    choice: HitRiderChoice.APPLY,
    sourceNamePt: 'Frio nos Ossos',
    pushedFt: 0,
    ...rider,
  });

const boom = () => {
  throw new ConnectError('boom', Code.Internal);
};

describe('CombatView: the card of a lasting effect (#869)', () => {
  it("says the server's sentence, with no distance, and applies", async () => {
    const { cards, button, tap, sent } = await open([chill()]);
    const [card] = cards();
    expect(card.getAttribute('aria-label')).toBe('Frio nos Ossos em Goblin 2');
    expect(plain(card.querySelector(':scope > mat-icon')!.textContent)).toBe('hourglass_empty');
    expect(plain(card.textContent)).toContain('Da mesa');
    expect(plain(card.textContent)).toContain(SENTENCE);
    expect(plain(card.textContent)).not.toContain('linha reta');
    expect(card.querySelector('.rider__wide')).toBeNull();
    expect(card.querySelector('[role="radiogroup"]')).toBeNull();
    await tap(button('Aplicar', card));
    expect(sent()).toEqual([['r5', HitRiderChoice.APPLY, undefined]]);
  });

  it('keeps the sentence in a combat with no map', async () => {
    const { cards } = await open([chill()], { over: { mode: EncounterMode.THEATRE } });
    expect(plain(cards()[0].textContent)).toContain(SENTENCE);
    expect(plain(cards()[0].textContent)).not.toContain('posiciona');
  });

  it.each([
    [14, `Teste de Força CD 14. Se falhar: ${SENTENCE}`],
    [0, `Teste de Força. Se falhar: ${SENTENCE}`],
  ])('says the save before the sentence, and that it only tries (DC %i)', async (saveDc, said) => {
    const { cards, button } = await open([chill({ saveAbility: 'str', saveDc })]);
    expect(plain(cards()[0].textContent)).toContain(said);
    expect(button('Tentar aplicar', cards()[0])).toBeDefined();
  });

  it('puts a push and an effect on one card and applies both', async () => {
    const { cards, button, tap, sent } = await open([offer(), chill()], {
      use: (_c, _e, id) => fight(id === 'r1' ? [chill()] : []),
    });
    expect(cards()).toHaveLength(1);
    await tap(button('Aplicar os dois', cards()[0]));
    expect(sent()).toEqual([
      ['r1', HitRiderChoice.PUSH, 10],
      ['r5', HitRiderChoice.APPLY, undefined],
    ]);
  });

  it('says each name once when a push and an effect of one feature are dismissed', async () => {
    const same = [offer(), chill({ actionNamePt: 'Explosão Repulsiva' })];
    const { cards, button, tap, el } = await open(same, { use: boom });
    const dismiss = button('Dispensar', cards()[0]);
    expect(dismiss.getAttribute('aria-label')).toBe('Dispensar Explosão Repulsiva');
    await tap(dismiss);
    expect(plain(el.querySelector('[data-testid="rider-error"] p')!.textContent)).toBe(
      'Não foi possível dispensar Explosão Repulsiva. Nada mudou: tente de novo.',
    );
  });

  it('keeps the accepted push and says the effect was refused', async () => {
    let lines: Line[] = [];
    const { cards, button, tap, el } = await open([offer(), chill()], {
      lines: () => lines,
      use: (_c, _e, id) => {
        if (id === 'r5') {
          throw new ConnectError('boom', Code.Internal);
        }
        lines = [line('l1')];
        return fight([chill()]);
      },
    });
    await tap(button('Aplicar os dois', cards()[0]));
    expect(plain(el.querySelector('[data-testid="rider-error"] p')!.textContent)).toBe(
      'Não foi possível aplicar Frio nos Ossos em Goblin 2. Tente de novo.',
    );
    expect(cards()).toHaveLength(1);
    expect(cards()[0].getAttribute('aria-label')).toBe('Frio nos Ossos em Goblin 2');
    expect(plain(el.querySelector('.groups__note')!.textContent)).toContain(
      'Goblin 2: empurrão de 3 m',
    );
  });

  it.each([
    [{}, 'Aplicar Frio nos Ossos'],
    [{ saveAbility: 'str', saveDc: 14 }, 'Tentar aplicar Frio nos Ossos'],
  ])('says what is left of the two with one unchecked (%o)', async (over, left) => {
    const { cards, button, fixture } = await open([offer(), chill(over)]);
    const [card] = cards();
    const boxes = () => [...card.querySelectorAll<HTMLInputElement>('app-check-row input')];
    boxes()[0].click();
    await settle(fixture);
    expect(button(left, card)).toBeDefined();
    boxes()[0].click();
    boxes()[1].click();
    await settle(fixture);
    expect(button('Empurrar 3 m', card)).toBeDefined();
  });

  it.each([
    [{}, 'Frio nos Ossos em Goblin 2: aplicado.'],
    [{ result: HitRiderLogResult.SAVED }, 'Frio nos Ossos: Goblin 2 passou no teste.'],
    [{ result: HitRiderLogResult.FAILED }, 'Frio nos Ossos: Goblin 2 falhou no teste; aplicado.'],
    [{ noEffectPt: 'o alvo é imune à condição' }, 'Frio nos Ossos em Goblin 2: aplicado.'],
    [{ noEffect: true }, 'Frio nos Ossos: não teve efeito em Goblin 2.'],
    [
      {
        noEffect: true,
        noEffectReasonMaster: 'o alvo está protegido contra este tipo de criatura',
        result: HitRiderLogResult.FAILED,
      },
      'Frio nos Ossos: não teve efeito em Goblin 2.',
    ],
  ])('says what the answer did (%o)', async (rider, note) => {
    let lines: Line[] = [];
    const { cards, button, tap, el, text } = await open([chill()], {
      lines: () => lines,
      use: () => {
        lines = [chillLine('l1', rider)];
        return fight([]);
      },
    });
    await tap(button('Aplicar', cards()[0]));
    expect(plain(el.querySelector('.groups__note')!.textContent)).toBe(`check_circle${note}`);
    expect(text()).not.toContain('imune');
    expect(el.querySelector('.groups__note')!.textContent).not.toContain('protegido');
  });

  it("says the log's sentence when somebody else applied it", async () => {
    let lines: Line[] = [];
    const { next, text } = await open([chill()], { lines: () => lines });
    lines = [chillLine('l1')];
    await next([]);
    expect(text()).toContain('Brisa usou Frio nos Ossos em Goblin 2: aplicado.');
  });

  it('keeps the card and says which effect was not applied', async () => {
    const { cards, button, tap, el } = await open([chill()], { use: boom });
    await tap(button('Aplicar', cards()[0]));
    expect(plain(el.querySelector('[data-testid="rider-error"] p')!.textContent)).toBe(
      'Não foi possível aplicar Frio nos Ossos em Goblin 2. Nada mudou: tente de novo.',
    );
    expect(cards()).toHaveLength(1);
  });
});

describe("CombatView: the ends of a hit's offers (#869)", () => {
  it('does not note an answer of another page in the turn after its own', async () => {
    let lines: Line[] = [];
    const { next, text } = await open([offer()], { lines: () => lines });
    lines = [line('l1')];
    await next([], { currentCombatantId: 'g1' });
    expect(text()).not.toContain('Brisa usou');
  });

  it('does not note an answer when the turn passes while the log is read', async () => {
    const held: (() => void)[] = [];
    let slow = false;
    let lines: Line[] = [];
    const view = mountCombatView({
      enc: fight([offer()]),
      api: {
        log: () => {
          const read = () => ({ rounds: [{ round: 2, entries: lines }], undoableEventId: '' });
          return slow ? new Promise((r) => held.push(() => r(read()))) : read();
        },
      },
    });
    await settle(view.fixture, 3);
    lines = [line('l1')];
    slow = true;
    view.state.apply(fight([], { revision: 2 }));
    await settle(view.fixture, 3);
    view.state.apply(fight([], { revision: 3, currentCombatantId: 'g1' }));
    await settle(view.fixture, 3);
    slow = false;
    held.forEach((release) => release());
    await settle(view.fixture, 4);
    expect(view.el.textContent).not.toContain('Brisa usou');
  });

  it('says no end when the log cannot be read once the offer left', async () => {
    let down = false;
    const { next, text } = await open([offer()], { lines: () => (down ? boom() : []) });
    down = true;
    await next([]);
    expect(text()).not.toContain('não vale mais');
    expect(text()).not.toContain('sem resposta');
  });

  it('keeps the notice of an undone offer listed before one the rider left open', async () => {
    const at = (id: string, hitId: string, targetId: string) => offer({ id, hitId, targetId });
    const [a, b, c]: Offer[] = [at('r1', 'h1', 'g2'), at('r3', 'h2', 'g1'), at('r4', 'h3', 'g2')];
    const lines: Line[] = [];
    const { cards, button, tap, text } = await open([a, b, c], {
      lines: () => lines,
      use: () => {
        lines.unshift(line('l1'));
        return fight([c]);
      },
    });
    await tap(button('Empurrar 3 m', cards()[0]));
    expect(text()).toContain('Explosão Repulsiva em Goblin 1 não vale mais.');
  });

  it('names the player it cannot name in good Portuguese', async () => {
    const pet = combatant({
      id: 'p',
      label: 'Brasa',
      kind: CombatantKind.NPC,
      ownerCharacterId: 'zz',
    });
    const { cards } = await open([offer({ attackerId: 'p' })], {
      master: true,
      over: { combatants: [{ ...mirela, mine: false }, g1, g2, pet] },
    });
    expect(plain(cards()[0].textContent)).toContain(
      'O jogador decide. Você pode responder pelo jogador.',
    );
  });

  it('does not repeat the name of an effect whose dismissal was refused', async () => {
    const { cards, button, tap, el } = await open([offer(), pull()], { use: boom });
    await tap(button('Dispensar', cards()[0]));
    expect(plain(el.querySelector('[data-testid="rider-error"] p')!.textContent)).toBe(
      'Não foi possível dispensar Explosão Repulsiva. Não foi possível dispensar Puxão Sombrio. Nada mudou: tente de novo.',
    );
  });
});
