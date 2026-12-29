import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { create } from '@bufbuild/protobuf';

import {
  CombatantKind,
  GetTurnOptionsResponseSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { RollMode } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import { CreatureSchema } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import {
  combatant,
  creatureAction,
  creaturesProvider,
  encounter,
} from '../../../../core/combat/combat-testing';
import { flat } from '../../../../core/creatures/creatures-testing';
import { settle } from '../../../../../test-settle';
import { NpcCard } from './npc-card';

const READING = 'Lendo as opções…';

const gaze = creatureAction({ key: 'monster:wight#gaze', name: 'Gaze', namePt: 'Olhar' } as never);

async function open(rollMode = RollMode.NORMAL) {
  TestBed.resetTestingModule();
  const rollAttack = vi.fn().mockRejectedValue(new Error('stop'));
  const npc = combatant({
    id: 'npc',
    label: 'Wight',
    kind: CombatantKind.NPC,
    bestiaryCreatureKey: 'monster:wight',
  });
  const vex = combatant({ id: 't', label: 'Vex' });
  const e = encounter({ combatants: [npc, vex] });
  const state = new CombatState();
  state.apply(e);
  TestBed.configureTestingModule({
    providers: [
      provideRouter([]),
      { provide: CombatClient, useValue: fakeCombatClient({ rollAttack }) },
      creaturesProvider({ 'monster:wight': create(CreatureSchema, { actions: [gaze] as never }) }),
    ],
  });
  const fixture = TestBed.createComponent(NpcCard);
  fixture.componentRef.setInput('campaignId', 'c');
  fixture.componentRef.setInput('encounter', e);
  fixture.componentRef.setInput('subject', npc);
  fixture.componentRef.setInput('state', state);
  fixture.componentRef.setInput(
    'options',
    create(GetTurnOptionsResponseSchema, {
      options: {
        attacks: [{ enabled: true, attack: { key: 'a1', namePt: 'Espada', damage: '1d8' } }],
        standardActions: [{ enabled: true, action: { key: 'standard:dodge', namePt: 'Esquivar' } }],
      },
      attackTargets: [{ attackKey: 'a1', targets: [{ combatantId: 't', label: 'Vex', rollMode }] }],
    }),
  );
  await settle(fixture, 2);
  const el = fixture.nativeElement as HTMLElement;
  const draw = () => settle(fixture, 2);
  const reading = async (on: boolean) => {
    fixture.componentRef.setInput('reading', on);
    await draw();
  };
  const button = (name: string) =>
    [...el.querySelectorAll('button')].find(
      (b) => b.getAttribute('aria-label') === name || flat(b)!.includes(name),
    )!;
  const press = async (name: string) => {
    button(name).click();
    await draw();
  };
  const fields = () => [...el.querySelectorAll<HTMLInputElement>('input[inputmode]')];
  const type = async (face: number) => {
    for (const f of fields()) {
      f.value = String(face);
      f.dispatchEvent(new Event('input'));
    }
    await draw();
  };
  const off = (name: string) => button(name).getAttribute('aria-disabled') === 'true';
  return { fixture, el, rollAttack, draw, reading, button, press, fields, type, off };
}

describe('NpcCard: while the turn’s options are read', () => {
  it('says so on the roll button, keeps it off, and rolls once they come', async () => {
    const t = await open();
    await t.reading(true);
    expect(t.button('Rolar ataque')).toBeUndefined();
    expect(t.off(READING)).toBe(true);
    await t.press(READING);
    expect(t.rollAttack).not.toHaveBeenCalled();
    await t.reading(false);
    await t.press('Rolar ataque');
    expect(t.rollAttack).toHaveBeenCalledTimes(1);
  });

  it('keeps the typed d20 with its hint and link, says so on its submit, and sends nothing', async () => {
    const t = await open();
    await t.press('Digitar o resultado');
    await t.type(14);
    await t.reading(true);
    expect(flat(t.el.querySelector('.type__hint'))).toBe('Digite o número do d20 (1 a 20).');
    expect(flat(t.el.querySelector('.type__back'))).toBe('Rolar ataque');
    expect(t.fields()[0].value).toBe('14');
    expect(t.button('Confirmar')).toBeUndefined();
    expect(t.off(READING)).toBe(true);
    await t.press(READING);
    expect(t.rollAttack).not.toHaveBeenCalled();
    await t.reading(false);
    await t.press('Confirmar 14');
    expect(t.rollAttack).toHaveBeenCalledTimes(1);
  });

  it('does the same with the form of two d20', async () => {
    const t = await open(RollMode.ADVANTAGE);
    await t.press('Digitar o resultado');
    await t.type(14);
    const hint = flat(t.el.querySelector('.type__hint'));
    await t.reading(true);
    expect(flat(t.el.querySelector('.type__hint'))).toBe(hint);
    expect(flat(t.el.querySelector('.type__back'))).toBe('Rolar 2d20 no app');
    const submit = t.el.querySelector('button[type=submit]')!;
    expect(flat(submit)).toBe(READING);
    expect(submit.getAttribute('aria-disabled')).toBe('true');
    await t.reading(false);
    expect(flat(submit)).toBe('Confirmar');
  });

  it('keeps the asked mode and its reason, and says so for the two d20 too', async () => {
    const t = await open(RollMode.ADVANTAGE);
    const card = t.fixture.componentInstance as unknown as {
      mode: {
        picked: { set(m: RollMode): void };
        reason: { (): string; set(r: string): void };
        chosen(): RollMode;
      };
    };
    card.mode.picked.set(RollMode.DISADVANTAGE);
    card.mode.reason.set('está atordoado');
    await t.draw();
    await t.reading(true);
    expect(t.off(READING)).toBe(true);
    await t.press(READING);
    expect(t.rollAttack).not.toHaveBeenCalled();
    await t.reading(false);
    expect(t.off('Rolar 2d20 no app')).toBe(false);
    expect([card.mode.chosen(), card.mode.reason()]).toEqual([
      RollMode.DISADVANTAGE,
      'está atordoado',
    ]);
  });

  it('offers no use of the other actions nor of the standard ones', async () => {
    const t = await open();
    await t.press('Ações padrão');
    await t.reading(true);
    expect(t.off('Usar Olhar')).toBe(true);
    expect(t.off('Esquivar')).toBe(true);
    await t.reading(false);
    expect(t.off('Usar Olhar')).toBe(false);
    expect(t.off('Esquivar')).toBe(false);
  });
});
