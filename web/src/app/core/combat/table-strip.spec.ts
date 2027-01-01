import { EncounterStatus } from '../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from './combat-testing';
import { tableStrip, turnTitle } from './table-strip';

const me = (over: object = {}) => combatant({ id: 'me', label: 'Brisa', mine: true, ...over });
const toren = combatant({ id: 't', label: 'Toren' });
const fight = (over: object = {}) =>
  encounter({
    status: EncounterStatus.ACTIVE,
    round: 2,
    combatants: [me(), toren],
    currentCombatantId: 'me',
    ...over,
  } as never);
const question = { icon: 'shield', title: 'Você foi atingido', line: 'Usar Escudo Arcano?' };
const HIT = 'O Goblin 1 acertou você: 5 de dano cortante.';
const pv = { current: 19, max: 24 };
const plain = (v: object | null) => v && JSON.parse(JSON.stringify(v).replace(/\u00a0/g, ' '));

describe('the strip over Conversa and Ficha', () => {
  it('says the question, then the turn, and nothing for somebody else\u2019s turn', () => {
    expect(plain(tableStrip(fight(), 'question', question, null, pv))).toMatchObject({
      tone: 'warning',
      title: 'Você foi atingido',
      line: 'Usar Escudo Arcano?',
      go: 'Responder',
    });
    expect(plain(tableStrip(fight(), 'turn', null, null, pv))).toMatchObject({
      title: 'Sua vez, Brisa',
      line: 'Rodada 2 · em seguida: Toren',
      go: 'Jogar',
    });
    expect(tableStrip(fight({ currentCombatantId: 't' }), null, null, null, pv)).toBeNull();
  });

  it('says a hit with what is left, and puts it in the second line of another strip', () => {
    expect(plain(tableStrip(fight(), null, null, HIT, pv))).toMatchObject({
      tone: 'danger',
      title: 'O Goblin 1 acertou você',
      line: '5 de dano cortante. Restam 19 de 24 PV.',
      go: null,
    });
    expect(plain(tableStrip(fight(), 'turn', null, HIT, pv))).toMatchObject({
      title: 'Sua vez, Brisa',
      line: `${HIT} Restam 19 de 24 PV.`,
      go: 'Jogar',
    });
    expect(
      plain(tableStrip(fight(), null, null, 'O mestre ajustou os seus PV.', pv)),
    ).toMatchObject({
      title: 'O mestre ajustou os seus PV',
      line: 'Restam 19 de 24 PV.',
    });
  });

  it('titles a fallen character as the turn card does', () => {
    expect(turnTitle(fight({ combatants: [me({ state: 3 }), toren] }))).toBeTruthy();
    expect(turnTitle(fight())).toBe('Sua vez, Brisa');
  });
});
