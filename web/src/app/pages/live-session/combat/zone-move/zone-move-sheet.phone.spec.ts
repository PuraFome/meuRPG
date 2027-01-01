import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { MAT_BOTTOM_SHEET_DATA, MatBottomSheetRef } from '@angular/material/bottom-sheet';
import { By } from '@angular/platform-browser';
import { create, type MessageInitShape } from '@bufbuild/protobuf';

import {
  PreviewSpellZoneMoveResponseSchema,
  type PreviewSpellZoneMoveResponse,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { combatant, encounter, spellZone } from '../../../../core/combat/combat-testing';
import { CombatMap } from '../../../../shared/combat-map/combat-map';
import { stubScreen } from '../../../../../test-phone';
import { settle, stubScrollIntoView } from '../../../../../test-settle';
import { ZoneMoveSheet, type ZoneMoveSheetData } from './zone-move-sheet';

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

const answer = (init: MessageInitShape<typeof PreviewSpellZoneMoveResponseSchema>) =>
  create(PreviewSpellZoneMoveResponseSchema, init);
const covering = () =>
  Promise.resolve(
    answer({
      origin: { col: 7, row: 4 },
      squares: [
        { col: 7, row: 4 },
        { col: 8, row: 4 },
      ],
    }),
  );

const brisa = combatant({ id: 'brisa', label: 'Brisa', col: 1, row: 1 });
const goblin = combatant({ id: 'g1', label: 'Goblin 1', col: 7, row: 4 });
const other = combatant({ id: 'g2', label: 'Goblin 2', col: 8, row: 4 });
const unseen = combatant({ id: 'g3', label: 'Goblin 3', col: 8, row: 4, hidden: true });

async function open(
  over: {
    phone?: boolean;
    sphere?: boolean;
    columns?: number;
    combatants?: ReturnType<typeof combatant>[];
    preview?: () => Promise<PreviewSpellZoneMoveResponse>;
  } = {},
) {
  TestBed.resetTestingModule();
  stubScreen(over.phone ?? true);
  const preview = vi.fn(over.preview ?? covering);
  const zone = spellZone({
    id: 'z1',
    spellKey: over.sphere ? 'spell:flaming-sphere' : 'spell:moonbeam',
    sizeFt: 5,
    origin: { col: 4, row: 4 },
    moveRangeFt: 60,
  });
  const data: ZoneMoveSheetData = {
    campaignId: 'c',
    encounterId: 'enc',
    zoneId: 'z1',
    mover: 'player',
    map: {
      image: { url: 'cave.png', width: 1200, height: 800 },
      mapName: 'A caverna',
      columns: over.columns ?? 20,
      rows: 8,
      layers: null,
      fog: null,
    },
    state: {
      encounter: signal(
        encounter({ combatants: over.combatants ?? [brisa, goblin, other], zones: [zone] }),
      ),
      apply: vi.fn(),
    } as never,
  };
  TestBed.configureTestingModule({
    providers: [
      { provide: CombatClient, useValue: fakeCombatClient({ previewSpellZoneMove: preview }) },
      { provide: MAT_BOTTOM_SHEET_DATA, useValue: data },
      { provide: MatBottomSheetRef, useValue: { dismiss: vi.fn() } },
    ],
  });
  const fixture = TestBed.createComponent(ZoneMoveSheet);
  await settle(fixture);
  const el = fixture.nativeElement as HTMLElement;
  const line = () => plain(el.querySelector('.foot [role="status"] .seen__words')?.textContent);
  const pick = async (col: number) => {
    fixture.debugElement
      .query(By.directive(CombatMap))
      .triggerEventHandler('choose', { col, row: 4 });
    await settle(fixture);
  };
  return { fixture, el, preview, line, pick };
}

describe('ZoneMoveSheet on a phone', () => {
  it('keeps one line over the buttons: what is to be done, then how many are in the area', async () => {
    const t = await open();
    const status = t.el.querySelector('.foot [role="status"]');
    expect(t.line()).toBe('Toque no mapa para escolher o ponto.');
    await t.pick(7);
    expect(t.preview).toHaveBeenCalledWith('c', 'enc', 'z1', { col: 7, row: 4 }, false);
    expect(t.line()).toBe('Você vê 2 criaturas na área.');
    expect(t.el.querySelector('.foot [role="status"]')).toBe(status);
  });

  it('says "perto dela" for the sphere, from the squares near it', async () => {
    const t = await open({
      sphere: true,
      preview: () =>
        Promise.resolve(answer({ origin: { col: 6, row: 4 }, nearSquares: [{ col: 7, row: 4 }] })),
    });
    await t.pick(6);
    expect(t.line()).toBe('Você vê 1 criatura perto dela.');
  });

  it('counts the same with or without a creature the player does not see', async () => {
    const t = await open({ combatants: [brisa, goblin, unseen] });
    await t.pick(7);
    expect(t.line()).toBe('Você vê 1 criatura na área.');
  });

  it('reads the same on two maps of different size', async () => {
    const read = async (columns: number) => {
      const t = await open({ columns });
      await t.pick(7);
      return [t.line(), plain(t.el.querySelector('app-move-summary')?.textContent)];
    };
    expect(await read(20)).toEqual(await read(40));
  });

  it('says an answer is on its way, and what is to be done when there is none', async () => {
    const waiting = await open({ preview: () => new Promise(() => undefined) });
    await waiting.pick(7);
    expect(waiting.line()).toBe('Vendo quem está na área…');
    const failed = await open({ preview: () => Promise.reject(new Error('no')) });
    await failed.pick(7);
    expect(failed.line()).toBe('Toque no mapa para escolher o ponto.');
  });

  it('scrolls nothing after a tap, and holds the height of the sheet', async () => {
    const scroll = stubScrollIntoView();
    const t = await open();
    await t.pick(7);
    expect(plain(t.el.querySelector('app-move-summary')?.textContent)).toContain('4,5 m');
    expect(scroll).not.toHaveBeenCalled();
    expect(t.el.querySelector<HTMLElement>('.frame')!.style.height).toBe('86dvh');
  });
});

describe('ZoneMoveSheet with a mouse', () => {
  it('asks the server nothing for an area that is no sphere, and holds no height', async () => {
    const t = await open({ phone: false });
    await t.pick(7);
    expect(t.preview).not.toHaveBeenCalled();
    expect(t.el.querySelector<HTMLElement>('.frame')!.style.height).toBe('');
  });
});
