import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';

import {
  PreviewSpellZoneMoveResponseSchema,
  type PreviewSpellZoneMoveResponse,
} from '../../../gen/meurpg/play/v1/combat_pb';
import type { Square } from '../../core/combat/combat-grid';
import { spellZone } from '../../core/combat/combat-testing';
import { settle } from '../../../test-settle';
import { CombatMap } from '../combat-map/combat-map';
import { AreaOverlay } from './area-overlay';
import { ZoneMoveMap } from './zone-move-map';

const zone = spellZone({
  id: 'z1',
  spellKey: 'spell:flaming-sphere',
  sizeFt: 5,
  origin: { col: 4, row: 4 },
  squares: [{ col: 4, row: 4 }],
});

const plain = (t: string | null | undefined) =>
  (t ?? '')
    .replace(/\u00a0/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();

async function setup(picked: Square | null, answer: PreviewSpellZoneMoveResponse | null = null) {
  const fixture = TestBed.createComponent(ZoneMoveMap);
  const ref = fixture.componentRef;
  ref.setInput('image', { url: 'map.png', width: 1200, height: 800 });
  ref.setInput('columns', 30);
  ref.setInput('rows', 8);
  ref.setInput('zone', zone);
  ref.setInput('sphere', true);
  ref.setInput('rangeFt', 30);
  ref.setInput('picked', picked);
  ref.setInput('answer', answer);
  await settle(fixture);
  const el = fixture.nativeElement as HTMLElement;
  const overlays = () =>
    fixture.debugElement
      .queryAll(By.directive(AreaOverlay))
      .map((d) => d.componentInstance as AreaOverlay);
  const chosen = () =>
    (fixture.debugElement.query(By.directive(CombatMap)).componentInstance as CombatMap).chosen();
  const legend = () => [...el.querySelectorAll('.mr-legend li')].map((li) => plain(li.textContent));
  return { el, overlays, chosen, legend };
}

const answer = (over: { col: number; rammedId?: string }) =>
  create(PreviewSpellZoneMoveResponseSchema, {
    origin: { col: over.col, row: 4 },
    nearSquares: [
      { col: over.col - 1, row: 4 },
      { col: over.col, row: 4 },
    ],
    rammedId: over.rammedId,
  });

describe('ZoneMoveMap for the sphere', () => {
  it('draws nothing new until the server answers, only the frame on the picked square', async () => {
    const m = await setup({ col: 8, row: 4 });
    expect(m.overlays()).toHaveLength(1);
    expect(plain(m.chosen()?.label)).toBe('6,0 m');
    expect(m.el.querySelector('app-near-overlay')).toBeNull();
    expect(m.legend()).toEqual(['Nova posição', 'Ponto atual', 'A até 1,5 m']);
  });

  it('draws the sphere where the answer stops it, with the near squares', async () => {
    const m = await setup({ col: 10, row: 4 }, answer({ col: 7 }));
    const [, now] = m.overlays();
    expect(now.squares()).toEqual([{ col: 7, row: 4 }]);
    expect(now.origin()).toEqual({ col: 7, row: 4 });
    expect(m.el.querySelector('app-near-overlay')).not.toBeNull();
    expect(m.chosen()?.square).toEqual({ col: 10, row: 4 });
  });

  it('marks the creature hit with "bate"', async () => {
    const m = await setup({ col: 8, row: 4 }, answer({ col: 7, rammedId: 'g2' }));
    expect(m.chosen()).toEqual({ square: { col: 8, row: 4 }, refused: false, label: 'bate' });
  });

  it('refuses a square past the range in the sphere words', async () => {
    const m = await setup({ col: 11, row: 4 });
    expect(plain(m.el.querySelector('[role="alert"]')?.textContent)).toContain(
      'Longe demais: a esfera anda até 9 m do ponto atual. Faltam 1,5 m.',
    );
  });
});
