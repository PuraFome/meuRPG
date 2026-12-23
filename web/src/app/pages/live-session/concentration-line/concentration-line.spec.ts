import { TestBed } from '@angular/core/testing';
import { create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';

import {
  CastingBlockedReason,
  CastingBlockedSchema,
} from '../../../../gen/meurpg/play/v1/casting_pb';
import {
  EncounterBlockedReason,
  EncounterBlockedSchema,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { CastingClient } from '../../../core/casting/casting-client';
import { CombatClient } from '../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../core/combat/combat-client-testing';
import { CombatState } from '../../../core/combat/combat-state';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { ConcentrationLine } from './concentration-line';
import { ConcentrationLineData, askDamage, castSpellName } from './concentration-line.types';

const concentrating = combatant({
  id: 'b',
  label: 'Brisa',
  concentrationSpell: 'spell:moonbeam',
  concentrationSpellNamePt: 'Raio Lunar',
});

describe('askDamage', () => {
  it('sends the hit points lost when they give the DC, else twice the DC', () => {
    expect(askDamage(5, 10)).toBe(5);
    expect(askDamage(30, 15)).toBe(30);
    expect(askDamage(0, 10)).toBe(20);
    expect(askDamage(4, 15)).toBe(30);
  });
});

describe('castSpellName', () => {
  it('names the cast, and says "uma magia" when it cannot be read', async () => {
    const casting = (list: unknown) => ({ list }) as unknown as CastingClient;
    const found = async () => ({ active: [{ id: 'x', spellNamePt: 'Bênção' }] });
    expect(await castSpellName(casting(found), 'c', 'x')).toBe('Bênção');
    expect(
      await castSpellName(
        casting(() => Promise.reject(new Error())),
        'c',
        'x',
      ),
    ).toBe('uma magia');
  });
});

describe('ConcentrationLine (#1627)', () => {
  const askConcentrationSave = vi.fn();
  const end = vi.fn();
  let state: CombatState;

  beforeEach(() => {
    askConcentrationSave.mockReset();
    end.mockReset();
    state = new CombatState();
    state.apply(encounter({ id: 'e1', revision: 1, combatants: [concentrating] }));
  });

  function setup(mode: 'character' | 'creature' | 'outside') {
    TestBed.configureTestingModule({
      providers: [
        { provide: CombatClient, useValue: fakeCombatClient({ askConcentrationSave }) },
        { provide: CastingClient, useValue: { end } },
      ],
    });
    const line: ConcentrationLineData = {
      name: 'Brisa',
      spell: 'Raio Lunar',
      dc: 10,
      target:
        mode === 'outside'
          ? { mode, campaignId: 'c', castId: 'cast-1' }
          : { mode, campaignId: 'c', encounterId: 'e1', combatantId: 'b', damage: 10, state },
    };
    const fixture = TestBed.createComponent(ConcentrationLine);
    fixture.componentRef.setInput('line', line);
    const busy: boolean[] = [];
    let resolved = 0;
    fixture.componentInstance.busyChange.subscribe((b) => busy.push(b));
    fixture.componentInstance.resolved.subscribe(() => resolved++);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const text = () => (el.textContent ?? '').replace(/\s+/g, ' ').trim();
    const button = () => el.querySelector('button');
    const press = async () => {
      button()!.click();
      await fixture.whenStable();
      fixture.detectChanges();
    };
    return { fixture, el, text, button, press, busy, resolved: () => resolved };
  }

  it.each([
    ['character', 'Pedir o teste', 'CD 10.'],
    ['creature', 'Rolar o teste', 'CD 10.'],
    ['outside', 'Perdeu a concentração', 'CD 10. A mesa rola o teste.'],
  ] as const)('waits with the words and the button of the %s case', (mode, label, end) => {
    const { text, button } = setup(mode);
    expect(text()).toContain('Brisa se concentra em Raio Lunar.Teste de Constituição, ' + end);
    expect(button()?.textContent?.trim()).toBe(label);
  });

  it('is busy while the request is in the air, and a second press does nothing', () => {
    askConcentrationSave.mockReturnValue(new Promise(() => undefined));
    const { fixture, button, busy } = setup('character');
    button()!.click();
    fixture.detectChanges();
    expect(button()!.getAttribute('aria-disabled')).toBe('true');
    button()!.click();
    expect(askConcentrationSave).toHaveBeenCalledTimes(1);
    expect(busy).toEqual([true]);
  });

  it('says the save was asked, and keeps the two lines', async () => {
    askConcentrationSave.mockResolvedValue({ encounter: state.encounter() });
    const { press, text, button, busy, resolved } = setup('character');
    await press();
    expect(text()).toContain('se concentra em Raio Lunar.');
    expect(text()).toContain('Teste pedido a Brisa.');
    expect(button()).toBeNull();
    expect(busy).toEqual([true, false]);
    expect(resolved()).toBe(1);
  });

  it.each([
    [14, true, 'manteve', 'self_improvement'],
    [7, false, 'perdeu', 'link_off'],
  ])('says what the creature rolled (%s)', async (total, kept, word, icon) => {
    askConcentrationSave.mockResolvedValue({
      encounter: state.encounter(),
      roll: { total },
      kept,
    });
    const { press, text, el } = setup('creature');
    await press();
    expect(text()).toContain(
      `Brisa rolou ${total} contra CD 10: ${word} a concentração em Raio Lunar.`,
    );
    expect(el.querySelector('mat-icon')?.textContent?.trim()).toBe(icon);
  });

  it('says why a request was refused, keeps the button, and tries again under the same key', async () => {
    askConcentrationSave.mockRejectedValue(new ConnectError('down', Code.Unavailable));
    const { press, el, button } = setup('character');
    await press();
    expect(el.querySelector('[role=alert]')?.textContent).toContain(
      'Não deu para pedir o teste: o servidor não respondeu. Tente de novo.',
    );
    expect(button()).not.toBeNull();
    await press();
    expect(askConcentrationSave.mock.calls[1][4]).toBe(askConcentrationSave.mock.calls[0][4]);
  });

  it('shows the save asked when one of the combatant waits already', async () => {
    askConcentrationSave.mockRejectedValue(
      new ConnectError('wait', Code.FailedPrecondition, undefined, [
        {
          desc: EncounterBlockedSchema,
          value: create(EncounterBlockedSchema, {
            reason: EncounterBlockedReason.CONCENTRATION_SAVE_PENDING,
          }),
        },
      ]),
    );
    const { press, text } = setup('character');
    await press();
    expect(text()).toContain('Teste pedido a Brisa.');
  });

  it('leaves when the server says the combatant no longer concentrates', async () => {
    askConcentrationSave.mockRejectedValue(new ConnectError('gone', Code.FailedPrecondition));
    const { press, text, resolved } = setup('character');
    await press();
    expect(text()).toBe('');
    expect(resolved()).toBe(1);
  });

  it('leaves when the combat read again has no concentration', () => {
    const { fixture, text } = setup('creature');
    state.apply(
      encounter({
        id: 'e1',
        revision: 2,
        combatants: [{ ...concentrating, concentrationSpell: '' }],
      }),
    );
    fixture.detectChanges();
    expect(text()).toBe('');
  });

  it('outside a combat ends the spell and says it was lost', async () => {
    end.mockResolvedValue({});
    const { press, text, button } = setup('outside');
    await press();
    expect(end).toHaveBeenCalledWith('c', 'cast-1', expect.any(String));
    expect(text()).toContain('Brisa perdeu a concentração em Raio Lunar.');
    expect(button()).toBeNull();
  });

  it('outside a combat, leaves when the cast is not active any more', async () => {
    end.mockRejectedValue(
      new ConnectError('gone', Code.FailedPrecondition, undefined, [
        {
          desc: CastingBlockedSchema,
          value: create(CastingBlockedSchema, { reason: CastingBlockedReason.CAST_NOT_ACTIVE }),
        },
      ]),
    );
    const { press, text } = setup('outside');
    await press();
    expect(text()).toBe('');
  });

  it('outside a combat, says the server did not answer', async () => {
    end.mockRejectedValue(new ConnectError('down', Code.Unavailable));
    const { press, text } = setup('outside');
    await press();
    expect(text()).toContain(
      'Não deu para encerrar a magia: o servidor não respondeu. Tente de novo.',
    );
  });
});
