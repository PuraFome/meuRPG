import { brisaVitals, pensantusVitals } from './live-testing';
import {
  applySnapshot,
  applyVitals,
  betterArmorClass,
  hitPointsPercent,
  hitPointsState,
  partyRowSub,
  usedWords,
  whoSeesTheChange,
} from './vitals';

describe('applySnapshot', () => {
  it('takes the snapshot as the list of characters', () => {
    const next = applySnapshot([pensantusVitals(), brisaVitals()], [brisaVitals()]);
    expect(next.map((v) => v.characterId)).toEqual(['brisa']);
  });

  it('keeps a change that arrived before the snapshot (larger revision)', () => {
    const early = pensantusVitals({ revision: 5, hitPointsCurrent: 3 });
    const next = applySnapshot([early], [pensantusVitals({ revision: 4 })]);
    expect(next[0].hitPointsCurrent).toBe(3);
  });

  it('takes the snapshot when it is as new or newer', () => {
    const next = applySnapshot(
      [pensantusVitals({ revision: 4, hitPointsCurrent: 3 })],
      [pensantusVitals({ revision: 4, hitPointsCurrent: 10 })],
    );
    expect(next[0].hitPointsCurrent).toBe(10);
  });
});

describe('applyVitals', () => {
  it('applies a change only if its revision is newer', () => {
    const list = [pensantusVitals({ revision: 3 })];
    expect(
      applyVitals(list, pensantusVitals({ revision: 4, hitPointsCurrent: 9 }))[0].hitPointsCurrent,
    ).toBe(9);
    expect(
      applyVitals(list, pensantusVitals({ revision: 3, hitPointsCurrent: 9 }))[0].hitPointsCurrent,
    ).toBe(17);
    expect(
      applyVitals(list, pensantusVitals({ revision: 2, hitPointsCurrent: 9 }))[0].hitPointsCurrent,
    ).toBe(17);
  });

  it('takes the window to prepare spells opening and closing at the same revision, never from an older copy', () => {
    const shut = [pensantusVitals({ revision: 5, prepareOpen: false })];
    const open = [pensantusVitals({ revision: 5, prepareOpen: true })];
    expect(
      applyVitals(shut, pensantusVitals({ revision: 5, prepareOpen: true }))[0].prepareOpen,
    ).toBe(true);
    expect(
      applyVitals(open, pensantusVitals({ revision: 5, prepareOpen: false }))[0].prepareOpen,
    ).toBe(false);
    expect(
      applyVitals(shut, pensantusVitals({ revision: 4, prepareOpen: true }))[0].prepareOpen,
    ).toBe(false);
    expect(
      applyVitals(open, pensantusVitals({ revision: 4, prepareOpen: false }))[0].prepareOpen,
    ).toBe(true);
  });

  it('takes other death save counts at the same revision, never from an older copy', () => {
    const list = [pensantusVitals({ revision: 5, deathSuccesses: 1, deathFailures: 1 })];
    const counts = (revision: number, deathSuccesses: number, deathFailures: number) => {
      const next = applyVitals(
        list,
        pensantusVitals({ revision, deathSuccesses, deathFailures }),
      )[0];
      return [next.deathSuccesses, next.deathFailures];
    };
    expect(counts(5, 2, 1)).toEqual([2, 1]);
    expect(counts(5, 1, 0)).toEqual([1, 0]);
    expect(counts(4, 2, 2)).toEqual([1, 1]);
  });

  it('takes the closing of the attunement window at the same revision, and never its reopening', () => {
    const open = [pensantusVitals({ revision: 5, attunementOpen: true })];
    expect(
      applyVitals(open, pensantusVitals({ revision: 5, attunementOpen: false }))[0].attunementOpen,
    ).toBe(false);
    const shut = [pensantusVitals({ revision: 5, attunementOpen: false })];
    expect(
      applyVitals(shut, pensantusVitals({ revision: 5, attunementOpen: true }))[0].attunementOpen,
    ).toBe(false);
    expect(
      applyVitals(open, pensantusVitals({ revision: 4, attunementOpen: false }))[0].attunementOpen,
    ).toBe(true);
  });

  it("drops the familiar's sight when the same revision arrives without it", () => {
    const sight = { creatureId: 'nanquim', inCombat: true };
    const list = [pensantusVitals({ revision: 5, familiarSight: sight })];
    expect(
      applyVitals(list, pensantusVitals({ revision: 5, familiarSight: null }))[0].familiarSight,
    ).toBeNull();
    // The same revision with the sight still on changes nothing, and an older copy never takes it away.
    expect(
      applyVitals(list, pensantusVitals({ revision: 5, familiarSight: sight }))[0].familiarSight,
    ).toEqual(sight);
    expect(
      applyVitals(list, pensantusVitals({ revision: 4, familiarSight: null }))[0].familiarSight,
    ).toEqual(sight);
  });

  it('adds a character that was not on screen', () => {
    expect(applyVitals([pensantusVitals()], brisaVitals()).map((v) => v.name)).toEqual([
      'Pensantus',
      'Brisa',
    ]);
  });
});

describe('hit point words', () => {
  it('fills the bar by the share of the maximum', () => {
    expect(hitPointsPercent({ hitPointsCurrent: 12, hitPointsMax: 24 })).toBe(50);
    expect(hitPointsPercent({ hitPointsCurrent: 0, hitPointsMax: 0 })).toBe(0);
  });

  it('says "Abaixo da metade" when current × 2 < max, and "Inconsciente" at 0', () => {
    const state = (hitPointsCurrent: number) =>
      hitPointsState({ hitPointsCurrent, hitPointsMax: 24 }, 'player');
    expect(state(12)).toBeNull();
    expect(state(11)).toEqual({ label: 'Abaixo da metade', tone: 'pending' });
    expect(state(0)).toEqual({ label: 'Inconsciente', tone: 'danger' });
  });

  describe('at 0 hit points, with the death save counts', () => {
    const at = (deathSuccesses: number, deathFailures: number, reader: 'master' | 'player') =>
      hitPointsState(
        { hitPointsCurrent: 0, hitPointsMax: 24, deathSuccesses, deathFailures },
        reader,
      );

    it('says "Estável" to both readers at three successes', () => {
      for (const reader of ['master', 'player'] as const) {
        expect(at(3, 0, reader)).toEqual({ label: 'Estável', tone: 'neutral' });
      }
    });

    it('says "Morrendo · 3 falhas" to the master alone', () => {
      expect(at(1, 3, 'master')).toEqual({ label: 'Morrendo · 3 falhas', tone: 'danger' });
      expect(at(1, 3, 'player')).toEqual({
        label: 'Inconsciente',
        tone: 'danger',
        counts: '1 sucesso, 3 falhas',
      });
    });

    it('says "Inconsciente" with the counts beside it otherwise', () => {
      for (const reader of ['master', 'player'] as const) {
        expect(at(2, 1, reader)).toEqual({
          label: 'Inconsciente',
          tone: 'danger',
          counts: '2 sucessos, 1 falha',
        });
        expect(at(0, 0, reader)).toEqual({ label: 'Inconsciente', tone: 'danger' });
      }
    });
  });

  it('counts with "usados"', () => {
    expect(usedWords(1, 3)).toBe('1 de 3 usados');
  });

  it('says "ilimitado" for a resource that never runs out (a maximum of 99)', () => {
    expect(usedWords(0, 99)).toBe('ilimitado');
    expect(usedWords(4, 99)).toBe('ilimitado');
    expect(usedWords(0, 6)).toBe('0 de 6 usados');
  });
});

describe('party row words', () => {
  it('names the class and the player', () => {
    expect(partyRowSub({ classSummary: 'Ladina 3', playerName: 'Ana' })).toBe('Ladina 3, de Ana');
  });

  it('never shows an empty name', () => {
    expect(partyRowSub({ classSummary: 'Mago 3', playerName: null })).toBe('Mago 3');
    expect(whoSeesTheChange(null, 'Pensantus')).toBe(
      'Quem joga com Pensantus vê a mudança na hora.',
    );
    expect(whoSeesTheChange('Ana', 'Brisa')).toBe('Ana vê a mudança na hora.');
  });
});

describe('betterArmorClass', () => {
  it('shows the base armor class an effect gives (Armadura Arcana) when it is better than the sheet', () => {
    expect(betterArmorClass(12, 15)).toBe(15);
    expect(betterArmorClass(16, 15)).toBe(16);
  });

  it('keeps the sheet without an effect, and has a number only from the effect when there is no sheet', () => {
    expect(betterArmorClass(12, undefined)).toBe(12);
    expect(betterArmorClass(12, 0)).toBe(12);
    expect(betterArmorClass(null, 15)).toBe(15);
    expect(betterArmorClass(null, undefined)).toBeNull();
  });
});
