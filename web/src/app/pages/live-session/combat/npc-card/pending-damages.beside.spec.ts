import { TestBed } from '@angular/core/testing';

import {
  CombatantKind,
  type PendingDamage,
  PendingDamageStatus,
  ReactionKind,
  ReactionWindowStatus,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { EffectPhase } from '../../../../../gen/meurpg/play/v1/lasting_effects_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { PendingDamages } from './pending-damages';

// PM-04, #1927: a save that a cast's damage asked holds "Aplicar" of its own creature, not of the cast's other targets.
// "Aplicar" is on only where the server lets the damage in.
describe('PendingDamages beside a save another target owes', () => {
  const damage = (targetId: string, castId = 'cast1', status = PendingDamageStatus.ROLLED) =>
    ({
      id: `p-${targetId}-${castId}`,
      attackerId: 'mag',
      attackKey: 'spell:fireball',
      castId,
      targetId,
      status,
      diceCount: 8,
      diceSides: 6,
      amount: 9,
      parts: [],
      partRolls: [],
      steps: [],
    }) as unknown as PendingDamage;

  const effectSave = (phase: EffectPhase, zoneId = '') => ({
    case: 'effectSave',
    value: { phase, zoneId },
  });

  interface Opts {
    kind?: ReactionKind;
    castId?: string;
    /** The cast of the damage this page saw go in on Lira (she has no row left). */
    applied?: string;
    /** Lira's own damage of the cast still waits in the list. */
    liraRow?: boolean;
    prompt?: object;
    current?: string;
  }

  function setup(targetId: string, opts: Opts = {}) {
    const applyDamage = vi.fn().mockRejectedValue(new Error('no'));
    TestBed.configureTestingModule({
      providers: [
        { provide: CombatClient, useValue: fakeCombatClient({ attacks: { applyDamage } }) },
      ],
    });
    const enc = encounter({
      currentCombatantId: opts.current ?? 'mag',
      combatants: [
        combatant({ id: 'mag', label: 'Mago 1' }),
        combatant({ id: 'lir', label: 'Lira', kind: CombatantKind.PLAYER }),
        combatant({ id: 'kai', label: 'Kai', kind: CombatantKind.PLAYER }),
      ],
      reactionWindows: [
        {
          id: 'w1',
          kind: opts.kind ?? ReactionKind.CONCENTRATION_SAVE,
          status: ReactionWindowStatus.UNSPECIFIED,
          reactorId: 'lir',
          reactorLabel: 'Lira',
          reactorIsPlayer: true,
          answerNow: true,
          trigger: { actorId: 'mag', actionKey: 'spell:fireball' },
          prompt: opts.prompt ?? { case: undefined },
        },
      ],
    } as never);
    const state = new CombatState();
    if (opts.applied !== undefined) {
      state.noteApplied([damage('lir', opts.applied, PendingDamageStatus.APPLIED)]);
    }
    const fixture = TestBed.createComponent(PendingDamages);
    const rows = [damage(targetId, opts.castId ?? 'cast1')];
    if (opts.liraRow) {
      rows.push(damage('lir', 'cast1', PendingDamageStatus.AWAITING_ROLL));
    }
    fixture.componentRef.setInput('pendings', rows);
    fixture.componentRef.setInput('applied', []);
    fixture.componentRef.setInput('encounter', enc);
    fixture.componentRef.setInput('campaignId', 'camp');
    fixture.componentRef.setInput('state', state);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const apply = () => el.querySelector<HTMLButtonElement>('.dmg__apply')!;
    const off = () => apply().disabled || apply().getAttribute('aria-disabled') === 'true';
    return { el, off, fixture, applyDamage, apply };
  }

  it('keeps "Aplicar" on for another target of the cast whose damage went in on the saver', () => {
    const { el, off } = setup('kai', { applied: 'cast1' });
    expect(off()).toBe(false);
    expect(el.textContent).not.toContain('Espere');
  });

  it('keeps it on when the saver still has a damage of the cast in the list', () => {
    expect(setup('kai', { liraRow: true }).off()).toBe(false);
  });

  it('turns it off when nothing ties the save to the cast', () => {
    const { el, off } = setup('kai');
    expect(off()).toBe(true);
    expect(el.textContent).toContain('Espere o teste de concentração de Lira.');
  });

  it('turns it off when the last damage seen on the saver is of another cast', () => {
    expect(setup('kai', { applied: 'cast0', liraRow: true }).off()).toBe(true);
  });

  it('turns it off for the creature that owes the save, and says whom it waits for', () => {
    const { el, off } = setup('lir', { applied: 'cast1' });
    expect(off()).toBe(true);
    expect(el.textContent).toContain('Espere o teste de concentração de Lira.');
  });

  it('turns it off for a damage of no cast', () => {
    expect(setup('kai', { applied: '', castId: '' }).off()).toBe(true);
  });

  it('keeps it on beside a save an effect asked on the damage', () => {
    const opts = { kind: ReactionKind.EFFECT_SAVE, applied: 'cast1' };
    expect(setup('kai', { ...opts, prompt: effectSave(EffectPhase.END) }).off()).toBe(false);
  });

  for (const [when, opts] of [
    ['at the start of a turn', { prompt: effectSave(EffectPhase.START) }],
    ['at the end of its turn', { prompt: effectSave(EffectPhase.END), current: 'lir' }],
    ['of a zone', { prompt: effectSave(EffectPhase.END, 'z1') }],
  ] as const) {
    it(`turns it off beside an effect's save ${when}`, () => {
      const got = setup('kai', { kind: ReactionKind.EFFECT_SAVE, applied: 'cast1', ...opts });
      expect(got.off()).toBe(true);
    });
  }

  it('turns it off while a window of another kind is open, a contest too', () => {
    const shield = setup('kai', { kind: ReactionKind.SHIELD, applied: 'cast1' });
    expect(shield.off()).toBe(true);
    expect(shield.el.textContent).toContain('Espere a reação de Lira.');
    TestBed.resetTestingModule();
    expect(setup('kai', { kind: ReactionKind.CONTEST, applied: 'cast1' }).off()).toBe(true);
  });

  it('keeps it on while the question about hidden creatures waits, which holds no damage', () => {
    expect(setup('kai', { kind: ReactionKind.HIDDEN_REVEAL }).off()).toBe(false);
  });

  it('applies nothing on a click with the number empty or invalid', async () => {
    const { el, fixture, applyDamage, apply } = setup('kai', { applied: 'cast1' });
    el.querySelector<HTMLButtonElement>('.dmg__other')!.click();
    fixture.detectChanges();
    const input = el.querySelector<HTMLInputElement>('.other__field input')!;
    for (const text of ['', 'x']) {
      input.value = text;
      input.dispatchEvent(new Event('input'));
      fixture.detectChanges();
      apply().click();
    }
    await fixture.whenStable();
    expect(applyDamage).not.toHaveBeenCalled();
  });
});
