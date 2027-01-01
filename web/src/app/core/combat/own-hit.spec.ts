import { ownHitOf, ownHitSentence, temporaryTakenWords, hitShort } from './own-hit';

describe('ownHitOf', () => {
  it("says the attack's damage, with who did it", () => {
    expect(
      ownHitOf({
        id: 'a',
        actorLabel: 'Espada voadora 2',
        amount: 9,
        damageTypePt: 'cortante',
        noAttackRoll: false,
        temporaryTaken: 0,
      }),
    ).toMatchObject({ id: 'a', text: 'A Espada voadora 2 acertou você: 9 de dano cortante.' });
  });

  it('writes the other types with "de"', () => {
    expect(
      ownHitOf({
        id: 'a',
        actorLabel: 'Armadura animada',
        amount: 9,
        damageTypePt: 'fogo',
        noAttackRoll: false,
        temporaryTaken: 0,
      }).text,
    ).toBe('A Armadura animada acertou você: 9 de dano de fogo.');
  });

  it('says "Alguém" when the attacker is hidden, and "dano" when the hit has no type', () => {
    expect(
      ownHitOf({
        id: 'a',
        actorLabel: '',
        amount: 5,
        damageTypePt: '',
        noAttackRoll: false,
        temporaryTaken: 0,
      }).text,
    ).toBe('Alguém acertou você: 5 de dano.');
  });
});

describe('ownHitSentence', () => {
  const hit = (over: object = {}) =>
    ownHitOf({
      id: 'a',
      actorLabel: 'Goblin 1',
      amount: 5,
      damageTypePt: 'cortante',
      noAttackRoll: false,
      temporaryTaken: 0,
      ...over,
    });

  it('names nobody when nobody rolled an attack', () => {
    const text = ownHitSentence(
      hit({ actorLabel: '', amount: 14, damageTypePt: 'fogo', noAttackRoll: true }),
      0,
    );
    expect(text).toBe('Você levou 14 de dano de fogo.');
  });

  it('says what the temporary hit points took, and what is left of them when they took it all', () => {
    expect(ownHitSentence(hit(), 0)).toBe('O Goblin 1 acertou você: 5 de dano cortante.');
    expect(ownHitSentence(hit({ amount: 12, temporaryTaken: 8 }), 0)).toBe(
      'O Goblin 1 acertou você: 12 de dano cortante, 8 nos PV temporários.',
    );
    expect(ownHitSentence(hit({ temporaryTaken: 5 }), 3)).toBe(
      'O Goblin 1 acertou você: 5 de dano cortante, tudo nos PV temporários (restam 3).',
    );
    expect(ownHitSentence(hit({ temporaryTaken: 5 }), 1)).toBe(
      'O Goblin 1 acertou você: 5 de dano cortante, tudo nos PV temporários (resta 1).',
    );
    expect(ownHitSentence(hit({ temporaryTaken: 5 }), 0)).toBe(
      'O Goblin 1 acertou você: 5 de dano cortante, tudo nos PV temporários.',
    );
    expect(ownHitSentence(hit({ actorLabel: '', noAttackRoll: true, temporaryTaken: 5 }), 3)).toBe(
      'Você levou 5 de dano cortante, tudo nos PV temporários (restam 3).',
    );
  });

  it('writes nothing of the temporary hit points when they took none', () => {
    expect(temporaryTakenWords(5, 0)).toBe('');
    expect(temporaryTakenWords(0, 0)).toBe('');
  });
});

describe('hitShort: the line of the own turn', () => {
  const blow = {
    id: '1',
    actorLabel: 'Lobo Sombrio',
    amount: 7,
    damageTypePt: 'Cortante',
    noAttackRoll: false,
    temporaryTaken: 0,
  };

  it.each([
    ['7 de dano do Lobo Sombrio', {}],
    ['7 de dano da Armadura animada', { actorLabel: 'Armadura animada' }],
    ['7 de dano de alguém', { actorLabel: '' }],
    [
      '14 de dano de fogo',
      { actorLabel: '', amount: 14, damageTypePt: 'Fogo', noAttackRoll: true },
    ],
  ])('%s', (words, over) => {
    expect(hitShort(ownHitOf({ ...blow, ...over }))).toBe(words);
  });

  it("keeps the correction's sentence as it is", () => {
    expect(hitShort('correction')).toBe('O mestre ajustou os seus PV.');
  });
});
