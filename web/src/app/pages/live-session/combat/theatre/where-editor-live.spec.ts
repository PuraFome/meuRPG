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

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

const dorn = (over: Partial<Combatant> = {}) =>
  combatant({
    id: 't',
    label: 'Dorn',
    kind: CombatantKind.PLAYER,
    side: CombatantSide.PARTY,
    besideIds: ['w'],
    coverMark: CoverDegree.NONE,
    ...over,
  });
const orc = combatant({ id: 'w', label: 'Orc', besideIds: ['t'] });
const shade = (over: Partial<Combatant> = {}) =>
  combatant({ id: 's', label: 'Sombra', hidden: true, ...over });

// The editor open while the combat goes on under it: what the master changed stays, the rest follows the table.
function setup() {
  const all = [dorn(), orc, shade()];
  const theatre = (combatants: Combatant[]) =>
    encounter({ mode: EncounterMode.THEATRE, combatants, revision: 1 });
  const state = new CombatState();
  state.apply(theatre(all));
  const setCover = vi.fn(async (..._args: unknown[]) => theatre(all));
  const get = vi.fn(async () => theatre(all));
  TestBed.configureTestingModule({
    providers: [{ provide: CombatClient, useValue: fakeCombatClient({ setCover, get }) }],
  });
  const fixture = TestBed.createComponent(CoverPanel);
  const set = (name: string, value: unknown) => fixture.componentRef.setInput(name, value);
  set('targets', [all[0]]);
  set('everyone', all);
  set('campaignId', 'c');
  set('encounterId', 'enc');
  set('state', state);
  const el = fixture.nativeElement as HTMLElement;
  document.body.appendChild(el);
  fixture.detectChanges();
  const button = (name: string) =>
    Array.from(el.querySelectorAll('button')).find(
      (b) => b.getAttribute('aria-label') === name || plain(b.textContent) === name,
    ) as HTMLButtonElement;
  const tap = async (b: HTMLElement) => {
    b.click();
    await settle(fixture);
  };
  const row = (name: string) =>
    Array.from(el.querySelectorAll('app-check-row')).find((r) =>
      plain(r.textContent).includes(name),
    );
  const box = (name: string) => row(name)!.querySelector('input')!;
  const radio = (at: number) => el.querySelectorAll<HTMLButtonElement>('[role="radio"]')[at];
  const chosenCover = () =>
    plain(el.querySelector('[role="radio"][aria-checked="true"]')?.textContent);
  const live = async (combatants: Combatant[]) => {
    set('everyone', combatants);
    set('targets', [combatants[0]]);
    await settle(fixture);
  };
  const open = async () => tap(button('Mudar onde Dorn está'));
  const save = async () => tap(button('Salvar'));
  const sent = () => setCover.mock.calls.map((c) => c.slice(3));
  return {
    fixture,
    el,
    state,
    setCover,
    get,
    set,
    button,
    tap,
    row,
    box,
    radio,
    chosenCover,
    live,
    open,
    save,
    sent,
  };
}

afterEach(() => document.body.replaceChildren());

describe('the editor over a combat that goes on', () => {
  it('keeps a mark an attack put on while it was open, when the master changes only the cover', async () => {
    const s = setup();
    await s.open();
    await s.live([dorn({ besideIds: ['w', 's'] }), orc, shade()]);
    expect(s.box('Sombra').checked).toBe(true);
    await s.tap(s.radio(1));
    await s.save();
    expect(s.sent()).toEqual([[CoverDegree.HALF, ['w', 's']]]);
  });

  it('does not bring back a mark a movement took off', async () => {
    const s = setup();
    await s.open();
    await s.live([dorn({ besideIds: [] }), orc, shade()]);
    expect(s.box('Orc').checked).toBe(false);
    await s.tap(s.radio(1));
    await s.save();
    expect(s.sent()).toEqual([[CoverDegree.HALF, []]]);
  });

  it("keeps the master's own tick and untick over the live list", async () => {
    const s = setup();
    await s.open();
    await s.tap(s.box('Orc'));
    await s.live([dorn({ besideIds: ['w', 's'] }), orc, shade()]);
    expect(s.box('Orc').checked).toBe(false);
    await s.live([dorn({ besideIds: ['w'] }), orc, shade()]);
    await s.tap(s.box('Sombra'));
    await s.live([dorn({ besideIds: [] }), orc, shade()]);
    expect(s.box('Sombra').checked).toBe(true);
    await s.save();
    expect(s.sent()).toEqual([[CoverDegree.NONE, ['s']]]);
  });

  it('follows the live cover while the master has not chosen one', async () => {
    const s = setup();
    await s.open();
    await s.live([dorn({ coverMark: CoverDegree.HALF }), orc, shade()]);
    expect(s.chosenCover()).toContain('Meia');
    await s.tap(s.box('Sombra'));
    await s.save();
    expect(s.sent()).toEqual([[CoverDegree.HALF, ['w', 's']]]);
  });

  it('drops the tick of a creature that left, which does not come back with it', async () => {
    const s = setup();
    await s.open();
    await s.tap(s.box('Sombra'));
    await s.live([dorn(), orc, shade({ defeated: true })]);
    expect(s.row('Sombra')).toBeUndefined();
    await s.live([dorn(), orc, shade()]);
    expect(s.box('Sombra').checked).toBe(false);
  });

  it('names who left even when the table heard of it before the refusal', async () => {
    const s = setup();
    await s.open();
    await s.tap(s.box('Sombra'));
    s.get.mockResolvedValue(encounter({ mode: EncounterMode.THEATRE, combatants: [dorn(), orc] }));
    s.setCover.mockImplementation(async () => {
      await s.live([dorn(), orc]);
      s.state.apply(
        encounter({ mode: EncounterMode.THEATRE, combatants: [dorn(), orc], revision: 2 }),
      );
      throw new ConnectError('gone', Code.InvalidArgument);
    });
    await s.save();
    expect(plain(s.el.querySelector('[role="alert"]')?.textContent)).toContain(
      'Não deu para salvar. Sombra saiu do combate.',
    );
  });

  it('says "Escondido" beside the hidden creature in the list', async () => {
    const s = setup();
    await s.open();
    expect(plain(s.row('Sombra')?.textContent)).toContain('Escondido');
    expect(plain(s.row('Orc')?.textContent)).not.toContain('Escondido');
  });

  it('is named "Onde está" with who', async () => {
    const s = setup();
    await s.open();
    expect(s.el.querySelector('section')?.getAttribute('aria-label')).toBe('Onde está Dorn');
  });

  it('keeps the focus on "Salvar" through a refusal', async () => {
    const s = setup();
    await s.open();
    await s.tap(s.box('Sombra'));
    s.setCover.mockRejectedValue(new ConnectError('down', Code.Unavailable));
    const salvar = s.button('Salvar');
    salvar.focus();
    await s.tap(salvar);
    expect(salvar.disabled).toBe(false);
    expect(document.activeElement).toBe(salvar);
  });

  it("moves the focus to the editor the order's menu asks for, another or the same", async () => {
    const s = setup();
    await s.open();
    const chosen = () => document.activeElement as HTMLElement;
    for (const [n, id, name] of [
      [1, 'w', 'Orc'],
      [2, 'w', 'Orc'],
    ] as const) {
      (document.activeElement as HTMLElement).blur();
      s.set('request', { id, n });
      await settle(s.fixture);
      expect(plain(s.el.querySelector('h3')?.textContent)).toBe(name);
      expect(s.el.contains(chosen())).toBe(true);
      expect(chosen().getAttribute('role')).toBe('radio');
      expect(chosen().getAttribute('aria-checked')).toBe('true');
    }
  });

  it("says it took the menu's request, so that it is not replayed", async () => {
    const s = setup();
    let taken = 0;
    (
      s.fixture.componentInstance as unknown as { requestTaken: { subscribe(f: () => void): void } }
    ).requestTaken?.subscribe(() => taken++);
    s.set('request', { id: 'w', n: 1 });
    await settle(s.fixture);
    expect(taken).toBe(1);
  });
});
