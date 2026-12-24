import { EncounterBlockedReason, SpellZoneMovement } from '../../../gen/meurpg/play/v1/combat_pb';
import { DisabledReasonCode } from '../../../gen/meurpg/rules/v1/rules_pb';
import { spellZone } from './combat-testing';
import { zoneMoveRows } from './zone-move-row';

const plain = (t: string) => t.replace(/\u00a0/g, ' ');
const offered = spellZone({ id: 'z', moveOffered: true });

describe('the rows that move an area', () => {
  it('reads the Moonbeam row in the words of the board, with the range of the zone', () => {
    const [row] = zoneMoveRows([offered], 'bartolo');
    expect(row).toMatchObject({
      zoneId: 'z',
      name: 'Mover o Raio Lunar',
      button: 'Mover o raio',
      economy: 'action',
      enabled: true,
      why: '',
    });
    expect(plain(row.detail)).toBe('Até 18 m do ponto atual. Quem ficar na nova área faz o teste.');
    const [short] = zoneMoveRows(
      [spellZone({ id: 'z', moveOffered: true, moveRangeFt: 30 })],
      'bartolo',
    );
    expect(plain(short.detail)).toContain('Até 9 m');
  });

  it('reads the Flaming Sphere row, which says what a ram does', () => {
    const [row] = zoneMoveRows(
      [
        spellZone({
          id: 'z',
          spellKey: 'spell:flaming-sphere',
          spellNamePt: 'Esfera Flamejante',
          moveOffered: true,
          moveRangeFt: 30,
          movement: SpellZoneMovement.BONUS_ACTION,
        }),
      ],
      'bartolo',
    );
    expect(row).toMatchObject({
      name: 'Mover a Esfera Flamejante',
      button: 'Mover a esfera',
      economy: 'bonus',
    });
    expect(plain(row.detail)).toBe(
      'Até 9 m. Se bater numa criatura, ela faz o teste e a esfera para.',
    );
  });

  it.each([
    [
      EncounterBlockedReason.ACTION_USED,
      DisabledReasonCode.ACTION_USED,
      'Você já usou a sua ação neste turno.',
    ],
    [
      EncounterBlockedReason.BONUS_ACTION_USED,
      DisabledReasonCode.BONUS_ACTION_USED,
      'Ação bônus já usada',
    ],
  ])('turns the row off when the server says %s', (moveBlocked, code, why) => {
    const [row] = zoneMoveRows(
      [
        spellZone({
          id: 'z',
          moveOffered: true,
          moveBlocked,
          movement: SpellZoneMovement.BONUS_ACTION,
        }),
      ],
      'bartolo',
    );
    expect(row).toMatchObject({ enabled: false, why, reason: { code }, economy: 'bonus' });
  });

  it('has no row for a zone not offered, or one another combatant cast', () => {
    expect(zoneMoveRows([spellZone({ id: 'z' })], 'bartolo')).toEqual([]);
    expect(zoneMoveRows([offered], 'bento')).toEqual([]);
  });
});
