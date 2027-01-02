// The conditions under a row's head in the master's order, read without opening the row.
import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';

import { CombatantKind } from '../../../../../gen/meurpg/play/v1/combat_pb';
import {
  CombatantEffectSchema,
  CombatantStateKind,
  ConditionSourceSchema,
} from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { OrderList } from './order-list';

const flat = (n: Element | null | undefined) => n?.textContent?.replace(/\s+/g, ' ').trim() ?? '';

function setup() {
  const fixture = TestBed.createComponent(OrderList);
  fixture.componentRef.setInput(
    'encounter',
    encounter({
      currentCombatantId: 'o',
      combatants: [
        combatant({ id: 'o', label: 'Ogro', initiative: 15 }),
        combatant({
          id: 'b',
          label: 'Vela',
          kind: CombatantKind.PLAYER,
          initiative: 12,
          conditionNamesPt: ['Agarrado', 'Caído', 'Envenenado'],
          conditionSources: [
            create(ConditionSourceSchema, {
              conditionKey: 'condition:grappled',
              sourceLabel: 'Ogro',
            }),
          ],
          states: [
            create(CombatantEffectSchema, {
              id: 's1',
              kind: CombatantStateKind.HUNTERS_MARK_TARGET,
              labelPt: 'Marcado',
              sourceLabel: 'Brisa',
              effectPt: 'Sofre 1d6 a mais.',
            }),
          ],
        }),
      ],
    }),
  );
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const row = (id: string) => el.querySelector(`li.row[data-combatant="${id}"]`)!;
  const head = (id: string) => row(id).querySelector<HTMLButtonElement>('.row__head')!;
  return { fixture, el, row, head };
}

describe('OrderList: the conditions of a closed row', () => {
  it("are a line of their own under the row's head, outside its button, all of them, without the cause", () => {
    const { row, head } = setup();
    const line = row('b').querySelector('.mo-tags')!;
    expect(head('b').contains(line)).toBe(false);
    expect(head('b').compareDocumentPosition(line) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(line.querySelector('ul')?.getAttribute('aria-label')).toBe('Condições de Vela');
    expect(Array.from(line.querySelectorAll('li .tag__text, li:not(.tag--state)'), flat)).toEqual([
      'Marcado',
      'Agarrado',
      'Caído',
      'Envenenado',
    ]);
    expect(row('o').querySelector('.mo-tags ul')).toBeNull();
  });

  it('names no cause in any chip of a closed row, its tooltip and the head included', () => {
    const { el, row, head } = setup();
    const chip = row('b').querySelector('.mo-tags li.tag--state')!;
    expect(chip.getAttribute('title')).toBe('Marcado. Sofre 1d6 a mais.');
    expect(row('b').querySelector('.mo-tags')!.textContent).not.toContain('Brisa');
    const said = el.querySelector(`#${head('b').getAttribute('aria-describedby')}`);
    expect(flat(said)).not.toContain('Brisa');
  });

  it("are named by the head's description", () => {
    const { el, head } = setup();
    const said = el.querySelector(`#${head('b').getAttribute('aria-describedby')}`);
    expect(flat(said)).toContain('Agarrado, Caído, Envenenado');
  });

  it('keep that description out of the reading order, beside the list that says the same', () => {
    const { el, head } = setup();
    const said = el.querySelector(`#${head('b').getAttribute('aria-describedby')}`)!;
    expect(said.hasAttribute('hidden')).toBe(true);
  });

  it('stay there when the row opens, with the cause, and are not repeated in the opened part', () => {
    const { fixture, row, head } = setup();
    head('b').click();
    fixture.detectChanges();
    expect(row('b').querySelectorAll('app-combatant-tags')).toHaveLength(1);
    expect(row('b').querySelector('.row__open app-combatant-tags')).toBeNull();
    const chips = Array.from(row('b').querySelectorAll('.mo-tags li'), flat);
    expect(chips[0]).toContain('Marcado por Brisa');
    expect(chips[1]).toBe('Agarrado , por Ogro');
  });

  it('open the row when tapped, and leave it open', () => {
    const { fixture, row, head } = setup();
    const line = row('b').querySelector<HTMLElement>('.mo-tags')!;
    line.click();
    fixture.detectChanges();
    expect(head('b').getAttribute('aria-expanded')).toBe('true');
    line.click();
    fixture.detectChanges();
    expect(head('b').getAttribute('aria-expanded')).toBe('true');
  });
});
