import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';

import { CombatantSchema } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { type MapLayers, NO_LAYERS } from '../../../../core/maps/layers';
import { MoveRow } from './move-row';

describe('MoveRow', () => {
  function setup(
    inputs: Partial<{
      locked: string;
      drag: boolean;
      grappled: boolean;
      reading: boolean;
      left: number;
      layers: MapLayers;
      size: number;
      placed: boolean;
    }> = {},
  ) {
    const fixture = TestBed.createComponent(MoveRow);
    const left = inputs.left ?? 30;
    fixture.componentRef.setInput(
      'own',
      create(CombatantSchema, {
        label: 'Brisa',
        speedDft: 300,
        movementLeftDft: left * 10,
        movementLeftFt: left,
        placed: inputs.placed ?? true,
        col: inputs.placed === false ? 0 : 2,
        row: inputs.placed === false ? 0 : 2,
        spaceSquares: inputs.size ?? 0,
      }),
    );
    for (const [k, v] of Object.entries(inputs)) {
      if (k !== 'left' && k !== 'size' && k !== 'placed') {
        fixture.componentRef.setInput(k, v);
      }
    }
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    return { el, buttons: () => el.querySelectorAll('button') };
  }
  const text = (el: HTMLElement) => (el.textContent ?? '').replace(/\s+/g, ' ');

  const door = (col: number): MapLayers => ({
    ...NO_LAYERS,
    doors: [{ col, row: 2, state: 2, axis: 'v' }],
  });
  const HINT = 'Porta fechada: ande até ela para abrir.';

  it('says to walk to a closed door beside the token', () => {
    expect(text(setup({ layers: door(3) }).el)).toContain(HINT);
    TestBed.resetTestingModule();
    expect(text(setup({ layers: door(4) }).el)).not.toContain(HINT);
  });

  it('looks from the whole space of a big creature', () => {
    expect(text(setup({ layers: door(4), size: 2 }).el)).toContain(HINT);
  });

  it('says nothing of a door with no movement to spend, or while the options are read', () => {
    for (const over of [{ left: 0 }, { grappled: true }, { reading: true }]) {
      expect(text(setup({ layers: door(3), ...over }).el)).not.toContain(HINT);
      TestBed.resetTestingModule();
    }
  });

  it('says nothing of a door to a character with no place on the map', () => {
    const corner: MapLayers = { ...NO_LAYERS, doors: [{ col: 1, row: 1, state: 2, axis: 'v' }] };
    expect(text(setup({ layers: corner, placed: false }).el)).not.toContain(HINT);
  });

  it('says the movement with its bar and has no button', () => {
    const { el, buttons } = setup();
    expect(text(el)).toContain('Restam 9,0 m · 6 quadrados');
    expect(buttons()).toHaveLength(0);
    expect(el.querySelector('.row__bar')).not.toBeNull();
  });

  it('says why nothing can be done while an answer is awaited', () => {
    const { el } = setup({ locked: 'Esperando a reação do mestre' });
    expect(el.querySelector('.row__why')!.textContent).toContain('Esperando a reação do mestre');
  });

  it("does not repeat the master's wait, which the turn card says", () => {
    const { el } = setup({ locked: 'Esperando o mestre' });
    expect(el.querySelector('.row__why')).toBeNull();
    expect(text(el)).not.toContain('Esperando o mestre');
  });

  it('says to drag the token, with no bar, when it is dragged on the map', () => {
    const { el } = setup({ drag: true });
    expect(text(el)).toContain('Restam 9,0 m · 6 quadrados · arraste o seu token no mapa');
    expect(el.querySelector('.row__bar')).toBeNull();
  });

  it('says why there is nothing to move: all used, or grappled', () => {
    expect(text(setup({ left: 0 }).el)).toContain('Sem movimento');
    TestBed.resetTestingModule();
    const grappled = text(setup({ grappled: true }).el);
    expect(grappled).toContain('Indisponível: Agarrada.');
    expect(grappled).not.toContain('Restam');
  });

  it('says it is reading the options, with no metres, until they come', () => {
    const el = setup({ reading: true }).el;
    expect(el.textContent).toContain('Lendo as suas opções…');
    expect(el.textContent).not.toContain('Restam');
  });
});
