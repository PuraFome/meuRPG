import { type ComponentFixture, TestBed } from '@angular/core/testing';

import { CombatantKind } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { ActionEconomy, DisabledReasonCode } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import type { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { NpcCard } from './npc-card';
import { cantripAttack, off, slot, spell, turnOptions } from './npc-spells-testing';

const caster = (over: object = {}) => combatant({ id: 'f', label: 'Fanático', ...over });
const cast = () =>
  turnOptions(
    [
      spell('spell:light', 'Luz', 0),
      spell('spell:command', 'Comando', 1),
      spell('spell:spiritual-weapon', 'Arma Espiritual', 2, {
        economy: ActionEconomy.BONUS_ACTION,
      }),
      spell('spell:hold-person', 'Imobilizar Pessoa', 2, { concentration: true }),
    ],
    [cantripAttack('spell:fire-bolt', 'Raio de Fogo')],
    [slot(1, 2, 4), slot(2, 3, 3)],
  );

function render(options: unknown, subject = caster(), encounterId = 'e1') {
  const fixture = TestBed.createComponent(NpcCard);
  fixture.componentRef.setInput('campaignId', 'c');
  fixture.componentRef.setInput('encounter', encounter({ id: encounterId, combatants: [subject] }));
  fixture.componentRef.setInput('subject', subject);
  fixture.componentRef.setInput('state', {
    apply: vi.fn(),
    removals: () => [],
    saves: () => [],
  } as unknown as CombatState);
  fixture.componentRef.setInput('options', options);
  fixture.detectChanges();
  return fixture;
}

const el = (f: ComponentFixture<NpcCard>) => f.nativeElement as HTMLElement;
const text = (e: Element | null) => (e?.textContent ?? '').replace(/\s+/g, ' ').trim();
const tab = (f: ComponentFixture<NpcCard>, name: string) =>
  [...el(f).querySelectorAll<HTMLButtonElement>('[role="tab"]')].find((b) =>
    text(b).includes(name),
  )!;
/**
 * The name a browser computes from a button's content: what is `aria-hidden` is left out, and a space goes around each box
 * that is not inline (a flex item, a visually hidden span), as Chrome and Playwright do.
 */
function nameOf(node: Node): string {
  const walk = (n: Node): string => {
    if (!(n instanceof Element)) {
      return n.nodeType === Node.TEXT_NODE ? (n.textContent ?? '') : '';
    }
    if (n.getAttribute('aria-hidden') === 'true') {
      return '';
    }
    const inner = [...n.childNodes].map(walk).join('');
    const boxed =
      n.classList.contains('mr-visually-hidden') ||
      getComputedStyle(n.parentElement!).display.includes('flex') ||
      !['', 'inline'].includes(getComputedStyle(n).display);
    return boxed ? ` ${inner} ` : inner;
  };
  return [...node.childNodes].map(walk).join('').replace(/\s+/g, ' ').trim();
}
const level = (f: ComponentFixture<NpcCard>, label: string) =>
  [...el(f).querySelectorAll<HTMLButtonElement>('app-npc-spells button[aria-expanded]')].find((b) =>
    nameOf(b).startsWith(label),
  )!;
const row = (f: ComponentFixture<NpcCard>, name: string) =>
  [...el(f).querySelectorAll<HTMLButtonElement>('app-npc-spells .sp')].find((b) =>
    nameOf(b).startsWith(`Conjurar ${name}`),
  )!;
const click = (f: ComponentFixture<NpcCard>, b: HTMLElement) => {
  b.click();
  f.detectChanges();
};

beforeEach(() => {
  TestBed.configureTestingModule({
    providers: [{ provide: CombatClient, useValue: fakeCombatClient({}) }],
  });
});

describe('NpcCard: the two tabs', () => {
  it('has them only when the options hold a spell', () => {
    const plain = render(turnOptions([], [cantripAttack('spell:fire-bolt', 'Raio de Fogo')]));
    expect(el(plain).querySelector('[role="tablist"]')).toBeNull();
    expect(el(plain).querySelector('app-npc-spells')).toBeNull();

    const f = render(cast());
    expect(text(tab(f, 'Ataques e ações'))).toContain('Ataques e ações');
    expect(tab(f, 'Magias').getAttribute('aria-label')).toBe('Magias 4, 4 magias');
    expect(tab(f, 'Ataques').getAttribute('aria-selected')).toBe('true');
  });

  it("shows none on a player's turn, spells or not", () => {
    const f = render(cast(), caster({ kind: CombatantKind.PLAYER }));
    expect(el(f).querySelector('[role="tablist"]')).toBeNull();
    expect(el(f).querySelector('app-npc-spells')).toBeNull();
    expect(el(f).querySelector('.conc')).toBeNull();
  });

  it('keeps both panels mounted and remembers the tab and the open levels for each combatant and combat', () => {
    const f = render(cast());
    expect(el(f).querySelectorAll('[role="tabpanel"]')).toHaveLength(2);
    click(f, tab(f, 'Magias'));
    click(f, level(f, '2º nível'));
    f.destroy();

    const again = render(cast());
    expect(tab(again, 'Magias').getAttribute('aria-selected')).toBe('true');
    expect(level(again, '2º nível').getAttribute('aria-expanded')).toBe('true');
    expect(level(again, '1º nível').getAttribute('aria-expanded')).toBe('false');
    again.destroy();

    const other = render(cast(), caster({ id: 'g' }));
    expect(tab(other, 'Ataques').getAttribute('aria-selected')).toBe('true');
    other.destroy();
    const fight = render(cast(), caster(), 'e2');
    expect(tab(fight, 'Ataques').getAttribute('aria-selected')).toBe('true');
  });

  it('starts the only group open', () => {
    const f = render(turnOptions([spell('spell:command', 'Comando', 1)]));
    expect(level(f, '1º nível').getAttribute('aria-expanded')).toBe('true');
  });

  it('says the concentration under the chips, on both tabs, and nothing without one', () => {
    const f = render(cast(), caster({ concentrationSpellNamePt: 'Escudo da Fé' }));
    expect(text(el(f).querySelector('.conc'))).toContain('Concentração: Escudo da Fé');
    for (const name of ['Magias', 'Ataques']) {
      click(f, tab(f, name));
      expect(el(f).querySelector('.conc')!.closest('[hidden]'), name).toBeNull();
    }
    expect(render(cast()).nativeElement.querySelector('.conc')).toBeNull();
  });

  it('says "Truque" first in the detail of an attack cantrip', () => {
    const f = render(cast());
    expect(text(el(f).querySelector('.atk__detail'))).toMatch(/^Truque · 4d10 de fogo/);
  });

  it('has no "Magias de área" any more', () => {
    expect(text(el(render(cast())))).not.toContain('Magias de área');
  });
});

describe('NpcCard: a row of a spell', () => {
  it('hands the cast reference to the page', () => {
    const f = render(cast());
    const sent: string[] = [];
    f.componentInstance.castSpell.subscribe((r) => sent.push(r));
    click(f, level(f, '2º nível'));
    click(f, row(f, 'Imobilizar Pessoa'));
    expect(sent).toEqual(['spell:hold-person']);
  });

  it('sends nothing from a row that is off, which keeps its focus stop', () => {
    const f = render(
      turnOptions([spell('spell:light', 'Luz', 0, off(DisabledReasonCode.SURPRISED))]),
    );
    const sent: string[] = [];
    f.componentInstance.castSpell.subscribe((r) => sent.push(r));
    const b = row(f, 'Luz');
    click(f, b);
    expect(sent).toEqual([]);
    expect(b.getAttribute('aria-disabled')).toBe('true');
    expect(b.disabled).toBe(false);
    expect(nameOf(b)).toBe('Conjurar Luz, truque, 1 ação, Surpresa');
    expect(b.getAttribute('aria-describedby')).toBeNull();
  });

  it('gives the focus back to the row, else its level, else the "Magias" tab', () => {
    const f = render(cast());
    document.body.appendChild(el(f));
    click(f, tab(f, 'Magias'));
    click(f, level(f, '2º nível'));
    click(f, row(f, 'Imobilizar Pessoa'));

    f.componentInstance.focusSpell('spell:hold-person');
    expect(document.activeElement).toBe(row(f, 'Imobilizar Pessoa'));

    click(f, level(f, '2º nível'));
    f.componentInstance.focusSpell('spell:hold-person');
    expect(document.activeElement).toBe(level(f, '2º nível'));

    f.componentRef.setInput('options', turnOptions([spell('spell:light', 'Luz', 0)]));
    f.detectChanges();
    f.componentInstance.focusSpell('spell:hold-person');
    expect(document.activeElement).toBe(tab(f, 'Magias'));
    el(f).remove();
  });
});

describe('NpcCard: what the spell list shows', () => {
  const inPanel = (f: ComponentFixture<NpcCard>, id: string) =>
    el(f).querySelectorAll<HTMLElement>('[role="tabpanel"]')[id === 'actions' ? 0 : 1];
  const described = (f: ComponentFixture<NpcCard>, b: HTMLElement) =>
    (b.getAttribute('aria-describedby') ?? '')
      .split(' ')
      .map((id) => text(el(f).querySelector(`[id="${id}"]`)))
      .join(' ');

  it('hides the panel of the tab that is not picked', () => {
    const f = render(cast());
    expect(inPanel(f, 'actions').hidden).toBe(false);
    expect(inPanel(f, 'spells').hidden).toBe(true);
    click(f, tab(f, 'Magias'));
    expect(inPanel(f, 'actions').hidden).toBe(true);
    expect(inPanel(f, 'spells').hidden).toBe(false);
  });

  it('has the gavel on the row, and the warning the row points to', () => {
    const f = render(
      turnOptions([
        spell('spell:command', 'Comando', 1, off(DisabledReasonCode.ACTION_USED)),
        spell('spell:light', 'Luz', 0),
      ]),
    );
    const b = row(f, 'Comando');
    expect(text(b.querySelector('.sp__icon--may'))).toBe('gavel');
    expect(text(row(f, 'Luz').querySelector('.sp__icon--may'))).toBe('');
    expect(described(f, b)).toContain('O app avisa antes de conjurar.');
  });

  it('keeps "Fora desta lista" folded with its count, and has the legend', () => {
    const f = render(
      turnOptions(
        [spell('spell:light', 'Luz', 0)],
        [cantripAttack('spell:fire-bolt', 'Raio de Fogo')],
      ),
    );
    const list = el(f).querySelector('app-npc-spells')!;
    const fold = [...list.querySelectorAll<HTMLButtonElement>('app-fold button')][0];
    expect(text(fold)).toContain('Fora desta lista');
    expect(text(fold)).toContain('1');
    expect(fold.getAttribute('aria-expanded')).toBe('false');
    expect(text(list.querySelector('.legend'))).toContain('sem marca: 1 ação');
    expect(text(list.querySelector('.legend'))).toContain('ação bônus');
    expect(text(list.querySelector('.legend'))).toContain('concentração');
  });

  it('names in "Fora desta lista" what has no row, each kind on its own line', () => {
    const reaction = { economy: ActionEconomy.REACTION };
    const f = render(
      turnOptions(
        [
          spell('spell:light', 'Luz', 0),
          spell('spell:shield', 'Escudo Arcano', 1, reaction),
          spell('spell:counterspell', 'Contramágica', 3, reaction),
          spell('spell:identify', 'Identificar', 1, { economy: ActionEconomy.UNSPECIFIED }),
        ],
        [cantripAttack('spell:fire-bolt', 'Raio de Fogo')],
      ),
    );
    const list = el(f).querySelector('app-npc-spells')!;
    const fold = list.querySelector<HTMLButtonElement>('app-fold button')!;
    expect(text(fold)).toContain('4');
    click(f, fold);
    expect(fold.getAttribute('aria-expanded')).toBe('true');
    expect([...list.querySelectorAll('app-fold .fine > span')].map(text)).toEqual([
      'Em “Ataques e ações”: Raio de Fogo. Rola ataque.',
      'Reação: Contramágica (3º). Só quando o gatilho acontecer.',
      'Reação: Escudo Arcano (1º). Quando ele for atingido, o app pergunta se quer usar.',
      'Demora demais para um combate: Identificar (1º).',
    ]);
  });

  it('counts the pact slots on their own level', () => {
    const f = render(
      turnOptions(
        [
          spell('spell:hold-person', 'Imobilizar Pessoa', 3, {
            slots: [{ level: 3, pact: true, free: 1, total: 2 }],
          }),
        ],
        [],
        [{ ...slot(3, 1, 2), pact: true }],
      ),
    );
    expect(nameOf(level(f, '3º nível'))).toBe('3º nível, 1 livre de 2, 1 magia');
    expect(level(f, '3º nível').querySelector('app-slot-dots')).not.toBeNull();
  });

  it('mutes the uses line and where the slot comes from, not a reason that turns off', () => {
    const f = render(
      turnOptions(
        [
          spell('spell:command', 'Comando', 1, {
            slots: [{ level: 2, pact: false, free: 3, total: 3 }],
          }),
          spell('spell:bless', 'Bênção', 1, {
            slots: [],
            grant: { sourceKey: 'item:x', sourceNamePt: 'Graça', usesLeft: 1, usesCost: 1 },
          }),
          spell('spell:light', 'Luz', 0, off(DisabledReasonCode.SURPRISED)),
        ],
        [],
        [slot(1, 0, 4), slot(2, 3, 3)],
      ),
    );
    click(f, level(f, '1º nível'));
    click(f, level(f, 'Truques'));
    // jsdom does not resolve a custom property in `color`: the class that carries the muted token is what it can tell.
    const quiet = (e: Element | null) => e!.classList.contains('sub--quiet');
    expect(quiet(level(f, '1º nível').querySelector('.sub'))).toBe(true);
    expect(quiet(row(f, 'Bênção').querySelector('.sub'))).toBe(true);
    expect(quiet(row(f, 'Luz').querySelector('.sub'))).toBe(false);
  });

  it('gives no gap to the "Outras ações" of an NPC that has none', () => {
    const f = render(cast());
    document.body.appendChild(el(f));
    const other = el(f).querySelector('app-creature-actions')!;
    expect(other.children).toHaveLength(0);
    expect(getComputedStyle(other).display).toBe('none');
    el(f).remove();
  });
});

describe('NpcCard: the names of the levels and rows of a spell', () => {
  const innate = (usesLeft: number) => ({
    slots: [],
    grant: {
      sourceKey: 'creature:drow#innate-spellcasting',
      sourceNamePt: 'Conjuração inata',
      atWill: usesLeft === 0,
      usesLeft,
      usesCost: 1,
      alsoWithSlot: false,
    },
  });
  const buttons = (f: ComponentFixture<NpcCard>) =>
    el(f).querySelectorAll<HTMLButtonElement>('app-npc-spells button[aria-expanded], .sp');

  it('come from the content, with the level first and then the spells shown, marks in words', () => {
    const f = render(cast());
    expect([...buttons(f)].filter((b) => b.hasAttribute('aria-label'))).toEqual([]);
    expect(nameOf(level(f, 'Truques'))).toBe('Truques, 1 magia: Luz');
    expect(nameOf(level(f, '2º nível'))).toBe(
      '2º nível, 3 livres de 3, 2 magias: Arma Espiritual (ação bônus), Imobilizar Pessoa (concentração)',
    );
    click(f, level(f, '2º nível'));
    click(f, level(f, 'Truques'));
    expect(nameOf(level(f, '2º nível'))).toBe('2º nível, 3 livres de 3, 2 magias');
    expect(nameOf(level(f, 'Truques'))).toBe('Truques, à vontade, 1 magia');
    expect(nameOf(row(f, 'Imobilizar Pessoa'))).toBe(
      'Conjurar Imobilizar Pessoa, 2º nível, 1 ação, concentração',
    );
  });

  it('end with the line of the slots when the level has one', () => {
    const f = render(
      turnOptions(
        [
          spell('spell:command', 'Comando', 1, {
            slots: [{ level: 2, pact: false, free: 3, total: 3 }],
          }),
          spell('spell:light', 'Luz', 0),
        ],
        [],
        [slot(1, 0, 4), slot(2, 3, 3)],
      ),
    );
    const sub = 'Sem espaço de 1º: gasta um de 2º.';
    expect(nameOf(level(f, '1º nível'))).toBe(`1º nível, 0 livres de 4, 1 magia: Comando, ${sub}`);
    click(f, level(f, '1º nível'));
    expect(nameOf(level(f, '1º nível'))).toBe(`1º nível, 0 livres de 4, 1 magia, ${sub}`);
  });

  it('say "à vontade" once, and have the uses in the row and not in its description', () => {
    const f = render(
      turnOptions([
        spell('spell:dancing-lights', 'Globos de Luz', 0, innate(0)),
        spell('spell:darkness', 'Escuridão', 2, innate(1)),
      ]),
    );
    expect(nameOf(level(f, 'À vontade'))).toBe('À vontade, 1 magia: Globos de Luz');
    click(f, level(f, 'À vontade'));
    click(f, level(f, 'Por dia'));
    expect(nameOf(level(f, 'À vontade'))).toBe('À vontade, 1 magia');
    expect(nameOf(level(f, 'Por dia'))).toBe('Por dia, usos de cada magia, 1 magia');
    const dark = row(f, 'Escuridão');
    expect(nameOf(dark)).toBe('Conjurar Escuridão, 2º nível, 1 ação, 1 uso');
    expect(dark.getAttribute('aria-describedby')).toBeNull();
  });
});
