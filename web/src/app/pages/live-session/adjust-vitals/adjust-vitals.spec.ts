import { signal } from '@angular/core';
import { Code, ConnectError } from '@connectrpc/connect';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';

import { EncounterStatus, CombatantKind } from '../../../../gen/meurpg/play/v1/combat_pb';
import { OutsideCastStatus } from '../../../../gen/meurpg/play/v1/casting_pb';
import { CastingClient } from '../../../core/casting/casting-client';
import { CombatClient } from '../../../core/combat/combat-client';
import { CombatState } from '../../../core/combat/combat-state';
import { fakeCombatClient } from '../../../core/combat/combat-client-testing';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { AuthService } from '../../../core/auth/auth.service';
import { LiveErrorKind, LiveSessionSource, VitalsVm } from '../../../core/play/live-session.types';
import { brisaVitals, pensantusVitals } from '../../../core/play/live-testing';
import { AdjustVitals } from './adjust-vitals';
import { AdjustVitalsData } from './adjust-vitals.types';

class KindError extends Error {
  constructor(readonly kind: LiveErrorKind) {
    super(kind);
  }
}

describe('AdjustVitals (RN-02, E5-05)', () => {
  const adjustVitals = vi.fn();
  const close = vi.fn();
  const askConcentrationSave = vi.fn();
  const end = vi.fn();
  const list = vi.fn();
  const onSaved = vi.fn();
  const answered = (vitals: VitalsVm, concentrationDc = 0, concentrationCastId = '') => ({
    vitals,
    concentrationDc,
    concentrationCastId,
  });
  const source = {
    adjustVitals,
    classifyError: (err: unknown) => (err instanceof KindError ? err.kind : 'transient'),
  };

  beforeEach(() => {
    adjustVitals.mockReset();
    close.mockReset();
    onStale.mockReset();
    onSaved.mockReset();
    askConcentrationSave.mockReset();
    end.mockReset();
    list.mockReset();
  });

  const onStale = vi.fn();

  function setup(vitals: VitalsVm, playerName: string | null = 'Ana', combat?: CombatState) {
    const data: AdjustVitalsData = {
      campaignId: 'mirathel',
      vitals,
      sub: 'Ladina 3, de Ana',
      playerName,
      onStale,
      onSaved,
      combat,
    };
    TestBed.configureTestingModule({
      imports: [AdjustVitals],
      providers: [
        { provide: LiveSessionSource, useValue: source },
        { provide: CombatClient, useValue: fakeCombatClient({ askConcentrationSave }) },
        { provide: CastingClient, useValue: { list, end } },
        {
          provide: AuthService,
          useValue: { signIn: vi.fn(), state: signal({ status: 'signed-in' }) },
        },
        { provide: MAT_DIALOG_DATA, useValue: data },
        { provide: MatDialogRef, useValue: { close } },
      ],
    });
    const fixture = TestBed.createComponent(AdjustVitals);
    fixture.detectChanges();
    return { fixture, el: fixture.nativeElement as HTMLElement };
  }

  const byLabel = (el: HTMLElement, label: string) =>
    el.querySelector<HTMLButtonElement>(`button[aria-label="${label}"]`)!;
  const field = (el: HTMLElement, label: string) =>
    el.querySelector<HTMLInputElement>(`input[aria-label="${label}"]`)!;
  const button = (el: HTMLElement, text: string) =>
    Array.from(el.querySelectorAll('button')).find((b) => b.textContent?.trim() === text)!;

  async function settle(fixture: ComponentFixture<AdjustVitals>) {
    await fixture.whenStable();
    fixture.detectChanges();
  }

  it('shows the character, the maximum and who sees the change', () => {
    const { el } = setup(brisaVitals());
    expect(el.querySelector('h2')?.textContent).toContain('Ajustar Brisa');
    expect(el.textContent).toContain('máximo 24');
    expect(el.textContent).toContain('3d8, 0 de 3 usados');
    expect(el.textContent).toContain('Ana vê a mudança na hora.');
    // Brisa has no spell slots: no section at all.
    expect(el.textContent).not.toContain('Espaços de');
  });

  it('stops the steppers at the limits (RN-02: never above the maximum)', async () => {
    const { el, fixture } = setup(brisaVitals({ hitPointsCurrent: 22 }));
    expect(byLabel(el, 'Somar 5 PV').disabled).toBe(false);
    byLabel(el, 'Somar 5 PV').click();
    await settle(fixture);
    expect(field(el, 'Pontos de vida atuais').value).toBe('24');
    expect(byLabel(el, 'Somar 5 PV').disabled).toBe(true);
    expect(byLabel(el, 'Somar 1 PV').disabled).toBe(true);
    // 0 hit dice used: nothing to give back.
    expect(byLabel(el, 'Devolver 1 dado de vida').disabled).toBe(true);
  });

  it('refuses a typed value above the maximum, and saves nothing', async () => {
    const { el, fixture } = setup(brisaVitals());
    const hp = field(el, 'Pontos de vida atuais');
    hp.value = '30';
    hp.dispatchEvent(new Event('input'));
    await settle(fixture);
    expect(el.textContent).toContain('Use um número de 0 a 24.');
    expect(hp.getAttribute('aria-invalid')).toBe('true');

    button(el, 'Salvar ajuste').click();
    await settle(fixture);
    expect(adjustVitals).not.toHaveBeenCalled();
  });

  it('saves only what changed, with one idempotency key, and closes with the new vitals', async () => {
    const saved = brisaVitals({ hitPointsCurrent: 4, revision: 3 });
    adjustVitals.mockResolvedValue(answered(saved));
    const { el, fixture } = setup(brisaVitals());
    byLabel(el, 'Tirar 5 PV').click();
    await settle(fixture);
    button(el, 'Salvar ajuste').click();
    await settle(fixture);

    expect(adjustVitals).toHaveBeenCalledTimes(1);
    const [campaignId, characterId, key, change, revision] = adjustVitals.mock.calls[0];
    expect([campaignId, characterId]).toEqual(['mirathel', 'brisa']);
    expect(revision).toBe(brisaVitals().revision); // the revision the sheet was opened with
    expect(key).toMatch(/^[0-9a-f-]{36}$/);
    expect(change).toEqual({ hitPointsCurrent: 4 });
    expect(close).toHaveBeenCalledWith({ kind: 'saved', vitals: saved });
  });

  it('reuses the key on a retry of the same numbers, and makes a new one for new numbers', async () => {
    adjustVitals.mockRejectedValueOnce(new Error('network'));
    adjustVitals.mockRejectedValueOnce(new Error('network'));
    adjustVitals.mockResolvedValue(answered(pensantusVitals()));
    const { el, fixture } = setup(pensantusVitals());
    byLabel(el, 'Usar 1 espaço de 2º nível').click();
    await settle(fixture);

    button(el, 'Salvar ajuste').click();
    await settle(fixture);
    expect(el.textContent).toContain('Não foi possível salvar o ajuste.');
    button(el, 'Salvar ajuste').click();
    await settle(fixture);
    const [first, second] = adjustVitals.mock.calls.map((c) => c[2]);
    expect(second).toBe(first);

    byLabel(el, 'Usar 1 espaço de 2º nível').click();
    await settle(fixture);
    button(el, 'Salvar ajuste').click();
    await settle(fixture);
    expect(adjustVitals.mock.calls[2][2]).not.toBe(first);
    expect(adjustVitals.mock.calls[2][3]).toEqual({ spellSlotsUsed: [{ level: 2, used: 2 }] });
  });

  it('says "A sessão acabou" when the save comes after the session ended', async () => {
    adjustVitals.mockRejectedValue(new KindError('no-session'));
    const { el, fixture } = setup(brisaVitals());
    byLabel(el, 'Somar 1 PV').click();
    await settle(fixture);
    button(el, 'Salvar ajuste').click();
    await settle(fixture);

    expect(el.textContent).toContain('A sessão acabou.');
    expect(button(el, 'Salvar ajuste')).toBeUndefined();
    button(el, 'Fechar').click();
    expect(close).toHaveBeenCalledWith({ kind: 'ended' });
  });

  it('says the numbers changed, and reads them again, when the server refuses a stale revision', async () => {
    adjustVitals.mockRejectedValue(new ConnectError('stale', Code.Aborted));
    const { el, fixture } = setup(brisaVitals());
    byLabel(el, 'Somar 1 PV').click();
    await settle(fixture);
    button(el, 'Salvar ajuste').click();
    await settle(fixture);

    expect(el.textContent).toContain('mudaram desde que você abriu o "Ajustar"');
    expect(el.textContent).not.toContain('Não foi possível salvar o ajuste.');
    expect(onStale).toHaveBeenCalledTimes(1);
    expect(close).not.toHaveBeenCalled();
  });

  it('closes without a call when nothing changed', async () => {
    const { el, fixture } = setup(brisaVitals());
    button(el, 'Salvar ajuste').click();
    await settle(fixture);
    expect(adjustVitals).not.toHaveBeenCalled();
    expect(close).toHaveBeenCalledWith(undefined);
  });

  it('says so when the player has no display name', () => {
    const { el } = setup(brisaVitals(), null);
    expect(el.textContent).toContain('Quem joga com Brisa vê a mudança na hora.');
  });

  it('gives back a spent use of a resource, and sends only that resource', async () => {
    adjustVitals.mockResolvedValue(answered(brisaVitals()));
    const { el, fixture } = setup(
      brisaVitals({
        resources: [
          { key: 'rage', namePt: 'Fúria', total: 2, used: 2, recharge: 'long_rest' },
          {
            key: 'second_wind',
            namePt: 'Retomar o Fôlego',
            total: 1,
            used: 1,
            recharge: 'short_rest',
          },
        ],
      }),
    );
    expect(el.textContent).toContain('Fúria');
    expect(el.textContent).toContain('Retomar o Fôlego');
    expect(byLabel(el, 'Usar 1 uso de Fúria').disabled).toBe(true);
    byLabel(el, 'Devolver 1 uso de Fúria').click();
    await settle(fixture);
    button(el, 'Salvar ajuste').click();
    await settle(fixture);
    expect(adjustVitals.mock.calls[0][3]).toEqual({ resourcesUsed: [{ key: 'rage', used: 1 }] });
  });

  it('never shows the internal key of a resource that has no Portuguese name', () => {
    const { el } = setup(
      brisaVitals({
        resources: [
          { key: 'feature:odd-pool', namePt: '', total: 1, used: 1, recharge: 'long_rest' },
        ],
      }),
    );
    expect(el.textContent).not.toContain('odd-pool');
    expect(byLabel(el, 'Devolver 1 uso de Recurso')).toBeDefined();
  });

  it("adjusts the beast's hit points apart from the character's, and 0 ends the form", async () => {
    adjustVitals.mockResolvedValue(answered(brisaVitals()));
    const wolf = {
      beastKey: 'monster:wolf',
      beastNamePt: 'Lobo',
      hitPointsCurrent: 9,
      hitPointsMax: 11,
    };
    const { el, fixture } = setup(brisaVitals({ wildShape: wolf }));
    expect(el.textContent).toContain('PV da fera: Lobo');
    expect(el.textContent).toContain('0 encerra a forma');
    const beast = field(el, 'Pontos de vida da fera');
    beast.value = '0';
    beast.dispatchEvent(new Event('input'));
    await settle(fixture);
    button(el, 'Salvar ajuste').click();
    await settle(fixture);
    expect(adjustVitals.mock.calls[0][3]).toEqual({ wildShapeHitPointsCurrent: 0 });
  });

  it('offers no beast row and no resource row to a character without them', () => {
    const { el } = setup(brisaVitals());
    expect(el.textContent).not.toContain('PV da fera');
    expect(el.querySelector('input[aria-label="Pontos de vida da fera"]')).toBeNull();
  });
  describe('the concentration line (#1627)', () => {
    const damaged = () => brisaVitals({ hitPointsCurrent: 4, revision: 3 });

    async function save(fixture: ComponentFixture<AdjustVitals>, el: HTMLElement) {
      byLabel(el, 'Tirar 5 PV').click();
      await settle(fixture);
      button(el, 'Salvar ajuste').click();
      await settle(fixture);
      await settle(fixture);
    }

    const fighting = () => {
      const state = new CombatState();
      state.apply(
        encounter({
          id: 'e1',
          revision: 1,
          status: EncounterStatus.ACTIVE,
          combatants: [
            combatant({
              id: 'b',
              label: 'Brisa',
              kind: CombatantKind.PLAYER,
              characterId: 'brisa',
              concentrationSpell: 'spell:moonbeam',
              concentrationSpellNamePt: 'Raio Lunar',
            }),
          ],
        }),
      );
      return state;
    };

    it('stays open with what was saved and the line, and asks the save in the combat', async () => {
      const vitals = damaged();
      adjustVitals.mockResolvedValue(answered(vitals, 10));
      const state = fighting();
      askConcentrationSave.mockResolvedValue({ encounter: state.encounter() });
      const { el, fixture } = setup(brisaVitals(), 'Ana', state);
      await save(fixture, el);

      expect(close).not.toHaveBeenCalled();
      expect(onSaved).toHaveBeenCalledWith(vitals);
      const region = el.querySelector('.adjust__after')!;
      expect(region.getAttribute('role')).toBe('status');
      expect(region.textContent).toContain('Ajuste salvo: Brisa com 4 de 24 PV.');
      expect(region.textContent).toContain('Brisa se concentra em Raio Lunar.');
      expect(region.textContent).toContain('Teste de Constituição, CD 10.');
      expect(button(el, 'Salvar ajuste')).toBeUndefined();

      button(el, 'Pedir o teste').click();
      await settle(fixture);
      const [campaignId, encounterId, combatantId, damage] = askConcentrationSave.mock.calls[0];
      expect([campaignId, encounterId, combatantId]).toEqual(['mirathel', 'e1', 'b']);
      // 5 hit points taken give the DC of 10.
      expect(damage).toBe(5);
      expect(el.textContent).toContain('Teste pedido a Brisa.');
      button(el, 'Fechar').click();
      expect(close).toHaveBeenCalledWith(undefined);
    });

    it('outside a combat names the spell of the cast, and ends it', async () => {
      adjustVitals.mockResolvedValue(answered(damaged(), 10, 'cast-1'));
      list.mockResolvedValue({
        active: [{ id: 'cast-1', spellNamePt: 'Bênção', status: OutsideCastStatus.ACTIVE }],
      });
      end.mockResolvedValue({});
      const { el, fixture } = setup(brisaVitals());
      await save(fixture, el);

      expect(el.textContent).toContain('Brisa se concentra em Bênção.');
      expect(el.textContent).toContain('CD 10. A mesa rola o teste.');
      button(el, 'Perdeu a concentração').click();
      await settle(fixture);
      expect(end).toHaveBeenCalledWith('mirathel', 'cast-1', expect.any(String));
      expect(el.textContent).toContain('Brisa perdeu a concentração em Bênção.');
    });

    it('does not close under the line while its request is in the air', async () => {
      adjustVitals.mockResolvedValue(answered(damaged(), 10, 'cast-1'));
      list.mockResolvedValue({ active: [{ id: 'cast-1', status: OutsideCastStatus.ACTIVE }] });
      end.mockReturnValue(new Promise(() => undefined));
      const { el, fixture } = setup(brisaVitals());
      await save(fixture, el);

      button(el, 'Perdeu a concentração').click();
      await settle(fixture);
      expect(button(el, 'Fechar').getAttribute('aria-disabled')).toBe('true');
      button(el, 'Fechar').click();
      expect(close).not.toHaveBeenCalled();
    });

    it('says a refusal in an alert outside the status region, there before its text', async () => {
      adjustVitals.mockResolvedValue(answered(damaged(), 10));
      askConcentrationSave.mockRejectedValue(new ConnectError('down', Code.Unavailable));
      const { el, fixture } = setup(brisaVitals(), 'Ana', fighting());
      await save(fixture, el);
      const alert = el.querySelector('[role=alert]')!;
      expect(alert.textContent?.trim()).toBe('');
      expect(alert.closest('[role=status]')).toBeNull();

      button(el, 'Pedir o teste').click();
      await settle(fixture);
      expect(el.querySelector('[role=alert]')).toBe(alert);
      expect(alert.textContent).toContain('o servidor não respondeu');
      expect(el.querySelector('[role=status] [role=alert]')).toBeNull();
    });

    it('asks with what each pool fell, never netting a gain against it', async () => {
      // 10 hit points down and 10 temporary ones up: the server takes 10, not 0.
      const vitals = brisaVitals({ hitPointsCurrent: 9, hitPointsTemporary: 10, revision: 3 });
      adjustVitals.mockResolvedValue(answered(vitals, 10));
      const state = fighting();
      askConcentrationSave.mockResolvedValue({ encounter: state.encounter() });
      const { el, fixture } = setup(brisaVitals({ hitPointsCurrent: 19 }), 'Ana', state);
      await save(fixture, el);
      button(el, 'Pedir o teste').click();
      await settle(fixture);
      expect(askConcentrationSave.mock.calls[0][3]).toBe(10);
    });

    it('closes as before with no DC', async () => {
      const vitals = damaged();
      adjustVitals.mockResolvedValue(answered(vitals));
      const { el, fixture } = setup(brisaVitals(), 'Ana', fighting());
      await save(fixture, el);
      expect(close).toHaveBeenCalledWith({ kind: 'saved', vitals });
      expect(onSaved).not.toHaveBeenCalled();
    });
  });

  describe('hit dice of several sizes', () => {
    const multi = () =>
      brisaVitals({
        hitDice: '5d10 e 1d6',
        hitDiceSizes: [
          { faces: 10, total: 5, used: 2 },
          { faces: 6, total: 1, used: 0 },
        ],
        hitDiceTotal: 6,
        hitDiceUsed: 2,
      });

    it('shows one stepper for each size, with what is spent of it', () => {
      const { el } = setup(multi());
      expect(el.textContent).toContain('Dados de vida d10');
      expect(el.textContent).toContain('5d10, 2 de 5 usados');
      expect(el.textContent).toContain('Dados de vida d6');
      expect(el.textContent).toContain('1d6, 0 de 1 usados');
      expect(field(el, 'Dados de vida d10 usados').value).toBe('2');
      expect(field(el, 'Dados de vida d6 usados').value).toBe('0');
    });

    it('sends the sizes that changed, by die', async () => {
      adjustVitals.mockResolvedValue(answered(brisaVitals()));
      const { el, fixture } = setup(multi());
      byLabel(el, 'Usar 1 dado de vida d6').click();
      byLabel(el, 'Devolver 1 dado de vida d10').click();
      await settle(fixture);
      button(el, 'Salvar ajuste').click();
      await settle(fixture);
      expect(adjustVitals.mock.calls[0][3]).toEqual({ hitDiceUsedByDie: { 10: 1, 6: 1 } });
    });

    it('stops each size at its own dice', async () => {
      const { el, fixture } = setup(multi());
      byLabel(el, 'Usar 1 dado de vida d6').click();
      await settle(fixture);
      expect(byLabel(el, 'Usar 1 dado de vida d6').disabled).toBe(true);
      expect(byLabel(el, 'Usar 1 dado de vida d10').disabled).toBe(false);
    });
  });
});
