// Who plays next at the end of a round (#1668, #1662): the server sends the order of the next round with the waiting totals
// (`next_round_ids`), and the bar, the turn card and the leave question read it.
import { TestBed } from '@angular/core/testing';

import { CombatantKind, type Encounter } from '../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { CombatBar } from './combat-bar/combat-bar';
import { leaveQuestion } from './order-list/remove-words';
import { TurnPanel } from './turn-panel/turn-panel';

const player = (id: string, label: string, initiative: number, over = {}) =>
  combatant({
    id,
    label,
    kind: CombatantKind.PLAYER,
    characterId: `${id}-c`,
    initiative,
    ...over,
  });
const goblin = (initiative: number) => combatant({ id: 'g', label: 'Goblin 1', initiative });
const wolf = (n: number) =>
  combatant({
    id: `w${n}`,
    label: `Lobo ${n}`,
    kind: CombatantKind.CREATURE,
    ownerCharacterId: 'brom-c',
    initiative: 5,
    monsterKey: 'k',
    monsterNamePt: 'Lobo',
  });

const text = (el: Element) => (el.textContent ?? '').replace(/\s+/g, ' ').trim();

function render(component: typeof CombatBar | typeof TurnPanel, e: Encounter): string {
  const fixture = TestBed.createComponent<unknown>(component);
  fixture.componentRef.setInput('encounter', e);
  fixture.detectChanges();
  return text(fixture.nativeElement as Element);
}
const bar = (e: Encounter) => render(CombatBar, e);
const card = (e: Encounter) => render(TurnPanel, e);
const leaves = (e: Encounter, id: string) => leaveQuestion(e, id, [])?.lines[0];

/** Round 2's last turn (the Goblin's): Toren, 9, waits to be first with 23. */
const first = (mine = '') =>
  encounter({
    combatants: [
      player('folha', 'Folha', 21, { mine: mine === 'folha' }),
      player('toren', 'Toren', 9, { mine: mine === 'toren', initiativeNext: 23 }),
      goblin(5),
    ],
    currentCombatantId: 'g',
    nextRoundIds: ['toren', 'folha', 'g'],
  });

/** The same turn: Folha, first, waits to leave the first place with 11. */
const leaving = (mine = '') =>
  encounter({
    combatants: [
      player('folha', 'Folha', 21, { mine: mine === 'folha', initiativeNext: 11 }),
      player('toren', 'Toren', 14, { mine: mine === 'toren' }),
      goblin(5),
    ],
    currentCombatantId: 'g',
    nextRoundIds: ['toren', 'folha', 'g'],
  });

describe('at the last turn of a round, with a correction that waits', () => {
  it('names on the bar the one that waits to be first, and the one that takes the place left', () => {
    expect(bar(first())).toContain('Em seguida: Toren');
    expect(bar(leaving())).toContain('Em seguida: Toren');
  });

  it('says on the turn card who is next, "Você é o próximo" to nobody else', () => {
    expect(card(first('toren'))).toContain('Você é o próximo: depois dele, Toren.');
    expect(card(first('folha'))).not.toContain('Você é o próximo');
    expect(card(leaving('toren'))).toContain('Você é o próximo: depois dele, Toren.');
    expect(card(leaving('folha'))).not.toContain('Você é o próximo');
  });

  it('says "em seguida" on the card of the last turn of the round', () => {
    const own = (e: Encounter) => ({
      ...e,
      combatants: [...e.combatants.slice(0, 2), { ...e.combatants[2], mine: true }],
    });
    expect(card(own(first()))).toMatch(/em seguida: Toren/i);
    expect(card(own(leaving()))).toMatch(/em seguida: Toren/i);
  });

  it('says after whom the own turn comes, in the order of the next round', () => {
    const joint = (e: Encounter) => ({
      ...e,
      combatants: [
        ...e.combatants.slice(0, 2),
        player('brisa', 'Brisa', 5),
        player('lyra', 'Lyra', 5),
      ],
      currentCombatantId: 'brisa',
      turnGroupIds: ['brisa', 'lyra'],
      nextRoundIds: ['toren', 'folha', 'brisa', 'lyra'],
    });
    expect(card(joint(first('toren')))).toContain('A sua vez vem depois de Brisa e Lyra.');
    expect(card(joint(leaving('folha')))).toContain('A sua vez vem depois do Toren.');
  });

  /** Brom, last of the round and on turn, goes home. */
  const home = (e: Encounter, ...more: ReturnType<typeof combatant>[]) => ({
    ...e,
    combatants: [...e.combatants.slice(0, 2), player('brom', 'Brom', 5), ...more],
    currentCombatantId: 'brom',
    turnGroupIds: ['brom', ...more.map((c) => c.id)],
    nextRoundIds: ['toren', 'folha', 'brom', ...more.map((c) => c.id)],
  });

  it('says in the leave question who the turn passes to, with and without its creatures', () => {
    expect(leaves(home(first()), 'brom')).toBe('O turno passa para Toren.');
    expect(leaves(home(leaving()), 'brom')).toBe('O turno passa para Toren.');
    expect(leaves(home(first(), wolf(1), wolf(2)), 'brom')).toBe('O turno passa para Toren.');
  });

  it('takes the controlled mount along with its rider, whose total is the one that waits', () => {
    const mount = combatant({
      id: 'corcel',
      label: 'Corcel',
      kind: CombatantKind.CREATURE,
      ownerCharacterId: 'toren-c',
      initiative: 9,
      mountKind: 'controlled',
      riderId: 'toren',
    });
    const e = first();
    const ridden = {
      ...e,
      combatants: [...e.combatants.slice(0, 2), mount, e.combatants[2]],
      nextRoundIds: ['toren', 'corcel', 'folha', 'g'],
    };
    expect(bar(ridden)).toContain('Em seguida: Toren e Corcel');
  });

  it('names as one a joint turn that the correction makes, and not one that it undoes', () => {
    const made = {
      ...first(),
      combatants: [
        first().combatants[0],
        player('toren', 'Toren', 9, { initiativeNext: 21 }),
        goblin(5),
      ],
      nextRoundIds: ['folha', 'toren', 'g'],
    };
    expect(bar(made)).toContain('Em seguida: Folha e Toren');
    const undone = {
      ...first(),
      combatants: [
        player('toren', 'Toren', 21, { initiativeNext: 9 }),
        player('folha', 'Folha', 21),
        goblin(5),
      ],
      nextRoundIds: ['folha', 'g', 'toren'],
    };
    expect(bar(undone)).toContain('Em seguida: Folha');
    expect(bar(undone)).not.toContain('Toren');
  });
});
