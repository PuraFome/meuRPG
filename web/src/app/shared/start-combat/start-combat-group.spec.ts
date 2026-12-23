import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { provideRouter } from '@angular/router';
import { Code, ConnectError } from '@connectrpc/connect';

import { DiceMode, DicePreference } from '../../../gen/meurpg/campaigns/v1/campaigns_pb';
import { CharacterKind } from '../../../gen/meurpg/characters/v1/characters_pb';
import {
  EncounterBlockedReason,
  EncounterBlockedSchema,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { CampaignsService } from '../../core/campaigns/campaigns.service';
import { TableRulesClient } from '../../core/campaigns/table-rules';
import { CombatClient } from '../../core/combat/combat-client';
import { fakeCombatClient } from '../../core/combat/combat-client-testing';
import { type JoinSpec } from '../../core/combat/combat-client-types';
import { combatant, encounter } from '../../core/combat/combat-testing';
import { CreaturesClient } from '../../core/creatures/creatures-client';
import { FakeCreaturesClient } from '../../core/creatures/creatures-testing';
import { GOBLIN } from '../../core/encounters/encounters-testing';
import { type RosterEntry, RosterClient } from '../../core/maps/roster-client';
import { nextTurn } from '../../../test-settle';
import { CreaturePick } from '../creature-pick/creature-pick';
import { StartCombatDialog, type StartCombatData } from './start-combat-dialog';

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

const player = (id: string, name: string, over: Partial<RosterEntry> = {}): RosterEntry => ({
  id,
  name,
  kind: CharacterKind.PLAYER,
  playerUserId: 'u-' + id,
  classSummary: 'Guerreiro 3',
  raceName: 'Humano',
  playerName: 'Jogador',
  portraitImageId: '',
  reserved: false,
  ...over,
});

const TAMSIN = player('p-tamsin', 'Tamsin');
const ORRIN = player('p-orrin', 'Orrin');
const GUARD = player('n-guard', 'Guarda', { kind: CharacterKind.MINION, playerUserId: '' });

const refused = (reason: EncounterBlockedReason) =>
  new ConnectError('refused', Code.FailedPrecondition, undefined, [
    { desc: EncounterBlockedSchema, value: { reason } },
  ]);

interface Fake {
  roster: () => Promise<RosterEntry[]>;
  inFight: string[];
  adds: { specs: JoinSpec[]; key: string }[];
  monsters: string[];
  addFails: unknown[];
  monsterFails: unknown[];
}

async function setup(over: Partial<Fake> = {}, data: Partial<StartCombatData> = {}) {
  const fake: Fake = {
    roster: async () => [TAMSIN, ORRIN, GUARD],
    inFight: [],
    adds: [],
    monsters: [],
    addFails: [],
    monsterFails: [],
    ...over,
  };
  const close = vi.fn();
  const current = () =>
    encounter({
      id: 'enc-1',
      combatants: fake.inFight.map((id) =>
        combatant({ id: 'c-' + id, label: id, characterId: id }),
      ),
    });
  TestBed.configureTestingModule({
    providers: [
      provideRouter([]),
      {
        provide: MAT_DIALOG_DATA,
        useValue: {
          campaignId: 'camp-1',
          mode: 'add',
          map: null,
          encounterId: 'enc-1',
          existing: 2,
          inFight: [...fake.inFight],
          ...data,
        } satisfies StartCombatData,
      },
      { provide: MatDialogRef, useValue: { close } },
      { provide: CreaturesClient, useValue: new FakeCreaturesClient() },
      { provide: RosterClient, useValue: { list: () => fake.roster() } },
      {
        provide: CampaignsService,
        useValue: {
          listMembers: async () => ({ members: [] }),
          getCampaign: async () => ({
            campaign: { diceMode: DiceMode.PLAYERS_CHOOSE, dicePreference: DicePreference.APP },
          }),
        },
      },
      { provide: TableRulesClient, useValue: { get: async () => ({ saved: {} }) } },
      {
        provide: CombatClient,
        useValue: fakeCombatClient({
          get: async () => current(),
          add: async (_c: string, _e: string, specs: JoinSpec[], key: string) => {
            fake.adds.push({ specs, key });
            const fail = fake.addFails.shift();
            if (fail) {
              throw fail;
            }
            fake.inFight = [...fake.inFight, ...specs.map((s) => s.characterId)];
            return current();
          },
          addMonsters: async (_c: string, _e: string, _a: unknown, key: string) => {
            fake.monsters.push(key);
            const fail = fake.monsterFails.shift();
            if (fail) {
              throw fail;
            }
            return { encounter: current(), combatantIds: [] };
          },
        }),
      },
    ],
  });
  const fixture = TestBed.createComponent(StartCombatDialog);
  const settle = async () => {
    for (let i = 0; i < 4; i++) {
      fixture.detectChanges();
      await nextTurn();
      await fixture.whenStable();
    }
    fixture.detectChanges();
  };
  await settle();
  const el = fixture.nativeElement as HTMLElement;
  const text = () => plain(el.textContent);
  const go = () => el.querySelector<HTMLButtonElement>('.dlg__go')!;
  const rows = () =>
    Array.from(el.querySelectorAll('app-player-row .name')).map((n) => plain(n.textContent));
  const boxes = () =>
    Array.from(el.querySelectorAll<HTMLInputElement>('app-player-row input[type="checkbox"]'));
  const check = async (name: string) => {
    boxes()[rows().indexOf(name)].click();
    await settle();
  };
  const press = async () => {
    go().click();
    await settle();
  };
  const cmp = fixture.componentInstance as unknown as { setCount(id: string, n: number): void };
  const count = async (id: string, n: number) => {
    cmp.setCount(id, n);
    await settle();
  };
  const goblins = async (n: number) => {
    const pick = fixture.debugElement.query(By.directive(CreaturePick))
      .componentInstance as CreaturePick;
    for (let i = 0; i < n; i++) {
      pick.picked.emit(GOBLIN);
    }
    await settle();
  };
  const groupCount = () => el.querySelector('#group-title ~ .sec__count');
  const footError = () => plain(el.querySelector('.dlg__error')?.textContent);
  return {
    el,
    fake,
    close,
    text,
    go,
    rows,
    boxes,
    check,
    press,
    count,
    goblins,
    settle,
    groupCount,
    footError,
  };
}

describe('"Adicionar combatentes": the group', () => {
  it('puts "Grupo" first, with nobody checked, the new lead and the count', async () => {
    const d = await setup();
    expect(d.el.querySelector('.dlg__body > section h3')?.textContent).toBe('Grupo');
    expect(d.rows()).toEqual(['Tamsin', 'Orrin']);
    expect(d.boxes().map((b) => b.checked)).toEqual([false, false]);
    expect(d.text()).toContain(
      'Quem entra agora rola a iniciativa e age quando chegar a sua vez. A vez de agora não muda.',
    );
    expect(plain(d.groupCount()?.textContent)).toBe('0 de 2 entra no combate');
    await d.check('Tamsin');
    expect(plain(d.groupCount()?.textContent)).toBe('1 de 2 entra no combate');
    await d.check('Orrin');
    expect(plain(d.groupCount()?.textContent)).toBe('2 de 2 entram no combate');
  });

  it('leaves out the characters already in the fight', async () => {
    const d = await setup({ inFight: ['p-orrin'] });
    expect(d.rows()).toEqual(['Tamsin']);
    expect(plain(d.groupCount()?.textContent)).toBe('0 de 1 entra no combate');
  });

  it('lists a reserved character with no checkbox to mark, and does not count it', async () => {
    const d = await setup({
      roster: async () => [TAMSIN, player('p-vesna', 'Vesna', { reserved: true })],
    });
    expect(d.rows()).toEqual(['Tamsin', 'Vesna']);
    expect(d.boxes().map((b) => b.disabled)).toEqual([false, true]);
    expect(d.text()).toContain('Reservado: ainda sem jogador');
    expect(plain(d.groupCount()?.textContent)).toBe('0 de 1 entra no combate');
  });

  it('says so when nobody of the group can come in', async () => {
    const d = await setup({ inFight: ['p-tamsin', 'p-orrin'] });
    expect(d.text()).toContain('Nenhum personagem do grupo para entrar.');
    expect(plain(d.groupCount()?.textContent)).toBe('');
  });

  it('says "Carregando..." and holds the button while the list is read', async () => {
    const d = await setup({ roster: () => new Promise<RosterEntry[]>(() => undefined) });
    expect(d.el.querySelector('[role="status"]')?.textContent).toContain('Carregando...');
    expect(plain(d.groupCount()?.textContent)).toBe('');
    expect(d.go().getAttribute('aria-disabled')).toBe('true');
    expect(d.text()).toContain('Carregando quem pode lutar.');
  });

  it('says the list failed', async () => {
    const d = await setup({ roster: () => Promise.reject(new Error('down')) });
    expect(d.el.querySelector('[role="alert"]')?.textContent).toContain(
      'Não foi possível carregar o grupo.',
    );
  });
});

describe('"Adicionar combatentes": the button says who comes in', () => {
  it('is the dashed "Adicionar" with its reason while nothing is chosen', async () => {
    const d = await setup();
    expect(plain(d.go().textContent)).toBe('Adicionar');
    expect(d.go().classList).toContain('dlg__go--off');
    const why = d.go().getAttribute('aria-describedby')!;
    expect(plain(d.el.querySelector('#' + why)?.textContent)).toBe('Escolha quem entra.');
  });

  it('counts characters alone, and combatants once an NPC or a creature is in', async () => {
    const d = await setup();
    await d.check('Tamsin');
    expect(plain(d.go().textContent)).toBe('Adicionar 1 personagem');
    expect(d.go().classList).not.toContain('dlg__go--off');
    await d.check('Orrin');
    expect(plain(d.go().textContent)).toBe('Adicionar 2 personagens');
    await d.check('Orrin');
    await d.goblins(2);
    expect(plain(d.go().textContent)).toBe('Adicionar 3 combatentes');
  });

  it('says "1 combatente" for one NPC alone', async () => {
    const d = await setup();
    await d.count('n-guard', 1);
    expect(plain(d.go().textContent)).toBe('Adicionar 1 combatente');
  });

  it('counts the checked characters in the limit of 40', async () => {
    const d = await setup({}, { existing: 39 });
    await d.check('Tamsin');
    expect(d.go().classList).not.toContain('dlg__go--off');
    await d.check('Orrin');
    expect(d.text()).toContain('Um combate tem no máximo 40 combatentes.');
  });
});

describe('"Adicionar combatentes": sending', () => {
  it('sends the characters in the same call as the NPCs', async () => {
    const d = await setup();
    await d.check('Tamsin');
    await d.count('n-guard', 1);
    await d.press();
    expect(d.fake.adds.map((a) => a.specs)).toEqual([
      [{ characterId: 'p-tamsin' }, { characterId: 'n-guard', count: 1, hidden: true }],
    ]);
    expect(d.close).toHaveBeenCalled();
  });

  it('names who is already in the fight, reads the group again and keeps the rest', async () => {
    const d = await setup();
    await d.check('Tamsin');
    await d.check('Orrin');
    d.fake.addFails = [refused(EncounterBlockedReason.CHARACTER_ALREADY_IN_FIGHT)];
    d.fake.inFight = ['p-tamsin'];
    await d.press();
    expect(d.footError()).toContain('Tamsin já está no combate. Nada foi mudado.');
    expect(d.el.querySelector('.dlg__error')?.getAttribute('role')).toBe('alert');
    expect(d.close).not.toHaveBeenCalled();
    expect(d.rows()).toEqual(['Orrin']);
    expect(d.boxes().map((b) => b.checked)).toEqual([true]);
    expect(plain(d.go().textContent)).toBe('Adicionar 1 personagem');
  });

  it('names several, with the verb in the plural', async () => {
    const d = await setup();
    await d.check('Tamsin');
    await d.check('Orrin');
    d.fake.addFails = [refused(EncounterBlockedReason.CHARACTER_ALREADY_IN_FIGHT)];
    d.fake.inFight = ['p-tamsin', 'p-orrin'];
    await d.press();
    expect(d.footError()).toContain('Tamsin e Orrin já estão no combate. Nada foi mudado.');
  });

  it("keeps the table's sentence when nobody can be named", async () => {
    const d = await setup();
    await d.check('Tamsin');
    d.fake.addFails = [refused(EncounterBlockedReason.CHARACTER_ALREADY_IN_FIGHT)];
    await d.press();
    expect(d.footError()).toContain('Este personagem já está no combate. Nada foi mudado.');
  });

  it('after a lost answer retries the same call with the same key', async () => {
    const d = await setup();
    await d.check('Tamsin');
    d.fake.addFails = [new ConnectError('lost', Code.Unavailable)];
    await d.press();
    await d.press();
    expect(d.fake.adds).toHaveLength(2);
    expect(d.fake.adds[1]).toEqual(d.fake.adds[0]);
    expect(d.close).toHaveBeenCalled();
  });

  for (const [what, failure] of [
    ['refused', refused(EncounterBlockedReason.CANNOT_ACT)],
    ['lost', new ConnectError('lost', Code.Unavailable)],
  ] as const) {
    it(`never sends twice who already entered when a later call is ${what}`, async () => {
      const d = await setup();
      await d.check('Tamsin');
      await d.count('n-guard', 1);
      await d.goblins(2);
      d.fake.monsterFails = [failure];
      await d.press();
      expect(d.close).not.toHaveBeenCalled();
      expect(d.rows()).toEqual(['Orrin']);
      expect(plain(d.go().textContent)).toBe('Adicionar 2 combatentes');
      await d.press();
      expect(d.fake.adds).toHaveLength(1);
      expect(d.fake.monsters).toHaveLength(2);
      expect(d.fake.monsters[1]).toBe(d.fake.monsters[0]);
      expect(d.close).toHaveBeenCalled();
    });
  }
});

describe('"Iniciar combate" keeps its group as it was', () => {
  it('comes after the name, pre-checked, with its own count, lead and button', async () => {
    const d = await setup({}, { mode: 'start', existing: undefined, inFight: undefined });
    const headings = Array.from(d.el.querySelectorAll('.dlg__body h3')).map((h) =>
      plain(h.textContent),
    );
    expect(headings.slice(0, 2)).toEqual(['Como este combate é jogado', 'Grupo']);
    expect(d.boxes().map((b) => b.checked)).toEqual([true, true]);
    expect(plain(d.groupCount()?.textContent)).toBe('2 de 2 no combate');
    expect(d.text()).toContain('Escolha quem luta e o app pede a iniciativa de todos.');
    expect(plain(d.go().textContent)).toBe('Iniciar combate');
  });
});
