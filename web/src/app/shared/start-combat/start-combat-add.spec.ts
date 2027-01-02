import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { provideRouter } from '@angular/router';

import { DiceMode, DicePreference } from '../../../gen/meurpg/campaigns/v1/campaigns_pb';
import { CombatantSide } from '../../../gen/meurpg/play/v1/combat_pb';
import { CharacterKind } from '../../../gen/meurpg/characters/v1/characters_pb';
import { CampaignsService } from '../../core/campaigns/campaigns.service';
import { TableRulesClient } from '../../core/campaigns/table-rules';
import { CombatClient } from '../../core/combat/combat-client';
import { encounter } from '../../core/combat/combat-testing';
import { CreaturesClient } from '../../core/creatures/creatures-client';
import { FakeCreaturesClient, flat } from '../../core/creatures/creatures-testing';
import { BANDIT, GOBLIN } from '../../core/encounters/encounters-testing';
import { RosterClient } from '../../core/maps/roster-client';
import { CreaturePick } from '../creature-pick/creature-pick';
import { StartCombatDialog, type StartCombatData } from './start-combat-dialog';
import { nextTurn } from '../../../test-settle';
import { fakeCombatClient } from '../../core/combat/combat-client-testing';
import { kindRows, press } from './start-combat-testing';

interface AddMonstersCall {
  creatureKey: string;
  count: number;
  hp: string;
  hidden: boolean;
  key: string;
}

/** "Adicionar combatente" during a combat also adds the monsters picked from the bestiary (AddMonsters). */
describe('StartCombatDialog: monsters picked in add mode', () => {
  let adds: { specs: { characterId: string }[]; key: string }[];
  let monsterCalls: AddMonstersCall[];
  let failMonsters: number;
  let close: ReturnType<typeof vi.fn>;

  async function setup() {
    adds = [];
    monsterCalls = [];
    failMonsters = 0;
    close = vi.fn();
    const data: StartCombatData = {
      campaignId: 'camp-1',
      mode: 'add',
      map: null,
      encounterId: 'enc-1',
      existing: 2,
    };
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        { provide: MAT_DIALOG_DATA, useValue: data },
        { provide: MatDialogRef, useValue: { close } },
        { provide: CreaturesClient, useValue: new FakeCreaturesClient() },
        {
          provide: RosterClient,
          useValue: {
            list: async () => [
              {
                id: 'npc-1',
                name: 'Guarda',
                kind: CharacterKind.MINION,
                playerUserId: '',
                classSummary: '',
                raceName: '',
                playerName: null,
              },
            ],
          },
        },
        {
          provide: CampaignsService,
          useValue: {
            listMembers: async () => ({ members: [] }),
            getCampaign: async () => ({
              campaign: { diceMode: DiceMode.PLAYERS_CHOOSE, dicePreference: DicePreference.APP },
            }),
          },
        },
        {
          provide: TableRulesClient,
          useValue: { get: async () => ({ saved: { combatStartsWithMap: false } }) },
        },
        {
          provide: CombatClient,
          useValue: fakeCombatClient({
            add: vi.fn(
              async (_c: string, _e: string, specs: { characterId: string }[], key: string) => {
                adds.push({ specs, key });
                return encounter({ id: 'enc-1', name: 'depois do NPC' });
              },
            ),
            addMonsters: vi.fn(
              async (
                _c: string,
                _e: string,
                add: { creatureKey: string; count: number; hp: string; hidden: boolean },
                key: string,
              ) => {
                monsterCalls.push({ ...add, key });
                if (failMonsters > 0) {
                  failMonsters--;
                  throw new Error('lost');
                }
                return {
                  encounter: encounter({ id: 'enc-1', name: 'depois dos monstros' }),
                  combatantIds: [],
                };
              },
            ),
          }),
        },
      ],
    });
    const fixture = TestBed.createComponent(StartCombatDialog);
    const settle = async () => {
      for (let i = 0; i < 6; i++) {
        fixture.detectChanges();
        await nextTurn();
        await fixture.whenStable();
      }
    };
    await settle();
    const el = fixture.nativeElement as HTMLElement;
    const pick = () =>
      fixture.debugElement.query(By.directive(CreaturePick)).componentInstance as CreaturePick;
    const cmp = fixture.componentInstance as unknown as { setCount(id: string, n: number): void };
    const go = async () => {
      el.querySelector<HTMLButtonElement>('.dlg__go')!.click();
      await settle();
    };
    return { el, settle, pick, cmp, go };
  }

  it('"Adicionar combatentes" counts the campaign NPCs and the picked creatures together', async () => {
    const { el, settle, pick, cmp } = await setup();
    const count = () => flat(el.querySelector('#npcs-title + .sec__count'));
    expect(count()).toContain('0 NPCs no combate');
    pick().picked.emit(GOBLIN);
    await settle();
    expect(count()).toContain('1 NPC no combate');
    cmp.setCount('npc-1', 2);
    await settle();
    expect(count()).toContain('3 NPCs no combate');
  });

  it('two Goblins enable "Adicionar" and call addMonsters once with count 2, never add', async () => {
    const { el, settle, pick, go } = await setup();
    expect(el.querySelector('.dlg__go--off')).not.toBeNull();
    pick().picked.emit(GOBLIN);
    pick().picked.emit(GOBLIN);
    await settle();
    expect(el.querySelector('.dlg__go--off')).toBeNull();
    await go();
    expect(adds).toHaveLength(0);
    expect(monsterCalls).toHaveLength(1);
    expect(monsterCalls[0]).toMatchObject({
      creatureKey: 'monster:goblin',
      count: 2,
      hp: 'average',
      hidden: true,
    });
    expect(close).toHaveBeenCalledWith(expect.objectContaining({ name: 'depois dos monstros' }));
  });

  it('an NPC plus a monster calls both', async () => {
    const { settle, pick, cmp, go } = await setup();
    cmp.setCount('npc-1', 1);
    pick().picked.emit(GOBLIN);
    await settle();
    await go();
    expect(adds).toHaveLength(1);
    expect(adds[0].specs).toMatchObject([{ characterId: 'npc-1', count: 1 }]);
    expect(monsterCalls).toHaveLength(1);
  });

  it('ticks "Aliado" when the word is tapped (#1683)', async () => {
    const { el, settle, cmp } = await setup();
    cmp.setCount('npc-1', 1);
    await settle();
    const word = Array.from(el.querySelectorAll<HTMLElement>('app-npc-row .ally span')).find(
      (s) => flat(s) === 'Aliado',
    )!;
    word.click();
    await settle();
    expect(el.querySelector<HTMLInputElement>('app-npc-row .ally input')!.checked).toBe(true);
  });

  it('sends an ally on the party’s side, shown, unless the master hid it again (#1683)', async () => {
    const { el, settle, pick, cmp, go } = await setup();
    cmp.setCount('npc-1', 1);
    pick().picked.emit(GOBLIN);
    await settle();
    const npcRow = () => el.querySelector('app-npc-row')!;
    const tick = async (name: string) => {
      Array.from(el.querySelectorAll<HTMLInputElement>('app-npc-row input'))
        .find((i) => i.parentElement!.textContent!.includes(`Aliado: ${name}`))!
        .click();
      await settle();
    };
    await tick('Guarda');
    expect(flat(npcRow().querySelector('.word'))).toBe('À vista no início');
    expect(flat(npcRow())).toContain('Luta do lado do grupo.');
    await tick('Guarda');
    expect(flat(npcRow().querySelector('.word'))).toBe('Escondido no início');
    await tick('Guarda');
    await tick('Goblin');
    el.querySelector<HTMLButtonElement>('[aria-label="Escondido no início: Goblin"]')!.click();
    await settle();
    await go();
    expect(adds[0].specs).toMatchObject([{ side: CombatantSide.PARTY, hidden: false }]);
    expect(monsterCalls[0]).toMatchObject({ side: CombatantSide.PARTY, hidden: true });
  });

  it('a retry after a failure reuses the key of what did not enter', async () => {
    const { settle, pick, cmp, go } = await setup();
    cmp.setCount('npc-1', 1);
    pick().picked.emit(GOBLIN);
    await settle();
    failMonsters = 1;
    await go();
    expect(close).not.toHaveBeenCalled();
    await go();
    // The NPC entered with the first try: it is not sent again.
    expect(adds).toHaveLength(1);
    expect(monsterCalls).toHaveLength(2);
    expect(monsterCalls[1].key).toBe(monsterCalls[0].key);
    expect(close).toHaveBeenCalled();
  });

  it('a picked kind has its own number and switch, and one at 0 is not added', async () => {
    const { el, settle, pick, go } = await setup();
    pick().picked.emit(GOBLIN);
    pick().picked.emit(BANDIT);
    await settle();
    await press(el, settle, 'Menos um Goblin');
    el.querySelector<HTMLButtonElement>('[aria-label="Escondido no início: Bandido"]')!.click();
    await settle();
    await go();
    expect(monsterCalls).toEqual([
      expect.objectContaining({ creatureKey: 'monster:bandit', count: 1, hidden: false }),
    ]);
  });

  it('takes up to 10 of a kind, what one call adds, however many times it is picked', async () => {
    const { el, settle, pick, go } = await setup();
    for (let i = 0; i < 10; i++) {
      pick().picked.emit(GOBLIN);
    }
    await settle();
    await press(el, settle, 'Mais um Goblin');
    pick().picked.emit(GOBLIN);
    await settle();
    expect(kindRows(el).map((r) => r.count)).toEqual(['10']);
    await go();
    expect(monsterCalls.map((c) => c.count)).toEqual([10]);
  });
});
