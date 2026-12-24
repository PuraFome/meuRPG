// The owner's page of a creature that acts with the owner's bonus action (#874).
import { create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';

import {
  CombatantKind,
  CombatantSide,
  EncounterBlockedReason,
  EncounterBlockedSchema,
  OpportunityOfferSchema,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { flat } from '../../../core/creatures/creatures-testing';
import { mountCombatView } from './combat-view-testing';

const brasa = combatant({
  id: 'b',
  label: 'Brasa',
  kind: CombatantKind.PLAYER,
  side: CombatantSide.PARTY,
  characterId: 'char-b',
  mine: true,
  controlledByMe: true,
});
const canhao = (over = {}) =>
  combatant({
    id: 'c',
    label: 'Canhão',
    kind: CombatantKind.CREATURE,
    ownerCharacterId: 'char-b',
    controlledByMe: true,
    actsOnOwnerBonus: true,
    hitPointsCurrent: 25,
    monsterKey: 'monster:canhao',
    ...over,
  });
const at = (over = {}, revision = 1) =>
  encounter({ revision, currentCombatantId: 'b', combatants: [brasa, canhao(over)] });
const creatures = { statBlock: async () => ({ armorClass: 18 }) };
const settle = async (f: { detectChanges(): void; whenStable(): Promise<unknown> }) => {
  f.detectChanges();
  await f.whenStable();
  f.detectChanges();
};

describe('CombatView: the owner of a commanded creature (#874)', () => {
  it("says it waits when the creature walked out of a reach: the owner's turn is held", async () => {
    const enc = {
      ...at(),
      combatants: [brasa, canhao(), combatant({ id: 'g', label: 'Goblin 1' })],
      opportunityOffers: [
        create(OpportunityOfferSchema, {
          id: 'o1',
          moverId: 'c',
          moverLabel: 'Canhão',
          reactorId: 'g',
          reactorLabel: 'Goblin 1',
        }),
      ],
    };
    const { fixture } = mountCombatView({ enc, creatures });
    await settle(fixture);
    expect(flat(fixture.nativeElement as HTMLElement)).toContain('Esperando a reação do mestre');
    expect(flat(fixture.nativeElement as HTMLElement)).toContain('O movimento do Canhão já valeu');
  });

  it('sends UseCreatureAction for a text action', async () => {
    const { view, callsOf } = mountCombatView({ enc: at(), creatures });
    await view.useTextAction('c', 'x#sinal');
    expect(callsOf('useCreatureAction')[0].args.slice(0, 5)).toEqual([
      'c',
      'enc',
      'c',
      'x#sinal',
      [],
    ]);
  });

  it('says the creature already acted when "Usar" comes late, not the player', async () => {
    const { view } = mountCombatView({
      enc: at(),
      creatures,
      api: {
        useCreatureAction: async () => {
          throw new ConnectError('used', Code.FailedPrecondition, undefined, [
            {
              desc: EncounterBlockedSchema,
              value: create(EncounterBlockedSchema, { reason: EncounterBlockedReason.ACTION_USED }),
            },
          ]);
        },
      },
    });
    await view.useTextAction('c', 'x#sinal');
    expect(view.calls.error()).toBe('O Canhão já agiu neste turno.');
  });

  it('keeps the move page open for the creature, which is in no turn', async () => {
    const { view, state, fixture } = mountCombatView({ enc: at(), creatures });
    view.moves.openCreature('c');
    await settle(fixture);
    expect(state.moving()).toBe(true);
  });

  it('says it left at 0 hit points, with Entendi, and goes back to the character', async () => {
    const { view, state, fixture } = mountCombatView({ enc: at(), creatures });
    await settle(fixture);
    view.tabId.set('c');
    await settle(fixture);
    state.apply(at({ defeated: true, hitPointsCurrent: 0 }, 2));
    await settle(fixture);
    const el = fixture.nativeElement as HTMLElement;
    const notice = el.querySelector('[data-testid="commanded-down"]')!;
    expect(flat(notice)).toContain('O Canhão chegou a 0 PV e saiu do combate.');
    expect(notice.closest('[role="status"]')).not.toBeNull();
    expect(view.tabId()).toBe('character');
    notice.querySelector('button')!.click();
    await settle(fixture);
    expect(el.querySelector('[data-testid="commanded-down"]')).toBeNull();
  });

  it("puts its row in the owner's class tab, which only opens its tab", async () => {
    const { view, fixture } = mountCombatView({ enc: at(), creatures });
    await settle(fixture);
    const el = fixture.nativeElement as HTMLElement;
    const row = el.querySelector('app-commanded-rows')!;
    // No class feature of her own: the tab is there for the row, and counts it.
    const panel = row.closest('[role="tabpanel"]')!;
    const button = el.querySelector(`#${panel.getAttribute('aria-labelledby')}`)!;
    expect(flat(button)).toContain('1');
    expect(flat(row)).toContain('Anda e ataca com a sua ação bônus.');
    row.querySelector('button')!.click();
    await settle(fixture);
    expect(view.tabId()).toBe('c');
  });
});
