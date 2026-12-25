import { TestBed } from '@angular/core/testing';

import { AttackDistance } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { DistanceRow } from '../../../../core/combat/reach-mark';
import { MeleeMark } from '../npc-card/melee-mark';
import { DistanceRowView } from './distance-row';

// The live regions are in the page before their text comes, and are real boxes (`.mr-live`).
const row = (together: boolean) =>
  ({
    together,
    value: AttackDistance.IN_REACH,
    chips: [{ value: AttackDistance.IN_REACH, label: 'Ao alcance' }],
    line: 'Até 24 m.',
    mark: '',
  }) as unknown as DistanceRow;

describe('the live regions of the distance', () => {
  it('has both regions before any text, keeps them, and none is display: contents', () => {
    const fixture = TestBed.createComponent(DistanceRowView);
    fixture.componentRef.setInput('name', 'Goblin 1');
    fixture.componentRef.setInput('lineId', 'x');
    fixture.componentRef.setInput('row', null);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const regions = () => [
      el.querySelector('[aria-live="polite"]')!,
      el.querySelector('[role="status"]')!,
    ];
    const before = regions();
    for (const region of [el, ...before]) {
      expect(region).not.toBeNull();
      expect(['contents', 'none']).not.toContain(getComputedStyle(region).display);
    }
    for (const together of [true, false]) {
      fixture.componentRef.setInput('row', row(together));
      fixture.detectChanges();
      expect(regions()).toEqual(before);
    }
    expect(before[1].textContent?.trim()).toBe('Até 24 m.');
  });

  it('keeps the melee line a real box while it has no text', () => {
    const fixture = TestBed.createComponent(MeleeMark);
    fixture.componentRef.setInput('text', '');
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    expect(getComputedStyle(el).display).not.toBe('contents');
  });
});
