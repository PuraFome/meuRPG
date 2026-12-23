// The step where the master rolls a player's readied action (#938), driven through the whole combat view: it survives the queue
// being drawn somewhere else, and while it is open this screen does not pass its window.
import { create } from '@bufbuild/protobuf';

import {
  AttackTargetsSchema,
  CombatantKind,
  ReactionBusy,
  ReactionKind,
  ReadiedActionSchema,
  ReadiedKind,
  ReadiedStatus,
  TargetInReachSchema,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import {
  AttackKind,
  AttackOptionSchema,
  TurnOptionsSchema,
} from '../../../../gen/meurpg/rules/v1/rules_pb';
import { combatant, encounter, reactionWindow } from '../../../core/combat/combat-testing';
import { settle } from '../../../../test-settle';
import { mountCombatView } from './combat-view-testing';

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

const player = (id: string, label: string) =>
  combatant({
    id,
    label,
    kind: CombatantKind.PLAYER,
    placed: false,
    readied: create(ReadiedActionSchema, {
      id: `r-${id}`,
      triggerText: 'Quando o zumbi passar pela porta',
      kind: ReadiedKind.ATTACK,
      actionKey: 'equipment:longsword',
      actionNamePt: 'Espada longa',
      targetCombatantId: 'z1',
      status: ReadiedStatus.WAITING,
    }),
  } as never);

const released = (id: string, label: string, over: Record<string, unknown> = {}) =>
  reactionWindow({
    id: `w-${id}`,
    kind: ReactionKind.READIED,
    groupId: `fire-${id}`,
    reactorId: id,
    reactorLabel: label,
    reactorIsPlayer: true,
    answerNow: true,
    ...over,
  } as never);

/** A window of the master's own: it takes the queue to the top of the column. */
const shield = reactionWindow({
  id: 'w-npc',
  kind: ReactionKind.SHIELD,
  reactorId: 'z1',
  reactorLabel: 'Zumbi 1',
  answerNow: true,
});

const enc = (revision: number, windows: unknown[]) =>
  encounter({
    revision,
    combatants: [
      player('tor', 'Tor'),
      player('ana', 'Brisa'),
      combatant({ id: 'z1', label: 'Zumbi 1', placed: false }),
    ],
    currentCombatantId: 'z1',
    reactionWindows: windows,
  } as never);

function mount(windows: unknown[]) {
  return mountCombatView({
    enc: enc(1, windows),
    master: true,
    matches: ['(min-width: 1024px)'],
    turnOptions: () => ({
      options: create(TurnOptionsSchema, {
        attacks: [
          create(AttackOptionSchema, {
            enabled: true,
            attack: {
              key: 'equipment:longsword',
              kind: AttackKind.WEAPON,
              melee: true,
              rangeFt: 5,
              attackBonus: 6,
            },
          } as never),
        ],
      }),
      attackTargets: [
        create(AttackTargetsSchema, {
          attackKey: 'equipment:longsword',
          targets: [
            create(TargetInReachSchema, { combatantId: 'z1', label: 'Zumbi 1', distanceFt: 5 }),
          ],
        }),
      ],
    }),
  });
}

type Mounted = ReturnType<typeof mount>;
const step = (m: Mounted) => m.el.querySelector<HTMLElement>('[data-testid=master-step]');
const button = (root: Element, text: string) =>
  Array.from(root.querySelectorAll('button')).find((b) => plain(b.textContent).endsWith(text))!;
async function click(m: Mounted, root: Element, text: string) {
  button(root, text).click();
  await settle(m.fixture, 2);
}
async function openStep(m: Mounted) {
  await settle(m.fixture, 2);
  await click(m, m.el, 'Atacar por Tor');
}

describe('CombatView, the step of the master who rolls for a player (#938)', () => {
  afterEach(() => vi.useRealTimers());

  it('keeps the step and the typed number while the queue moves to the top and back', async () => {
    const m = mount([released('tor', 'Tor')]);
    await openStep(m);
    await click(m, step(m)!, 'Digitar por Tor');
    const field = step(m)!.querySelector('input')!;
    field.value = '14';
    field.dispatchEvent(new Event('input'));
    for (const [revision, windows] of [
      [2, [released('tor', 'Tor'), shield]],
      [3, [released('tor', 'Tor')]],
    ] as const) {
      m.state.apply(enc(revision, [...windows]));
      await settle(m.fixture, 3);
      expect(m.el.querySelectorAll('[data-testid=master-step]')).toHaveLength(1);
      expect(step(m)!.querySelector('input')?.value).toBe('14');
    }
    expect(m.callsOf('answerReaction')).toHaveLength(0);
  });

  it('does not pass the window of the open step past 30 s, passes another, and passes it after "Voltar"', async () => {
    vi.useFakeTimers();
    const m = mount([released('tor', 'Tor'), released('ana', 'Brisa')]);
    await openStep(m);
    await vi.advanceTimersByTimeAsync(32_000);
    await settle(m.fixture);
    const passed = () => m.callsOf('answerReaction').map((c) => c.args[2]);
    expect(passed()).toEqual(['w-ana']);
    expect(plain(m.el.textContent)).toContain('Você responde por Tor · o relógio espera');
    await click(m, step(m)!, 'Voltar');
    await vi.advanceTimersByTimeAsync(32_000);
    expect(passed()).toContain('w-tor');
  });

  it('draws the die on the band while the player types', async () => {
    const m = mount([released('tor', 'Tor', { rolling: true, busy: ReactionBusy.DICE })]);
    await settle(m.fixture, 2);
    const chip = Array.from(m.el.querySelectorAll('app-combat-bar .bar__pending')).find((c) =>
      plain(c.textContent).includes('Tor rola o dado'),
    )!;
    expect(chip.querySelector('mat-icon')?.textContent?.trim()).toBe('casino');
  });
});
