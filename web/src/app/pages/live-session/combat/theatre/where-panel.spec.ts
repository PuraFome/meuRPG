import { TestBed } from '@angular/core/testing';
import { Code, ConnectError } from '@connectrpc/connect';

import {
  type Combatant,
  CombatantKind,
  CombatantSide,
  CoverDegree,
  EncounterMode,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { settle } from '../../../../../test-settle';
import { CoverPanel } from './cover-panel';
import { NoMapPanel } from './no-map-panel';

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();
const button = (el: HTMLElement, name: string) =>
  Array.from(el.querySelectorAll('button')).find(
    (b) => b.getAttribute('aria-label') === name || plain(b.textContent) === name,
  ) as HTMLButtonElement;

const hero = (id: string, label: string, besideIds: string[] = [], over: Partial<Combatant> = {}) =>
  combatant({
    id,
    label,
    kind: CombatantKind.PLAYER,
    side: CombatantSide.PARTY,
    besideIds,
    ...over,
  });
const foe = (id: string, label: string, besideIds: string[] = [], over: Partial<Combatant> = {}) =>
  combatant({ id, label, besideIds, ...over });

function setup(
  all: Combatant[],
  opts: { targets?: Combatant[]; fail?: unknown; after?: Combatant[] } = {},
) {
  const theatre = (combatants: Combatant[], revision: number) =>
    encounter({ mode: EncounterMode.THEATRE, combatants, revision });
  const state = new CombatState();
  state.apply(theatre(all, 1));
  const setCover = vi.fn(async () => {
    if (opts.fail) {
      throw opts.fail;
    }
    return theatre(all, 2);
  });
  const get = vi.fn(async () => theatre(opts.after ?? all, 3));
  TestBed.configureTestingModule({
    providers: [{ provide: CombatClient, useValue: fakeCombatClient({ setCover, get }) }],
  });
  const fixture = TestBed.createComponent(CoverPanel);
  const set = (name: string, value: unknown) => fixture.componentRef.setInput(name, value);
  set('targets', opts.targets ?? all);
  set('everyone', all);
  set('campaignId', 'c');
  set('encounterId', 'enc');
  set('state', state);
  const el = fixture.nativeElement as HTMLElement;
  document.body.appendChild(el);
  fixture.detectChanges();
  const rows = () => Array.from(el.querySelectorAll('li.target'), (li) => plain(li.textContent));
  const box = (name: string) =>
    Array.from(el.querySelectorAll('app-check-row'))
      .find((r) => plain(r.textContent).includes(name))!
      .querySelector('input')!;
  const tap = async (b: HTMLElement) => {
    b.click();
    await settle(fixture);
  };
  return { fixture, el, state, setCover, get, rows, box, tap };
}

afterEach(() => document.body.replaceChildren());

describe('"Onde cada um está": the panel', () => {
  const lead =
    'Sem mapa, vale o que você marca: a cobertura de cada um e quem está junto de quem, a até 1,5 m.';
  const foot =
    'Um ataque corpo a corpo de 1,5 m marca os dois sozinho. Quem gasta movimento sai de perto de todos; a cobertura fica.';

  it('says the title, the lead and the foot, and no "Junto de" when nobody is beside anyone', () => {
    const s = setup([foe('o', 'Orc'), foe('g', 'Goblin 1')]);
    const text = plain(s.el.textContent);
    expect(plain(s.el.querySelector('h3')?.textContent)).toBe('Onde cada um está');
    expect(text).toContain(lead);
    expect(text).toContain(foot);
    expect(text).not.toContain('Junto de');
    expect(button(s.el, 'Mudar onde Orc está')).toBeTruthy();
  });

  it('names one, two, three and, past three, two and "e mais N", with all of them for a screen reader', () => {
    const all = [
      hero('a', 'Lira'),
      hero('b', 'Dorn'),
      hero('c', 'Lobo 1'),
      hero('d', 'Lobo 2'),
      hero('e', 'Lobo 3'),
      foe('o1', 'Orc 1', ['a']),
      foe('o2', 'Orc 2', ['b', 'a']),
      foe('o3', 'Orc 3', ['c', 'a', 'b']),
      foe('o4', 'Orc 4', ['e', 'd', 'c', 'b', 'a']),
    ];
    const s = setup(all, { targets: all.slice(5) });
    const lines = Array.from(s.el.querySelectorAll('.target__beside .seen'), (n) =>
      plain(n.textContent),
    );
    expect(lines).toEqual([
      'Junto de Lira',
      'Junto de Lira e Dorn',
      'Junto de Lira, Dorn e Lobo 1',
      'Junto de Lira, Dorn e mais 3',
    ]);
    expect(plain(s.el.querySelector('.mr-visually-hidden.all')?.textContent)).toBe(
      'Junto de Lira, Dorn, Lobo 1, Lobo 2 e Lobo 3',
    );
  });

  it('tags a hidden creature "Escondido" and a row an attack just marked "agora"', () => {
    const s = setup([
      foe('s', 'Sombra', ['d'], { hidden: true }),
      hero('d', 'Dorn', ['s'], { besideNewIds: ['s'] }),
    ]);
    const [shade, dorn] = s.rows();
    expect(shade).toContain('Escondido');
    expect(shade).not.toContain('agora');
    expect(dorn).toContain('agora');
    expect(dorn).not.toContain('Escondido');
    expect(s.el.querySelectorAll('li.target--new').length).toBe(1);
  });

  it('says there is nobody to aim at, with no rows and no foot', () => {
    const s = setup([], {});
    const text = plain(s.el.textContent);
    expect(text).toContain(lead);
    expect(text).toContain('Ninguém para mirar agora.');
    expect(text).not.toContain(foot);
  });
});

describe('"Onde cada um está": the editor', () => {
  const all = () => [
    hero('t', 'Dorn', ['w'], { coverMark: CoverDegree.NONE }),
    hero('l', 'Lira'),
    foe('w', 'Orc', ['t']),
    foe('s', 'Sombra'),
    foe('z', 'Goblin 1', [], { defeated: true }),
  ];

  const open = async (s: ReturnType<typeof setup>, name = 'Dorn') => {
    await s.tap(button(s.el, `Mudar onde ${name} está`));
  };

  it('opens on the chosen cover, with the other side standing and the marked ones checked', async () => {
    const s = setup(all(), { targets: [all()[0]] });
    await open(s);
    const text = plain(s.el.textContent);
    expect(text).toContain('Onde está');
    expect(plain(s.el.querySelector('h3')?.textContent)).toBe('Dorn');
    expect(text).toContain('Junto de (a até 1,5 m)');
    const radios = Array.from(s.el.querySelectorAll('[role="radio"]'), (r) => plain(r.textContent));
    expect(radios.map((r) => r.replace(/^check\s*/, ''))).toEqual([
      'Sem',
      'Meia',
      'Três quartos',
      'Total',
    ]);
    expect(
      Array.from(s.el.querySelectorAll('app-check-row'), (r) =>
        plain(r.textContent).replace(/^check\s*/, ''),
      ),
    ).toEqual(['Orc', 'Sombra']);
    expect(s.box('Orc').checked).toBe(true);
    expect(s.box('Sombra').checked).toBe(false);
    expect(document.activeElement?.getAttribute('aria-checked')).toBe('true');
    expect(document.activeElement?.getAttribute('role')).toBe('radio');
  });

  it('says what each cover does under the chips', async () => {
    const s = setup(all(), { targets: [all()[0]] });
    await open(s);
    const line = () => plain(s.el.querySelector('.follow')?.textContent);
    expect(line()).toBe('Sem cobertura.');
    const radios = () => s.el.querySelectorAll<HTMLButtonElement>('[role="radio"]');
    for (const [i, expected] of [
      [1, 'Meia cobertura: +2 na CA e em Destreza.'],
      [2, 'Três quartos: +5 na CA e em Destreza.'],
      [3, 'Total: não dá para mirar.'],
    ] as const) {
      await s.tap(radios()[i]);
      expect(line()).toBe(expected);
    }
  });

  it('saves the cover and the whole list in one call, and gives the focus back to the row', async () => {
    const s = setup(all(), { targets: [all()[0]] });
    await open(s);
    await s.tap(s.el.querySelectorAll<HTMLButtonElement>('[role="radio"]')[1]);
    await s.tap(s.box('Sombra'));
    await s.tap(button(s.el, 'Salvar'));
    expect(s.setCover.mock.calls).toEqual([['c', 'enc', 't', CoverDegree.HALF, ['w', 's']]]);
    expect(plain(s.el.querySelector('h3')?.textContent)).toBe('Onde cada um está');
    expect(document.activeElement).toBe(button(s.el, 'Mudar onde Dorn está'));
  });

  it('sends nothing on "Cancelar", or when nothing changed', async () => {
    const s = setup(all(), { targets: [all()[0]] });
    await open(s);
    await s.tap(button(s.el, 'Cancelar'));
    expect(document.activeElement).toBe(button(s.el, 'Mudar onde Dorn está'));
    await open(s);
    await s.tap(button(s.el, 'Salvar'));
    expect(s.setCover).not.toHaveBeenCalled();
  });

  it('holds both buttons while it saves, the second saying "Salvando…"', async () => {
    const s = setup(all(), { targets: [all()[0]] });
    s.setCover.mockReturnValue(new Promise(() => undefined));
    await open(s);
    await s.tap(s.box('Sombra'));
    await s.tap(button(s.el, 'Salvar'));
    const acts = Array.from(s.el.querySelectorAll<HTMLButtonElement>('.acts button'));
    expect(acts.map((b) => plain(b.textContent))).toEqual(['Cancelar', 'Salvando…']);
    // Held, and not natively disabled: the button pressed keeps the focus.
    expect(acts.map((b) => b.getAttribute('aria-disabled'))).toEqual(['true', 'true']);
    expect(acts.map((b) => b.disabled)).toEqual([false, false]);
    await s.tap(acts[0]);
    await s.tap(acts[1]);
    expect(s.setCover).toHaveBeenCalledTimes(1);
    expect(plain(s.el.querySelector('h3')?.textContent)).toBe('Dorn');
    expect(s.box('Sombra').disabled).toBe(true);
  });

  it('says who left the combat on a refusal, keeps the editor and reads the combat again', async () => {
    const after = all().map((c) => (c.id === 's' ? { ...c, defeated: true } : c));
    const s = setup(all(), {
      targets: [all()[0]],
      fail: new ConnectError('gone', Code.InvalidArgument),
      after,
    });
    await open(s);
    await s.tap(s.box('Sombra'));
    await s.tap(button(s.el, 'Salvar'));
    expect(plain(s.el.querySelector('[role="alert"]')?.textContent)).toContain(
      'Não deu para salvar. Sombra saiu do combate. Confira a lista e salve de novo.',
    );
    expect(s.get).toHaveBeenCalled();
    expect(plain(s.el.querySelector('h3')?.textContent)).toBe('Dorn');
    expect(s.box('Orc').checked).toBe(true);
  });

  it("says any other error of the server with the app's own words", async () => {
    const s = setup(all(), {
      targets: [all()[0]],
      fail: new ConnectError('down', Code.Unavailable),
    });
    await open(s);
    await s.tap(s.box('Sombra'));
    await s.tap(button(s.el, 'Salvar'));
    expect(plain(s.el.querySelector('[role="alert"]')?.textContent)).toContain(
      'Não deu para salvar: o servidor não respondeu. Tente de novo.',
    );
    expect(s.box('Sombra').checked).toBe(true);
  });

  it('opens from the order\'s menu and gives the focus back to its "Mais"', async () => {
    const s = setup(all(), { targets: [] });
    const more = document.createElement('button');
    more.setAttribute('data-more', 'w');
    document.body.appendChild(more);
    const back: string[] = [];
    s.fixture.componentInstance.backToMenu.subscribe((id) => back.push(id));
    s.fixture.componentRef.setInput('request', { id: 'w', n: 1 });
    await settle(s.fixture);
    expect(plain(s.el.querySelector('h3')?.textContent)).toBe('Orc');
    await s.tap(button(s.el, 'Cancelar'));
    expect(back).toEqual(['w']);
    expect(document.activeElement).toBe(more);
  });
});

describe('"Combate sem mapa": who is beside the player', () => {
  const render = (combatants: Combatant[], own: Combatant) => {
    const f = TestBed.createComponent(NoMapPanel);
    f.componentRef.setInput('combatants', combatants);
    f.componentRef.setInput('own', own);
    f.detectChanges();
    const el = f.nativeElement as HTMLElement;
    return {
      el,
      lines: Array.from(el.querySelectorAll('.panel__beside'), (p) =>
        plain(p.textContent).replace(/^join_inner\s*/, ''),
      ),
    };
  };

  it('says who is beside their character, or nobody, in a polite live region', () => {
    const me = hero('t', 'Dorn', ['a', 'b']);
    const near = render([me, foe('a', 'Orc'), foe('b', 'Goblin 1')], me);
    expect(near.lines).toEqual(['Junto de você: Orc e Goblin 1.']);
    expect(near.el.querySelector('[aria-live="polite"] .panel__beside')).not.toBeNull();
    TestBed.resetTestingModule();
    const alone = hero('j', 'Lira');
    expect(render([alone, foe('a', 'Orc')], alone).lines).toEqual(['Ninguém junto de você.']);
  });

  it('adds a line for each creature of theirs that has somebody beside it, and none for the others', () => {
    const me = hero('t', 'Dorn');
    const wolf = (n: number, beside: string[]) =>
      hero(`w${n}`, `Lobo ${n}`, beside, { kind: CombatantKind.CREATURE });
    const all = [
      me,
      wolf(1, ['a']),
      wolf(2, []),
      wolf(3, ['a', 'b']),
      foe('a', 'Orc'),
      foe('b', 'Goblin 1'),
    ];
    expect(render(all, me).lines).toEqual([
      'Ninguém junto de você.',
      'Junto de Lobo 1: Orc.',
      'Junto de Lobo 3: Orc e Goblin 1.',
    ]);
  });
});
