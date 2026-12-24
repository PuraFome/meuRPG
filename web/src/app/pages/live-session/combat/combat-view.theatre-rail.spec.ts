import { EncounterMode } from '../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { nextTurn } from '../../../../test-settle';
import { mountCombatView } from './combat-view-testing';

// Without a map, from 1280 px, the numbers, the chips and "Movimento" of the NPC on turn are drawn in the rail's "Turno",
// after what waits for the master, and not in the card (RN-25).

const LAPTOP = '(min-width: 1024px)';
const WIDE = '(min-width: 1280px)';

async function mount(opts: { matches: string[]; theatre?: boolean }) {
  const wight = combatant({ id: 'w', label: 'Wight', placed: false });
  const toren = combatant({ id: 't', label: 'Toren', placed: false });
  const enc = encounter({
    mode: opts.theatre === false ? EncounterMode.GRID : EncounterMode.THEATRE,
    currentCombatantId: 'w',
    combatants: [wight, toren],
  });
  const view = mountCombatView({ enc, master: true, matches: opts.matches });
  const draw = async () => {
    for (let i = 0; i < 3; i++) {
      view.fixture.detectChanges();
      await view.fixture.whenStable();
      await nextTurn();
    }
  };
  await draw();
  const el = view.fixture.nativeElement as HTMLElement;
  const card = () => el.querySelector('app-npc-card')!;
  const rail = () => el.querySelector<HTMLElement>('app-combat-master-turn')!;
  return { ...view, el, card, rail, draw };
}

const MOVED = ['.stats', '.chips', 'app-master-spend'];

describe('CombatView without a map: the numbers of the NPC on turn in the rail', () => {
  it('draws them in the rail from 1280 px, after what waits and before the rest, and not in the card', async () => {
    const { card, rail } = await mount({ matches: [LAPTOP, WIDE] });
    for (const part of MOVED) {
      expect(card().querySelectorAll(part)).toHaveLength(0);
      expect(rail().querySelectorAll(part)).toHaveLength(1);
    }
    const group = rail().querySelector('[role="group"][aria-label="O Wight neste turno"]')!;
    const follows = (a: Element, b: Element) =>
      !!(a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING);
    expect(follows(rail().querySelector('app-pending-damages')!, group)).toBe(true);
    expect(follows(group, rail().querySelector('app-readied-fold')!)).toBe(true);
  });

  it('spends the movement from the rail', async () => {
    const { rail, calls, draw } = await mount({ matches: [LAPTOP, WIDE] });
    const button = [...rail().querySelectorAll('button')].find((b) =>
      b.textContent?.includes('Gastar movimento'),
    )!;
    button.click();
    await draw();
    expect(calls.filter((c) => c.name === 'spendMovement')).toHaveLength(1);
  });

  it('keeps them in the card below 1280 px', async () => {
    const { card, rail } = await mount({ matches: [LAPTOP] });
    for (const part of MOVED) {
      expect(card().querySelectorAll(part)).toHaveLength(1);
      expect(rail().querySelectorAll(part)).toHaveLength(0);
    }
  });

  it('keeps them in the card on a map', async () => {
    // On a map the card itself is in the rail.
    const { el, card } = await mount({ matches: [LAPTOP, WIDE], theatre: false });
    for (const part of ['.stats', '.chips']) {
      expect(card().querySelectorAll(part)).toHaveLength(1);
      expect(el.querySelectorAll(part)).toHaveLength(1);
    }
    expect(el.querySelector('[aria-label="O Wight neste turno"]')).toBeNull();
  });
});
