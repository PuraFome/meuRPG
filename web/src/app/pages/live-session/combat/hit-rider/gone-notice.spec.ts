import { encounter } from '../../../../core/combat/combat-testing';
import { GoneNotice } from './gone-notice';

/** Each call is a pass to another turn. */
const turns = (notice: GoneNotice) => {
  let n = 0;
  const next = () => notice.follow(encounter({ currentCombatantId: `c${n++}` }));
  next();
  return next;
};

const LONG = 'Onda de Choque em Goblin 1';

const say = (...lapses: [string, boolean][]) => {
  const notice = new GoneNotice();
  lapses.forEach(([what, passed]) => notice.add(what, passed));
  return notice.text();
};

describe('GoneNotice: what left without an answer, in one notice (#1918)', () => {
  it('says nothing with nothing', () => {
    expect(new GoneNotice().text()).toBe('');
  });

  it('names what the turn took with it, one or several', () => {
    expect(say([LONG, true])).toBe(`A vez passou. Ficou sem resposta: ${LONG}.`);
    expect(say(['A em B', true], ['C em D', true])).toBe(
      'A vez passou. Ficaram sem resposta: A em B, C em D.',
    );
  });

  it('lists what fits in two lines of a phone, then counts the rest', () => {
    expect(say([LONG, true], [LONG, true])).toBe(
      `A vez passou. Ficaram sem resposta: ${LONG} e mais 1.`,
    );
    expect(say([LONG, true], [LONG, true], [LONG, true], [LONG, true])).toBe(
      `A vez passou. Ficaram sem resposta: ${LONG} e mais 3.`,
    );
  });

  it('always names at least one, however long', () => {
    const name = 'Um efeito de nome muito comprido em um monstro de nome também muito comprido';
    expect(say([name, true], ['A em B', true])).toBe(
      `A vez passou. Ficaram sem resposta: ${name} e mais 1.`,
    );
  });

  it('says what stopped counting within its turn in the words it had', () => {
    expect(say(['A em B', false])).toBe('A em B não vale mais.');
    expect(say(['A em B', false], ['C em D', false])).toBe(
      'A em B não vale mais. C em D não vale mais.',
    );
    expect(say([LONG, false], [LONG, false], [LONG, false])).toBe(
      `${LONG} não vale mais, e mais 2.`,
    );
  });

  it('puts the two kinds in the same notice, what the turn took first', () => {
    expect(say(['C em D', false], ['A em B', true])).toBe(
      'A vez passou. Ficou sem resposta: A em B. C em D não vale mais.',
    );
  });

  it('never counts as unanswered what only stopped counting', () => {
    expect(say([LONG, true], [LONG, false])).toBe(
      `A vez passou. Ficou sem resposta: ${LONG}. Outra não vale mais.`,
    );
    expect(say([LONG, true], [LONG, false], [LONG, false])).toBe(
      `A vez passou. Ficou sem resposta: ${LONG}. Outras 2 não valem mais.`,
    );
    expect(say([LONG, true], [LONG, true], [LONG, false])).toBe(
      `A vez passou. Ficaram sem resposta: ${LONG} e mais 1. Outra não vale mais.`,
    );
  });

  it('stays through the turn that follows and goes with the one after', () => {
    const notice = new GoneNotice();
    const pass = turns(notice);
    notice.add('A em B', true);
    pass();
    expect(notice.text()).not.toBe('');
    pass();
    expect(notice.text()).toBe('');
  });

  it('starts that life again when another joins it', () => {
    const notice = new GoneNotice();
    const pass = turns(notice);
    notice.add('A em B', true);
    pass();
    notice.add('C em D', true);
    pass();
    expect(notice.text()).toBe('A vez passou. Ficaram sem resposta: A em B, C em D.');
    pass();
    expect(notice.text()).toBe('');
  });

  it('is closed whole', () => {
    const notice = new GoneNotice();
    notice.add('A em B', true);
    notice.add('C em D', true);
    notice.clear();
    expect(notice.text()).toBe('');
  });
});

describe('GoneNotice: a sheet the turn closed (#1879)', () => {
  it('says the turn passed, alone or with what was left without an answer', () => {
    const alone = new GoneNotice();
    alone.turnPassed();
    expect(alone.text()).toBe('A vez passou.');

    const left = new GoneNotice();
    left.turnPassed();
    left.add(LONG, true);
    expect(left.text()).toBe(`A vez passou. Ficou sem resposta: ${LONG}.`);

    const dead = new GoneNotice();
    dead.add(LONG, false);
    dead.turnPassed();
    expect(dead.text()).toBe(`A vez passou. ${LONG} não vale mais.`);
  });

  it('lives as long as the lapses do, and goes with "Entendi"', () => {
    const notice = new GoneNotice();
    const pass = turns(notice);
    notice.turnPassed();
    pass();
    expect(notice.text()).toBe('A vez passou.');
    pass();
    expect(notice.text()).toBe('');
    notice.turnPassed();
    notice.clear();
    expect(notice.text()).toBe('');
  });
});
