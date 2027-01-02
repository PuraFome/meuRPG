import { TestBed } from '@angular/core/testing';

import { CombatantKind, CoverDegree } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { MasterHides } from '../contest-master/master-hides';
import { OrderList } from './order-list';

const rows = [
  combatant({
    id: 'g1',
    label: 'Goblin 1',
    hitPointsCurrent: 7,
    hitPointsMax: 7,
    initiative: 14,
    armorClass: 15,
  }),
  combatant({
    id: 'pen',
    label: 'Pensantus',
    kind: CombatantKind.PLAYER,
    characterId: 'pen-c',
    hitPointsCurrent: 23,
    hitPointsMax: 23,
    initiative: 12,
  }),
  combatant({
    id: 'cul',
    label: 'Cultista',
    hidden: true,
    hitPointsCurrent: 9,
    hitPointsMax: 9,
    initiative: 7,
    armorClass: 12,
  }),
];

describe('OrderList compact rows (C1-02, Main)', () => {
  function setup(list = rows, inputs: Record<string, unknown> = {}) {
    const fixture = TestBed.createComponent(OrderList);
    fixture.componentRef.setInput(
      'encounter',
      encounter({ combatants: list, currentCombatantId: 'g1' }),
    );
    fixture.componentRef.setInput('adjustable', new Set(['pen-c']));
    for (const [k, v] of Object.entries(inputs)) {
      fixture.componentRef.setInput(k, v);
    }
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const plain = (n?: Element | null) => (n?.textContent ?? '').replace(/\u00a0/g, ' ').trim();
    const head = (label: string) =>
      Array.from(el.querySelectorAll<HTMLButtonElement>('.row__head')).find((h) =>
        h.querySelector('.row__label')?.textContent?.startsWith(label),
      )!;
    return { fixture, el, head, plain };
  }

  it('draws a closed row of one line, with the name, the initiative and armor class, the hit points and a bar', () => {
    const { el, head, plain } = setup();
    expect(head('Goblin 1').getAttribute('aria-expanded')).toBe('false');
    // The head is named by what it shows (WCAG 2.5.3); the state and the hit points in words are its description.
    expect(head('Goblin 1').hasAttribute('aria-label')).toBe(false);
    const said = head('Goblin 1').getAttribute('aria-describedby')!;
    expect(plain(el.querySelector(`#${said}`))).toBe('Goblin 1, é a vez, 7 de 7 PV');
    const first = el.querySelector('li.row')!;
    expect(plain(first.querySelector('.row__sub'))).toBe('Inic. 14 · CA 15');
    expect(first.querySelector('.row__hp-n')?.textContent?.replace(/\s+/g, '')).toBe('7/7');
    expect(first.querySelector('.row__bar')).not.toBeNull();
    expect(el.querySelector('.row__actions')).toBeNull();
  });

  it('says the state word before the initiative on the line of a hidden one', () => {
    const { el, plain } = setup();
    const line = Array.from(el.querySelectorAll('li.row .row__sub')).map((n) => plain(n));
    expect(line).toEqual(['Inic. 14 · CA 15', 'Inic. 12', 'Escondido · inic. 7']);
  });

  it('opens the row in place on a tap, with "Dano/Cura", "Condições" and "Mais", and closes it on the next', () => {
    const { fixture, el, head } = setup();
    head('Pensantus').click();
    fixture.detectChanges();
    expect(head('Pensantus').getAttribute('aria-expanded')).toBe('true');
    const open = el.querySelector('li.row[data-combatant="pen"] .row__open')!;
    expect(head('Pensantus').getAttribute('aria-controls')).toBe(open.id);
    const names = Array.from(open.querySelectorAll('.row__actions button'), (b) =>
      b.getAttribute('aria-label'),
    );
    expect(names).toEqual([
      'Dano/Cura: Pensantus',
      'Condições de Pensantus',
      'Mais ações para Pensantus',
    ]);
    head('Pensantus').click();
    fixture.detectChanges();
    expect(el.querySelector('.row__open')).toBeNull();
  });

  it('says "Revelar aos jogadores" in the opened row of a hidden NPC', () => {
    const { fixture, el, head } = setup();
    head('Cultista').click();
    fixture.detectChanges();
    expect(el.textContent).toContain('Só você vê este combatente.');
    expect(
      Array.from(el.querySelectorAll('button')).some((b) =>
        b.textContent?.includes('Revelar aos jogadores'),
      ),
    ).toBe(true);
  });

  it('says the cover line in the opened row, where "Marcar cobertura" is', () => {
    const { fixture, el, head } = setup(rows, {
      coverAgainst: new Map([['g1', { cover: CoverDegree.HALF, source: 1 }]]),
      turnLabel: 'Pensantus',
    });
    expect(el.querySelector('app-row-cover')).toBeNull();
    head('Goblin 1').click();
    fixture.detectChanges();
    expect(el.querySelector('app-row-cover')).not.toBeNull();
  });

  it('shows the count of combatants only when the order is long', () => {
    expect(setup().el.querySelector('.order__count')).toBeNull();
    const many = Array.from({ length: 9 }, (_, i) =>
      combatant({ id: `c${i}`, label: `Cultista ${i}`, hitPointsCurrent: 9, hitPointsMax: 9 }),
    );
    const { el } = setup(many);
    expect(el.querySelector('.order__count')?.textContent?.trim()).toBe('9');
    expect(el.querySelector('.order__count')?.getAttribute('aria-label')).toBe('9 combatentes');
  });

  // The name of a token's button holds the initials it shows (axe label-content-name-mismatch).
  it('has the fold button only where the layout can fold it, and folds to a strip of tokens', () => {
    expect(setup().el.querySelector('[aria-label="Recolher a ordem de iniciativa"]')).toBeNull();
    const { fixture, el } = setup(rows, { foldable: true });
    const fold = el.querySelector<HTMLButtonElement>(
      '[aria-label="Recolher a ordem de iniciativa"]',
    )!;
    fold.click();
    fixture.detectChanges();
    expect(fixture.componentInstance.folded()).toBe(true);
    expect(el.querySelector('.order')).toBeNull();
    const tokens = Array.from(el.querySelectorAll<HTMLButtonElement>('.strip__token'), (t) =>
      t.getAttribute('aria-label'),
    );
    expect(tokens).toEqual([
      'Goblin 1, é a vez, 7 de 7 PV, G1',
      'Pensantus, 23 de 23 PV, P',
      'Cultista, Escondido, 9 de 9 PV, C',
    ]);
    expect(el.querySelector('[aria-label="Ordem de iniciativa, recolhida"]')).not.toBeNull();
  });

  it('unfolds with the row of the token that was tapped open', () => {
    const { fixture, el } = setup(rows, { foldable: true, folded: true });
    el.querySelectorAll<HTMLButtonElement>('.strip__token')[1].click();
    fixture.detectChanges();
    expect(fixture.componentInstance.folded()).toBe(false);
    expect(
      el.querySelector('li.row[data-combatant="pen"] .row__head')?.getAttribute('aria-expanded'),
    ).toBe('true');
  });

  it('keeps a row open while its question is', () => {
    const { fixture, el } = setup();
    const cmp = fixture.componentInstance as unknown as { ask(id: string): void };
    cmp.ask('cul');
    fixture.detectChanges();
    expect(
      el.querySelector('li.row[data-combatant="cul"] .row__head')?.getAttribute('aria-expanded'),
    ).toBe('true');
    expect(el.querySelector('[role="alertdialog"]')).not.toBeNull();
  });

  it('opens a row with "CA 13 · 14 de 24 PV", the state only when there is one, and no ND or "Revelado" line (C7-02)', () => {
    const { fixture, el, head, plain } = setup([
      combatant({
        id: 'g1',
        label: 'Goblin 1',
        hitPointsCurrent: 14,
        hitPointsMax: 24,
        initiative: 14,
        armorClass: 13,
        challengeRating: '1/4',
      }),
    ]);
    head('Goblin 1').click();
    fixture.detectChanges();
    expect(plain(el.querySelector('.row__facts'))).toBe('CA 13 · 14 de 24 PV');
    expect(el.querySelector('.row__state-line')).toBeNull();
    expect(el.querySelector('.row__open')!.textContent).not.toContain('Revelado');
    expect(el.querySelector('.row__open')!.textContent).not.toContain('ND');
  });

  it('puts "Dano/Cura", "Condições" and "Mais" in one grid of three equal columns', () => {
    const { fixture, el, head } = setup();
    head('Pensantus').click();
    fixture.detectChanges();
    const actions = el.querySelector<HTMLElement>('.row__actions')!;
    expect(actions.querySelectorAll('button').length).toBe(3);
    expect(getComputedStyle(actions).display).toBe('grid');
  });

  it('keeps the head quiet where a tab above already says "Ordem"', () => {
    const { fixture, el } = setup();
    fixture.componentRef.setInput('titled', false);
    fixture.detectChanges();
    expect(el.querySelector('.order__icon')).toBeNull();
    expect(el.querySelector('.order__title')!.classList).toContain('mr-visually-hidden');
  });

  it('says one state word in a closed row, by priority: "Escondido" before "Concentração"; the spell is in the opened row', () => {
    const { fixture, el, head, plain } = setup([
      combatant({
        id: 'bri',
        label: 'Brisa',
        kind: CombatantKind.PLAYER,
        characterId: 'bri-c',
        hitPointsCurrent: 14,
        hitPointsMax: 24,
        initiative: 11,
        concentrationSpell: 'spell:faerie-fire',
        concentrationSpellNamePt: 'Fogo das Fadas',
      }),
      combatant({
        id: 'cul',
        label: 'Cultista',
        hidden: true,
        initiative: 7,
        concentrationSpell: 'spell:hold-person',
        concentrationSpellNamePt: 'Imobilizar Pessoa',
      }),
    ]);
    const sub = (label: string) => plain(head(label).querySelector('.row__sub'));
    expect(sub('Brisa')).toBe('Concentração · inic. 11');
    expect(sub('Cultista')).toBe('Escondido · inic. 7');
    expect(plain(head('Brisa'))).not.toContain('Fogo das Fadas');
    head('Brisa').click();
    fixture.detectChanges();
    expect(plain(el.querySelector('.row__conc'))).toContain('Concentração: Fogo das Fadas');
  });

  it('wraps the line of a surprised row whole, hidden or not, and no other line (#1901)', () => {
    TestBed.overrideProvider(MasterHides, {
      useValue: { isSurprised: (id: string) => id === 'g1' || id === 'cul' },
    });
    const { el } = setup();
    const lines = Array.from(el.querySelectorAll('li.row .row__sub'));
    expect(lines.map((n) => n.textContent!.includes('Surpreso'))).toEqual([true, false, true]);
    expect(lines.map((n) => n.classList.contains('row__sub--wait'))).toEqual([true, false, true]);
  });

  it('marks the surprised in the folded strip', () => {
    TestBed.overrideProvider(MasterHides, {
      useValue: { isSurprised: (id: string) => id === 'pen' },
    });
    const { fixture, el } = setup(rows, { foldable: true });
    el.querySelector<HTMLButtonElement>('[aria-label="Recolher a ordem de iniciativa"]')!.click();
    fixture.detectChanges();
    const marks = Array.from(el.querySelectorAll('.strip__token'), (t) =>
      Array.from(t.querySelectorAll('mat-icon'), (i) => i.textContent!.trim()).includes('bolt'),
    );
    expect(marks).toEqual([false, true, false]);
  });
});
