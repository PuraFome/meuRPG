import { TestBed } from '@angular/core/testing';
import { MatBottomSheet } from '@angular/material/bottom-sheet';
import { MAT_DIALOG_DATA, MatDialog, MatDialogRef } from '@angular/material/dialog';
import { provideRouter } from '@angular/router';
import { create } from '@bufbuild/protobuf';
import { TurnOptionsSchema } from '../../../../gen/meurpg/rules/v1/rules_pb';

import {
  DeathSaveVisibility,
  DiceMode,
  DicePreference,
} from '../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  CombatantKind,
  CombatantSide,
  EncounterMode,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { TableRulesClient } from '../../../core/campaigns/table-rules';
import { CombatClient } from '../../../core/combat/combat-client';
import { CombatState } from '../../../core/combat/combat-state';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { CreaturesClient } from '../../../core/creatures/creatures-client';
import { raven } from '../../../core/creatures/creatures-testing';
import { MapState } from '../../../core/maps/map-state';
import { MapsClient } from '../../../core/maps/maps-client';
import { RosterClient } from '../../../core/maps/roster-client';
import { SpellCatalog } from '../../../core/combat/spell-catalog';
import { CombatView } from './combat-view';
import { nextTurn } from '../../../../test-settle';
import { anyCallCombatClient } from '../../../core/combat/combat-client-testing';
import { SpendSheet, type SpendSheetData } from './theatre/spend-sheet';

// With --coverage test-setup.ts only hooks the first file of a worker, so the stubbed globals this file leaves on would
// reach the next file (a real setTimeout never fires on a fake clock).
afterEach(() => {
  vi.unstubAllGlobals();
});

// Who stands beside whom, as the combat screen of a combat without a map carries it (RN-25): from the movement spent to the
// sentence under "Movimento", and from the order's menu to the editor.

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();
const hero = combatant({
  id: 't',
  label: 'Dorn',
  kind: CombatantKind.PLAYER,
  side: CombatantSide.PARTY,
  characterId: 'dorn-c',
  initiative: 15,
  hitPointsCurrent: 40,
  hitPointsMax: 40,
  movementLeftFt: 30,
  movementLeftDft: 300,
  mine: true,
  placed: false,
});
const wolf = combatant({
  id: 'w',
  label: 'Lobo 1',
  kind: CombatantKind.CREATURE,
  monsterKey: 'monster:wolf',
  initiative: 12,
  side: CombatantSide.PARTY,
  hitPointsCurrent: 11,
  hitPointsMax: 11,
  movementLeftFt: 30,
  movementLeftDft: 300,
  speedFt: 30,
  speedDft: 300,
  controlledByMe: true,
  placed: false,
});
const orc = combatant({
  id: 'o',
  label: 'Orc',
  initiative: 10,
  hitPointsCurrent: 15,
  hitPointsMax: 15,
  placed: false,
});

function setup(opts: { master: boolean; current: string; data?: { combatantId: string } }) {
  TestBed.resetTestingModule();
  // A phone: no query matches, so the master has the tabbed layout.
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: false,
    media: query,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    addListener: () => undefined,
    removeListener: () => undefined,
  }));
  const state = new CombatState();
  const table = (revision: number) =>
    encounter({
      mode: EncounterMode.THEATRE,
      mapId: '',
      gridColumns: 0,
      gridRows: 0,
      currentCombatantId: opts.current,
      combatants: [hero, wolf, orc],
      revision,
    });
  state.apply(table(1));
  const api = anyCallCombatClient((name) => {
    switch (name) {
      case 'spendMovement':
        return async () => ({ encounter: table(2), movementLeftDft: 250, leftIds: ['o'] });
      case 'log':
        return async () => ({ rounds: [], undoableEventId: '' });
      case 'turnOptions':
        return async () => ({
          options: create(TurnOptionsSchema, {}),
          attackTargets: [],
          spellTargets: [],
          pendingDamages: [],
        });
      default:
        return async () => ({});
    }
  });
  const data: SpendSheetData = {
    campaignId: 'c',
    encounterId: 'enc',
    combatantId: opts.data?.combatantId ?? '',
    state,
  };
  TestBed.configureTestingModule({
    providers: [
      provideRouter([]),
      { provide: CombatClient, useValue: api },
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close: () => undefined } },
      { provide: RosterClient, useValue: { list: async () => [] } },
      { provide: MapsClient, useValue: { layers: async () => ({}) } },
      { provide: SpellCatalog, useValue: { details: async () => null } },
      {
        provide: CreaturesClient,
        useValue: {
          list: async () => [],
          statBlock: async () => raven(),
          summonOptions: async () => [],
        },
      },
      {
        provide: TableRulesClient,
        useValue: {
          get: async () => ({ saved: { deathSaves: DeathSaveVisibility.VISIBLE_TO_ALL } }),
        },
      },
      {
        provide: MatDialog,
        useValue: { open: () => ({ afterClosed: () => ({ subscribe: () => undefined }) }) },
      },
      {
        provide: MatBottomSheet,
        useValue: { open: () => ({ afterDismissed: () => ({ subscribe: () => undefined }) }) },
      },
    ],
  });
  const fixture = TestBed.createComponent(CombatView);
  fixture.componentRef.setInput('campaignId', 'c');
  fixture.componentRef.setInput('isMaster', opts.master);
  fixture.componentRef.setInput('state', state);
  fixture.componentRef.setInput('mapState', new MapState(async () => ({}) as never));
  fixture.componentRef.setInput('diceMode', DiceMode.PLAYERS_CHOOSE);
  fixture.componentRef.setInput('dicePreference', DicePreference.APP);
  const el = fixture.nativeElement as HTMLElement;
  document.body.appendChild(el);
  fixture.detectChanges();
  const settle = async () => {
    await fixture.whenStable();
    await nextTurn();
    await fixture.whenStable();
    fixture.detectChanges();
  };
  return { fixture, el, state, settle };
}

afterEach(() => document.body.replaceChildren());

describe('CombatView without a map: the sentence under "Movimento"', () => {
  async function spendIn(combatantId: string) {
    const s = setup({ master: false, current: combatantId, data: { combatantId } });
    await s.settle();
    const sheet = TestBed.createComponent(SpendSheet);
    sheet.detectChanges();
    Array.from((sheet.nativeElement as HTMLElement).querySelectorAll('button'))
      .find((b) => plain(b.textContent).startsWith('Gastar 1,5'))!
      .click();
    await sheet.whenStable();
    await s.settle();
    return s;
  }

  it("says it in the player's own actions, after their sheet spends", async () => {
    const s = await spendIn('t');
    expect(plain(s.el.querySelector('app-action-groups app-beside-note')?.textContent)).toContain(
      'Dorn saiu de perto de Orc.',
    );
  });

  it('says it in the block of a creature of theirs', async () => {
    const s = await spendIn('w');
    expect(plain(s.el.querySelector('app-creature-block')?.textContent)).toContain(
      'Lobo 1 saiu de perto de Orc.',
    );
  });
});

describe("CombatView without a map: the order's menu on a phone", () => {
  it('shows the "Turno" tab with the editor, and does not keep the request', async () => {
    const s = setup({ master: true, current: 'o' });
    await s.settle();
    const tab = (name: string) =>
      Array.from(s.el.querySelectorAll<HTMLElement>('[role="tab"]')).find((t) =>
        plain(t.textContent).includes(name),
      )!;
    tab('Ordem').click();
    await s.settle();
    s.el.querySelector<HTMLButtonElement>('li[data-combatant="t"] [aria-expanded]')!.click();
    await s.settle();
    s.el.querySelector<HTMLButtonElement>('button[aria-label="Mais ações para Dorn"]')!.click();
    await s.settle();
    Array.from(document.querySelectorAll<HTMLElement>('[role="menuitem"]'))
      .find((i) => plain(i.textContent).includes('Cobertura e quem está junto'))!
      .click();
    await s.settle();
    expect(tab('Turno').getAttribute('aria-selected')).toBe('true');
    expect(plain(s.el.querySelector('app-where-editor h3')?.textContent)).toBe('Dorn');
    const view = s.fixture.componentInstance as unknown as { coverRequest(): unknown };
    expect(view.coverRequest()).toBeNull();
  });
});
