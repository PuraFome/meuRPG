import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { MAT_BOTTOM_SHEET_DATA, MatBottomSheetRef } from '@angular/material/bottom-sheet';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { By } from '@angular/platform-browser';
import { create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  CombatantKind,
  EncounterBlockedReason,
  EncounterBlockedSchema,
  SpellTargetsSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { ActionEconomy } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { SpellCatalog } from '../../../../core/combat/spell-catalog';
import { TeleportMap } from '../../../../shared/area-picker/teleport-map';
import { CombatMap } from '../../../../shared/combat-map/combat-map';
import { stubScreen } from '../../../../../test-phone';
import { settle } from '../../../../../test-settle';
import { CastSheet, type CastSheetData } from './cast-sheet';

const REACH_FT = 30;

const plain = (t: string | null | undefined) =>
  (t ?? '')
    .replace(/\u00a0/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();

const pensantus = combatant({
  id: 'p',
  label: 'Pensantus',
  kind: CombatantKind.PLAYER,
  mine: true,
  col: 2,
  row: 4,
});

const mistyStep = { spell: { level: 2 }, damage: [], healBySlotLevel: {}, higherLevel: [] };

/** A refusal as the server sends it: `failed_precondition` with the typed reason. */
function refused(reason: EncounterBlockedReason): ConnectError {
  return new ConnectError('refused', Code.FailedPrecondition, undefined, [
    { desc: EncounterBlockedSchema, value: create(EncounterBlockedSchema, { reason }) },
  ]);
}

async function open(
  over: {
    master?: boolean;
    npc?: boolean;
    map?: boolean;
    castSpell?: ReturnType<typeof vi.fn>;
    /** The phone's bottom sheet instead of the dialog. */
    sheet?: boolean;
    combatants?: readonly ReturnType<typeof combatant>[];
  } = {},
) {
  TestBed.resetTestingModule();
  const castSpell =
    over.castSpell ??
    vi.fn().mockResolvedValue({
      encounter: encounter({ combatants: [pensantus] }),
      cast: { targets: [], pendingDamages: [], metamagicKeys: [], slot: { level: 2, pact: false } },
      summoned: [],
    });
  const data = {
    campaignId: 'c',
    encounterId: 'enc',
    casterId: over.npc ? 'g' : 'p',
    npcName: over.npc ? 'Fanático do culto' : undefined,
    round: 2,
    spellKey: 'spell:misty-step',
    name: 'Passo Nebuloso',
    level: 2,
    concentration: false,
    cantripDice: '',
    economy: ActionEconomy.BONUS_ACTION,
    slots: [{ level: 2, free: 2, pact: false }],
    usage: [{ level: 2, total: 2, used: 0 }],
    pact: null,
    targets: create(SpellTargetsSchema, {
      spellKey: 'spell:misty-step',
      teleportRangeFt: REACH_FT,
    }),
    shieldFree: null,
    shieldName: '',
    attackBonus: 0,
    diceMode: DiceMode.PLAYERS_CHOOSE,
    preference: DicePreference.APP,
    master: over.master ?? over.npc ?? false,
    state: {
      encounter: signal(encounter({ combatants: [...(over.combatants ?? [pensantus])] })),
      apply: vi.fn(),
    },
    map:
      over.map === false
        ? null
        : {
            image: { url: 'cave.png', width: 1200, height: 800 },
            mapName: 'A caverna',
            columns: 12,
            rows: 8,
            layers: null,
            fog: null,
          },
  } as unknown as CastSheetData;
  TestBed.configureTestingModule({
    providers: [
      { provide: CombatClient, useValue: fakeCombatClient({ castSpell }) },
      { provide: SpellCatalog, useValue: { details: () => Promise.resolve(mistyStep) } },
      ...(over.sheet
        ? [
            { provide: MAT_BOTTOM_SHEET_DATA, useValue: data },
            { provide: MatBottomSheetRef, useValue: { dismiss: vi.fn() } },
          ]
        : [
            { provide: MAT_DIALOG_DATA, useValue: data },
            { provide: MatDialogRef, useValue: { close: vi.fn() } },
          ]),
    ],
  });
  const fixture = TestBed.createComponent(CastSheet);
  await settle(fixture);
  const el = fixture.nativeElement as HTMLElement;
  const cast = () =>
    Array.from(el.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
      plain(b.textContent).includes('Conjurar Passo Nebuloso'),
    )!;
  const pickSquare = async (col: number, row: number) => {
    fixture.debugElement.query(By.directive(TeleportMap)).componentInstance.pick.emit({ col, row });
    await settle(fixture);
  };
  /** A square tried on the map itself, with the picker's own judgement. */
  const tap = async (col: number, row: number) => {
    fixture.debugElement.query(By.directive(CombatMap)).triggerEventHandler('choose', { col, row });
    await settle(fixture);
  };
  const line = () => plain(el.querySelector('[foot] .missing')?.lastChild?.textContent);
  return { fixture, el, cast, pickSquare, castSpell, tap, line };
}

describe('CastSheet: a teleport spell on the map', () => {
  it('asks a player for the square and keeps "Conjurar" off until one is picked', async () => {
    const { fixture, el, cast, pickSquare, castSpell } = await open();
    expect(el.querySelector('app-teleport-map')).not.toBeNull();
    expect(cast().getAttribute('aria-disabled')).toBe('true');
    expect(plain(el.querySelector('.missing')?.textContent)).toContain(
      'Escolha no mapa o espaço para onde você vai.',
    );
    cast().click();
    await settle(fixture);
    expect(castSpell).not.toHaveBeenCalled();
    await pickSquare(6, 4);
    expect(cast().getAttribute('aria-disabled')).not.toBe('true');
  });

  it('casts with the square picked, as the destination', async () => {
    const { fixture, cast, pickSquare, castSpell } = await open();
    await pickSquare(6, 4);
    cast().click();
    await settle(fixture);
    expect(castSpell).toHaveBeenCalledTimes(1);
    const call = castSpell.mock.calls[0] as unknown[];
    expect(call[12]).toEqual({ destination: { col: 6, row: 4 } });
  });

  it('folds no spell text under a cast that took the caster to its square', async () => {
    const { fixture, el, cast, pickSquare } = await open();
    await pickSquare(6, 4);
    cast().click();
    await settle(fixture);
    expect(el.querySelector('app-cast-result')).not.toBeNull();
    expect(el.querySelector('app-spell-text')).toBeNull();
  });

  it('reads a cast that failed as one, with no other result', async () => {
    const castSpell = vi.fn().mockResolvedValue({
      encounter: encounter({ combatants: [pensantus] }),
      cast: {
        failed: true,
        failedWhyPt: '',
        targets: [],
        pendingDamages: [],
        metamagicKeys: [],
        slot: { level: 2, pact: false },
      },
      summoned: [],
    });
    const { fixture, el, cast, pickSquare } = await open({ castSpell });
    await pickSquare(6, 4);
    cast().click();
    await settle(fixture);
    const said = plain(el.querySelector('app-cast-result')?.textContent);
    expect(said).toBe('A magia falhou.');
  });

  it('turns the server refusals into the words of the table', async () => {
    const castSpell = vi
      .fn()
      .mockRejectedValueOnce(refused(EncounterBlockedReason.TELEPORT_TOO_FAR))
      .mockRejectedValueOnce(refused(EncounterBlockedReason.DESTINATION_UNAVAILABLE))
      .mockRejectedValueOnce(refused(EncounterBlockedReason.DESTINATION_REQUIRED));
    const { fixture, el, cast, pickSquare } = await open({ castSpell });
    await pickSquare(6, 4);
    const said: string[] = [];
    for (let i = 0; i < 3; i++) {
      cast().click();
      await settle(fixture);
      said.push(plain(el.querySelector('[role="alert"] p')?.textContent));
    }
    expect(said).toEqual([
      'Longe demais',
      'Esse espaço não está disponível',
      'Escolha no mapa o espaço para onde você vai.',
    ]);
  });

  it('lets the master cast without a square, and with one', async () => {
    const { fixture, cast, pickSquare, castSpell } = await open({ master: true });
    expect(cast().getAttribute('aria-disabled')).not.toBe('true');
    await pickSquare(9, 4);
    cast().click();
    await settle(fixture);
    expect((castSpell.mock.calls[0] as unknown[])[12]).toEqual({ destination: { col: 9, row: 4 } });
  });

  it('picks the square for an NPC, and casts as that NPC', async () => {
    const { fixture, cast, pickSquare, castSpell } = await open({ npc: true });
    const map = fixture.debugElement.query(By.directive(TeleportMap)).componentInstance;
    expect((map as TeleportMap).casterId()).toBe('g');
    await pickSquare(6, 4);
    cast().click();
    await settle(fixture);
    const call = castSpell.mock.calls[0] as unknown[];
    expect(call[2]).toBe('g');
    expect(call[12]).toEqual({ destination: { col: 6, row: 4 } });
  });

  it('has no picker without a map, and casts as before', async () => {
    const { fixture, el, cast, castSpell } = await open({ map: false });
    expect(el.querySelector('app-teleport-map')).toBeNull();
    cast().click();
    await settle(fixture);
    expect((castSpell.mock.calls[0] as unknown[])[12]).toEqual({});
  });

  it("holds the height of the phone's sheet, so that a notice moves no map", async () => {
    const phone = await open({ sheet: true });
    expect(phone.el.querySelector<HTMLElement>('.frame')!.style.height).toBe('86dvh');
    const dialog = await open();
    expect(dialog.el.querySelector<HTMLElement>('.frame')!.style.height).toBe('');
  });
});

describe('CastSheet: a teleport spell on a phone', () => {
  const goblin = combatant({ id: 'g1', label: 'Goblin 1', col: 3, row: 4 });
  const phone = () => {
    stubScreen(true);
    return open({ sheet: true, combatants: [pensantus, goblin] });
  };

  it('keeps one line over the buttons: what to do, then the distance or the refusal', async () => {
    const t = await phone();
    expect(t.line()).toBe('Escolha no mapa o espaço para onde você vai.');
    await t.tap(4, 4);
    expect(t.line()).toBe('Espaço a 3,0 m de você.');
    await t.tap(9, 4);
    expect(t.line()).toBe('Longe demais');
    await t.tap(3, 4);
    expect(t.line()).toBe('Esse espaço não está disponível');
    expect(t.el.querySelector('[role="alert"]')).toBeNull();
    // the picker's live region says each pick; the line is not a second one
    expect(t.el.querySelector('[foot] .missing')!.getAttribute('role')).toBeNull();
    expect(t.el.querySelectorAll('[foot] .missing')).toHaveLength(1);
  });

  it('puts "Cancelar" beside the confirm, and holds the height only while the square is picked', async () => {
    const t = await phone();
    expect(t.cast().parentElement!.classList).toContain('actions--place');
    const frame = () => t.el.querySelector<HTMLElement>('.frame')!.style.height;
    expect(frame()).toBe('86dvh');
    await t.tap(4, 4);
    t.cast().click();
    await settle(t.fixture);
    expect(frame()).toBe('');
  });
});
