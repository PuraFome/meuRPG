import { TestBed } from '@angular/core/testing';
import { create } from '@bufbuild/protobuf';

import {
  CombatantKind,
  CombatantSide,
  GetTurnOptionsResponseSchema,
  ReadiedActionSchema,
  ReadiedKind,
  SpellTargetsSchema,
  TargetInReachSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { settle } from '../../../../../test-settle';
import { ReadiedAimList } from './readied-aim';

const text = (n: Element | null | undefined) => (n?.textContent ?? '').replace(/\s+/g, ' ').trim();
const near = create(TargetInReachSchema, { combatantId: 'g1', label: 'Goblin 1' });
const far = create(TargetInReachSchema, { combatantId: 'g2', label: 'Goblin 2', tooFar: true });

async function mount(targets: (typeof near)[], master: boolean, combat = encounter()) {
  const turnOptions = vi.fn().mockResolvedValue(
    create(GetTurnOptionsResponseSchema, {
      attackTargets: [{ attackKey: 'attack:bow', targets }],
    }),
  );
  TestBed.configureTestingModule({
    providers: [{ provide: CombatClient, useValue: fakeCombatClient({ turnOptions }) }],
  });
  const fixture = TestBed.createComponent(ReadiedAimList);
  const readied = create(ReadiedActionSchema, {
    kind: ReadiedKind.ATTACK,
    actionKey: 'attack:bow',
  });
  for (const [name, value] of Object.entries({
    campaignId: 'c',
    encounterId: 'enc',
    readied,
    encounter: combat,
    reactorId: 'me',
    master,
  })) {
    fixture.componentRef.setInput(name, value);
  }
  await settle(fixture);
  const el = fixture.nativeElement as HTMLElement;
  const input = (label: string) =>
    Array.from(el.querySelectorAll('label'))
      .find((l) => text(l).includes(label))!
      .querySelector('input')!;
  const described = (n: Element) =>
    el.querySelector(`[id="${n.getAttribute('aria-describedby')}"]`);
  const gavels = () =>
    Array.from(el.querySelectorAll('mat-icon')).filter((i) => text(i) === 'gavel');
  return { el, input, described, gavels };
}

describe('ReadiedAimList: the targets of a readied attack', () => {
  it('keeps a target out of reach pickable for the master, with the gavel and the sentence', async () => {
    const { el, input, described } = await mount([near, far], true);
    const marked = input('Goblin 2');
    expect(marked.disabled).toBe(false);
    expect(text(described(marked))).toContain('gavelFora de alcance: até');
    expect(text(described(el.querySelector('fieldset')!))).toContain('Fora da regra:');
  });

  it('draws no gavel and no sentence for the master in legal play', async () => {
    const { el, input, gavels } = await mount([near], true);
    expect(input('Goblin 1').disabled).toBe(false);
    expect(gavels()).toEqual([]);
    expect(text(el)).not.toContain('Fora da regra');
  });

  it("leaves a player's target out of reach off, with today's words", async () => {
    const { el, input, gavels } = await mount([near, far], false);
    expect(input('Goblin 2').disabled).toBe(true);
    expect(text(el)).toContain('blockFora de alcance: até');
    expect(gavels()).toEqual([]);
    expect(text(el)).not.toContain('Fora da regra');
  });

  it('tells a player their own side as "Do seu lado", never by the name of who attacks', async () => {
    const party = (id: string, label: string) =>
      combatant({ id, label, kind: CombatantKind.PLAYER, side: CombatantSide.PARTY });
    const ally = create(TargetInReachSchema, { combatantId: 'b', label: 'Brisa' });
    const combat = encounter({
      combatants: [
        party('me', 'Pensantus'),
        party('b', 'Brisa'),
        combatant({ id: 'g1', label: 'Goblin 1' }),
      ],
    });
    const { el } = await mount([near, ally], false, combat);
    expect(text(el)).toContain('Do seu lado');
    expect(text(el)).not.toContain('Do lado');
  });
});

describe('ReadiedAimList: a held spell that keeps its area, without a map', () => {
  it('heads the list "Quem está na área", and the sphere with who is near it', async () => {
    for (const [nearFt, heading] of [
      [0, 'Quem está na área (pode ser ninguém)'],
      [5, 'Quem você vê perto dela'],
    ] as const) {
      TestBed.resetTestingModule();
      const turnOptions = vi.fn().mockResolvedValue(
        create(GetTurnOptionsResponseSchema, {
          spellTargets: [
            create(SpellTargetsSchema, {
              spellKey: 'spell:web',
              keepsArea: true,
              nearFt,
              targets: [near],
            }),
          ],
        }),
      );
      TestBed.configureTestingModule({
        providers: [{ provide: CombatClient, useValue: fakeCombatClient({ turnOptions }) }],
      });
      const fixture = TestBed.createComponent(ReadiedAimList);
      for (const [name, value] of Object.entries({
        campaignId: 'c',
        encounterId: 'enc',
        readied: create(ReadiedActionSchema, { kind: ReadiedKind.SPELL, actionKey: 'spell:web' }),
        encounter: encounter(),
        reactorId: 'me',
      })) {
        fixture.componentRef.setInput(name, value);
      }
      await settle(fixture);
      expect(text((fixture.nativeElement as HTMLElement).querySelector('.cap'))).toBe(heading);
    }
  });
});

describe('ReadiedAimList: the side in a held spell', () => {
  const me = combatant({ id: 'me', label: 'Pensantus', side: CombatantSide.PARTY });
  const ally = combatant({ id: 'b', label: 'Brisa', side: CombatantSide.PARTY });
  const goblin = combatant({ id: 'g1', label: 'Goblin 1' });

  async function held(spellTargets: object[], combatants: (typeof me)[]) {
    const turnOptions = vi
      .fn()
      .mockResolvedValue(create(GetTurnOptionsResponseSchema, { spellTargets }));
    TestBed.configureTestingModule({
      providers: [{ provide: CombatClient, useValue: fakeCombatClient({ turnOptions }) }],
    });
    const fixture = TestBed.createComponent(ReadiedAimList);
    for (const [name, value] of Object.entries({
      campaignId: 'c',
      encounterId: 'enc',
      readied: create(ReadiedActionSchema, { kind: ReadiedKind.SPELL, actionKey: 'spell:bane' }),
      encounter: encounter({ combatants }),
      reactorId: 'me',
    })) {
      fixture.componentRef.setInput(name, value);
    }
    await settle(fixture);
    return text(fixture.nativeElement as HTMLElement);
  }

  const bane = (ids: string[]) =>
    create(SpellTargetsSchema, {
      spellKey: 'spell:bane',
      maxTargets: 1,
      targets: ids.map((id) => create(TargetInReachSchema, { combatantId: id, label: id })),
    });

  it('heads its own side in the list the server gives', async () => {
    expect(await held([bane(['g1', 'b'])], [me, ally, goblin])).toContain('Do seu lado');
  });

  it('heads darts whose list holds only its own side', async () => {
    const darts = create(SpellTargetsSchema, {
      spellKey: 'spell:bane',
      darts: [{ slotLevel: 0, darts: 3 }],
      targets: [create(TargetInReachSchema, { combatantId: 'b', label: 'Brisa' })],
    });
    expect(await held([darts], [me, ally, goblin])).toContain('Do seu lado');
  });

  it('tells no side and keeps the order of the fight when the server lists nothing', async () => {
    const said = await held([], [goblin, me, ally]);
    expect(said).not.toContain('Do seu lado');
    expect(said.indexOf('Goblin 1')).toBeLessThan(said.indexOf('Pensantus'));
    expect(said.indexOf('Pensantus')).toBeLessThan(said.indexOf('Brisa'));
  });
});
