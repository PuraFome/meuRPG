import { ChangeDetectionStrategy, Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { create } from '@bufbuild/protobuf';

import {
  CombatantSchema,
  EncounterBlockedReason,
  ReadiedKind,
  ReadiedStatus,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { TurnOptionsSchema } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { spellZone } from '../../../../core/combat/combat-testing';
import { MASTER_WAIT_NOTE_ID } from '../../../../core/combat/reactions';
import { ActionGroups } from './action-groups';
import { ZoneMoveRows } from './zone-move-rows';

const zone = spellZone({ id: 'z', moveOffered: true });
const spent = spellZone({
  id: 'z',
  moveOffered: true,
  moveBlocked: EncounterBlockedReason.ACTION_USED,
});

function setup(inputs: Record<string, unknown> = {}) {
  const fixture = TestBed.createComponent(ZoneMoveRows);
  const all = { zones: [zone], casterId: 'bartolo', ...inputs };
  for (const [k, v] of Object.entries(all)) {
    fixture.componentRef.setInput(k, v);
  }
  const moved: string[] = [];
  fixture.componentInstance.move.subscribe((id) => moved.push(id));
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const row = () => el.querySelector<HTMLElement>('.groups__zone');
  const button = () => row()!.querySelector('button')!;
  const press = () => {
    button().click();
    fixture.detectChanges();
  };
  const why = () => plain(row()!.querySelector('.row__why'));
  return { el, row, button, press, why, moved };
}
const plain = (n: Element | null) => (n?.textContent ?? '').replace(/\s+/g, ' ').trim();
const described = (el: HTMLElement, button: HTMLElement) =>
  el.querySelector(`#${button.getAttribute('aria-describedby')}`);

describe('ZoneMoveRows: the row that moves an area (RN-37)', () => {
  it('reads as the board draws it, and moves the zone', () => {
    const { row, button, press, moved } = setup();
    expect(plain(row()!.querySelector('.row__name'))).toBe('Mover o Raio Lunar');
    expect(plain(row()!.querySelector('.row__econ'))).toContain('Ação');
    expect(plain(button())).toBe('Mover o raio');
    expect(button().getAttribute('aria-label')).toBe('Mover o Raio Lunar');
    press();
    expect(moved).toEqual(['z']);
  });

  it('is dashed with its reason once the action is spent, and does nothing', () => {
    const { el, button, press, why, moved } = setup({ zones: [spent] });
    expect(button().getAttribute('aria-disabled')).toBe('true');
    expect(button().classList.contains('row__btn--off')).toBe(true);
    expect(why()).toContain('Você já usou a sua ação neste turno.');
    expect(plain(described(el, button()))).toContain('Você já usou a sua ação neste turno.');
    press();
    expect(moved).toEqual([]);
  });

  it('stays open for the master acting, with the gavel, the warning being the server one', () => {
    const { row, press, moved } = setup({ zones: [spent], master: true });
    expect(plain(row()!.querySelector('.row__why mat-icon'))).toBe('gavel');
    press();
    expect(moved).toEqual(['z']);
  });

  it('waits for the master with no line of its own, pointing at the note of the turn card', () => {
    const { button, press, row, moved } = setup({ locked: 'Esperando o mestre' });
    expect(button().getAttribute('aria-describedby')).toBe(MASTER_WAIT_NOTE_ID);
    expect(row()!.querySelector('.row__why')).toBeNull();
    press();
    expect(moved).toEqual([]);
  });

  it('writes another wait on the row, also for the master', () => {
    const { why, press, moved } = setup({ locked: 'Esperando a reação do Goblin', master: true });
    expect(why()).toContain('Esperando a reação do Goblin');
    press();
    expect(moved).toEqual([]);
  });

  it('is not there off turn, for another combatant or without a map', () => {
    expect(setup({ zones: [spellZone({ id: 'z' })] }).row()).toBeNull();
    expect(setup({ casterId: 'tor' }).row()).toBeNull();
    expect(setup({ theatre: true }).row()).toBeNull();
  });
});

@Component({
  imports: [ActionGroups, ZoneMoveRows],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <app-action-groups [options]="options" [own]="own()" [beast]="beast()">
      <app-zone-move-rows areas [zones]="zones" casterId="bartolo" />
    </app-action-groups>
  `,
})
class Host {
  readonly options = create(TurnOptionsSchema, {});
  readonly zones = [zone];
  readonly own = signal(create(CombatantSchema, { id: 'bartolo' }));
  readonly beast = signal('');
}

describe('ActionGroups: where the area rows stand', () => {
  function mount() {
    const fixture = TestBed.createComponent(Host);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const children = () => [...el.querySelector('section.groups')!.children];
    const at = (s: string) => children().indexOf(el.querySelector(s)!);
    return { fixture, el, at };
  }

  it('right above the tab list, outside every panel', () => {
    const { el, at } = mount();
    expect(at('app-zone-move-rows')).toBe(at('app-tab-list') - 1);
    expect(el.querySelector('.groups__zone')!.closest('[role="tabpanel"]')).toBeNull();
  });

  it('stays in a beast form', () => {
    const { fixture, el } = mount();
    fixture.componentInstance.beast.set('Urso-pardo');
    fixture.detectChanges();
    expect(el.querySelector('.groups__zone')).not.toBeNull();
  });

  it('comes after the readied card: economy, card, row, tabs', () => {
    const { fixture, at } = mount();
    fixture.componentInstance.own.set(
      create(CombatantSchema, {
        id: 'bartolo',
        readied: {
          id: 'r1',
          kind: ReadiedKind.ATTACK,
          actionNamePt: 'Adaga',
          triggerText: 'Quando o goblin sair',
          status: ReadiedStatus.WAITING,
        },
      }),
    );
    fixture.detectChanges();
    expect(at('.econ')).toBeLessThan(at('app-readied-card'));
    expect(at('app-readied-card')).toBeLessThan(at('app-zone-move-rows'));
    expect(at('app-zone-move-rows')).toBeLessThan(at('app-tab-list'));
  });
});
