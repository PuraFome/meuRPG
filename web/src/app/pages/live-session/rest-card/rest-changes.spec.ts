import type { VitalsVm } from '../../../core/play/live-session.types';
import { pensantusVitals } from '../../../core/play/live-testing';
import { restChanges } from './rest-changes';

const hero = (over: Partial<VitalsVm> = {}) =>
  pensantusVitals({ characterId: 'ana', name: 'Ana', ...over });

const linesOf = (before: VitalsVm, after: VitalsVm) =>
  restChanges([before], [after])[0]?.lines ?? [];

describe('restChanges ("Como estava antes")', () => {
  it('writes hit points as they were, of the maximum they had', () => {
    const before = hero({ hitPointsCurrent: 14, hitPointsMax: 38 });
    expect(linesOf(before, hero({ hitPointsCurrent: 38, hitPointsMax: 38 }))).toEqual([
      'Pontos de vida 14 de 38',
    ]);
  });

  it("writes the beast's hit points, also when the rest ended the form", () => {
    const beast = {
      beastKey: 'wolf',
      beastNamePt: 'Lobo',
      hitPointsCurrent: 3,
      hitPointsMax: 11,
      timeLeftPt: '1 h',
      armorClass: 13,
      secondsTotal: 3600,
    };
    const before = hero({ wildShape: beast });
    expect(linesOf(before, hero({ wildShape: null }))).toEqual(['PV da fera: Lobo 3 de 11']);
    expect(linesOf(before, hero({ wildShape: { ...beast, hitPointsCurrent: 11 } }))).toEqual([
      'PV da fera: Lobo 3 de 11',
    ]);
  });

  it('writes temporary hit points only when there were some and the rest took them', () => {
    expect(linesOf(hero({ hitPointsTemporary: 5 }), hero({ hitPointsTemporary: 0 }))).toEqual([
      'PV temporários 5',
    ]);
    expect(restChanges([hero()], [hero({ hitPointsTemporary: 3 })])).toEqual([]);
  });

  it('writes the spell slots and the pact slots as used', () => {
    const before = hero({
      spellSlots: [
        { level: 1, total: 4, used: 4 },
        { level: 2, total: 2, used: 0 },
      ],
      pactSlots: { slotLevel: 1, total: 2, used: 2 },
    });
    const after = hero({
      spellSlots: [
        { level: 1, total: 4, used: 0 },
        { level: 2, total: 2, used: 0 },
      ],
      pactSlots: { slotLevel: 1, total: 2, used: 0 },
    });
    expect(linesOf(before, after)).toEqual([
      'Espaços de 1º nível 4 de 4 usados',
      'Espaços de pacto 2 de 2 usados',
    ]);
  });

  it('counts a row whose total changed, written as it was', () => {
    const state = (total: number, used: number) =>
      hero({
        spellSlots: [{ level: 1, total, used }],
        pactSlots: { slotLevel: 1, total, used },
        hitDiceSizes: [{ faces: 8, total, used }],
        resources: [{ key: 'ki', namePt: 'Chi', total, used, recharge: 'short_rest' }],
      });
    expect(linesOf(state(5, 0), state(4, 0))).toEqual([
      'Espaços de 1º nível 0 de 5 usados',
      'Espaços de pacto 0 de 5 usados',
      'Dados de vida 0 de 5 usados',
      'Chi 0 de 5 usados',
    ]);
    expect(linesOf(hero({ hitPointsMax: 38 }), hero({ hitPointsMax: 19 }))).toEqual([
      `Pontos de vida ${hero().hitPointsCurrent} de 38`,
    ]);
  });

  it('writes the hit dice, with the size when there are several', () => {
    const one = hero({ hitDiceSizes: [{ faces: 8, total: 5, used: 3 }] });
    expect(linesOf(one, hero({ hitDiceSizes: [{ faces: 8, total: 5, used: 1 }] }))).toEqual([
      'Dados de vida 3 de 5 usados',
    ]);
    const two = (d8: number) =>
      hero({
        hitDiceSizes: [
          { faces: 10, total: 2, used: 1 },
          { faces: 8, total: 3, used: d8 },
        ],
      });
    expect(linesOf(two(2), two(0))).toEqual(['Dados de vida d8 2 de 3 usados']);
  });

  it('writes each limited use by its name', () => {
    const uses = (ki: number, rage: number) =>
      hero({
        resources: [
          { key: 'ki', namePt: 'Chi', total: 5, used: ki, recharge: 'short_rest' },
          { key: 'rage', namePt: 'Fúria', total: 3, used: rage, recharge: 'long_rest' },
        ],
      });
    expect(linesOf(uses(4, 1), uses(0, 1))).toEqual(['Chi 4 de 5 usados']);
  });

  it('keeps the order of "Ajustar"', () => {
    const state = (n: number) =>
      hero({
        hitPointsCurrent: n,
        hitPointsTemporary: n,
        spellSlots: [{ level: 1, total: 4, used: n === 1 ? 2 : 0 }],
        hitDiceSizes: [{ faces: 6, total: 3, used: n === 1 ? 1 : 0 }],
        resources: [
          { key: 'ki', namePt: 'Chi', total: 5, used: n === 1 ? 1 : 0, recharge: 'short_rest' },
        ],
      });
    expect(linesOf(state(1), state(9)).map((l) => l.replace(/ \d.*/, ''))).toEqual([
      'Pontos de vida',
      'PV temporários',
      'Espaços de',
      'Dados de vida',
      'Chi',
    ]);
  });

  it('is empty when the rest changed nobody', () => {
    expect(restChanges([hero()], [hero({ revision: 2 })])).toEqual([]);
    expect(restChanges([hero()], [])).toEqual([]);
  });

  it('lists who was not touched with no lines, and never somebody new', () => {
    const bia = pensantusVitals({ characterId: 'bia', name: 'Bia' });
    const changed = hero({ hitPointsCurrent: 1 });
    const rows = restChanges(
      [changed, bia],
      [hero(), pensantusVitals({ characterId: 'new', name: 'Nova', hitPointsCurrent: 2 })],
    );
    expect(rows.map((r) => [r.name, r.lines.length])).toEqual([
      ['Ana', 1],
      ['Bia', 0],
    ]);
  });
});
