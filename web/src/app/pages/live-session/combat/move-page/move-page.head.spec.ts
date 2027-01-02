import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';

import {
  CombatantKind,
  GetMoveOptionsResponseSchema,
  ReachableSquareSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { MovePage } from './move-page';

const plain = (t: string | null | undefined) =>
  (t ?? '')
    .replace(/\u00a0/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();

const toren = combatant({
  id: 'toren',
  label: 'Toren',
  kind: CombatantKind.PLAYER,
  mine: true,
  col: 8,
  row: 7,
  speedFt: 30,
  speedDft: 300,
  movementLeftFt: 30,
  movementLeftDft: 300,
});
const goblin = combatant({ id: 'g2', label: 'Goblin 2', col: 2, row: 2 });
const options = create(GetMoveOptionsResponseSchema, {
  movementLeftDft: 300,
  reachable: [create(ReachableSquareSchema, { col: 9, row: 8, costDft: 71, leftAfterDft: 229 })],
});

function setup(over: { current?: string; master?: boolean; used?: number } = {}) {
  const fixture = TestBed.createComponent(MovePage);
  const ref = fixture.componentRef;
  const current = over.current ?? 'toren';
  const me = over.used ? { ...toren, movementUsedDft: over.used } : toren;
  ref.setInput(
    'encounter',
    encounter({
      round: 2,
      combatants: [me, goblin],
      currentCombatantId: current,
      turnGroupIds: [current],
    }),
  );
  ref.setInput('image', { url: '/images/x', width: 2000, height: 1400 });
  ref.setInput('mapName', 'A caverna');
  ref.setInput('options', options);
  ref.setInput('isMaster', over.master ?? false);
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  return { fixture, el, text: (s: string) => plain(el.querySelector(s)?.textContent) };
}

describe('MovePage: the head and the dock', () => {
  afterEach(() => vi.unstubAllGlobals());
  beforeEach(() => {
    vi.stubGlobal('matchMedia', (query: string) => ({
      matches: false,
      media: query,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    }));
  });

  it('heads the page with the way back, the title, whose turn it is and what is left', () => {
    const { el, text } = setup();
    expect(el.querySelector('.bar__back')?.getAttribute('aria-label')).toBe('Voltar ao combate');
    expect(text('h1')).toBe('Mover Toren');
    expect(text('.bar__sub')).toBe('Sua vez · Rodada 2');
    expect(text('.bar__left')).toBe('Restam 9,0 m');
    expect(el.querySelector('app-live-pill')).toBeNull();
    expect(el.textContent).not.toContain('Sessão');
    expect(el.querySelector('.move__lead')).toBeNull();
  });

  it('says only the round off the turn and for the master', () => {
    expect(setup({ current: 'g2' }).text('.bar__sub')).toBe('Rodada 2');
    expect(setup({ master: true }).text('.bar__sub')).toBe('Rodada 2');
  });

  it('asks for a square in the box while nothing is chosen', () => {
    const { text } = setup();
    expect(text('app-move-status [role="status"]:not([data-testid])')).toBe(
      'Toque num quadrado destacado',
    );
  });

  it('keeps over the map what was already moved, and nothing when nothing was', () => {
    expect(setup({ used: 100 }).text('.move__lead')).toBe('Você já se moveu 3,0 m.');
    expect(setup().el.querySelector('.move__lead')).toBeNull();
  });

  it('puts the arrows in the dock and "Cancelar" before "Mover para cá"', () => {
    const { el } = setup();
    expect(el.querySelector('.move__dock app-move-adjust')).not.toBeNull();
    expect(el.querySelector('.move__main app-move-adjust')).toBeNull();
    expect(
      [...el.querySelectorAll('.move__foot button')].map((b) =>
        plain(b.textContent).replace(/^arrow_forward ?/, ''),
      ),
    ).toEqual(['Cancelar', 'Mover para cá']);
  });
});
