import { type Type } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { AreaPlacement } from '../../../gen/meurpg/play/v1/combat_pb';
import { combatant, spellZone } from '../../core/combat/combat-testing';
import { decodeVision, type Vision } from '../../core/maps/vision';
import { visionResponse } from '../../core/maps/vision-testing';
import { squareSide, stubScreen } from '../../../test-phone';
import { AreaMap } from './area-map';
import { TeleportMap } from './teleport-map';
import { ZoneMoveMap } from './zone-move-map';

/** Two maps of different size on which a player has seen the same squares. */
const SMALL = [8, 6] as const;
const LARGE = [20, 12] as const;

const seen = (columns: number, rows: number) =>
  decodeVision(
    visionResponse(
      Array.from({ length: rows }, (_, r) =>
        Array.from({ length: columns }, (_, c) =>
          c >= 1 && c <= 6 && r >= 1 && r <= 4 ? 'B' : '.',
        ).join(''),
      ),
    ),
  );

const me = combatant({ id: 'p', label: 'Pensantus', col: 2, row: 2 });
const goblin = combatant({ id: 'g', label: 'Goblin 1', col: 5, row: 3 });

interface Picker {
  readonly name: string;
  readonly type: Type<unknown>;
  readonly inputs: (columns: number, rows: number, fog: Vision) => Record<string, unknown>;
}

const shared = (columns: number, rows: number, fog: Vision) => ({
  image: { url: 'map.png', width: columns * 60, height: rows * 60 },
  columns,
  rows,
  fog,
  combatants: [me, goblin],
});

const PICKERS: readonly Picker[] = [
  {
    name: 'the point of a spell',
    type: AreaMap,
    inputs: (c, r, f) => ({
      ...shared(c, r, f),
      casterId: 'p',
      spell: 'Bola de Fogo',
      placement: AreaPlacement.POINT,
      area: { shape: 1, sizeFt: 20 },
      rangeFt: 15,
    }),
  },
  {
    name: 'the move of an area',
    type: ZoneMoveMap,
    inputs: (c, r, f) => ({
      ...shared(c, r, f),
      zone: spellZone({
        id: 'z',
        sizeFt: 5,
        origin: { col: 3, row: 2 },
        squares: [{ col: 3, row: 2 }],
      }),
      rangeFt: 60,
    }),
  },
  {
    name: 'a teleport',
    type: TeleportMap,
    inputs: (c, r, f) => ({ ...shared(c, r, f), casterId: 'p', reachFt: 30 }),
  },
];

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

/** What a player sees and hears of a picker: its frame, its zoom, the limits of its pan, its legend and its words. */
async function read(picker: Picker, [columns, rows]: readonly [number, number]) {
  stubScreen(true);
  const fixture = TestBed.createComponent(picker.type);
  for (const [name, value] of Object.entries(picker.inputs(columns, rows, seen(columns, rows)))) {
    fixture.componentRef.setInput(name, value);
  }
  await fixture.whenStable();
  const el = fixture.nativeElement as HTMLElement;
  const cm = () => el.querySelector<HTMLElement>('.cm')!;
  const look = () => ({
    frame: [
      cm().style.getPropertyValue('--cols'),
      cm().style.getPropertyValue('--rows'),
      el.querySelector<HTMLElement>('.cm__surface')!.style.aspectRatio,
    ],
    side: squareSide(el, Number(cm().style.getPropertyValue('--cols'))),
    disabled: [...el.querySelectorAll('button[aria-label]')].map((b) => [
      b.getAttribute('aria-label'),
      b.getAttribute('aria-disabled') ?? b.hasAttribute('disabled'),
    ]),
    legend: plain(el.querySelector('.mr-legend')?.textContent),
    words: [...el.querySelectorAll('.hint, [role="status"], [role="alert"]')].map((n) =>
      plain(n.textContent),
    ),
  });
  const steps = [look()];
  for (let i = 0; i < 3; i++) {
    el.querySelector<HTMLButtonElement>('[aria-label="Afastar o mapa"]')?.click();
    await fixture.whenStable();
    steps.push(look());
  }
  TestBed.resetTestingModule();
  return steps;
}

describe('a picker of a player on a map with fog', () => {
  for (const picker of PICKERS) {
    it(`looks and reads the same whatever the size of the map: ${picker.name}`, async () => {
      const small = await read(picker, SMALL);
      expect(small).toEqual(await read(picker, LARGE));
      expect(small[0].frame).toEqual(['10', '8', '10 / 8']);
    });
  }
});
