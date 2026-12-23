import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';

import {
  CombatantKind,
  GetMoveOptionsResponseSchema,
  MoveMode,
  ReachableSquareSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { JumpLimitsSchema } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { textOf } from '../../../../core/combat/contest-testing';
import type { WayChoice } from '../../../../core/combat/move-ways';
import { MovePage } from './move-page';

// The states of the board "A pé ou voando e derrubado no mapa" (#1229, #1164): a Coruja that walks 1,5 m and flies 18,0 m.

const owl = (over: object = {}) =>
  combatant({
    id: 'owl',
    label: 'Coruja',
    kind: CombatantKind.PLAYER,
    mine: true,
    col: 8,
    row: 7,
    speedFt: 60,
    speedDft: 600,
    speedFlyFt: 60,
    movementLeftFt: 60,
    movementLeftDft: 600,
    airborne: true,
    ...over,
  });

const choice = (over: Partial<WayChoice> = {}): WayChoice => ({
  selected: MoveMode.FLY,
  walkDft: 50,
  flyDft: 600,
  takeOffBlocked: false,
  ...over,
});

const limits = (over: object = {}) =>
  create(JumpLimitsSchema, {
    longRunningDft: 50,
    longStandingDft: 20,
    highRunningDft: 30,
    highStandingDft: 10,
    ...over,
  });

const answer = (left: number) =>
  create(GetMoveOptionsResponseSchema, {
    movementLeftDft: left,
    reachable: [create(ReachableSquareSchema, { col: 9, row: 7, costDft: 50, leftAfterDft: 0 })],
  });

function setup(inputs: Record<string, unknown> = {}, who = owl()) {
  const fixture = TestBed.createComponent(MovePage);
  const ref = fixture.componentRef;
  ref.setInput(
    'encounter',
    encounter({ combatants: [who], currentCombatantId: who.id, turnGroupIds: [who.id] }),
  );
  ref.setInput('image', { url: '/images/x', width: 2000, height: 1400 });
  ref.setInput('options', answer(600));
  ref.setInput('ways', choice());
  ref.setInput('jumps', limits());
  for (const [name, value] of Object.entries(inputs)) {
    ref.setInput(name, value);
  }
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const choose = (col: number, row: number) => {
    (fixture.componentInstance as unknown as { choose(s: object): void }).choose({ col, row });
    fixture.detectChanges();
  };
  const labels = () => Array.from(el.querySelectorAll('.seg__item'), (l) => textOf(l));
  const radio = (label: string) =>
    Array.from(el.querySelectorAll('label'))
      .find((l) => textOf(l).includes(label))!
      .querySelector('input')!;
  const groups = () =>
    Array.from(el.querySelectorAll('[role="radiogroup"]'), (g) => g.getAttribute('aria-label'));
  const go = () => el.querySelector<HTMLButtonElement>('.move__go')!;
  return { fixture, el, choose, labels, radio, groups, go };
}

describe('MovePage: "A pé" or "Voando"', () => {
  it('opens on where the creature is, with what is left under each way and no jump in the air', () => {
    const { el, labels, radio, groups } = setup();
    expect(labels().join(' | ')).toContain('A pé · 1,5 m');
    expect(labels().join(' | ')).toContain('Voando · 18,0 m');
    expect(radio('Voando').checked).toBe(true);
    expect(groups()).toEqual(['A pé ou voando']);
    expect(textOf(el.querySelector('.move__lead')!)).toContain('Restam 18,0 m de 18,0 m');
  });

  it('only asks to change the way: nothing moves, and "Andar | Saltar" comes back on foot', () => {
    const { fixture, radio, groups, el } = setup();
    const asked: MoveMode[] = [];
    const moved: unknown[] = [];
    fixture.componentInstance.wayChange.subscribe((m) => asked.push(m));
    fixture.componentInstance.confirm.subscribe((s) => moved.push(s));
    radio('A pé').click();
    expect(asked).toEqual([MoveMode.WALK]);
    fixture.componentRef.setInput('ways', choice({ selected: MoveMode.WALK }));
    fixture.componentRef.setInput('options', answer(50));
    fixture.detectChanges();
    expect(groups()).toEqual(['A pé ou voando', 'Como se mover']);
    expect(textOf(el.querySelector('.move__lead')!)).toContain('Restam 1,5 m de 1,5 m');
    expect(moved).toEqual([]);
  });

  it('states the total of the way shown, not the most of the two, for a creature that landed', () => {
    const { el } = setup(
      {
        ways: choice({ selected: MoveMode.WALK, walkDft: 100, flyDft: 500 }),
        options: answer(100),
      },
      owl({ airborne: false, speedDft: 500, movementLeftDft: 500 }),
    );
    expect(textOf(el.querySelector('.move__lead')!)).toContain('Restam 3,0 m de 3,0 m');
    expect(textOf(el.querySelector('.move__lead')!)).not.toContain('15,0 m');
  });

  it('says the way on the cost card', () => {
    const { choose, el } = setup();
    choose(9, 7);
    expect(textOf(el.querySelector('.status__text')!)).toBe('Voando. Depois restam 0,0 m.');
  });

  it('refuses the own square while flying', () => {
    const { choose, el, go } = setup();
    choose(8, 7);
    expect(textOf(el.querySelector('.err__title')!)).toBe('Você já está aqui');
    expect(go().getAttribute('aria-disabled')).toBe('true');
  });

  it('lands on its own square with "A pé", for nothing, even with nothing left on foot', () => {
    const { fixture, choose, el, go } = setup({
      ways: choice({ selected: MoveMode.WALK, walkDft: 0 }),
      options: create(GetMoveOptionsResponseSchema, { movementLeftDft: 0 }),
    });
    const moved: unknown[] = [];
    fixture.componentInstance.confirm.subscribe((s) => moved.push(s));
    choose(8, 7);
    expect(textOf(el.querySelector('.status__title')!)).toBe('Mover 0,0 m');
    expect(textOf(el.querySelector('.status__text')!)).toBe('A pé. Depois restam 0,0 m.');
    expect(textOf(go())).toContain('Mover para cá');
    go().click();
    expect(moved).toEqual([{ col: 8, row: 7 }]);
  });

  it('lands by a tap on its own token', () => {
    const { fixture, el } = setup({ ways: choice({ selected: MoveMode.WALK }) });
    el.querySelector<HTMLElement>('.cm__surface')!.getBoundingClientRect = () =>
      ({ left: 0, top: 0, width: 200, height: 140 }) as DOMRect;
    el.querySelector<HTMLElement>('[data-id="owl"]')!.dispatchEvent(
      new MouseEvent('click', { clientX: 85, clientY: 75, bubbles: true }),
    );
    fixture.detectChanges();
    expect(textOf(el.querySelector('.status__title')!)).toBe('Mover 0,0 m');
  });

  it('keeps the own square refused for a creature already on the ground', () => {
    const { choose, el } = setup(
      { ways: choice({ selected: MoveMode.WALK }) },
      owl({ airborne: false }),
    );
    choose(8, 7);
    expect(textOf(el.querySelector('.err__title')!)).toBe('Você já está aqui');
  });

  it('turns "Voando" and "Saltar" off with one reason for a prone creature on the ground', () => {
    const { el, radio } = setup(
      {
        ways: choice({ selected: MoveMode.WALK, takeOffBlocked: true }),
        jumps: limits({ standUpFirst: true }),
      },
      owl({ airborne: false, crawling: true }),
    );
    const why = el.querySelector('.move__why')!;
    expect(textOf(why)).toContain('Levante-se antes de saltar ou voar.');
    expect(why.parentElement?.getAttribute('role')).toBe('status');
    for (const name of ['Voando', 'Saltar']) {
      expect(radio(name).disabled).toBe(true);
      expect(radio(name).getAttribute('aria-describedby')).toBe(why.id);
    }
    expect(radio('Andar').hasAttribute('aria-describedby')).toBe(false);
  });

  it('turns "Saltar" alone off for a prone creature that only walks', () => {
    const { el, radio, groups } = setup(
      { ways: null, jumps: limits({ standUpFirst: true }) },
      owl({ airborne: false }),
    );
    expect(groups()).toEqual(['Como se mover']);
    expect(radio('Saltar').disabled).toBe(true);
    expect(textOf(el.querySelector('.move__why')!)).toContain('Levante-se antes de saltar.');
    expect(textOf(el.querySelector('.move__why')!)).not.toContain('voar');
  });

  it('is the page of today with no choice, and names the sides alone while unread', () => {
    const none = setup({ ways: null });
    expect(none.groups()).toEqual(['Como se mover']);
    TestBed.resetTestingModule();
    const unread = setup({ ways: choice({ walkDft: null, flyDft: null }) });
    expect(unread.labels().slice(0, 2)).toEqual(['A pé', 'Voando']);
  });

  it('shows the movement left after some was moved, under the other way, as the server says', () => {
    const { el } = setup(
      { ways: choice({ selected: MoveMode.WALK }), options: answer(40) },
      owl({ movementUsedDft: 10, movementLeftDft: 590 }),
    );
    expect(textOf(el.querySelector('.move__lead')!)).toContain(
      'Restam 1,2 m de 1,5 m (0 quadrados de 1,5 m). Você já se moveu 0,3 m.',
    );
  });

  const release = (master: boolean) => ({
    master,
    band: { title: '', lines: [] },
    note: '',
    gone: null,
  });

  it('offers the choice on the release of a readied move, with names only for the master', () => {
    const mine = setup({ release: release(false) });
    expect(mine.labels().slice(0, 2)).toEqual(['A pé · 1,5 m', 'Voando · 18,0 m']);
    TestBed.resetTestingModule();
    const theirs = setup({ release: release(true) });
    expect(theirs.labels().slice(0, 2)).toEqual(['A pé', 'Voando']);
  });

  it('states no number of the other way while the chosen one is not read', () => {
    const { el } = setup({
      ways: choice({ selected: MoveMode.WALK, walkDft: null, flyDft: null }),
      options: null,
      optionsFailed: true,
    });
    expect(textOf(el.querySelector('.move__lead')!)).toBe('');
    expect(textOf(el)).not.toContain('18,0 m');
    expect(textOf(el)).not.toContain('Alcance de');
  });

  it('adds what a crawl costs on the card (board state 4)', () => {
    const { el, choose } = setup(
      {
        ways: choice({ selected: MoveMode.WALK }),
        options: create(GetMoveOptionsResponseSchema, {
          movementLeftDft: 300,
          reachable: [
            create(ReachableSquareSchema, {
              col: 9,
              row: 7,
              costDft: 100,
              crawlExtraDft: 50,
              leftAfterDft: 200,
            }),
          ],
        }),
      },
      owl({ airborne: false, crawling: true, movementLeftDft: 300, movementLeftFt: 30 }),
    );
    choose(9, 7);
    expect(textOf(el.querySelector('.status__extra')!)).toContain('rastejando');
  });

  it('scrolls the page to a chosen square the cost card covers, and leaves one that shows', async () => {
    const scrolled = vi.spyOn(window, 'scrollBy').mockImplementation(() => undefined);
    // A phone: no media query holds (the unit tests' default is the wide layout).
    const media = vi.spyOn(window, 'matchMedia').mockReturnValue({
      matches: false,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    } as unknown as MediaQueryList);
    const { fixture, el, choose } = setup();
    const at = (top: number) => () => ({ top }) as DOMRect;
    // The map starts 100px down, the dock at 300px; row 7 of 30px squares is 310 to 340.
    const map = el.querySelector<HTMLElement>('.move__scroll')!;
    map.getBoundingClientRect = at(100);
    // Tall enough that the map itself has nothing to scroll.
    Object.defineProperty(map, 'clientHeight', { value: 300 });
    Object.defineProperty(map, 'clientWidth', { value: 390 });
    map.scrollTop = 0;
    el.querySelector<HTMLElement>('.move__dock')!.getBoundingClientRect = at(300);
    choose(9, 7);
    await fixture.whenStable();
    expect(scrolled).toHaveBeenCalledExactlyOnceWith({ top: 48, behavior: 'smooth' });
    scrolled.mockClear();
    choose(9, 2);
    await fixture.whenStable();
    expect(scrolled).not.toHaveBeenCalled();
    scrolled.mockRestore();
    media.mockRestore();
  });

  it("says the server's refusal of a creature that fell prone (board state 6)", () => {
    const said =
      'Quem está derrubado só rasteja. Levante-se antes de saltar ou voar. Nada foi mudado.';
    const { el } = setup({ serverError: said });
    expect(textOf(el.querySelector('[role="alert"]')!)).toContain(said);
  });
});
