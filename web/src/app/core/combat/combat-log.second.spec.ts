import { create } from '@bufbuild/protobuf';

import {
  AttackOutcome,
  CombatLogEntrySchema,
  CombatLogKind,
  PendingDamageStatus,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { logLine } from './combat-log';

const ctx = { master: false, players: new Set(['Faísca']) };
const clean = (s?: string) => s?.replace(/\u00a0/g, ' ');

describe('the log line of a weapon cantrip with a second creature (#868)', () => {
  const entry = (rerolled: object[] = []) =>
    create(CombatLogEntrySchema, {
      id: 'a',
      kind: CombatLogKind.ATTACK,
      actorLabel: 'Faísca',
      targetLabel: 'Goblin 1',
      key: 'spell:lamina-de-brasa@mesa@attack:dagger',
      keyNamePt: 'Lâmina de Brasa com Adaga',
      outcome: AttackOutcome.HIT,
      secondCreature: {
        targetId: 'g2',
        targetLabel: 'Goblin 2',
        damage: {
          status: PendingDamageStatus.APPLIED,
          amount: 7,
          damageTypePt: 'fogo',
          roll: { diceCount: 1, diceSides: 8, faces: [4], modifier: 3, total: 7, rerolled },
        },
      },
    });

  it('has the swords of a weapon attack and tells the second creature', () => {
    const line = logLine(entry(), '', ctx)!;
    expect(line.icon).toBe('swords');
    expect(line.notes!.map(clean)).toContain('Também em Goblin 2: 7 de fogo · 1d8 (4) + 3');
  });

  it('says the die that was rolled again', () => {
    const line = logLine(entry([{ index: 0, from: 1, to: 4 }]), '', ctx)!;
    expect(line.notes!.map(clean).join(' ')).toContain('rolou de novo 1→4');
  });
});
