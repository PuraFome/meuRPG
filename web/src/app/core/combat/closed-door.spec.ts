import type { DoorKind, MapLayers } from '../maps/layers';
import { NO_LAYERS } from '../maps/layers';
import { closedDoorAmong, closedDoorBeside } from './closed-door';

const withDoor = (state: DoorKind): MapLayers => ({
  ...NO_LAYERS,
  doors: [{ col: 5, row: 5, state, axis: 'h' }],
});

describe('closedDoorAmong', () => {
  it('finds a closed door on one of the squares', () => {
    expect(closedDoorAmong(withDoor(2), [{ col: 5, row: 5 }])).toBe(true);
    expect(closedDoorAmong(withDoor(2), [{ col: 5, row: 4 }])).toBe(false);
  });

  it('takes no open door, no grade and no map without layers', () => {
    expect(closedDoorAmong(withDoor(1), [{ col: 5, row: 5 }])).toBe(false);
    expect(closedDoorAmong(withDoor(4), [{ col: 5, row: 5 }])).toBe(false);
    expect(closedDoorAmong(NO_LAYERS, [{ col: 5, row: 5 }])).toBe(false);
    expect(closedDoorAmong(null, [{ col: 5, row: 5 }])).toBe(false);
  });
});

describe('closedDoorBeside', () => {
  it('finds a door on any of the eight squares around a creature', () => {
    for (const at of [
      { col: 4, row: 4 },
      { col: 5, row: 4 },
      { col: 6, row: 6 },
      { col: 4, row: 5 },
    ]) {
      expect(closedDoorBeside(withDoor(2), [at])).toBe(true);
    }
    expect(closedDoorBeside(withDoor(2), [{ col: 3, row: 5 }])).toBe(false);
  });

  it('looks from every square a big creature holds', () => {
    const big = [
      { col: 2, row: 4 },
      { col: 3, row: 4 },
      { col: 2, row: 5 },
      { col: 3, row: 5 },
    ];
    expect(closedDoorBeside(withDoor(2), big)).toBe(false);
    expect(closedDoorBeside(withDoor(2), [...big, { col: 4, row: 5 }])).toBe(true);
  });
});
