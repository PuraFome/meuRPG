import { ChangeDetectionStrategy, Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { create } from '@bufbuild/protobuf';
import { describe, expect, it } from 'vitest';

import {
  CombatantSchema,
  HitRiderKind,
  HitRiderOfferSchema,
  type HitRiderOffer,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { Ability, CreatureSchema } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { creatureAction, creaturesProvider } from '../../../../core/combat/combat-testing';
import { settle } from '../../../../../test-settle';
import { HitRiderCard } from './hit-rider-card';

const brisa = create(CombatantSchema, { id: 'brisa', label: 'Brisa' });
const specter = create(CombatantSchema, { id: 'specter', label: 'Espectro 1' });
const effect = 'o máximo de pontos de vida cai 7, o dano sofrido, até um descanso longo.';

function offer(kind: HitRiderKind, actionKey: string, effectTextPt = ''): HitRiderOffer {
  return create(HitRiderOfferSchema, {
    id: 'r1',
    kind,
    attackerId: 'specter',
    targetId: 'brisa',
    saveDc: kind === HitRiderKind.CREATURE ? 10 : 0,
    actionKey,
    actionNamePt: 'Drenar vida',
    effectTextPt,
  });
}

let next: HitRiderOffer[] = [];

@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [HitRiderCard],
  template: `<app-hit-rider-card campaignId="c" [master]="true" [offers]="offers" [combatants]="all" />`,
})
class Host {
  offers = next;
  all = [brisa, specter];
}

async function text(o: HitRiderOffer): Promise<string> {
  next = [o];
  const save = (damage: unknown[]) => ({ ability: Ability.CONSTITUTION, dc: 10, damage });
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [
      creaturesProvider({
        'monster:specter': create(CreatureSchema, {
          actions: [
            creatureAction({ key: 'monster:specter#life-drain', save: save([]) } as never),
            creatureAction({ key: 'monster:specter#poison', save: save([{}]) } as never),
          ],
        }),
      }),
    ],
  });
  const fixture = TestBed.createComponent(Host);
  await settle(fixture);
  await settle(fixture);
  return (fixture.nativeElement as HTMLElement).textContent!.replace(/\s+/g, ' ');
}

describe('HitRiderCard: a life drain', () => {
  const card = HitRiderKind.CREATURE;

  it('says what a failed save does, never extra damage', async () => {
    const shown = await text(offer(card, 'monster:specter#life-drain', effect));
    expect(shown).toContain(`Se falhar: ${effect}`);
    expect(shown).not.toContain('dano extra');
  });

  it('says extra damage only when the save governs damage', async () => {
    expect(await text(offer(card, 'monster:specter#poison'))).toContain('Se falhar: dano extra');
    expect(await text(offer(card, 'monster:specter#life-drain'))).not.toContain('dano extra');
  });

  it('keeps the number on the reminder a failed save leaves', async () => {
    const shown = await text(offer(HitRiderKind.REMINDER, 'monster:specter#life-drain', effect));
    expect(shown).toContain(`Falhou no teste: ${effect}`);
  });
});
