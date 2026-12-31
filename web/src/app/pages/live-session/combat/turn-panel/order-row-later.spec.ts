// The owner of a creature reads its waiting initiative in the column and in the strip, as the master's list says it (#1668).
import { TestBed } from '@angular/core/testing';

import { CombatantKind } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { OrderColumn } from './order-column';
import { OrderStrip } from './order-strip';

const wolf = (n: number, over = {}) =>
  combatant({
    id: `w${n}`,
    label: `Lobo atroz ${n}`,
    kind: CombatantKind.CREATURE,
    ownerCharacterId: 'char-pen',
    initiative: 9,
    ...over,
  });
const waits = { controlledByMe: true, initiativeNext: 19, initiativeNextRound: 3 };
const own = combatant({
  id: 'pen',
  label: 'Pensantus',
  kind: CombatantKind.PLAYER,
  mine: true,
  initiative: 14,
  initiativeNext: 20,
  initiativeNextRound: 3,
});

describe.each([
  ['the column', OrderColumn, '.row'],
  ['the strip', OrderStrip, '.chip'],
])('a waiting initiative in %s', (_name, component, row) => {
  function later(...creatures: ReturnType<typeof combatant>[]): string[] {
    const fixture = TestBed.createComponent<unknown>(component);
    fixture.componentRef.setInput('encounter', encounter({ combatants: [own, ...creatures] }));
    fixture.detectChanges();
    return [...(fixture.nativeElement as HTMLElement).querySelectorAll(row)].map(
      (r) => r.querySelector('app-row-later')?.textContent?.replace(/\s+/g, ' ').trim() ?? '',
    );
  }

  it('is read by the owner of one creature, never in their own row', () => {
    expect(later(wolf(1, waits))).toEqual(['', 'schedule19 na rodada 3']);
  });

  it('is read in each of three of one summon', () => {
    const three = [1, 2, 3].map((n) => wolf(n, waits));
    expect(later(...three)).toEqual(['', ...Array(3).fill('schedule19 na rodada 3')]);
  });

  it('is not there for another player, who is sent no waiting total', () => {
    expect(later(wolf(1))).toEqual(['', '']);
  });
});
