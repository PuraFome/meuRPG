import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';

import {
  CombatantKind,
  GetMoveOptionsResponseSchema,
  ReachableSquareSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { JumpLimitsSchema } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { moveReleaseView } from '../../../../core/combat/move-release';
import { MovePage } from './move-page';

// What the squares need to stay where they are between two taps: everything said stands in one box, and what comes with a
// choice has its room from the opening. The sizes are measured in the browser (e2e).
const toren = combatant({
  id: 'toren',
  label: 'Toren',
  kind: CombatantKind.PLAYER,
  mine: true,
  col: 3,
  row: 4,
  speedFt: 30,
  speedDft: 300,
  movementLeftFt: 30,
  movementLeftDft: 300,
});

const options = create(GetMoveOptionsResponseSchema, {
  movementLeftDft: 300,
  reachable: [
    create(ReachableSquareSchema, {
      col: 4,
      row: 4,
      costDft: 50,
      leftAfterDft: 250,
      knownTrapName: 'Fosso',
    }),
  ],
});

function setup(inputs: Record<string, unknown> = {}, who = toren) {
  const fixture = TestBed.createComponent(MovePage);
  const ref = fixture.componentRef;
  ref.setInput(
    'encounter',
    encounter({ combatants: [who], currentCombatantId: 'toren', turnGroupIds: ['toren'] }),
  );
  ref.setInput('image', { url: '/images/x', width: 2000, height: 1400 });
  ref.setInput('options', options);
  ref.setInput(
    'jumps',
    create(JumpLimitsSchema, { longStandingDft: 100, longRunningDft: 200 } as never),
  );
  for (const [name, value] of Object.entries(inputs)) {
    ref.setInput(name, value);
  }
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const tap = (col: number, row: number) => {
    ref.setInput('start', { col, row });
    fixture.detectChanges();
    TestBed.tick();
    fixture.detectChanges();
  };
  const entry = () =>
    el.querySelector<HTMLElement>('.move__legend li:has(.mr-swatch--chosen)') ?? null;
  return { fixture, ref, el, tap, entry };
}

describe('MovePage: a tap moves no square', () => {
  beforeEach(() => {
    vi.stubGlobal('matchMedia', (query: string) => ({
      matches: false,
      media: query,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    }));
  });
  afterEach(() => vi.unstubAllGlobals());

  it('keeps the room of "Quadrado escolhido" in the legend before any choice', () => {
    const t = setup();
    expect(t.entry()?.textContent).toContain('Quadrado escolhido');
    expect(t.entry()!.style.visibility).toBe('hidden');
    t.tap(4, 4);
    expect(t.entry()!.style.visibility).toBe('');
  });

  it('names the room "Espaço escolhido" from the opening for a large mover', () => {
    const t = setup({}, { ...toren, spaceSquares: 2 });
    expect(t.entry()?.textContent).toContain('Espaço escolhido');
  });

  it('says everything in one box that is reached by keyboard and has a name', () => {
    const t = setup({ optionsFailed: true, lockedDoor: true });
    const body = t.el.querySelector('.move__body')!;
    expect(Array.from(body.children).map((c) => c.className || c.localName)).toEqual([
      'move__said',
      'app-move-adjust',
    ]);
    const box = body.querySelector<HTMLElement>('.move__said > [role="group"]')!;
    expect(box.getAttribute('tabindex')).toBe('0');
    expect(box.getAttribute('aria-label')).toBeTruthy();
    expect(box.textContent).toContain('A porta está trancada.');
    expect(box.textContent).toContain('Não deu para ler o alcance.');
    expect(box.querySelector('app-move-status')).not.toBeNull();
    t.tap(4, 4);
    t.ref.setInput('serverError', 'Não deu para mover.');
    t.fixture.detectChanges();
    expect(box.querySelector('[role="alert"]')?.textContent).toContain('Não deu para mover.');
  });

  it('puts the box back at its top at each new choice', () => {
    const t = setup();
    t.tap(4, 4);
    const scrollTo = vi.fn();
    t.el.querySelector<HTMLElement>('.move__talk')!.scrollTo = scrollTo;
    t.tap(3, 3);
    expect(scrollTo).toHaveBeenCalledWith({ top: 0 });
  });

  it('asks about a trap with the buttons stacked as the ones of a released move', () => {
    const release = moveReleaseView(
      {
        windowId: 'w',
        readiedId: 'r',
        reactorId: 'toren',
        reactor: 'Toren',
        trigger: 'x',
        master: false,
      },
      'vez do Ogro',
      null,
    );
    const t = setup({ release });
    t.tap(4, 4);
    t.el.querySelector<HTMLButtonElement>('.move__go')!.click();
    t.fixture.detectChanges();
    expect(t.el.querySelector('.move__ask')).not.toBeNull();
    expect(t.el.querySelector('.move__ask ~ .move__buttons--stack')).not.toBeNull();
  });
});
