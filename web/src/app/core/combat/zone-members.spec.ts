import { CombatantState } from '../../../gen/meurpg/play/v1/combat_pb';
import { combatant } from './combat-testing';
import {
  type MembersDraft,
  type ZoneMembersSource,
  cardWords,
  catchesLine,
  membersModel,
  membersTitle,
  putIn,
} from './zone-members';

const source = (over: Partial<ZoneMembersSource> = {}): ZoneMembersSource => ({
  zoneId: 'z',
  spellKey: 'spell:moonbeam',
  spellName: 'Raio Lunar',
  ownerId: 'brisa',
  ownerLabel: 'Brisa',
  ownerPlayer: true,
  sizeFt: 5,
  damageDice: '2d10',
  saveAbility: 'con',
  restrains: false,
  inside: ['g1'],
  near: [],
  spared: [],
  caught: [],
  catches: ['enter', 'start'],
  ...over,
});

const people = [
  combatant({ id: 'g1', label: 'Goblin 1', state: CombatantState.HURT }),
  combatant({ id: 'bento', label: 'Bento' }),
  combatant({ id: 'g3', label: 'Goblin 3', hidden: true }),
  combatant({ id: 'fallen', label: 'Goblin 4', defeated: true }),
];

const model = (over: Partial<ZoneMembersSource> = {}, draft: MembersDraft = new Map()) =>
  membersModel(source(over), people, draft);
const line = (m: ReturnType<typeof model>) =>
  m.sentences.map((s) => `${s.strong} ${s.rest}`.trim()).join(' ');

describe('the edit of who is in an area: the model', () => {
  it('lists who stands, in order, and marks who is listed', () => {
    const m = model();
    expect(m.rows.map((r) => [r.label, r.place, r.state, r.hidden])).toEqual([
      ['Goblin 1', 'in', 'Ferido', false],
      ['Bento', 'out', 'Ileso', false],
      ['Goblin 3', 'out', 'Ileso', true],
    ]);
    expect(m.dirty).toBe(false);
    expect(m.sentences).toEqual([]);
  });

  it('says how hurt a character is from the hit points the reader sees', () => {
    const words = [38, 30, 19].map(
      (hitPointsCurrent) =>
        membersModel(
          source(),
          [
            combatant({
              id: 'p1',
              label: 'Brisa',
              state: CombatantState.UNSPECIFIED,
              hitPointsCurrent,
              hitPointsMax: 38,
            }),
          ],
          new Map(),
        ).rows[0].state,
    );
    expect(words).toEqual(['Ileso', 'Ferido', 'Muito ferido']);
  });

  it('says who comes first, then who leaves, and sends the list it read', () => {
    const m = model(
      {},
      new Map([
        ['g1', 'out'],
        ['g3', 'in'],
      ]),
    );
    expect(line(m)).toBe('Goblin 3 entra: faz o teste agora. Goblin 1 sai.');
    expect(m.asks).toBe(true);
    expect(m.rows.map((r) => r.change)).toEqual(['sai', '', 'entra']);
    expect(m.members).toEqual([{ combatantId: 'g3', near: false }]);
    expect(m.seen).toEqual([{ combatantId: 'g1', near: false }]);
  });

  it('asks no second save of who was caught on this turn', () => {
    const m = model({ caught: ['g3'] }, new Map([['g3', 'in']]));
    expect(line(m)).toBe('Goblin 3 já fez o teste neste turno: entra sem outro.');
    expect(m.asks).toBe(false);
  });

  it('keeps the own changes over a list that changed meanwhile', () => {
    const m = model({ inside: ['bento'] }, new Map([['g3', 'in']]));
    expect(m.members.map((x) => x.combatantId)).toEqual(['bento', 'g3']);
    expect(m.seen).toEqual([{ combatantId: 'bento', near: false }]);
  });

  it('forgets a row put back where it was, so a later change of the list is no change of the master', () => {
    const twice = putIn(source(), putIn(source(), new Map(), 'g1', 'out'), 'g1', 'in');
    expect(twice.size).toBe(0);
    expect(model({ inside: [] }, twice).dirty).toBe(false);
  });

  it('puts who the zone spares last, out and not sent', () => {
    const m = model({ spared: ['g1'] });
    expect(m.rows.map((r) => [r.id, r.spared, r.place])).toEqual([
      ['bento', false, 'out'],
      ['g3', false, 'out'],
      ['g1', true, 'out'],
    ]);
    expect(m.members).toEqual([]);
  });

  it('words the spells that differ', () => {
    const bento = new Map([['bento', 'in']] as const);
    expect(
      line(model({ spellKey: 'spell:entangle', catches: [], saveAbility: 'str' }, bento)),
    ).toBe('Bento entra: sem teste. O terreno ali é difícil.');
    expect(
      line(
        model({ spellKey: 'spell:spike-growth', catches: ['travel'], damageDice: '2d4' }, bento),
      ).replace(/\u00a0/g, ' '),
    ).toBe('Bento entra: sem teste. Cada 1,5 m que gastar ali dentro fere 2d4.');
    const wall = model(
      { spellKey: 'spell:wall-of-fire', catches: ['enter', 'turn_end'], inside: [] },
      new Map([
        ['g1', 'in'],
        ['bento', 'near'],
      ]),
    );
    expect(wall.choices?.map((c) => c.label)).toEqual([
      'Fora',
      'Na muralha',
      'Perto do lado que queima',
    ]);
    expect(line(wall)).toBe(
      'Goblin 1 entra na muralha: sofre o dano agora, sem teste. Bento fica perto do lado que queima: sem dano agora.',
    );
    expect(wall.members).toEqual([
      { combatantId: 'g1', near: false },
      { combatantId: 'bento', near: true },
    ]);
  });

  it('writes the near group for the sphere, which nobody is inside', () => {
    const m = model(
      { spellKey: 'spell:flaming-sphere', inside: [], catches: ['turn_end'] },
      new Map([['bento', 'near']]),
    );
    expect(m.markedAs).toBe('near');
    expect(m.rows[1].change).toBe('chega');
    expect(line(m)).toBe(
      'Bento chega perto: sem teste agora. Faz o teste se terminar o turno ali.',
    );
  });

  it('asks the title by spell, with no article before a player character', () => {
    const t = (over: Partial<ZoneMembersSource>) =>
      membersTitle(source(over)).title.replace(/\u00a0/g, ' ');
    expect(t({})).toBe('Quem está na área do Raio Lunar?');
    expect(t({ spellKey: 'spell:web', spellName: 'Teia' })).toBe('Quem está na área da Teia?');
    const guardians = { spellKey: 'spell:spirit-guardians', sizeFt: 15 };
    expect(t({ ...guardians, ownerLabel: 'Sacerdote', ownerPlayer: false })).toBe(
      'Quem está a até 4,5 m do Sacerdote?',
    );
    expect(t(guardians)).toBe('Quem está a até 4,5 m de Brisa?');
  });

  it('says when the app asks, and words the card of each spell', () => {
    expect(catchesLine(['enter', 'start'], 'spell:moonbeam')).toBe(
      'Pega quem entra e quem começa o turno ali.',
    );
    expect(catchesLine([], 'spell:moonbeam')).toBe('');
    expect(catchesLine(['turn_end'], 'spell:flaming-sphere')).toBe(
      'Pega quem termina o turno a até 1,5 m dela.',
    );
    expect(catchesLine([], 'spell:flaming-sphere')).toBe('');
    expect(cardWords('spell:flaming-sphere').button).toBe('Quem está perto');
    expect(cardWords('spell:moonbeam').nobody).toBe('Ninguém na área.');
  });
});
