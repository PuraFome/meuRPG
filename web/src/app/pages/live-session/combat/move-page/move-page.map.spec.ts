import { TestBed } from '@angular/core/testing';

import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { decodeVision } from '../../../../core/maps/vision';
import { visionResponse } from '../../../../core/maps/vision-testing';
import { MovePage } from './move-page';

const me = combatant({ id: 'p', label: 'Pensantus', mine: true, col: 2, row: 2 });

/** "Ver mapa": the read-only page of a player on a map of that size with fog, the same squares seen on both. */
async function look(columns: number, rows: number) {
  const states = Array.from({ length: rows }, (_, r) =>
    Array.from({ length: columns }, (_, c) =>
      c >= 1 && c <= 6 && r >= 1 && r <= 4 ? 'B' : '.',
    ).join(''),
  );
  const fixture = TestBed.createComponent(MovePage);
  const ref = fixture.componentRef;
  ref.setInput('encounter', encounter({ gridColumns: columns, gridRows: rows, combatants: [me] }));
  ref.setInput('image', { url: 'map.png', width: columns * 60, height: rows * 60 });
  ref.setInput('mapName', 'Cripta');
  ref.setInput('sessionLabel', 'Sessão 6');
  ref.setInput('fog', decodeVision(visionResponse(states)));
  ref.setInput('readOnly', true);
  await fixture.whenStable();
  const el = fixture.nativeElement as HTMLElement;
  const cm = el.querySelector<HTMLElement>('.cm')!;
  const said = {
    frame: [
      cm.style.getPropertyValue('--cols'),
      cm.style.getPropertyValue('--rows'),
      cm.style.width,
    ],
    ratio: el.querySelector<HTMLElement>('.move__map')!.style.getPropertyValue('--move-ratio'),
    words: el.querySelector('.move')!.textContent,
  };
  TestBed.resetTestingModule();
  return said;
}

describe('MovePage as "Ver mapa" on a map with fog', () => {
  it('has the same frame and words whatever the size of the map', async () => {
    const small = await look(8, 6);
    expect(small).toEqual(await look(20, 12));
    expect(small.frame.slice(0, 2)).toEqual(['10', '8']);
  });
});
