import { reachChoices, reachLabel, withMark } from './reach-mark';

describe('the mark "beyond reach" of a cast without a map (#1475)', () => {
  it('defaults to "ao alcance" and offers "além do alcance", or "a mais de 1,5 m" for Touch', () => {
    expect(reachChoices('ranged')).toEqual([
      { value: false, label: 'Ao alcance' },
      { value: true, label: 'Além do alcance' },
    ]);
    expect(reachChoices('touch')[1]).toEqual({ value: true, label: 'A mais de 1,5 m' });
  });

  it('says 9 m for a Touch spell made Distant, and keeps "além do alcance" for a ranged one', () => {
    expect(reachChoices('touch', true)[1]).toEqual({ value: true, label: 'A mais de 9 m' });
    expect(reachChoices('ranged', true)[1]).toEqual({ value: true, label: 'Além do alcance' });
  });

  it('names the group of a target', () => {
    expect(reachLabel('Toren')).toBe('Distância de Toren');
  });

  it('adds and drops a mark without repeating it', () => {
    expect(withMark([], 'a', true)).toEqual(['a']);
    expect(withMark(['a'], 'a', true)).toEqual(['a']);
    expect(withMark(['a', 'b'], 'a', false)).toEqual(['b']);
  });
});
