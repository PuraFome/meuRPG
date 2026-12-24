import { TestBed } from '@angular/core/testing';
import { create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';

import {
  CastingBlockedReason,
  CastingBlockedSchema,
  OutsideCastStatus,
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
  const abandon = vi.fn();
  const list = vi.fn();
  let state: CombatState;
  const cast = (status: OutsideCastStatus) => ({ active: [{ id: 'cast-1', status }] });
  const blocked = (reason: CastingBlockedReason) =>
    new ConnectError('no', Code.FailedPrecondition, undefined, [
      { desc: CastingBlockedSchema, value: create(CastingBlockedSchema, { reason }) },
    ]);

  beforeEach(() => {
    askConcentrationSave.mockReset();
    end.mockReset();
    abandon.mockReset();
    list.mockReset();
    list.mockResolvedValue(cast(OutsideCastStatus.ACTIVE));
    state = new CombatState();
    state.apply(encounter({ id: 'e1', revision: 1, combatants: [concentrating] }));
  });

  function setup(mode: 'character' | 'creature' | 'outside') {
    TestBed.configureTestingModule({
      providers: [
        { provide: CombatClient, useValue: fakeCombatClient({ askConcentrationSave }) },
        { provide: CastingClient, useValue: { end, abandon, list } },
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
    let refused = '';
    fixture.componentInstance.refused.subscribe((why) => (refused = why));
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const text = () => (el.textContent ?? '').replace(/\s+/g, ' ').trim();
    const button = () => el.querySelector('button');
    const press = async () => {
      button()!.click();
      await fixture.whenStable();
      fixture.detectChanges();
    };
    return {
      fixture,
      el,
      text,
      button,
      press,
      busy,
      resolved: () => resolved,
      refused: () => refused,
    };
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
    const { press, el, button, refused } = setup('character');
    await press();
    expect(refused()).toBe('Não deu para pedir o teste: o servidor não respondeu. Tente de novo.');
    // The host draws the alert: the line sits in the host's status region.
    expect(el.querySelector('[role=alert]')).toBeNull();
    expect(button()).not.toBeNull();
    await press();
    expect(askConcentrationSave.mock.calls[1][4]).toBe(askConcentrationSave.mock.calls[0][4]);
  });

  it('refuses a second save while one waits, and asks it once the first is rolled', async () => {
    askConcentrationSave.mockRejectedValueOnce(
      new ConnectError('wait', Code.FailedPrecondition, undefined, [
        {
          desc: EncounterBlockedSchema,
          value: create(EncounterBlockedSchema, {
            reason: EncounterBlockedReason.CONCENTRATION_SAVE_PENDING,
          }),
        },
      ]),
    );
    askConcentrationSave.mockResolvedValue({ encounter: state.encounter() });
    const { press, text, button, refused } = setup('character');
    await press();
    expect(refused()).toBe('Um teste de concentração ainda espera resposta.');
    expect(text()).not.toContain('Teste pedido');
    expect(button()).not.toBeNull();
    await press();
    expect(refused()).toBe('');
    expect(text()).toContain('Teste pedido a Brisa.');
  });

  it('keeps a lost answer and its retry when the concentration is gone meanwhile', async () => {
    askConcentrationSave.mockRejectedValueOnce(new ConnectError('down', Code.Unavailable));
    const { fixture, press, text, button, refused } = setup('creature');
    await press();
    // The server had applied the failed save: the stream clears the concentration.
    state.apply(
      encounter({
        id: 'e1',
        revision: 2,
        combatants: [{ ...concentrating, concentrationSpell: '' }],
      }),
    );
    fixture.detectChanges();
    expect(refused()).toContain('o servidor não respondeu');
    expect(button()).not.toBeNull();
    askConcentrationSave.mockResolvedValue({
      encounter: state.encounter(),
      roll: { total: 7 },
      kept: false,
    });
    await press();
    expect(askConcentrationSave.mock.calls[1][4]).toBe(askConcentrationSave.mock.calls[0][4]);
    expect(text()).toContain('Brisa rolou 7 contra CD 10: perdeu a concentração em Raio Lunar.');
  });

  it('lets a typed refusal go when the concentration ends, as a waiting line goes', async () => {
    askConcentrationSave.mockRejectedValueOnce(
      new ConnectError('wait', Code.FailedPrecondition, undefined, [
        {
          desc: EncounterBlockedSchema,
          value: create(EncounterBlockedSchema, {
            reason: EncounterBlockedReason.CONCENTRATION_SAVE_PENDING,
          }),
        },
      ]),
    );
    const { fixture, press, text, refused, resolved } = setup('character');
    await press();
    expect(refused()).not.toBe('');
    state.apply(
      encounter({
        id: 'e1',
        revision: 2,
        combatants: [{ ...concentrating, concentrationSpell: '' }],
      }),
    );
    fixture.detectChanges();
    await fixture.whenStable();
    expect(text()).toBe('');
    expect(refused()).toBe('');
    expect(resolved()).toBe(1);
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
    expect(list).toHaveBeenCalledWith('c');
    expect(end).toHaveBeenCalledWith('c', 'cast-1', expect.any(String));
    expect(abandon).not.toHaveBeenCalled();
    expect(text()).toContain('Brisa perdeu a concentração em Raio Lunar.');
    expect(button()).toBeNull();
  });

  it('outside a combat, stops a spell that is still being cast', async () => {
    list.mockResolvedValue(cast(OutsideCastStatus.CASTING));
    abandon.mockResolvedValue({ cast: { status: OutsideCastStatus.FAILED } });
    const { press, text } = setup('outside');
    await press();
    expect(abandon).toHaveBeenCalledWith('c', 'cast-1', expect.any(String));
    expect(end).not.toHaveBeenCalled();
    expect(text()).toContain('Brisa perdeu a concentração em Raio Lunar.');
  });

  it('outside a combat, leaves without a call when the cast is over', async () => {
    list.mockResolvedValue({ active: [] });
    const { press, text, resolved } = setup('outside');
    await press();
    expect(end).not.toHaveBeenCalled();
    expect(abandon).not.toHaveBeenCalled();
    expect(text()).toBe('');
    expect(resolved()).toBe(1);
  });

  it('outside a combat, leaves when the cast is not found', async () => {
    end.mockRejectedValue(new ConnectError('no', Code.NotFound));
    const { press, text } = setup('outside');
    await press();
    expect(text()).toBe('');
  });

  it('outside a combat, reads again when the cast turns out to be still going', async () => {
    list.mockResolvedValueOnce(cast(OutsideCastStatus.ACTIVE));
    list.mockResolvedValue(cast(OutsideCastStatus.CASTING));
    end.mockRejectedValue(blocked(CastingBlockedReason.CAST_NOT_ACTIVE));
    abandon.mockResolvedValue({ cast: { status: OutsideCastStatus.FAILED } });
    const { press, text } = setup('outside');
    await press();
    expect(abandon).toHaveBeenCalledTimes(1);
    expect(text()).toContain('Brisa perdeu a concentração em Raio Lunar.');
  });

  it('outside a combat, ends a spell that was finished before the stop arrived', async () => {
    list.mockResolvedValueOnce(cast(OutsideCastStatus.CASTING));
    abandon.mockResolvedValue({ cast: { status: OutsideCastStatus.ACTIVE } });
    end.mockResolvedValue({});
    const { press, text } = setup('outside');
    await press();
    expect(end).toHaveBeenCalledTimes(1);
    expect(text()).toContain('Brisa perdeu a concentração em Raio Lunar.');
  });

  it('outside a combat, reads again only once', async () => {
    end.mockRejectedValue(blocked(CastingBlockedReason.CAST_NOT_ACTIVE));
    const { press, button, refused } = setup('outside');
    await press();
    expect(list).toHaveBeenCalledTimes(2);
    expect(end).toHaveBeenCalledTimes(2);
    expect(refused()).not.toBe('');
    expect(button()).not.toBeNull();
  });

  it('outside a combat, says the server did not answer, and retries under the same key', async () => {
    end.mockRejectedValue(new ConnectError('down', Code.Unavailable));
    const { press, refused } = setup('outside');
    await press();
    expect(refused()).toBe(
      'Não deu para encerrar a magia: o servidor não respondeu. Tente de novo.',
    );
    await press();
    expect(end.mock.calls[1][2]).toBe(end.mock.calls[0][2]);
  });

  it('outside a combat, says it was lost when the lost answer had ended it', async () => {
    end.mockRejectedValueOnce(new ConnectError('down', Code.Unavailable));
    const { press, text } = setup('outside');
    await press();
    list.mockResolvedValue({ active: [] });
    await press();
    expect(text()).toContain('Brisa perdeu a concentração em Raio Lunar.');
  });
});
