// A sheet opened for a fight closes when that fight ends or is no longer the one on screen (#2012).
import { create } from '@bufbuild/protobuf';

import {
  type Encounter,
  EncounterMode,
  EncounterStatus,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { TurnOptionsSchema } from '../../../../gen/meurpg/rules/v1/rules_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { settle } from '../../../../test-settle';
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

  it('closes nothing on a change inside the same fight', async () => {
    const m = await mount();
    m.view.openAttack('attack:longsword');

    await show(m, fight({ revision: 5, round: 3, currentCombatantId: 'g' }));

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
