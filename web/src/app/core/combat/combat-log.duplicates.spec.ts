import { create } from '@bufbuild/protobuf';

import { AttackOutcome, CombatLogEntrySchema } from '../../../gen/meurpg/play/v1/combat_pb';
import { DuplicateRollSchema } from '../../../gen/meurpg/play/v1/combat_rolls_pb';
import { attackText, castText } from './combat-log-attack';
import type { LogContext } from './combat-log-types';

const ctx = { players: new Set(['Pensantus']), master: false } as unknown as LogContext;
const attack = (duplicateRoll?: object) =>
  create(CombatLogEntrySchema, {
    key: 'attack:longsword',
    keyNamePt: 'Espada longa',
    targetLabel: 'Pensantus',
    outcome: AttackOutcome.MISS,
    duplicateRoll: duplicateRoll ? create(DuplicateRollSchema, duplicateRoll) : undefined,
  });

describe('the log of an attack on a creature with duplicates', () => {
  it('says a duplicate was hit, how many are left, and no number of the die', () => {
    expect(attackText(attack({ struck: true, destroyed: true, left: 2 }), false, ctx)).toBe(
      ' atacou Pensantus com Espada longa e acertou um reflexo, que se desfez. Restam 2 reflexos.',
    );
    expect(attackText(attack({ struck: true, destroyed: true, left: 1 }), false, ctx)).toContain(
      'Resta 1 reflexo.',
    );
    expect(attackText(attack({ struck: true, destroyed: true, left: 0 }), false, ctx)).toContain(
      'Era o último reflexo: a magia acabou.',
    );
  });

  it('says a struck duplicate that was missed', () => {
    expect(attackText(attack({ struck: true, left: 2 }), false, ctx)).toBe(
      ' atacou Pensantus com Espada longa: o ataque foi num reflexo e errou.',
    );
  });

  it('writes an ordinary line when no duplicate was struck or none may be read', () => {
    expect(attackText(attack({ left: 2 }), false, ctx)).toContain(': errou');
    expect(attackText(attack(), false, ctx)).toContain(': errou');
  });

  it('says who cast Reflexos', () => {
    const e = create(CombatLogEntrySchema, { key: 'spell:mirror-image', keyNamePt: 'Reflexos' });
    expect(castText(e, ctx).text).toBe(' conjurou Reflexos.');
  });
});
