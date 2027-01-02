// The chips of a combatant that has no initiative in a running fight.
import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';

import {
  CombatantKind,
  CombatantState,
  NpcGroupSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { OrderStrip } from './order-strip';

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

function chips(combatants: ReturnType<typeof combatant>[]) {
  const fixture = TestBed.createComponent(OrderStrip);
  fixture.componentRef.setInput('encounter', encounter({ currentCombatantId: 'g', combatants }));
  fixture.detectChanges();
  return [...(fixture.nativeElement as HTMLElement).querySelectorAll('.chip')].map((c) => ({
    top: plain(c.querySelector('.chip__word')?.textContent),
    name: plain(c.querySelector('.chip__name')?.textContent),
    sub: plain(c.querySelector('.chip__sub')?.textContent),
  }));
}

const goblin = combatant({ id: 'g', label: 'Goblin 2', initiative: 19 });

describe('OrderStrip, without initiative', () => {
  it('says the party member is awaited, and tells the joiner so as "Você"', () => {
    const list = chips([
      goblin,
      combatant({ id: 'a', label: 'Brisa', kind: CombatantKind.PLAYER }),
      combatant({ id: 'm', label: 'Brom', kind: CombatantKind.PLAYER, mine: true }),
    ]);
    expect(list[1].sub).toBe('Esperando a iniciativa');
    expect(list[2]).toEqual({ top: 'Você', name: 'Brom', sub: 'Falta a iniciativa' });
  });

  it('says nothing different for an NPC with no number, which is only masked', () => {
    const list = chips([combatant({ id: 'g', label: 'Goblin 2', state: CombatantState.UNHURT })]);
    expect(list[0].sub).toBe('Ileso');
  });
});

describe('OrderStrip, the one on turn in a box that is not on turn', () => {
  it('keeps its frame there (an NPC added with its total during its turn)', () => {
    const fixture = TestBed.createComponent(OrderStrip);
    fixture.componentRef.setInput(
      'encounter',
      encounter({
        currentCombatantId: 'a',
        sharedTurnGroups: [create(NpcGroupSchema, { combatantIds: ['a', 'g'] })],
        combatants: [
          combatant({ id: 'a', label: 'Brisa', kind: CombatantKind.PLAYER, initiative: 19 }),
          goblin,
        ],
      }),
    );
    fixture.detectChanges();
    document.body.appendChild(fixture.nativeElement);
    const chip = (fixture.nativeElement as HTMLElement).querySelector('.group-item .chip--turn')!;
    // The frame of the turn is 2px with 1px less padding; the box would put a plain chip's back.
    expect(getComputedStyle(chip).paddingTop).toBe('7px');
    fixture.nativeElement.remove();
  });
});
