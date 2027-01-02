import { Code, ConnectError } from '@connectrpc/connect';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { By } from '@angular/platform-browser';
import { onTestFinished } from 'vitest';

import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import {
  CombatantKind,
  CombatantSide,
  CombatantState,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { MasterRule } from '../../../../../gen/meurpg/play/v1/rule_warning_pb';
import { answerWarnings, warningError } from '../../../../shared/rule-warning/rule-warning-testing';
import { combatant, encounter, spellZone } from '../../../../core/combat/combat-testing';
import { CombatMap } from '../../../../shared/combat-map/combat-map';
import { settle, stubScrollIntoView } from '../../../../../test-settle';
import { ZoneMoveSheet, type ZoneMoveSheetData } from './zone-move-sheet';
import { watchStanding } from '../../../../shared/sheet/turn-standing-testing';

const plain = (t: string | null | undefined) =>
  (t ?? '').replace(/ /g, ' ').replace(/\s+/g, ' ').trim();

async function open(
  moveSpellZone: () => Promise<unknown>,
  mover: ZoneMoveSheetData['mover'] = 'master',
) {
  TestBed.resetTestingModule();
  const close = vi.fn();
  const apply = vi.fn();
  const next = encounter({ id: 'enc', revision: 7 });
  const move = vi.fn(async (..._args: unknown[]) => {
    await moveSpellZone();
    return next;
  });
  const data: ZoneMoveSheetData = {
    campaignId: 'c',
    encounterId: 'enc',
    zoneId: 'z1',
    mover,
    map: {
      image: { url: 'cave.png', width: 1200, height: 800 },
      mapName: 'A caverna',
      columns: 20,
      rows: 8,
      layers: null,
      fog: null,
    },
    state: {
      encounter: signal(
        encounter({
          combatants: [combatant({ id: 'bartolo', label: 'Bartolo', col: 1, row: 1 })],
          zones: [spellZone({ id: 'z1', origin: { col: 4, row: 4 } })],
        }),
      ),
      apply,
    } as never,
  };
  TestBed.configureTestingModule({
    providers: [
      { provide: CombatClient, useValue: fakeCombatClient({ moveSpellZone: move }) },
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close } },
    ],
  });
  const fixture = TestBed.createComponent(ZoneMoveSheet);
  await settle(fixture);
  const el = fixture.nativeElement as HTMLElement;
  const buttons = () => Array.from(el.querySelectorAll<HTMLButtonElement>('.foot button'));
  const byText = (t: string) => buttons().find((b) => plain(b.textContent).includes(t))!;
  const pick = async (col: number, row: number) => {
    fixture.debugElement.query(By.directive(CombatMap)).triggerEventHandler('choose', { col, row });
    await settle(fixture);
  };
  return { fixture, el, close, apply, move, next, buttons, byText, pick };
}

async function openList(
  opts: {
    mover?: ZoneMoveSheetData['mover'];
    combatants?: ReturnType<typeof combatant>[];
    zone?: Parameters<typeof spellZone>[0];
    answer?: () => Promise<unknown>;
  } = {},
) {
  TestBed.resetTestingModule();
  const close = vi.fn();
  const move = vi.fn(async (..._args: unknown[]) => {
    await opts.answer?.();
    return encounter({ id: 'enc', revision: 7 });
  });
  const combatants = opts.combatants ?? [
    combatant({ id: 'g1', label: 'Goblin 1', kind: CombatantKind.NPC, state: CombatantState.HURT }),
    combatant({ id: 'g2', label: 'Goblin 2', kind: CombatantKind.NPC }),
    combatant({ id: 'g3', label: 'Goblin 3', kind: CombatantKind.NPC, hidden: true }),
    combatant({ id: 'g4', label: 'Goblin 4', kind: CombatantKind.NPC, defeated: true }),
    combatant({ id: 'bartolo', label: 'Bartolo', kind: CombatantKind.PLAYER }),
  ];
  const zone = spellZone(opts.zone ?? { id: 'z1', occupantIds: ['g1'] });
  const state = signal(encounter({ combatants, zones: [zone] }));
  TestBed.configureTestingModule({
    providers: [
      { provide: CombatClient, useValue: fakeCombatClient({ moveSpellZone: move }) },
      {
        provide: MAT_DIALOG_DATA,
        useValue: {
          campaignId: 'c',
          encounterId: 'enc',
          zoneId: 'z1',
          mover: opts.mover ?? 'player',
          map: null,
          state: { encounter: state, apply: vi.fn() },
        },
      },
      { provide: MatDialogRef, useValue: { close } },
    ],
  });
  const fixture = TestBed.createComponent(ZoneMoveSheet);
  await settle(fixture);
  const el = fixture.nativeElement as HTMLElement;
  document.body.replaceChildren(el);
  onTestFinished(() => document.body.replaceChildren());
  const names = () => [...el.querySelectorAll('.target__name')].map((n) => plain(n.textContent));
  const boxes = () => [...el.querySelectorAll<HTMLInputElement>('.target input')];
  const status = () => plain(el.querySelector('.status[role="status"]')?.textContent);
  const confirm = () => el.querySelector<HTMLButtonElement>('.foot button')!;
  const tap = async (i: number) => {
    boxes()[i].click();
    await settle(fixture);
  };
  return { fixture, el, close, move, state, names, boxes, status, confirm, tap };
}

describe('ZoneMoveSheet without a map', () => {
  it('lists who is standing and seen, with those inside marked, in the words of the board', async () => {
    const s = await openList();
    expect(s.el.querySelector('[role="application"]')).toBeNull();
    expect(plain(s.el.querySelector('.frame__sub')?.textContent)).toBe(
      'Até 18 m do ponto atual. Gasta a ação de Bartolo.',
    );
    expect(plain(s.el.querySelector('.cap')?.textContent)).toBe(
      'Quem fica na nova área? Marque todos.',
    );
    expect(plain(s.el.querySelector('.body')?.textContent)).toContain(
      'O mestre confere quem está na área.',
    );
    // A player's encounter carries no hidden creature; the list draws what it is sent.
    expect(s.names()).toEqual(['Goblin 1', 'Goblin 2', 'Goblin 3', 'Bartolo (você)']);
    expect(s.boxes().map((b) => b.checked)).toEqual([true, false, false, false]);
    expect(plain(s.el.textContent)).toContain('Jogador');
    expect(plain(s.confirm().textContent)).toBe('Mover o raio');
  });

  it('says what the move does for none, one and several, with the button never off', async () => {
    const s = await openList();
    expect(s.status()).toBe(
      '1 criatura na nova área. Faz o teste na primeira vez que estiver ali num turno.',
    );
    await s.tap(1);
    expect(s.status()).toBe(
      '2 criaturas na nova área. Fazem o teste na primeira vez que estiverem ali num turno.',
    );
    await s.tap(0);
    await s.tap(1);
    expect(s.status()).toBe('Ninguém na nova área.');
    expect(s.confirm().getAttribute('aria-disabled')).toBeNull();
    s.confirm().click();
    await settle(s.fixture);
    expect(s.move).toHaveBeenCalledWith('c', 'enc', 'z1', []);
    expect(s.close).toHaveBeenCalledWith(true);
  });

  it('says the word of a player at 0 hit points and lists the other side first', async () => {
    const s = await openList({
      combatants: [
        combatant({
          id: 'bartolo',
          label: 'Bartolo',
          kind: CombatantKind.PLAYER,
          side: CombatantSide.PARTY,
        }),
        combatant({
          id: 'brisa',
          label: 'Brisa',
          kind: CombatantKind.PLAYER,
          side: CombatantSide.PARTY,
          state: CombatantState.DOWN,
        }),
        combatant({
          id: 'g1',
          label: 'Goblin 1',
          kind: CombatantKind.NPC,
          side: CombatantSide.ENEMY,
        }),
      ],
    });
    expect(s.names()).toEqual(['Goblin 1', 'Bartolo (você)', 'Brisa']);
    expect(plain(s.el.textContent)).toContain('Caída');
  });

  it('leaves hidden creatures out for the master acting for a player character', async () => {
    const s = await openList({ mover: 'actFor' });
    expect(s.names()).toEqual(['Goblin 1', 'Goblin 2', 'Bartolo']);
    s.confirm().click();
    await settle(s.fixture);
    expect(s.move.mock.calls[0]).toEqual(['c', 'enc', 'z1', ['g1'], true, undefined]);
  });

  it('lists everyone for the master with his own NPC', async () => {
    const s = await openList({
      mover: 'actFor',
      combatants: [
        combatant({ id: 'bartolo', label: 'Cultista', kind: CombatantKind.NPC }),
        combatant({ id: 'g3', label: 'Goblin 3', kind: CombatantKind.NPC, hidden: true }),
      ],
    });
    expect(s.names()).toEqual(['Cultista', 'Goblin 3']);
  });

  it('does not let a spared creature be marked, and words another spell in general', async () => {
    const s = await openList({
      zone: {
        id: 'z1',
        spellKey: 'spell:table',
        occupantIds: ['g1', 'g2'],
        sparedIds: ['g2'],
      },
    });
    expect(s.boxes()[1].disabled).toBe(true);
    expect(s.boxes()[1].checked).toBe(false);
    expect(plain(s.confirm().textContent)).toBe('Mover a zona');
  });

  it('drops from the pick who leaves the combat meanwhile', async () => {
    const s = await openList();
    await s.tap(1);
    s.state.set(
      encounter({
        combatants: [combatant({ id: 'g2', label: 'Goblin 2', kind: CombatantKind.NPC })],
        zones: [spellZone({ id: 'z1', occupantIds: [] })],
      }),
    );
    await settle(s.fixture);
    expect(s.status()).toContain('1 criatura na nova área.');
    s.confirm().click();
    await settle(s.fixture);
    expect(s.move.mock.calls[0]).toEqual(['c', 'enc', 'z1', ['g2']]);
  });

  it('counts no hidden creature inside for the master acting for a player character', async () => {
    const s = await openList({ mover: 'actFor', zone: { id: 'z1', occupantIds: ['g1', 'g3'] } });
    expect(s.status()).toContain('1 criatura na nova área.');
    expect(plain(s.el.textContent)).not.toContain('Goblin 3');
  });

  it('asks the master once and sends the same list with the rules he confirmed', async () => {
    let refused = false;
    const s = await openList({
      mover: 'actFor',
      answer: async () => {
        if (!refused) {
          refused = true;
          throw warningError([MasterRule.ACTION_USED], [{}]);
        }
      },
    });
    answerWarnings(true);
    s.confirm().click();
    await settle(s.fixture);
    expect(s.move.mock.calls[1]).toEqual([
      'c',
      'enc',
      'z1',
      ['g1'],
      true,
      [MasterRule.ACTION_USED],
    ]);
  });

  it('says that the zone or somebody in the list is gone, and keeps the pick', async () => {
    const s = await openList({
      answer: async () => {
        throw new ConnectError('gone', Code.NotFound);
      },
    });
    s.confirm().click();
    await settle(s.fixture);
    expect(plain(s.el.querySelector('[role="alert"]')?.textContent)).toContain(
      'A zona ou alguém da lista não está mais no combate',
    );
    expect(s.status()).toContain('1 criatura');
  });

  it('keeps the pick under a refusal', async () => {
    const s = await openList({
      answer: async () => {
        throw new ConnectError('no', Code.PermissionDenied);
      },
    });
    await s.tap(1);
    s.confirm().click();
    await settle(s.fixture);
    expect(s.el.querySelector('[role="alert"]')).not.toBeNull();
    expect(s.boxes().map((b) => b.checked)).toEqual([true, true, false, false]);
    expect(s.close).not.toHaveBeenCalled();
  });

  it('says a zone that is gone and keeps only "Cancelar"', async () => {
    const s = await openList();
    s.state.set(encounter({ combatants: [], zones: [] }));
    await settle(s.fixture);
    expect(plain(s.el.textContent)).toContain('Essa zona não existe mais. A tela foi atualizada.');
    expect([...s.el.querySelectorAll('.foot button')].map((b) => plain(b.textContent))).toEqual([
      'Cancelar',
    ]);
    expect(document.activeElement).toBe(s.el.querySelector('.gone[role="alert"]'));
  });
});

describe('ZoneMoveSheet', () => {
  it('is named for the zone and has exactly one filled button, "Mover a zona", and "Cancelar"', async () => {
    const { el, buttons, byText } = await open(async () => undefined);
    expect(plain(el.querySelector('h2')?.textContent)).toBe('Mover o Raio Lunar');
    expect(buttons().filter((b) => b.className.includes('mat-mdc-unelevated-button'))).toHaveLength(
      1,
    );
    expect(byText('Mover a zona')).toBeTruthy();
    expect(byText('Cancelar')).toBeTruthy();
  });

  it('says the master spends no action and a player spends the caster action', async () => {
    const master = await open(async () => undefined, 'master');
    expect(plain(master.el.querySelector('.frame__sub')?.textContent)).toContain(
      'Sem limite de alcance',
    );
    // the keys are in the map's description, not in the words on the screen
    expect(plain(master.el.querySelector('.frame__sub')?.textContent)).not.toContain('setas');
    const player = await open(async () => undefined, 'player');
    expect(plain(player.el.querySelector('.frame__sub')?.textContent)).toContain(
      'Gasta a ação de Bartolo',
    );
    expect(plain(player.el.querySelector('.frame__sub')?.textContent)).toContain('Até 18 m');
    expect(player.el.querySelector('.hint')?.classList).toContain('mr-visually-hidden');
  });

  it('keeps the confirm off until a square other than the current one is picked', async () => {
    const { byText, pick, move } = await open(async () => undefined);
    expect(byText('Mover a zona').getAttribute('aria-disabled')).toBe('true');
    await pick(4, 4);
    expect(byText('Mover a zona').classList.contains('mr-button--off')).toBe(true);
    expect(byText('Mover a zona').getAttribute('aria-disabled')).toBe('true');
    await pick(8, 4);
    expect(byText('Mover a zona').classList.contains('mr-button--off')).toBe(false);
    expect(byText('Mover a zona').getAttribute('aria-disabled')).toBeNull();
    expect(move).not.toHaveBeenCalled();
  });

  it('shows the distance and the squares of the picked square', async () => {
    const { el, pick } = await open(async () => undefined);
    await pick(7, 4);
    expect(plain(el.querySelector('.summary')?.textContent)).toContain('4,5 m · 3 quadrados');
  });

  it('brings a new summary into view, from a live region that was there before the pick', async () => {
    const scroll = stubScrollIntoView();
    const { el, pick } = await open(async () => undefined);
    const region = el.querySelector('app-move-summary [role="status"]');
    expect(region).not.toBeNull();
    expect(scroll).not.toHaveBeenCalled();
    await pick(7, 4);
    expect(plain(region!.textContent)).toContain('4,5 m · 3 quadrados');
    expect(scroll).toHaveBeenCalledWith({ block: 'nearest' });
  });

  it('moves the zone with its id and the square, applies the combat and closes', async () => {
    const { byText, pick, move, apply, close, next, fixture } = await open(async () => undefined);
    await pick(8, 4);
    byText('Mover a zona').click();
    await settle(fixture);
    expect(move).toHaveBeenCalledWith('c', 'enc', 'z1', { col: 8, row: 4 });
    expect(apply).toHaveBeenCalledWith(next);
    expect(close).toHaveBeenCalledWith(true);
  });

  it('says the refusal in the words of the move and stays open', async () => {
    const { el, byText, pick, close, fixture } = await open(async () => {
      throw new ConnectError('gone', Code.NotFound);
    });
    await pick(8, 4);
    byText('Mover a zona').click();
    await settle(fixture);
    expect(plain(el.querySelector('[role="alert"]')?.textContent)).toContain('não existe mais');
    expect(close).not.toHaveBeenCalled();
  });

  it('keeps the confirm off for a player beyond the range, and says why', async () => {
    const { el, byText, pick, move } = await open(async () => undefined, 'player');
    await pick(19, 4);
    expect(plain(el.querySelector('[role="alert"]')?.textContent)).toContain('Longe demais');
    expect(byText('Mover a zona').classList.contains('mr-button--off')).toBe(true);
    byText('Mover a zona').click();
    expect(move).not.toHaveBeenCalled();
  });

  it('sends the player move with no field of the master', async () => {
    const { byText, pick, move, fixture } = await open(async () => undefined, 'player');
    await pick(8, 4);
    byText('Mover a zona').click();
    await settle(fixture);
    expect(move.mock.calls[0]).toEqual(['c', 'enc', 'z1', { col: 8, row: 4 }]);
  });

  it('acting for the caster says the action it spends and sends by_caster', async () => {
    const { el, byText, pick, move, fixture } = await open(async () => undefined, 'actFor');
    expect(plain(el.querySelector('.frame__sub')?.textContent)).toBe(
      'Até 18 m do ponto atual. Gasta a ação de Bartolo.',
    );
    await pick(8, 4);
    byText('Mover a zona').click();
    await settle(fixture);
    expect(move.mock.calls[0]).toEqual(['c', 'enc', 'z1', { col: 8, row: 4 }, true, undefined]);
  });

  it('acting for the caster lets a square past the range be asked for, with no range line', async () => {
    const { el, byText, pick } = await open(async () => undefined, 'actFor');
    await pick(19, 4);
    expect(el.querySelector('[role="alert"]')).toBeNull();
    expect(plain(el.querySelector('.summary')?.textContent)).not.toContain('alcance');
    expect(byText('Mover a zona').classList.contains('mr-button--off')).toBe(false);
  });

  const past = () => warningError([MasterRule.SPELL_RANGE], [{ missingFt: 15 }]);

  it('asks the master once and sends again with the rules he confirmed', async () => {
    let refused = false;
    const { byText, pick, move, close, fixture } = await open(async () => {
      if (!refused) {
        refused = true;
        throw past();
      }
    }, 'actFor');
    const { open: dialog } = answerWarnings(true);
    await pick(19, 4);
    byText('Mover a zona').click();
    await settle(fixture);
    expect(dialog).toHaveBeenCalledTimes(1);
    expect(move.mock.calls[1]).toEqual([
      'c',
      'enc',
      'z1',
      { col: 19, row: 4 },
      true,
      [MasterRule.SPELL_RANGE],
    ]);
    expect(close).toHaveBeenCalledWith(true);
  });

  it('sends nothing more and stays open when the master cancels the warning', async () => {
    const { el, byText, pick, move, close, apply, fixture } = await open(async () => {
      throw past();
    }, 'actFor');
    answerWarnings(false);
    await pick(19, 4);
    byText('Mover a zona').click();
    await settle(fixture);
    expect(move).toHaveBeenCalledTimes(1);
    expect(apply).not.toHaveBeenCalled();
    expect(close).not.toHaveBeenCalled();
    expect(el.querySelector('[role="alert"]')).toBeNull();
  });

  it('cancels without a call', async () => {
    const { byText, close, move } = await open(async () => undefined);
    byText('Cancelar').click();
    expect(close).toHaveBeenCalledWith(false);
    expect(move).not.toHaveBeenCalled();
  });
});

describe('ZoneMoveSheet: what it tells the turn', () => {
  it('is unsent, then waiting for its answer', async () => {
    const standing = watchStanding();
    const s = await openList({ answer: () => new Promise(() => undefined) });
    expect(standing()).toBe('unsent');
    s.confirm().click();
    expect(standing()).toBe('waits');
  });
});
