import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';

import { AttackDistance, TargetInReachSchema } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { RollMode } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import type { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { NpcCard } from './npc-card';

const { BESIDE, IN_REACH, LONG } = AttackDistance;
const flat = (n: Element | null | undefined) => n?.textContent?.replace(/\s+/g, ' ').trim() ?? '';

describe('NpcCard: the distance of the target without a map (nm-05 states 1 and 3)', () => {
  async function setup(beside = false, opts: { melee?: boolean; ally?: boolean } = {}) {
    TestBed.resetTestingModule();
    const rollAttack = vi.fn().mockRejectedValue(new Error('lost'));
    TestBed.configureTestingModule({
      providers: [{ provide: CombatClient, useValue: fakeCombatClient({ rollAttack }) }],
    });
    const fixture = TestBed.createComponent(NpcCard);
    const subject = combatant({ id: 'npc', label: 'Esqueleto' });
    const t = (id: string, beside_ = beside) =>
      create(TargetInReachSchema, {
        combatantId: id,
        label: id,
        beside: beside_,
        atDistance: opts.melee
          ? []
          : [
              { distance: BESIDE, rollMode: RollMode.DISADVANTAGE },
              { distance: IN_REACH },
              { distance: LONG, rollMode: RollMode.DISADVANTAGE },
            ],
      });
    fixture.componentRef.setInput('campaignId', 'c');
    const others = opts.ally ? [combatant({ id: 't1', label: 't1', side: subject.side })] : [];
    fixture.componentRef.setInput('encounter', encounter({ combatants: [subject, ...others] }));
    fixture.componentRef.setInput('subject', subject);
    fixture.componentRef.setInput('state', {
      apply: vi.fn(),
      removals: () => [],
      saves: () => [],
      movedAwayText: () => '',
      encounter: () => encounter({ combatants: [subject] }),
    } as unknown as CombatState);
    const options = (marked: boolean) =>
      ({
        options: {
          attacks: [
            {
              attack: {
                key: 'a1',
                saveDc: 0,
                attackBonus: 4,
                namePt: 'Arco',
                damage: '1d6',
                rangeFt: opts.melee ? 5 : 80,
                reachFt: 5,
                longRangeFt: opts.melee ? 0 : 320,
                melee: !!opts.melee,
              },
            },
          ],
        },
        attackTargets: [
          {
            attackKey: 'a1',
            targets: [t('t1', marked), t('t2', marked)],
            distances: opts.melee
              ? []
              : [
                  { distance: BESIDE, fromFt: 0, toFt: 5 },
                  { distance: IN_REACH, fromFt: 0, toFt: 80 },
                  { distance: LONG, fromFt: 80, toFt: 320 },
                ],
          },
        ],
        pendingDamages: [],
      }) as never;
    fixture.componentRef.setInput('theatre', true);
    fixture.componentRef.setInput('options', options(beside));
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const card = fixture.componentInstance as unknown as { rollApp(): Promise<void> };
    const chosen = () => flat(el.querySelector('app-distance-row [aria-checked="true"]'));
    const redraw = async () => {
      fixture.detectChanges();
      await fixture.whenStable();
      fixture.detectChanges();
    };
    const chips = () =>
      Array.from(el.querySelectorAll<HTMLButtonElement>('app-distance-row [role="radio"]'));
    return { el, fixture, card, rollAttack, chosen, redraw, chips, options, subject };
  }

  it('asks under "Alvo" and sends the choice with the roll, and the d20 follows it', async () => {
    const s = await setup();
    expect(s.chosen()).toBe('checkAo alcance');
    Array.from(s.el.querySelectorAll<HTMLElement>('app-distance-row [role="radio"]'))[2].click();
    s.fixture.detectChanges();
    expect(s.el.querySelector('app-multi-roll')).not.toBeNull();
    await s.card.rollApp();
    expect(s.rollAttack.mock.calls[0][11]).toMatchObject({ distance: LONG });
  });

  it('opens on "Junto" for a pair already marked', async () => {
    const s = await setup(true);
    expect(s.chosen()).toContain('Junto');
    await s.card.rollApp();
    expect(s.rollAttack.mock.calls[0][11]).toMatchObject({ distance: BESIDE });
  });

  it("does not carry a choice to the next creature's turn", async () => {
    const s = await setup();
    s.chips()[2].click();
    const next = combatant({ id: 'npc2', label: 'Zumbi' });
    s.fixture.componentRef.setInput('encounter', encounter({ combatants: [s.subject, next] }));
    s.fixture.componentRef.setInput('subject', next);
    await s.redraw();
    expect(s.chosen()).toBe('checkAo alcance');
  });

  it('follows the marks and renews the key when the choice changes under it', async () => {
    const s = await setup();
    await s.card.rollApp();
    s.fixture.componentRef.setInput('options', s.options(true));
    await s.redraw();
    expect(s.chosen()).toContain('Junto');
    await s.card.rollApp();
    const [first, second] = s.rollAttack.mock.calls;
    expect(second[11]).toMatchObject({ distance: BESIDE });
    expect(second[6]).not.toBe(first[6]);
  });

  it('keeps the key of a retry that sends the same', async () => {
    const s = await setup();
    await s.card.rollApp();
    await s.card.rollApp();
    expect(s.rollAttack.mock.calls[1][6]).toBe(s.rollAttack.mock.calls[0][6]);
  });

  it('turns the chips off while the roll is on its way', async () => {
    const s = await setup();
    s.rollAttack.mockReturnValue(new Promise(() => undefined));
    void s.card.rollApp();
    s.fixture.detectChanges();
    expect(s.chips().every((c) => c.disabled)).toBe(true);
  });

  it('says a melee roll marks the two, until they are together', async () => {
    const s = await setup(false, { melee: true });
    const line = () => flat(s.el.querySelector('.melee[role="status"]'));
    expect(line()).toContain('Corpo a corpo: ao rolar, o app marca Esqueleto e t1 como juntos.');
    s.fixture.componentRef.setInput('options', s.options(true));
    await s.redraw();
    expect(line()).toBe('');
  });

  it('says no such line for a target of the same side: those two are never read as together', async () => {
    const s = await setup(false, { melee: true, ally: true });
    expect(flat(s.el.querySelector('.melee[role="status"]'))).toBe('');
  });

  it('says no such line for an attack with a distance to pick', async () => {
    const s = await setup();
    expect(flat(s.el.querySelector('.melee'))).toBe('');
  });
});
