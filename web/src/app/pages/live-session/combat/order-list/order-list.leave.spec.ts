import { TestBed } from '@angular/core/testing';
import { create, type MessageInitShape } from '@bufbuild/protobuf';

import {
  CombatantKind,
  EncounterStatus,
  type PendingDamage,
  PendingDamageSchema,
  PendingDamageStatus,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { textOf } from '../../../../core/format/text-testing';
import { OrderList } from './order-list';
import { openAllRows } from './order-list-testing';

const player = (id: string, label: string, over = {}) =>
  combatant({ id, label, kind: CombatantKind.PLAYER, characterId: `${id}-c`, ...over });
const wolf = (id: string, label: string) =>
  combatant({ id, label, kind: CombatantKind.CREATURE, ownerCharacterId: 'folha-c' });
const rows = [
  player('folha', 'Folha', { concentrationSpell: 'spell:conjure-animals' }),
  wolf('w1', 'Lobo Sombrio 1'),
  wolf('w2', 'Lobo Sombrio 2'),
  wolf('w3', 'Lobo Sombrio 3'),
  combatant({ id: 'g1', label: 'Goblin 1' }),
  player('brisa', 'Brisa'),
  player('toren', 'Toren'),
];

const damage = (over: MessageInitShape<typeof PendingDamageSchema>): PendingDamage =>
  create(PendingDamageSchema, { id: 'd', status: PendingDamageStatus.ROLLED, ...over });

describe("OrderList, a player's character leaves the fight (#1662)", () => {
  function setup(over: Parameters<typeof encounter>[0] = {}, pending: PendingDamage[] = []) {
    const fixture = TestBed.createComponent(OrderList);
    fixture.componentRef.setInput(
      'encounter',
      encounter({ combatants: rows, currentCombatantId: 'g1', ...over }),
    );
    fixture.componentRef.setInput('pendingDamages', pending);
    const removed: string[] = [];
    fixture.componentInstance.remove.subscribe((id) => removed.push(id));
    fixture.detectChanges();
    openAllRows(fixture);
    const el = fixture.nativeElement as HTMLElement;
    return { fixture, el, removed };
  }

  const items = () =>
    Array.from(
      document.querySelectorAll<HTMLButtonElement>('.mat-mdc-menu-panel [role="menuitem"]'),
    );

  function ask(s: ReturnType<typeof setup>, id: string): HTMLElement {
    s.el.querySelector<HTMLButtonElement>(`[data-more="${id}"]`)!.click();
    s.fixture.detectChanges();
    const last = items().at(-1)!;
    expect(textOf(last)).toContain('Remover do combate');
    last.click();
    s.fixture.detectChanges();
    return s.el.querySelector<HTMLElement>('[role="alertdialog"]')!;
  }

  const said = (q: HTMLElement) => Array.from(q.querySelectorAll('.ask__text'), textOf);
  const remove = (q: HTMLElement) =>
    Array.from(q.querySelectorAll('button')).find((b) => textOf(b) === 'Remover')!;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((n) => n.remove()));

  it('asks who leaves, what goes with them and how to come back', () => {
    const s = setup();
    const q = ask(s, 'toren');
    expect(q.getAttribute('aria-label')).toBe('Remover Toren do combate?');
    expect(said(q)).toEqual([
      'Toren leva os PV e os efeitos.',
      'Para voltar: “Adicionar combatentes”, com nova iniciativa.',
    ]);
    expect(document.activeElement?.textContent?.trim()).toBe('Voltar');
    remove(q).click();
    expect(s.removed).toEqual(['toren']);
  });

  it('counts the creatures and says the concentration and who is next without them all', () => {
    const q = ask(setup({ currentCombatantId: 'folha' }), 'folha');
    expect(q.getAttribute('aria-label')).toBe('Remover Folha e os 3 Lobos Sombrios do combate?');
    expect(said(q).slice(0, 2)).toEqual([
      'Folha leva os PV, os efeitos e a concentração.',
      'O turno passa para o Goblin 1.',
    ]);
  });

  it('says who stays in a joint turn, and the turn does not pass', () => {
    const q = ask(
      setup({ currentCombatantId: 'brisa', turnGroupIds: ['brisa', 'toren'] }),
      'toren',
    );
    expect(said(q)).toContain('Brisa continua na vez.');
    expect(said(q).join(' ')).not.toContain('O turno passa');
  });

  it('waits for a rolled damage that names a creature of the leaver, and says it in place', () => {
    const s = setup();
    const q = ask(s, 'folha');
    const status = q.querySelector('[role="status"]')!;
    s.fixture.componentRef.setInput('pendingDamages', [
      damage({ attackerId: 'g1', targetId: 'w2', amount: 5 }),
    ]);
    s.fixture.detectChanges();
    expect(q.querySelector('[role="status"]')).toBe(status);
    expect(textOf(status.querySelector('strong'))).toBe(
      'Falta aplicar 5 de dano no Lobo Sombrio 2.',
    );
    expect(textOf(status)).toContain('Aplique ou descarte em “Turno” primeiro.');
    const b = remove(q);
    expect(b.getAttribute('aria-disabled')).toBe('true');
    expect(b.classList).toContain('mr-button--off');
    expect(q.querySelector(`#${b.getAttribute('aria-describedby')}`)).not.toBeNull();
    b.click();
    expect(s.removed).toEqual([]);
  });

  it('waits for a damage that is still to roll', () => {
    const open = damage({
      attackerId: 'toren',
      targetId: 'g1',
      status: PendingDamageStatus.AWAITING_ROLL,
    });
    const q = ask(setup({}, [open]), 'toren');
    expect(said(q)).toEqual([
      'Falta rolar o dano de Toren no Goblin 1. Role e aplique em “Turno” primeiro.',
    ]);
  });

  it('keeps the bare question for an NPC, and offers nothing new before the fight', () => {
    const npc = ask(setup(), 'g1');
    expect(textOf(npc.querySelector('p'))).toBe('Remover Goblin 1 do combate?');
    expect(npc.querySelector('app-lose-question')).toBeNull();
    TestBed.resetTestingModule();
    document.querySelectorAll('.cdk-overlay-container').forEach((n) => n.remove());
    const s = setup({ status: EncounterStatus.SETUP });
    s.el.querySelector<HTMLButtonElement>('[data-more="toren"]')!.click();
    s.fixture.detectChanges();
    const offered = items().filter((i) => !i.hidden);
    expect(offered.map(textOf).join(' ')).not.toContain('Remover do combate');
  });
});
