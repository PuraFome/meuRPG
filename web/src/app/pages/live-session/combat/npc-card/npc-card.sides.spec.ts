import { TestBed } from '@angular/core/testing';
import { signal, type WritableSignal } from '@angular/core';

import { CombatantKind, CombatantSide } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import type { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import type { MapAim } from '../../../../core/combat/target-side';
import { settle } from '../../../../../test-settle';
import { NpcCard } from './npc-card';

const goblin = combatant({ id: 'g1', label: 'Goblin 1' });
const people = [
  goblin,
  combatant({
    id: 'b',
    label: 'Brisa',
    kind: CombatantKind.PLAYER,
    side: CombatantSide.PARTY,
  }),
  combatant({ id: 'g2', label: 'Goblin 2' }),
];
const options = {
  options: {
    attacks: [
      {
        attack: {
          key: 'a1',
          namePt: 'Cimitarra',
          damage: '1d6',
          attackBonus: 4,
          rangeFt: 5,
          saveDc: 0,
        },
      },
    ],
  },
  attackTargets: [
    {
      attackKey: 'a1',
      targets: [
        { combatantId: 'b', label: 'Brisa', distanceFt: 5 },
        { combatantId: 'g2', label: 'Goblin 2', distanceFt: 15, tooFar: true },
      ],
    },
  ],
  pendingDamages: [],
} as never;

describe('NpcCard: "Alvo" tells the side of the creature (#1925)', () => {
  async function open(theatre = false) {
    TestBed.configureTestingModule({
      providers: [{ provide: CombatClient, useValue: fakeCombatClient({}) }],
    });
    const fixture = TestBed.createComponent(NpcCard);
    const aim: WritableSignal<MapAim | null> = signal(null);
    const set = (name: string, value: unknown) => fixture.componentRef.setInput(name, value);
    set('campaignId', 'c');
    set('encounter', encounter({ combatants: people }));
    set('subject', goblin);
    set('state', {
      apply: vi.fn(),
      encounter: () => encounter({ combatants: people }),
      removals: () => [],
      movedAwayText: () => '',
      saves: () => [],
    } as unknown as CombatState);
    set('options', options);
    set('mapAim', aim);
    set('theatre', theatre);
    await settle(fixture);
    return { fixture, aim, el: fixture.nativeElement as HTMLElement };
  }

  it('lists its own side last under a heading, and tells the map who it reaches while open', async () => {
    const { fixture, aim, el } = await open();
    expect(aim()?.legend).toBe('Alvo do Goblin 1');
    el.querySelector<HTMLElement>('.aim__field .mat-mdc-select-trigger')!.click();
    await settle(fixture);
    const group = document.querySelector('mat-optgroup')!;
    expect(group.textContent).toContain('Do lado do Goblin 1');
    expect(group.textContent).toContain('Goblin 2');
    expect(group.textContent).not.toContain('Brisa');
    expect(group.querySelector('.side--end')).not.toBeNull();
    expect(document.querySelector('.nc-aim-panel')).not.toBeNull();
    expect(aim()?.legend).toBe('Alvo ao alcance do Goblin 1');
    expect([...aim()!.ring]).toEqual(['b']);
    expect([...aim()!.dim]).toEqual(['g2']);
    fixture.destroy();
    expect(aim()).toBeNull();
  });

  it('opens the list as tall as the window leaves on the side it opened to', async () => {
    const { fixture, el } = await open();
    el.querySelector<HTMLElement>('.aim__field .mat-mdc-select-trigger')!.click();
    await settle(fixture);
    const panel = document.querySelector<HTMLElement>('.nc-aim-panel')!;
    expect(panel.style.maxHeight).toBe(`${window.innerHeight - 8}px`);
  });

  it('puts the handshake of a warned row just before its gavel', async () => {
    const { fixture, el } = await open();
    el.querySelector<HTMLElement>('.aim__field .mat-mdc-select-trigger')!.click();
    await settle(fixture);
    const gavel = document.querySelector('mat-optgroup mat-option .aim__gavel')!;
    expect(gavel.previousElementSibling?.classList.contains('side--end')).toBe(true);
    fixture.destroy();
  });

  it('takes the aim off the map when the turn passes', async () => {
    const { fixture, aim } = await open();
    expect(aim()).not.toBeNull();
    // The new turn's options are not read yet.
    fixture.componentRef.setInput('options', undefined);
    await settle(fixture);
    expect(aim()).toBeNull();
    fixture.destroy();
  });

  it('never tells an aim without a map', async () => {
    const { fixture, aim } = await open(true);
    expect(aim()).toBeNull();
    fixture.destroy();
  });
});
