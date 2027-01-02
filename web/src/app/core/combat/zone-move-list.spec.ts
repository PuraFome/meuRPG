import { create } from '@bufbuild/protobuf';

import {
  CombatantKind,
  CombatantSide,
  SpellZoneSchema,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { combatant } from './combat-testing';
import { zoneMoveList } from './zone-move-list';

const hero = (id: string, label: string) =>
  combatant({ id, label, kind: CombatantKind.PLAYER, side: CombatantSide.PARTY });
const people = [
  combatant({ id: 'g1', label: 'Goblin 1' }),
  combatant({ id: 'g2', label: 'Goblin 2' }),
  hero('p', 'Pensantus'),
  hero('b', 'Brisa'),
];
const zone = (ownerCombatantId: string) =>
  create(SpellZoneSchema, { spellKey: 'spell:moonbeam', ownerCombatantId });
const told = (owner: string, mover: 'player' | 'actFor' | 'master') =>
  zoneMoveList(zone(owner), people, mover)
    .rows.filter((r) => 'ofSide' in r)
    .map((r) => [r.id, 'head' in r ? r.head : '']);

describe('an area that stands is told from its owner, whoever moves it (#1925)', () => {
  it("is the owner's side when the master moves a creature's area", () => {
    expect(told('g1', 'master').map(([id]) => id)).toEqual(['g1', 'g2']);
    expect(told('g1', 'master')[0][1]).toBe('Do lado do Goblin 1');
  });

  it('names the character to the master who acts for it, and says "seu" to its player', () => {
    expect(told('p', 'actFor')[0][1]).toBe('Do lado de Pensantus');
    expect(told('p', 'player')[0][1]).toBe('Do seu lado');
    expect(told('p', 'player').map(([id]) => id)).toEqual(['p', 'b']);
  });
});
