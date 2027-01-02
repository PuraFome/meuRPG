// The end button names every wait (#1917): the player's own question, and a refusal the page did not foresee.
import { create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';

import {
  CombatantKind,
  CombatantState,
  type Encounter,
  EncounterBlockedReason,
  EncounterBlockedSchema,
  HeldRollKind,
  HeldRollOfferSchema,
  type PendingDamage,
  PendingDamageSchema,
  PendingDamageStatus,
  ReactionKind,
  ReactionWaitSchema,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { TurnOptionsSchema } from '../../../../gen/meurpg/rules/v1/rules_pb';
import { combatant, encounter, reactionWindow } from '../../../core/combat/combat-testing';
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
const goblin = combatant({ id: 'g', label: 'Goblin 1', placed: false });
const wolf = combatant({
  id: 'w',
  label: 'Lobo 1',
  kind: CombatantKind.CREATURE,
  controlledByMe: true,
  ownerCharacterId: 'pen-c',
  monsterKey: 'monster:wolf',
  placed: false,
  actionUsed: true,
});

const held = (question: object) =>
  create(HeldRollOfferSchema, {
    holdId: 'h1',
    kind: HeldRollKind.WEAPON_ATTACK,
    attackKey: 'attack:longbow',
    targetId: 'g',
    question,
  } as never);
const lucky = held({ case: 'lucky', value: { luckyIndex: 0 } });
const save = create(HeldRollOfferSchema, {
  holdId: 'h2',
  kind: HeldRollKind.SPELL_ATTACK,
  question: { case: 'indomitable', value: {} },
} as never);

function damage(over: Partial<PendingDamage> = {}): PendingDamage {
  const base = create(PendingDamageSchema, {
    id: 'a',
    attackerId: 'p',
    targetId: 'g',
    attackKey: 'attack:longbow',
    status: PendingDamageStatus.AWAITING_ROLL,
    diceCount: 1,
    diceSides: 8,
  });
  return Object.assign(base, over);
}

const refused =
  (reason = EncounterBlockedReason.REACTION_PENDING) =>
  () => {
    throw new ConnectError('refused', Code.FailedPrecondition, undefined, [
      { desc: EncounterBlockedSchema, value: { reason } },
    ]);
  };
const SENTENCE =
  'Uma reação ainda espera resposta. Espere a resposta ou responda no lugar de quem reage.';

interface Setup {
  readonly combatants?: ReturnType<typeof combatant>[];
  readonly current?: string;
  readonly mine?: PendingDamage[];
  readonly over?: Partial<Encounter>;
  readonly api?: Parameters<typeof mountCombatView>[0]['api'];
  readonly matches?: readonly string[];
  readonly master?: boolean;
}

async function mount({
  combatants,
  current = 'p',
  mine = [],
  over,
  api,
  matches,
  master,
}: Setup = {}) {
  const view = mountCombatView({
    enc: encounter({
      combatants: combatants ?? [pen, toren, goblin],
      currentCombatantId: current,
      ...over,
    }),
    api,
    matches,
    master,
    creatures: { statBlock: async () => ({ armorClass: 13 }) },
    turnOptions: (id) => ({
      options: create(TurnOptionsSchema, {
        attacks: [{ attack: { key: 'attack:longbow', namePt: 'Arco longo' } }],
      }),
      pendingDamages: id === 'p' ? mine : [],
    }),
  });
  await settle(view.fixture);
  return view;
}

type View = Awaited<ReturnType<typeof mount>>;

const box = (el: HTMLElement, scope: string) => el.querySelector<HTMLElement>(scope)!;
const why = (el: HTMLElement, scope = 'app-turn-bar') =>
  plain(box(el, scope).querySelector('app-end-hold [role="status"]')?.textContent).replace(
    /^(warning|hourglass_top|error) ?/,
    '',
  );
const top = (el: HTMLElement) =>
  plain([...el.querySelectorAll('[role="alert"]')].map((a) => a.textContent).join(' '));
const button = (el: HTMLElement, label: string, scope = 'app-turn-bar') =>
  [...box(el, scope).querySelectorAll('button')].find((b) => plain(b.textContent).endsWith(label))!;
const end = (el: HTMLElement, scope?: string) => button(el, 'Encerrar turno', scope);
const off = (b: HTMLButtonElement) => b.getAttribute('aria-disabled') === 'true';
async function press(view: View, b: HTMLButtonElement) {
  b.click();
  await settle(view.fixture);
}

const OWN = 'A sua rolagem espera a sua resposta.';
const SAVE = 'O teste de resistência do fim do turno espera a sua rolagem.';
const effectSave = reactionWindow({
  id: 'es',
  kind: ReactionKind.EFFECT_SAVE,
  reactorId: 'p',
  forYou: true,
  prompt: { case: 'effectSave', value: {} } as never,
});

describe('CombatView, the player’s own question holds the end button (#1917)', () => {
  it.each([
    ['Lucky', lucky],
    ['a reroll', held({ case: 'reroll', value: { rerollIndex: 0 } })],
    ['Stroke of Luck', held({ case: 'strokeOfLuck', value: {} })],
    ['Bardic Inspiration', held({ case: 'die', value: { sides: 6 } })],
    ['a roll that is no weapon attack', save],
  ])('says it for %s, with no second "Responder"', async (_, offer) => {
    const view = await mount({ combatants: [{ ...pen, heldRollOffer: offer }, toren, goblin] });
    expect(why(view.el)).toBe(OWN);
    expect(off(end(view.el))).toBe(true);
    expect(button(view.el, 'Responder')).toBeUndefined();
  });

  it('says the saving throw of an effect in its own words', async () => {
    const view = await mount({ over: { reactionWindows: [effectSave] } });
    expect(why(view.el)).toBe(SAVE);
    expect(off(end(view.el))).toBe(true);
  });

  it('puts a damage to roll before the question, and the question before a damage that waits', async () => {
    const combatants = [{ ...pen, heldRollOffer: lucky }, toren, goblin];
    const owes = await mount({ combatants, mine: [damage()] });
    expect(why(owes.el)).toContain('Falta rolar o dano:');
    const waits = await mount({
      combatants,
      mine: [damage({ status: PendingDamageStatus.ROLLED, amount: 3 })],
      over: { reactionWait: create(ReactionWaitSchema, { titlePt: 'Esperando o mestre' }) },
    });
    expect(why(waits.el)).toBe(OWN);
  });

  it('holds a creature’s page for the creature’s question, and for a window, not for the character’s', async () => {
    const of = async (me: typeof pen, beast: typeof wolf, over?: Partial<Encounter>) =>
      (await mount({ combatants: [me, toren, goblin, beast], current: 'w', over })).el;
    const label = 'Encerrar a vez do Lobo 1';
    const mine = await of(pen, { ...wolf, heldRollOffer: lucky });
    expect(why(mine, 'app-creature-bar')).toBe(OWN);
    expect(off(button(mine, label, 'app-creature-bar'))).toBe(true);
    const other = await of({ ...pen, heldRollOffer: lucky }, wolf);
    expect(why(other, 'app-creature-bar')).toBe('');
    const window = await of(pen, wolf, { reactionWindows: [effectSave] });
    expect(why(window, 'app-creature-bar')).toBe(SAVE);
  });
});

describe('CombatView, a refused end of a part stands by the button pressed (#1917)', () => {
  it('says it by the character’s button, not at the top, until the turn passes', async () => {
    const view = await mount({ api: { endTurn: refused() } });
    await press(view, end(view.el));
    expect(why(view.el)).toBe(SENTENCE);
    expect(top(view.el)).not.toContain(SENTENCE);
    expect(off(end(view.el))).toBe(false);
    view.state.apply(encounter({ combatants: [pen, toren, goblin], currentCombatantId: 't' }));
    await settle(view.fixture);
    expect(view.el.textContent).not.toContain(SENTENCE);
  });

  it('says it by the button of a creature’s page', async () => {
    const view = await mount({
      combatants: [pen, toren, goblin, wolf],
      current: 'w',
      api: { endTurn: refused() },
    });
    await press(view, button(view.el, 'Encerrar a vez do Lobo 1', 'app-creature-bar'));
    expect(why(view.el, 'app-creature-bar')).toBe(SENTENCE);
    expect(top(view.el)).not.toContain(SENTENCE);
  });

  it('says it by the joint part’s button', async () => {
    const view = await mount({
      over: { turnGroupIds: ['p', 't'] },
      api: { endTurn: refused() },
    });
    await press(view, button(view.el, 'Encerrar a minha parte'));
    await press(view, view.el.querySelector<HTMLButtonElement>('app-turn-bar .btn--go')!);
    expect(why(view.el)).toBe(SENTENCE);
    expect(top(view.el)).not.toContain(SENTENCE);
  });

  it('says it at the top while no button on screen can say it: the save against death is due', async () => {
    const down = encounter({
      combatants: [{ ...pen, state: CombatantState.DOWN, deathSaveDue: true }, toren, goblin],
      currentCombatantId: 'p',
    });
    const fallen = await mount({
      api: { endTurn: refused(EncounterBlockedReason.DEATH_SAVE_DUE), get: () => down },
    });
    await press(fallen, end(fallen.el));
    expect(fallen.el.querySelector('app-end-hold')).toBeNull();
    expect(top(fallen.el)).toContain('Role o teste contra a morte');
  });

  const passed = (combatants: ReturnType<typeof combatant>[]) => () =>
    encounter({ combatants, currentCombatantId: 't' });

  it('says it at the top when the turn passed with the press and the button is gone', async () => {
    const view = await mount({
      api: { endTurn: refused(), get: passed([pen, toren, goblin]) },
    });
    await press(view, end(view.el));
    expect(view.el.querySelector('app-end-hold')).toBeNull();
    expect(top(view.el)).toContain(SENTENCE);
  });

  it('says it at the top when the turn passed with the press on a creature’s page', async () => {
    const all = [pen, toren, goblin, wolf];
    const view = await mount({
      combatants: all,
      current: 'w',
      api: { endTurn: refused(), get: passed(all) },
    });
    await press(view, button(view.el, 'Encerrar a vez do Lobo 1', 'app-creature-bar'));
    expect(view.el.querySelector('app-end-hold')).toBeNull();
    expect(top(view.el)).toContain(SENTENCE);
  });

  it('says it at the top while the question stands where the button was', async () => {
    const view = await mount({
      over: { turnGroupIds: ['p', 't'] },
      api: { endTurn: refused() },
    });
    await press(view, button(view.el, 'Encerrar a minha parte'));
    await press(view, view.el.querySelector<HTMLButtonElement>('app-turn-bar .btn--go')!);
    await press(view, button(view.el, 'Encerrar a minha parte'));
    expect(view.el.querySelector('app-end-hold')).toBeNull();
    expect(top(view.el)).toContain(SENTENCE);
  });

  it('says it at the top while the question stands on a laptop, where no bar is on the page', async () => {
    const view = await mount({
      over: { turnGroupIds: ['p', 't'] },
      api: { endTurn: refused() },
      matches: ['(min-width: 1024px)'],
    });
    const go = () => view.el.querySelector<HTMLButtonElement>('app-end-part .btn--go')!;
    await press(view, button(view.el, 'Encerrar a minha parte', 'app-end-part'));
    await press(view, go());
    expect(why(view.el, 'app-end-part')).toBe(SENTENCE);
    await press(view, button(view.el, 'Encerrar a minha parte', 'app-end-part'));
    expect(view.el.querySelector('app-turn-bar')).toBeNull();
    expect(top(view.el)).toContain(SENTENCE);
  });

  it('says it by the button of a stable character, not at the top', async () => {
    const stable = { ...pen, state: CombatantState.STABLE };
    const view = await mount({ combatants: [stable, toren, goblin], api: { endTurn: refused() } });
    await press(view, end(view.el, 'app-death-saves'));
    expect(why(view.el, 'app-death-saves')).toBe(SENTENCE);
    expect(top(view.el)).not.toContain(SENTENCE);
  });

  it('says the refusal of the character’s end at the top while the page of a creature is open', async () => {
    const view = await mount({
      combatants: [pen, toren, goblin, wolf],
      current: 'w',
      over: { ragePendingCombatantId: 'p' },
      api: { answerRageEnd: refused() },
    });
    await press(view, button(view.el, 'Deixar a fúria acabar', 'app-rage-question'));
    expect(why(view.el, 'app-creature-bar')).toBe('');
    expect(top(view.el)).toContain(SENTENCE);
  });

  it('says the master’s refused end at the top, the one of "Deixar a fúria acabar" too', async () => {
    const view = await mount({
      master: true,
      over: { ragePendingCombatantId: 'p' },
      api: { answerRageEnd: refused() },
    });
    await press(view, button(view.el, 'Deixar a fúria acabar', 'app-rage-question'));
    expect(top(view.el)).toContain(SENTENCE);
  });

  it('keeps a refused "Levantar-se" at the top while a damage holds the turn', async () => {
    const view = await mount({
      mine: [damage()],
      api: { standUp: refused(EncounterBlockedReason.PENDING_DAMAGE) },
    });
    expect(why(view.el)).toContain('Falta rolar o dano:');
    await view.view.standUp();
    await settle(view.fixture);
    expect(top(view.el)).toContain('dano');
  });
});

describe('CombatView, the joint part’s question closed by a wait', () => {
  const asked = async () => {
    const over = { turnGroupIds: ['p', 't'] };
    // The card of a computer: the pinned bar of a phone is `display: none` in jsdom's window, and takes no focus.
    const view = await mount({ over, matches: ['(min-width: 1024px)'] });
    document.body.append(view.el);
    await press(view, button(view.el, 'Encerrar a minha parte', 'app-turn-panel'));
    const wait = async () => {
      view.state.apply(
        encounter({
          combatants: [pen, toren, goblin],
          currentCombatantId: 'p',
          revision: 2,
          reactionWait: create(ReactionWaitSchema, { titlePt: 'Esperando o mestre' }),
          ...over,
        }),
      );
      await settle(view.fixture);
    };
    return { view, wait };
  };

  it('gives the focus to the button when the question had it', async () => {
    const { view, wait } = await asked();
    view.el.querySelector<HTMLButtonElement>('app-turn-panel .btn--back')!.focus();
    await wait();
    expect(document.activeElement).toBe(
      button(view.el, 'Encerrar a minha parte', 'app-turn-panel'),
    );
    view.el.remove();
  });

  it('leaves the focus where it was when the question did not have it', async () => {
    const { view, wait } = await asked();
    const other = document.createElement('button');
    document.body.append(other);
    other.focus();
    await wait();
    expect(document.activeElement).toBe(other);
    other.remove();
    view.el.remove();
  });
});
