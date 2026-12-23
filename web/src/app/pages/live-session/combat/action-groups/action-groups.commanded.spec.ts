import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';

import { CombatantSchema } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { TurnOptionsSchema } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { flat } from '../../../../core/creatures/creatures-testing';
import { ActionGroups } from './action-groups';

describe("ActionGroups: the row of a commanded creature on its owner's tab (#874)", () => {
  function setup(row: { off: boolean; reason: string }) {
    const fixture = TestBed.createComponent(ActionGroups);
    fixture.componentRef.setInput('options', create(TurnOptionsSchema, {}));
    fixture.componentRef.setInput('own', create(CombatantSchema, {}));
    fixture.componentRef.setInput('commandedRows', [{ tabId: 'c', name: 'Canhão', ...row }]);
    const opened: string[] = [];
    fixture.componentInstance.openTab.subscribe((id) => opened.push(id));
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const found = Array.from(el.querySelectorAll('app-action-row')).find((r) =>
      (flat(r) ?? '').includes('Canhão'),
    )!;
    return { fixture, found, opened };
  }

  it('is in the class tab, spends the Bônus and only opens the tab', () => {
    const { found, opened } = setup({ off: false, reason: '' });
    expect(flat(found)).toContain('Bônus');
    expect(flat(found)).toContain('Anda e ataca com a sua ação bônus.');
    const button = found.querySelector('button')!;
    expect(button.getAttribute('aria-label')).toBe('Abrir a aba do Canhão');
    expect(flat(button)).toContain('Abrir');
    button.click();
    expect(opened).toEqual(['c']);
  });

  it("is dashed with the reason in the block's cases", () => {
    const { found, opened } = setup({ off: true, reason: 'Ação bônus já usada' });
    expect(flat(found)).toContain('Ação bônus já usada');
    const button = found.querySelector('button')!;
    expect(button.getAttribute('aria-disabled')).toBe('true');
    button.click();
    expect(opened).toEqual([]);
  });
});
