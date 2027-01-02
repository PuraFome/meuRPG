import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';

import {
  CombatantKind,
  GetMoveOptionsResponseSchema,
  MoveMode,
  ReachableSquareSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { JumpLimitsSchema } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { CombatMap } from '../../../../shared/combat-map/combat-map';
import { MovePage } from './move-page';

const plain = (t: string | null | undefined) =>
  (t ?? '')
    .replace(/\u00a0/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();

const brisa = (over: Partial<Parameters<typeof combatant>[0]> = {}) =>
  combatant({
    id: 'brisa',
    label: 'Brisa',
    kind: CombatantKind.PLAYER,
    mine: true,
    col: 2,
    row: 2,
    speedFt: 30,
    speedDft: 300,
    movementLeftFt: 30,
    movementLeftDft: 300,
    conditions: ['condition:prone'],
    crawling: true,
    standUpCostDft: 150,
    ...over,
  });
const stood = brisa({
  conditions: [],
  crawling: false,
  movementLeftFt: 15,
  movementLeftDft: 150,
  movementUsedDft: 150,
});

const square = (over: object = {}) =>
  create(ReachableSquareSchema, {
    col: 3,
    row: 2,
    costDft: 200,
    pathDft: 100,
    crawlExtraDft: 100,
    leftAfterDft: 100,
    ...over,
  });
const optionsOf = (reachable = [square()], movementLeftDft = 300) =>
  create(GetMoveOptionsResponseSchema, { movementLeftDft, reachable });

function setup(who = brisa(), over: { inputs?: Record<string, unknown> } = {}) {
  const fixture = TestBed.createComponent(MovePage);
  const ref = fixture.componentRef;
  const at = (c = who) =>
    encounter({ combatants: [c], currentCombatantId: c.id, turnGroupIds: [c.id] });
  ref.setInput('encounter', at());
  ref.setInput('image', { url: '/images/x', width: 2000, height: 1400 });
  ref.setInput('options', optionsOf());
  ref.setInput('jumps', create(JumpLimitsSchema, { standUpFirst: true, longRunningDft: 100 }));
  for (const [name, value] of Object.entries(over.inputs ?? {})) {
    ref.setInput(name, value);
  }
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  document.body.appendChild(el);
  const text = (s: string) => plain(el.querySelector(s)?.textContent);
  const map = () =>
    fixture.debugElement.query(By.directive(CombatMap)).componentInstance as CombatMap;
  const button = () =>
    el.querySelector<HTMLButtonElement>('app-move-crawl button[aria-label="Levantar-se"]');
  const choose = () => {
    map().choose.emit({ col: 3, row: 2 });
    fixture.detectChanges();
  };
  const become = (c = stood) => {
    ref.setInput('encounter', at(c));
    fixture.detectChanges();
    TestBed.tick();
    fixture.detectChanges();
  };
  const stands = vi.fn();
  fixture.componentInstance.standUp.subscribe(stands);
  return { fixture, ref, el, text, map, button, choose, become, stands };
}

describe('MovePage: a prone character crawls, and stands up there (#1924)', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    document.body.innerHTML = '';
  });
  beforeEach(() => {
    vi.stubGlobal('matchMedia', (query: string) => ({
      matches: false,
      media: query,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    }));
  });

  it('says how far the crawl goes and offers to stand up, between the choices and the map', () => {
    const { el, text, map } = setup();
    expect(text('.crawl__line')).toBe('Rastejando, cada metro conta dobrado: até 4,5 m.');
    expect(text('app-move-crawl app-action-row')).toContain('Gasta 4,5 m. Depois restam 4,5 m.');
    const order = Array.from(el.querySelectorAll('app-move-choices, app-move-crawl, .move__map'));
    expect(order.map((n) => n.tagName)).toEqual(['APP-MOVE-CHOICES', 'APP-MOVE-CRAWL', 'DIV']);
    // The circle and the legend have the crawl's radius: half of what is left.
    expect(map().reach()?.leftDft).toBe(150);
    expect(text('.move__legend')).toContain('Alcance de 4,5 m');
    expect(text('.bar__left')).toBe('Restam 9,0 m');
    expect(el.textContent).not.toContain('Você já está');
    expect(text('app-move-crawl')).not.toContain('você');
  });

  it('halves what is left, not the speed', () => {
    const { text, map } = setup(brisa({ movementLeftFt: 15, movementLeftDft: 150 }));
    expect(text('.crawl__line')).toContain('até 2,1 m');
    expect(map().reach()?.leftDft).toBe(70);
  });

  it('leaves the crawl to a creature on the ground: one in the air has no line and no row', () => {
    const { el, button, map } = setup(brisa({ crawling: false }), {
      inputs: { options: optionsOf([square({ crawlExtraDft: 0 })]) },
    });
    expect(el.querySelector('.crawl__line')).toBeNull();
    expect(button()).toBeNull();
    expect(map().reach()?.leftDft).toBe(300);
  });

  it('puts the cost with what is left on one line and its parts under it, with no line in bold', () => {
    const { el, text, choose } = setup();
    choose();
    expect(text('.status__title')).toBe('Mover 6,0 m');
    expect(text('.status__text:not(.status__parts)')).toBe('Depois restam 3,0 m.');
    expect(text('.status__parts')).toBe('3,0 m do caminho + 3,0 m rastejando.');
    expect(el.querySelector('.status__extra')).toBeNull();
  });

  it('keeps the line in bold when the crawl is not the only extra', () => {
    const { text, choose } = setup(brisa(), {
      inputs: { options: optionsOf([square({ swimExtraDft: 100, costDft: 300 })]) },
    });
    choose();
    expect(text('.status__extra')).toContain('nadando');
  });

  it('stands up at once and stays: choice cleared, no old squares, focus on the title, and said aloud', () => {
    const t = setup();
    t.choose();
    t.button()!.click();
    expect(t.stands).toHaveBeenCalledTimes(1);

    t.become();
    expect(t.el.querySelector('.crawl__line')).toBeNull();
    expect(t.button()).toBeNull();
    // Until the new options come, neither the old squares nor the circle.
    expect(t.map().reach()).toBeNull();
    expect(t.el.querySelector('.move__go')!.classList).toContain('move__go--off');
    expect(t.text('.status')).toBe('Toque num quadrado destacado');
    expect(t.text('.bar__left')).toBe('Restam 4,5 m');
    expect(t.text('app-move-crawl [role="status"]')).toBe('Brisa se levantou. Restam 4,5 m.');
    expect(document.activeElement).toBe(t.el.querySelector('h1'));

    t.ref.setInput('options', optionsOf([square({ crawlExtraDft: 0, costDft: 100 })], 150));
    t.fixture.detectChanges();
    expect(t.map().reach()?.leftDft).toBe(150);
    expect(t.map().reach()?.squares).toEqual([{ col: 3, row: 2 }]);
  });

  it('keeps the row, off, with the reason that describes the button, said once', () => {
    const t = setup(brisa({ movementLeftFt: 10, movementLeftDft: 100 }));
    expect(t.text('app-move-crawl .row__detail')).toBe('Gasta 4,5 m.');
    const why = t.el.querySelector('app-move-crawl .row__why')!;
    expect(plain(why.textContent)).toContain('Faltam 1,5 m de movimento.');
    expect(t.button()!.getAttribute('aria-describedby')).toBe(why.id);
    expect(t.text('app-move-crawl app-action-row').split('Faltam')).toHaveLength(2);
    expect(t.button()!.getAttribute('aria-disabled')).toBe('true');
    t.button()!.click();
    expect(t.stands).not.toHaveBeenCalled();
  });

  it('says nothing of "se moveu" once it stood up', () => {
    const t = setup();
    t.button()!.click();
    t.become();
    expect(t.el.textContent).not.toContain('se moveu');
  });

  it('forgets a press that was refused or cancelled: standing up elsewhere says nothing', () => {
    const t = setup();
    t.choose();
    t.button()!.click();
    for (const busy of [true, false]) {
      t.ref.setInput('busy', busy);
      t.fixture.detectChanges();
      TestBed.tick();
    }
    t.become();
    expect(t.text('app-move-crawl [role="status"]')).toBe('');
    expect(document.activeElement).not.toBe(t.el.querySelector('h1'));
    expect(t.fixture.componentInstance['chosen']()).not.toBeNull();
  });

  it('says it stood up once: what changes later is not said again and takes no focus', () => {
    const t = setup();
    t.button()!.click();
    t.become();
    t.el.querySelector<HTMLElement>('h1')!.blur();
    t.become({ ...stood, movementLeftFt: 5, movementLeftDft: 50 });
    expect(t.text('app-move-crawl [role="status"]')).toBe('Brisa se levantou. Restam 4,5 m.');
    expect(document.activeElement).not.toBe(t.el.querySelector('h1'));
  });

  it('confirms no square while the squares of the crawl are old', () => {
    const t = setup();
    const moves = vi.fn();
    t.fixture.componentInstance.confirm.subscribe(moves);
    t.become();
    t.choose();
    const go = t.el.querySelector<HTMLButtonElement>('.move__go')!;
    expect(go.classList).toContain('move__go--off');
    go.click();
    expect(moves).not.toHaveBeenCalled();
    // The read that should replace them failed: as with any options that could not be read.
    t.ref.setInput('optionsFailed', true);
    t.fixture.detectChanges();
    expect(go.classList).not.toContain('move__go--off');
  });

  it('lights and confirms the squares of a Prone creature in the air that chose "A pé"', () => {
    const ways = { selected: MoveMode.WALK, walkDft: 300, flyDft: 300, takeOffBlocked: false };
    const t = setup(brisa({ crawling: false, airborne: true }), { inputs: { ways } });
    expect(t.map().reach()?.squares).toEqual([{ col: 3, row: 2 }]);
    const off = () => t.el.querySelector('.move__go')!.classList.contains('move__go--off');
    t.choose();
    expect(off()).toBe(false);
    t.map().choose.emit({ col: 2, row: 2 });
    t.fixture.detectChanges();
    expect(off()).toBe(false);
  });

  it('turns the row off while the turn waits, with why', () => {
    const t = setup(brisa(), { inputs: { locked: 'Esperando o mestre' } });
    expect(t.button()!.getAttribute('aria-disabled')).toBe('true');
    const why = t.el.querySelector('app-move-crawl .row__why')!;
    expect(plain(why?.textContent)).toContain('Esperando o mestre');
    expect(t.button()!.getAttribute('aria-describedby')).toBe(why.id);
    t.button()!.click();
    expect(t.stands).not.toHaveBeenCalled();
  });

  it('counts what stays from what the page shows as left, which a drag halves', () => {
    const halved = create(GetMoveOptionsResponseSchema, {
      movementLeftDft: 150,
      draggingHalved: true,
    });
    const t = setup(brisa({ standUpCostDft: 100 }), { inputs: { options: halved } });
    expect(t.text('.bar__left')).toBe('Restam 4,5 m');
    expect(t.text('app-move-crawl .row__detail')).toBe('Gasta 1,5 m. Depois restam 3,0 m.');
  });

  it('says no "Depois restam" when the answer has less left and does not say it is halved', () => {
    const less = create(GetMoveOptionsResponseSchema, { movementLeftDft: 150 });
    const t = setup(brisa(), { inputs: { options: less } });
    expect(t.text('app-move-crawl .row__detail')).toBe('Gasta 4,5 m.');
  });

  it('says only the cost while it cannot know what is left', () => {
    const t = setup(brisa(), { inputs: { options: null } });
    expect(t.text('app-move-crawl .row__detail')).toBe('Gasta 4,5 m.');
  });

  it('says why a creature with no speed cannot stand up', () => {
    const t = setup(brisa({ standUpCostDft: 0 }));
    expect(t.text('app-move-crawl app-action-row')).toContain('Sem velocidade');
    expect(t.button()!.getAttribute('aria-disabled')).toBe('true');
  });

  it('marks the choices for a short screen, where "Saltar" and its reason go', () => {
    const t = setup();
    expect(t.el.querySelector('.move')!.classList).toContain('move--stuck');
    t.become();
    expect(t.el.querySelector('.move')!.classList).not.toContain('move--stuck');
  });

  it('offers no "Levantar-se" on a readied move, made off the turn', () => {
    const release = { band: { title: 'x', text: 'y' }, note: '', master: false };
    const { el, button } = setup(brisa(), { inputs: { release } });
    expect(el.querySelector('.crawl__line')).not.toBeNull();
    expect(button()).toBeNull();
  });

  it('has no crawl on "Ver mapa"', () => {
    const { el } = setup(brisa(), { inputs: { readOnly: true } });
    expect(el.querySelector('.crawl__line')).toBeNull();
  });
});
