// A sheet opened for a fight closes when that fight ends or is no longer the one on screen (#2012).
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { create } from '@bufbuild/protobuf';

import {
  type Encounter,
  EncounterMode,
  EncounterStatus,
  SpellZoneSchema,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { TurnOptionsSchema } from '../../../../gen/meurpg/rules/v1/rules_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { settle } from '../../../../test-settle';
import { FightSheets, type Standing } from '../../../shared/sheet/fight-sheets';
import { openUseConsumable } from '../../../shared/consumable-use/use-consumable-sheet';
import { type MountOptions, mountCombatView } from './combat-view-testing';

const toren = combatant({ id: 't', label: 'Toren', characterId: 'toren-c', mine: true } as never);
const goblin = combatant({ id: 'g', label: 'Goblin', placed: false });
const fight = (over: object = {}): Encounter =>
  encounter({
    mode: EncounterMode.THEATRE,
    mapId: '',
    gridColumns: 0,
    gridRows: 0,
    currentCombatantId: 't',
    combatants: [toren, goblin],
    ...over,
  });

const sword = {
  key: 'attack:longsword',
  name: 'Longsword',
  namePt: 'Espada longa',
  melee: true,
  rangeFt: 5,
};
const options = {
  options: create(TurnOptionsSchema, { attacks: [{ enabled: true, attack: sword }] }),
};

/** How the fight on screen stops being the one the sheet was opened for. */
const END = () => fight({ status: EncounterStatus.ENDED, revision: 9 });
const ANOTHER = () => fight({ id: 'fight-2', revision: 1 });

async function mount(over: Partial<MountOptions> = {}) {
  const m = mountCombatView({ enc: fight(), turnOptions: () => options, ...over });
  await settle(m.fixture);
  return m;
}

async function show(m: Awaited<ReturnType<typeof mount>>, next: Encounter): Promise<void> {
  m.state.apply(next);
  m.fixture.detectChanges();
  await settle(m.fixture);
}

describe('the sheets of a fight (#2012)', () => {
  it.each([
    ['ends', END],
    ['gives way to another', ANOTHER],
  ])("closes the player's attack sheet when the fight %s", async (_, next) => {
    const m = await mount();
    m.view.openAttack('attack:longsword');
    expect(m.opened.map((o) => o.closed)).toEqual([false]);

    await show(m, next());

    expect(m.opened[0].closed).toBe(true);
  });

  it.each([
    ['ends', END],
    ['gives way to another', ANOTHER],
  ])("closes the master's own sheets when the fight %s", async (_, next) => {
    const m = await mount({ master: true });
    m.view.sheets.actions.conditions('g');
    expect(m.opened.map((o) => o.closed)).toEqual([false]);

    await show(m, next());

    expect(m.opened[0].closed).toBe(true);
  });

  it('closes nothing on a change inside the same turn', async () => {
    const m = await mount();
    m.view.openAttack('attack:longsword');

    await show(m, fight({ revision: 5 }));

    expect(m.opened[0].closed).toBe(false);
  });

  it('opens nothing for a sheet asked in a fight that is over when its read arrives', async () => {
    let answer: (value: unknown) => void = () => undefined;
    const m = await mount({
      creatures: { summonOptions: () => new Promise((done) => (answer = done)) },
    });
    const asked = m.view.sheets.actions.openReady() as Promise<void>;

    await show(m, ANOTHER());
    answer({ spells: [] });
    await asked;

    expect(m.opened).toHaveLength(0);
  });
});

/** The turn goes to the Goblin, and comes back in the next round. */
const PASSED = () => fight({ ...ZONE, revision: 5, currentCombatantId: 'g' });
// The fight starts in round 2, so the character's next turn is in round 3.
const MINE_AGAIN = () => fight({ revision: 7, round: 3 });
const PASSED_AGAIN = () => fight({ revision: 9, round: 3, currentCombatantId: 'g' });

const feature = { action: { key: 'feature:x', namePt: 'Toque' }, choices: [], targetMax: 0 };
/** The members of the screen the openers call; the screen keeps them to itself. */
interface Openers {
  readonly dialog: Parameters<typeof openUseConsumable>[0];
  readonly bottomSheet: Parameters<typeof openUseConsumable>[1];
  openAttack(key: string): unknown;
  readonly sheets: {
    readonly actions: {
      secondWind(...args: unknown[]): unknown;
      useFeature(...args: unknown[]): { subscribe(): unknown };
      tableAction(...args: unknown[]): unknown;
      openReady(): unknown;
      conditions(id: string): unknown;
      spend(): unknown;
      searchTraps(): unknown;
      wildShape(): unknown;
      familiarEyes(name: string): unknown;
      resource(...args: unknown[]): unknown;
    };
    castSheet(key: string): unknown;
    cast(key: string): unknown;
    moveZone(...args: unknown[]): unknown;
  };
  readonly contest: {
    openHelp(): unknown;
    openHide(key: string): unknown;
    openEscape(): unknown;
    openAttack(kind: number): unknown;
  };
}
const OPENERS: readonly [string, (view: Openers) => unknown][] = [
  ['attack', (v) => v.openAttack('attack:longsword')],
  ['feature-sheet (second wind)', (v) => v.sheets.actions.secondWind(toren, fight(), 'Retomar', 1)],
  ['use-feature', (v) => v.sheets.actions.useFeature(toren, fight(), feature).subscribe()],
  ['table-action', (v) => v.sheets.actions.tableAction(toren, fight(), feature)],
  ['ready', (v) => v.sheets.actions.openReady()],
  ['spend', (v) => v.sheets.actions.spend()],
  ['search traps', (v) => v.sheets.actions.searchTraps()],
  ['wild-shape', (v) => v.sheets.actions.wildShape()],
  ['familiar eyes', (v) => v.sheets.actions.familiarEyes('Nanquim')],
  ['lay-on-hands', (v) => v.sheets.actions.resource('lay-on-hands', 'k', 't', 'encounter-1')],
  [
    'flexible-casting',
    (v) => v.sheets.actions.resource('flexible-create', 'k', 't', 'encounter-1'),
  ],
  ['bardic-inspiration', (v) => v.sheets.actions.resource('bardic-give', 'k', 't', 'encounter-1')],
  ['help', (v) => v.contest.openHelp()],
  ['hide', (v) => v.contest.openHide('standard:hide')],
  ['cast', (v) => v.sheets.castSheet('spell:bolt')],
  ['revivify', (v) => v.sheets.cast('spell:revivify')],
  ['summon', (v) => v.sheets.cast('spell:summon')],
  ['zone-move', (v) => v.sheets.moveZone('z', () => undefined, true)],
  ['contest (escape)', (v) => v.contest.openEscape()],
  ['contest (grapple)', (v) => v.contest.openAttack(1)],
  ['use-consumable', (v) => openUseConsumable(v.dialog, v.bottomSheet, {} as never).subscribe()],
];

const spellOf = (key: string) => ({ enabled: true, spell: { key, name: key, level: 0 } });
const wide = {
  options: create(TurnOptionsSchema, {
    attacks: [{ enabled: true, attack: sword }],
    spells: [spellOf('spell:bolt'), spellOf('spell:summon'), spellOf('spell:revivify')],
  }),
  contestState: { grapplerId: 'g', escapeOptions: [], hideActions: [] },
  contestAttackOptions: [{ kind: 1, targets: [] }],
} as never;
const SUMMONS = { summonOptions: async () => ({ spells: [{ spellKey: 'spell:summon' }] }) };
const ZONE = { zones: [create(SpellZoneSchema, { id: 'z', spellNamePt: 'Raio' })] };

async function openOne(open: (view: Openers) => unknown, over: Partial<MountOptions> = {}) {
  const m = await mount({
    enc: fight(ZONE),
    turnOptions: () => wide,
    creatures: SUMMONS,
    ...over,
  });
  await open(m.view as unknown as Openers);
  await settle(m.fixture);
  expect(m.opened).toHaveLength(1);
  return m;
}

const noticeOf = (m: Awaited<ReturnType<typeof mount>>) =>
  m.el.querySelector('[data-testid="rider-gone"]')?.textContent ?? '';
const windowWords = (m: Awaited<ReturnType<typeof mount>>) =>
  m.el.querySelector('[data-testid="reaction-closed"] p')?.textContent ?? '';

describe('the sheets of a turn (#1879)', () => {
  it.each(OPENERS)('closes the %s sheet when the turn passes, and says so', async (_, open) => {
    const m = await openOne(open);

    await show(m, PASSED());

    expect(m.opened[0].closed).toBe(true);
    expect(noticeOf(m)).toContain('A vez passou.');
  });

  it('keeps a sheet opened off turn until the own turn has come and passed', async () => {
    const m = await openOne((v) => v.openAttack('attack:longsword'), { enc: PASSED() });

    await show(m, fight({ revision: 6, currentCombatantId: 'x', combatants: [toren, goblin] }));
    expect(m.opened[0].closed).toBe(false);

    await show(m, MINE_AGAIN());
    expect(m.opened[0].closed).toBe(false);

    await show(m, PASSED_AGAIN());
    expect(m.opened[0].closed).toBe(true);
  });

  it("leaves the master's own sheets open when the turn passes", async () => {
    const m = await openOne((v) => v.sheets.actions.conditions('g'), { master: true });

    await show(m, PASSED());

    expect(m.opened[0].closed).toBe(false);
    expect(noticeOf(m)).toBe('');
  });
});

describe('a sheet that still has something to settle (#1879)', () => {
  it.each([
    ['a request in the air', 'waits'],
    ['a held d20', 'waits'],
    ['a damage to type', 'waits'],
  ] as const)('stays past the turn with %s, and closes once it is settled', async (_, waits) => {
    const m = await openOne((v) => v.openAttack('attack:longsword'));
    const standing = signal<Standing>(waits);
    TestBed.inject(FightSheets).tell(m.opened[0].ref, () => standing());

    await show(m, PASSED());
    expect(m.opened[0].closed).toBe(false);

    standing.set('unsent');
    await settle(m.fixture);
    expect(m.opened[0].closed).toBe(true);
    expect(noticeOf(m)).toContain('A vez passou.');
  });

  it('closes with its turn, and says nothing, when nothing is left to do or to read', async () => {
    const m = await openOne((v) => v.openAttack('attack:longsword'));
    const standing = signal<Standing>('waits');
    TestBed.inject(FightSheets).tell(m.opened[0].ref, () => standing());
    await show(m, PASSED());

    standing.set('settled');
    await settle(m.fixture);

    expect(m.opened[0].closed).toBe(true);
    expect(noticeOf(m)).toBe('');
  });

  it('keeps a result until the turn passes, and closes it with no notice', async () => {
    const m = await openOne((v) => v.openAttack('attack:longsword'));
    TestBed.inject(FightSheets).tell(m.opened[0].ref, () => 'result');
    await show(m, fight({ ...ZONE, revision: 3 }));
    expect(m.opened[0].closed).toBe(false);

    await show(m, PASSED());

    expect(m.opened[0].closed).toBe(true);
    expect(noticeOf(m)).toBe('');
  });

  it('keeps a result that comes after the turn passed, until the next turn passes', async () => {
    const m = await openOne((v) => v.openAttack('attack:longsword'));
    const standing = signal<Standing>('waits');
    TestBed.inject(FightSheets).tell(m.opened[0].ref, () => standing());
    await show(m, PASSED());

    standing.set('result');
    await settle(m.fixture);
    expect(m.opened[0].closed).toBe(false);

    await show(m, MINE_AGAIN());
    expect(m.opened[0].closed).toBe(true);
    expect(noticeOf(m)).toBe('');
  });

  it("keeps a window's sheet until its result, which gives way when the turn it was shown in passes", async () => {
    const m = await openOne((v) => v.openAttack('attack:longsword'));
    const standing = signal<Standing>('apart');
    TestBed.inject(FightSheets).tell(m.opened[0].ref, () => standing());
    await show(m, PASSED());
    expect(m.opened[0].closed).toBe(false);

    standing.set('result');
    await settle(m.fixture);
    expect(m.opened[0].closed).toBe(false);

    await show(m, MINE_AGAIN());
    expect(m.opened[0].closed).toBe(true);
    expect(noticeOf(m)).toBe('');
  });
});

const owl = combatant({
  id: 'o',
  label: 'Coruja',
  monsterKey: 'owl',
  placed: false,
  controlledByMe: true,
} as never);
/** Sheets with a standing of their own, each noting when the page closes it. */
function told(m: Awaited<ReturnType<typeof mount>>, ...standings: string[]): string[] {
  const order: string[] = [];
  standings.forEach((standing, i) =>
    TestBed.inject(FightSheets).tell(
      m.opened[i].ref,
      () => standing as Standing,
      () => {
        order.push(standing);
        m.opened[i].close();
      },
    ),
  );
  return order;
}

describe('whose turn closes a sheet (#1879)', () => {
  it("closes a sheet when a creature's turn passes", async () => {
    const withOwl = (over: object) => fight({ combatants: [toren, owl, goblin], ...over });
    const m = await openOne((v) => v.sheets.actions.wildShape(), {
      enc: withOwl({ currentCombatantId: 'o' }),
      creatures: { ...SUMMONS, statBlock: async () => ({ armorClass: 11 }) },
    });

    await show(m, withOwl({ revision: 5, currentCombatantId: 'g' }));

    expect(m.opened[0].closed).toBe(true);
    expect(noticeOf(m)).toContain('A vez passou.');
  });

  it("closes a sheet when the character's part of a joint turn ends", async () => {
    const joint = (ended: boolean) =>
      fight({
        revision: ended ? 5 : 1,
        turnGroupIds: ['t', 'g'],
        combatants: [{ ...toren, turnPartEnded: ended }, goblin],
      });
    const m = await openOne((v) => v.sheets.actions.wildShape(), { enc: joint(false) });

    await show(m, joint(true));

    expect(m.opened[0].closed).toBe(true);
  });
});

describe('a turn that goes back (#1879)', () => {
  const order = (over: object) => fight({ combatants: [goblin, toren], ...over });

  it('closes nothing and says nothing, and the sheet still goes when the turn passes', async () => {
    const m = await openOne((v) => v.sheets.actions.wildShape(), { enc: order({}) });

    await show(m, order({ revision: 5, currentCombatantId: 'g' }));

    expect(m.opened[0].closed).toBe(false);
    expect(noticeOf(m)).toBe('');

    await show(m, order({ revision: 6 }));
    await show(m, order({ revision: 7, round: 3, currentCombatantId: 'g' }));
    expect(m.opened[0].closed).toBe(true);
  });

  it('forgets that the turn passed when the undo gives it back', async () => {
    const m = await openOne((v) => v.openAttack('attack:longsword'));
    const standing = signal<Standing>('waits');
    TestBed.inject(FightSheets).tell(m.opened[0].ref, () => standing());
    await show(m, PASSED());

    await show(m, fight({ ...ZONE, revision: 6 }));
    standing.set('unsent');
    await settle(m.fixture);

    expect(m.opened[0].closed).toBe(false);
  });
});

describe('what is over a sheet, and a sheet on its way out (#1879)', () => {
  it('closes a description with the sheet under it, the description first, and leaves a window', async () => {
    const m = await openOne((v) => v.sheets.actions.wildShape());
    (m.view as unknown as Openers).sheets.actions.spend();
    (m.view as unknown as Openers).sheets.actions.searchTraps();
    await settle(m.fixture);
    const order = told(m, 'unsent', 'detail', 'apart');

    await show(m, PASSED());

    expect(m.opened.map((o) => o.closed)).toEqual([true, true, false]);
    expect(order).toEqual(['detail', 'unsent']);
  });

  it('says nothing of a sheet that closed by itself and is still leaving the screen', async () => {
    const m = await openOne((v) => v.sheets.actions.wildShape(), { animated: true });
    const ref = m.opened[0].ref as { close?: () => void; dismiss?: () => void };
    (ref.close ?? ref.dismiss)?.();

    await show(m, PASSED());

    expect(noticeOf(m)).toBe('');
  });
});

describe('the notice of a turn that passed (#1879)', () => {
  it("leaves the server's word about a window as it was", async () => {
    const m = await openOne((v) => v.sheets.actions.wildShape());
    m.state.noteReactionClosed('w1', 'A janela fechou.');

    await show(m, PASSED());

    expect(windowWords(m)).toBe('A janela fechou.');
    expect(noticeOf(m)).toContain('A vez passou.');
  });
});
