// The log's line of a corrected initiative and what its undo names (#1668).
import { type MessageInitShape, create } from '@bufbuild/protobuf';

import {
  type CombatLogEntry,
  CombatLogEntrySchema,
  CombatLogKind,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { logLine, undoLabel } from './combat-log';

type Over = MessageInitShape<typeof CombatLogEntrySchema>;
const entry = (over: Over): CombatLogEntry =>
  create(CombatLogEntrySchema, {
    id: 'e1',
    kind: CombatLogKind.INITIATIVE_CORRECTED,
    actorLabel: 'Toren',
    ...over,
  } as never);
const line = (over: Over) => {
  const l = logLine(entry(over))!;
  return { icon: l.icon, text: l.actor + l.text, hidden: l.hidden };
};

describe('the log of a corrected initiative', () => {
  it('says from what to what, and the round when it waits', () => {
    expect(line({ initiative: { from: 9, to: 13 } })).toEqual({
      icon: 'edit',
      text: 'Toren teve a iniciativa corrigida pelo mestre, de 9 para 13',
      hidden: false,
    });
    expect(line({ initiative: { from: 9, to: 19, round: 3 } }).text).toBe(
      'Toren teve a iniciativa corrigida pelo mestre, de 9 para 19, a partir da rodada 3',
    );
  });

  it('says the total that stays when the master takes it back', () => {
    expect(line({ initiative: { from: 9, to: 19, takenBack: true } })).toMatchObject({
      icon: 'undo',
      text: 'Toren fica com a iniciativa 9: o mestre desistiu da correção',
    });
  });

  it('names the creatures of one casting together', () => {
    const actorLabel = 'Lobo Sombrio 1';
    expect(line({ actorLabel, initiative: { from: 8, to: 13, together: 3 } }).text).toBe(
      'Os 3 Lobos Sombrios tiveram a iniciativa corrigida pelo mestre, de 8 para 13',
    );
    expect(
      line({ actorLabel, initiative: { from: 8, to: 13, together: 3, takenBack: true } }).text,
    ).toBe('Os 3 Lobos Sombrios ficam com a iniciativa 8: o mestre desistiu da correção');
    expect(line({ actorLabel: 'Cobra 2', initiative: { from: 8, to: 13, together: 2 } }).text).toBe(
      'As 2 Cobras tiveram a iniciativa corrigida pelo mestre, de 8 para 13',
    );
  });

  it("marks an NPC's line as the master's alone, and writes nothing without the totals", () => {
    expect(line({ hidden: true, initiative: { from: 12, to: 17 } }).hidden).toBe(true);
    expect(logLine(entry({}))).toBeNull();
  });

  it('names what the undo takes back, a creature with its article', () => {
    expect(undoLabel(entry({}), new Set(['Toren']))).toBe('a correção da iniciativa de Toren');
    expect(undoLabel(entry({ actorLabel: 'Goblin 2' }), new Set(['Toren']))).toBe(
      'a correção da iniciativa do Goblin 2',
    );
    const actorLabel = 'Lobo Sombrio 1';
    expect(undoLabel(entry({ actorLabel, initiative: { together: 3 } }))).toBe(
      'a correção da iniciativa dos 3 Lobos Sombrios',
    );
    expect(undoLabel(entry({ actorLabel: 'Cobra 2', initiative: { together: 2 } }))).toBe(
      'a correção da iniciativa das 2 Cobras',
    );
  });
});
