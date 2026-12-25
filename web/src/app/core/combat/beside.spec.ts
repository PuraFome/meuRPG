import { CoverDegree } from '../../../gen/meurpg/play/v1/combat_pb';
import { leftText, nowBesideText, shortNames } from './beside';
import { CombatMoveCalls } from './combat-client-move';
import { CombatState } from './combat-state';
import { combatant, encounter } from './combat-testing';

describe('who stands beside whom, in words', () => {
  it('names up to three, then two and "e mais N"', () => {
    expect(shortNames(['Orc'])).toBe('Orc');
    expect(shortNames(['Orc', 'Lira'])).toBe('Orc e Lira');
    expect(shortNames(['Orc', 'Lira', 'Dorn'])).toBe('Orc, Lira e Dorn');
    expect(shortNames(['Orc', 'Lira', 'Dorn', 'Lobo 1', 'Lobo 2'])).toBe('Orc, Lira e mais 3');
  });

  it('says the pair an attack put together and who a movement left', () => {
    expect(nowBesideText('Orc', 'Lira')).toBe('Orc e Lira agora estão juntos.');
    expect(leftText('Orc', ['Lira'])).toBe('Orc saiu de perto de Lira.');
    expect(leftText('Orc', ['Lira', 'Dorn'])).toBe('Orc saiu de perto de Lira e de Dorn.');
    expect(leftText('Orc', [])).toBe('');
  });

  it('keeps the sentence of a movement for that combatant until the turn changes', () => {
    const orc = combatant({ id: 'o', label: 'Orc' });
    const lira = combatant({ id: 'l', label: 'Lira' });
    const at = (round: number) =>
      encounter({ round, currentCombatantId: 'o', combatants: [orc, lira] });
    const state = new CombatState();
    state.apply(at(1));
    state.noteLeft(at(1), 'o', ['l']);
    expect(state.movedAwayText('o')).toBe('Orc saiu de perto de Lira.');
    expect(state.movedAwayText('l')).toBe('');
    state.apply({ ...at(2), revision: 9 });
    expect(state.movedAwayText('o')).toBe('');
  });
});

describe('the one call of the editor', () => {
  it('sends the cover, set_beside and the whole list', async () => {
    const setCombatantCover = vi.fn().mockResolvedValue({ encounter: encounter({}) });
    const calls = new CombatMoveCalls({
      keyed: (_k: unknown, send: (key: string) => unknown) => send('k1'),
      client: { setCombatantCover },
    } as never);
    await calls.setCover('c', 'e', 'o', CoverDegree.HALF, ['l']);
    expect(setCombatantCover).toHaveBeenCalledWith({
      campaignId: 'c',
      encounterId: 'e',
      combatantId: 'o',
      idempotencyKey: 'k1',
      cover: CoverDegree.HALF,
      setBeside: true,
      besideIds: ['l'],
    });
  });
});
