import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';

import {
  CombatantKind,
  CombatantSide,
  GetMoveOptionsResponseSchema,
  HiddenRevealQuestionSchema,
  ReachableSquareSchema,
  SpellZoneVisibility,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter, spellZone } from '../../../../core/combat/combat-testing';
import { MovePage } from './move-page';

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

const brisa = combatant({
  id: 'brisa',
  label: 'Brisa',
  kind: CombatantKind.PLAYER,
  side: CombatantSide.PARTY,
  mine: true,
  col: 2,
  row: 2,
  speedDft: 300,
  movementLeftDft: 300,
});

const beam = (visibility = SpellZoneVisibility.UNSPECIFIED) =>
  spellZone({
    id: 'z',
    visibility,
    squares: [
      { col: 4, row: 2 },
      { col: 5, row: 2 },
    ],
  });

/** The server's last area, which only the master's encounter carries. */
const question = create(HiddenRevealQuestionSchema, {
  id: 'q',
  casterId: 'brisa',
  spellKey: 'spell:fireball',
  area: { origin: { col: 6, row: 5 }, squares: [{ col: 6, row: 5 }] },
});

function setup(over: { readOnly: boolean; isMaster?: boolean; zones?: ReturnType<typeof beam>[] }) {
  const fixture = TestBed.createComponent(MovePage);
  const ref = fixture.componentRef;
  ref.setInput(
    'encounter',
    encounter({
      gridColumns: 10,
      gridRows: 8,
      combatants: [brisa],
      currentCombatantId: 'brisa',
      turnGroupIds: ['brisa'],
      zones: over.zones ?? [beam()],
      pendingHiddenReveals: over.isMaster ? [question] : [],
    }),
  );
  ref.setInput('image', { url: '/images/x', width: 1000, height: 800 });
  ref.setInput('readOnly', over.readOnly);
  ref.setInput('isMaster', over.isMaster ?? false);
  ref.setInput(
    'options',
    create(GetMoveOptionsResponseSchema, {
      movementLeftDft: 300,
      reachable: [create(ReachableSquareSchema, { col: 4, row: 2, costDft: 100 })],
    }),
  );
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const legend = () =>
    Array.from(el.querySelectorAll('.mr-legend li'), (li) => plain(li.textContent));
  return { fixture, el, legend };
}

for (const [page, readOnly] of [
  ['"Ver mapa"', true],
  ['"Mover"', false],
] as const) {
  describe(`MovePage, ${page}: the areas the small map draws`, () => {
    it('draws the zones inside the map and names them in the legend', () => {
      const { el, legend } = setup({ readOnly });
      expect(el.querySelector('app-combat-map app-zone-layer')).not.toBeNull();
      expect(plain(el.querySelector('.legend__zone .legend__name')?.textContent)).toBe(
        'Raio Lunar',
      );
      expect(el.querySelector('.legend__zone [role="img"]')?.getAttribute('aria-label')).toBe(
        'Zona A',
      );
      expect(legend()).toContain('A: Raio Lunar');
    });

    it('draws the last area for the master only, with its two legend rows', () => {
      const master = setup({ readOnly, isMaster: true });
      expect(master.el.querySelector('app-combat-map app-area-overlay')).not.toBeNull();
      expect(master.legend()).toContain('Área da última magia');
      expect(master.legend()).toContain('Ponto de origem');

      const player = setup({ readOnly });
      expect(player.el.querySelector('app-area-overlay')).toBeNull();
      expect(player.legend()).not.toContain('Área da última magia');
    });

    it('says "só você vê" of a hidden caster\'s zone', () => {
      const { el } = setup({
        readOnly,
        isMaster: true,
        zones: [beam(SpellZoneVisibility.MASTER_ONLY)],
      });
      expect(plain(el.querySelector('.legend__name')?.textContent)).toBe('Raio Lunar só você vê');
    });

    it('draws no layer and no row with no zone on the map', () => {
      const { el } = setup({ readOnly, zones: [] });
      expect(el.querySelector('app-zone-layer')).toBeNull();
      expect(el.querySelector('.legend__zone')).toBeNull();
    });
  });
}

describe('MovePage, "Mover": a square under an area', () => {
  it('is not taken from the map by the areas: no layer takes the pointer', () => {
    const { el } = setup({ readOnly: false, isMaster: true });
    const layers = el.querySelectorAll('app-combat-map :is(app-zone-layer, app-area-overlay)');
    expect(layers).toHaveLength(2);
    for (const layer of Array.from(layers)) {
      expect(getComputedStyle(layer).pointerEvents).toBe('none');
      for (const inside of Array.from(layer.querySelectorAll('*'))) {
        expect(['', 'none']).toContain(getComputedStyle(inside).pointerEvents);
      }
    }
  });

  it('is picked as any other', () => {
    const { fixture, el, legend } = setup({ readOnly: false });
    const surface = el.querySelector<HTMLElement>('.cm__surface')!;
    surface.getBoundingClientRect = () =>
      ({ left: 0, top: 0, width: 100, height: 80, right: 100, bottom: 80 }) as DOMRect;
    surface.dispatchEvent(new MouseEvent('click', { clientX: 45, clientY: 25, bubbles: true }));
    fixture.detectChanges();
    expect(legend()).toContain('Quadrado escolhido');
  });
});
