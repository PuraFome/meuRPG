import { create } from '@bufbuild/protobuf';

import { CombatantSchema } from '../../../gen/meurpg/play/v1/combat_pb';
import { moveLine } from './move-line';

const own = (over: Parameters<typeof create<typeof CombatantSchema>>[1] = {}) =>
  create(CombatantSchema, {
    label: 'Brisa',
    speedDft: 300,
    movementLeftDft: 300,
    movementLeftFt: 30,
    ...over,
  });

/** The text as the eye reads it: a no-break space is a space. */
const plain = (t: string) => t.replace(/\u00a0/g, ' ');

describe('moveLine', () => {
  it('says the metres left with one decimal and the squares', () => {
    const line = moveLine(own(), false);
    expect(
      [line.lead, line.rest, line.left, line.canMove].map((v) =>
        typeof v === 'string' ? plain(v) : v,
      ),
    ).toEqual(['Restam 9,0 m', '6 quadrados', '9,0 m', true]);
    expect(line.percent).toBe(100);
  });

  it('reads tenths of a foot', () => {
    const line = moveLine(own({ movementLeftDft: 229, movementLeftFt: 22 }), false);
    expect(plain(line.lead)).toBe('Restam 6,9 m');
    expect(plain(line.rest)).toBe('4 quadrados');
    expect(Math.round(line.percent)).toBe(76);
  });

  it('says how far the crawl goes, half of what is left, in place of the squares', () => {
    expect(plain(moveLine(own({ crawling: true }), false).rest)).toBe('rastejando, até 4,5 m');
    const after = own({ crawling: true, movementLeftDft: 150, movementLeftFt: 15 });
    expect(plain(moveLine(after, false).rest)).toBe('rastejando, até 2,1 m');
    expect(plain(moveLine(own({ crawling: true, disengaged: true }), false).rest)).toBe(
      'rastejando, até 4,5 m · sem provocar',
    );
  });

  it('says the squares do not provoke after Desengajar', () => {
    expect(plain(moveLine(own({ disengaged: true }), false).rest)).toBe(
      '6 quadrados · sem provocar',
    );
  });

  it('has no move for a surprised one, as for a grappled one (#1901)', () => {
    expect(moveLine(own(), false, true)).toMatchObject({
      lead: 'Indisponível: Surpresa.',
      rest: '',
      percent: 0,
      canMove: false,
    });
  });

  it('has no move left', () => {
    expect(moveLine(own({ movementLeftDft: 0, movementLeftFt: 0 }), false)).toMatchObject({
      lead: 'Sem movimento',
      canMove: false,
      percent: 0,
    });
  });

  it('says a grapple makes the movement unavailable, by the character’s gender', () => {
    expect(moveLine(own(), true)).toMatchObject({
      lead: 'Indisponível: Agarrada.',
      canMove: false,
    });
    expect(moveLine(own({ label: 'Toren' }), true).lead).toBe('Indisponível: Agarrado.');
  });

  it('draws the most left of the greater speed (board state 9)', () => {
    const line = moveLine(own({ speedDft: 600, movementLeftDft: 400, movementLeftFt: 40 }), false);
    expect(plain(line.lead)).toBe('Restam 12,0 m');
    expect(Math.round(line.percent)).toBe(67);
  });
});
