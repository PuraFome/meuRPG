import { type MessageInitShape, create } from '@bufbuild/protobuf';

import {
  CombatantKind,
  CombatantSide,
  CombatLogEntrySchema,
  CombatLogKind,
  HitRiderChoice,
  HitRiderKind,
  HitRiderLogResult,
  HitRiderOfferSchema,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { settle } from '../../../../test-settle';
import { mountCombatView } from './combat-view-testing';

// The fixtures of the specs of the cards a hit's offers draw (#869).

export const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

export const mirela = combatant({
  id: 'm',
  label: 'Mirela',
  kind: CombatantKind.PLAYER,
  side: CombatantSide.PARTY,
  characterId: 'mc',
  mine: true,
});
export const g1 = combatant({ id: 'g1', label: 'Goblin 1' });
export const g2 = combatant({ id: 'g2', label: 'Goblin 2' });

export type Offer = ReturnType<typeof create<typeof HitRiderOfferSchema>>;

export const offer = (over: MessageInitShape<typeof HitRiderOfferSchema> = {}): Offer =>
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

export const pull = (over: MessageInitShape<typeof HitRiderOfferSchema> = {}) =>
  offer({
    id: 'r2',
    actionKey: 'feature:puxao-sombrio@mesa',
    actionNamePt: 'Puxão Sombrio',
    choice: HitRiderChoice.PULL,
    ...over,
  });

export const fight = (hitRiders: Offer[], over: object = {}) =>
  encounter({
    combatants: [mirela, g1, g2],
    currentCombatantId: 'm',
    hitRiders,
    ...over,
  });

/** A log line of an answered offer of a feature. */
export const line = (id: string, rider: object = {}, targetId = 'g2') =>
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

export type Line = ReturnType<typeof line>;

export async function open(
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
