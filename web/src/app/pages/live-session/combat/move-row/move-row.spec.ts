import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';

import { CombatantSchema } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { MoveRow } from './move-row';

describe('MoveRow', () => {
  function setup(
    inputs: Partial<{
      locked: string;
      drag: boolean;
      grappled: boolean;
      left: number;
    }> = {},
  ) {
    const fixture = TestBed.createComponent(MoveRow);
    const left = inputs.left ?? 30;
    fixture.componentRef.setInput(
      'own',
      create(CombatantSchema, {
        label: 'Brisa',
        speedDft: 300,
        movementLeftDft: left * 10,
        movementLeftFt: left,
      }),
    );
    for (const [k, v] of Object.entries(inputs)) {
      if (k !== 'left') {
        fixture.componentRef.setInput(k, v);
      }
    }
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    return { el, buttons: () => el.querySelectorAll('button') };
  }
  const text = (el: HTMLElement) => (el.textContent ?? '').replace(/\s+/g, ' ');

  it('says the movement with its bar and has no button', () => {
    const { el, buttons } = setup();
    expect(text(el)).toContain('Restam 9,0 m · 6 quadrados');
    expect(buttons()).toHaveLength(0);
    expect(el.querySelector('.row__bar')).not.toBeNull();
  });

  it('says why nothing can be done while an answer is awaited', () => {
    const { el, buttons } = setup({ locked: 'Esperando a reação do mestre' });
    expect(el.querySelector('.row__why')!.textContent).toContain('Esperando a reação do mestre');
    expect(buttons()).toHaveLength(0);
  });

  it("does not repeat the master's wait, which the turn card says", () => {
    const { el, buttons } = setup({ locked: 'Esperando o mestre' });
    expect(el.querySelector('.row__why')).toBeNull();
    expect(text(el)).not.toContain('Esperando o mestre');
    expect(buttons()).toHaveLength(0);
  });

  it('says to drag the token, with no bar, when it is dragged on the map', () => {
    const { el, buttons } = setup({ drag: true });
    expect(text(el)).toContain('Restam 9,0 m · 6 quadrados · arraste o seu token no mapa');
    expect(el.querySelector('.row__bar')).toBeNull();
    expect(buttons()).toHaveLength(0);
  });

  it('says why there is nothing to move: all used, or grappled', () => {
    expect(text(setup({ left: 0 }).el)).toContain('Sem movimento');
    TestBed.resetTestingModule();
    const grappled = text(setup({ grappled: true }).el);
    expect(grappled).toContain('Indisponível: Agarrada.');
    expect(grappled).not.toContain('Restam');
  });
});
