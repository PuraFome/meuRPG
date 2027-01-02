import { TestBed } from '@angular/core/testing';

import { PendingDamageStatus } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { PendingDamages } from './pending-damages';

describe('PendingDamages: what the temporary hit points took of the applied damage (#1919)', () => {
  const pending = {
    id: 'p1',
    attackerId: 'cap',
    targetId: 'pen',
    status: PendingDamageStatus.ROLLED,
    amount: 12,
    total: 12,
    damageTypePt: 'cortante',
    parts: [],
    modifiers: [],
    secondCreatures: [],
  } as never;

  async function say(amount: number, taken: number, hp: number, temporary: number) {
    TestBed.resetTestingModule();
    const after = encounter({
      combatants: [
        combatant({
          id: 'pen',
          label: 'Pensantus',
          hitPointsCurrent: hp,
          hitPointsMax: 24,
          hitPointsTemporary: temporary,
        }),
      ],
    });
    const applyDamage = vi.fn().mockResolvedValue({
      encounter: after,
      pending: { ...(pending as object), amount, total: amount, temporaryTaken: taken },
    });
    TestBed.configureTestingModule({
      providers: [{ provide: CombatClient, useValue: fakeCombatClient({ applyDamage }) }],
    });
    const fixture = TestBed.createComponent(PendingDamages);
    fixture.componentRef.setInput('pendings', [{ ...(pending as object), amount, total: amount }]);
    fixture.componentRef.setInput('applied', []);
    fixture.componentRef.setInput('encounter', after);
    fixture.componentRef.setInput('campaignId', 'camp');
    fixture.componentRef.setInput('state', new CombatState());
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const button = Array.from(el.querySelectorAll('button')).find((b) =>
      (b.textContent ?? '').includes('Aplicar'),
    )!;
    button.click();
    await fixture.whenStable();
    fixture.detectChanges();
    return (el.querySelector('.settled')?.textContent ?? '').replace(/\s+/g, ' ').trim();
  }

  it('says all of it, and what is left', async () => {
    expect(await say(5, 5, 24, 3)).toContain(
      'Dano de 5 aplicado, tudo nos PV temporários. Pensantus: 24 de 24 PV · 3 temporários.',
    );
  });

  it('says the part they took, and that none is left', async () => {
    expect(await say(12, 8, 20, 0)).toContain(
      'Dano de 12 aplicado, 8 nos PV temporários. Pensantus: 20 de 24 PV · sem temporários.',
    );
  });

  it('says nothing of them when there were none', async () => {
    const text = await say(12, 0, 12, 0);
    expect(text).toContain('Dano de 12 aplicado. Pensantus: 12 de 24 PV.');
    expect(text).not.toContain('temporários');
  });
});
