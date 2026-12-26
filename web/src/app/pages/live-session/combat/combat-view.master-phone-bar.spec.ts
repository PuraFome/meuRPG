// The tag of the master's bar on a phone when the one on turn owes only the target's reaction: the wait, with its clock,
// is the one place a phone shows it (RN-31).
import { create } from '@bufbuild/protobuf';
import { timestampFromMs } from '@bufbuild/protobuf/wkt';

import {
  CombatantKind,
  GetTurnOptionsResponseSchema,
  PendingDamageSchema,
  PendingDamageStatus,
  ReactionKind,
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

const goblin = combatant({ id: 'g', label: 'Goblin 1', placed: false });
const toren = combatant({
  id: 't',
  label: 'Toren',
  kind: CombatantKind.PLAYER,
  characterId: 'toren-c',
  placed: false,
});
const shield = reactionWindow({
  id: 'w1',
  kind: ReactionKind.SHIELD,
  reactorId: 't',
  reactorLabel: 'Toren',
  reactorIsPlayer: true,
  answerNow: true,
  openedAt: timestampFromMs(1000),
  openMs: 9000n,
} as never);

/** The tag of the phone's bar on Goblin 1's turn, with one damage of its attack on Toren. */
async function tag(status: PendingDamageStatus, waiting: boolean): Promise<string> {
  const enc = encounter({
    combatants: [goblin, toren],
    currentCombatantId: 'g',
    revision: 1,
    reactionWindows: waiting ? [shield] : [],
  } as never);
  const pending = create(PendingDamageSchema, {
    id: 'p1',
    status,
    attackerId: 'g',
    targetId: 't',
    attackKey: 'attack:scimitar',
    diceCount: 1,
    diceSides: 6,
  });
  const view = mountCombatView({
    enc,
    master: true,
    matches: [],
    turnOptions: () =>
      create(GetTurnOptionsResponseSchema, {
        options: create(TurnOptionsSchema, {}),
        pendingDamages: [pending],
      }),
  });
  await settle(view.fixture);
  const found = view.el.querySelector('.phone__bar .mr-tag');
  found?.querySelector('mat-icon')?.remove();
  return plain(found?.textContent);
}

describe('CombatView, the phone’s tag of the master while the target’s reaction is owed', () => {
  it('shows the wait and its clock', async () => {
    expect(await tag(PendingDamageStatus.AWAITING_REACTION, true)).toBe(
      'Esperando a reação de Toren · passa sozinho em 21 s',
    );
  });

  it('keeps saying the reaction is owed when there is no wait', async () => {
    expect(await tag(PendingDamageStatus.AWAITING_REACTION, false)).toBe('Falta a reação do alvo');
  });

  it('keeps the damage still to roll before the wait', async () => {
    expect(await tag(PendingDamageStatus.AWAITING_ROLL, true)).toBe('Falta rolar o dano');
  });
});
