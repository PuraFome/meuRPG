// The adjust sheet works from the combatant as the combat has it now, not as it was at open.
import { Code, ConnectError } from '@connectrpc/connect';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { CombatClient } from '../../../../core/combat/combat-client';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import {
  type Combatant,
  CombatantKind,
  CombatantState,
  EncounterStatus,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { VitalsVm } from '../../../../core/play/live-session.types';
import { AdjustNpc } from './adjust-npc';
import { CastingClient } from '../../../../core/casting/casting-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';

describe('AdjustNpc reads the live hit points', () => {
  it('compares an exact value with the current hit points', async () => {
    const at5 = combatant({ id: 'g', label: 'Goblin', hitPointsCurrent: 5, hitPointsMax: 12 });
    const at10 = { ...at5, hitPointsCurrent: 10 };
    const state = new CombatState();
    state.apply(encounter({ id: 'e1', revision: 1, combatants: [at5] }));
    const adjustHitPoints = vi.fn(async () => ({
      encounter: encounter({ id: 'e1', revision: 3, combatants: [at10] }),
      concentrationDc: 0,
    }));
    const close = vi.fn();
    TestBed.configureTestingModule({
      providers: [
        { provide: CombatClient, useValue: fakeCombatClient({ adjustHitPoints }) },
        { provide: CastingClient, useValue: {} },
        { provide: MatDialogRef, useValue: { close } },
        {
          provide: MAT_DIALOG_DATA,
          useValue: { campaignId: 'c1', encounterId: 'e1', combatant: at5, state },
        },
      ],
    });
    const fixture = TestBed.createComponent(AdjustNpc);
    fixture.detectChanges();
    const cmp = fixture.componentInstance as unknown as {
      mode: { set(v: string): void };
      amount: { set(v: number): void };
      save(): Promise<void>;
    };
    // The stream brings the goblin to 10 HP while the sheet is open.
    state.apply(encounter({ id: 'e1', revision: 2, combatants: [at10] }));
    cmp.mode.set('exact');
    cmp.amount.set(5);
    await cmp.save();
    expect(adjustHitPoints).toHaveBeenCalledTimes(1);
    expect(adjustHitPoints).toHaveBeenCalledWith(
      'c1',
      'e1',
      'g',
      { change: { kind: 'exact', value: 5 }, temporary: undefined },
      expect.any(String),
    );
  });

  describe('while a correction is on its way', () => {
    function open(adjustHitPoints: ReturnType<typeof vi.fn>) {
      const goblin = combatant({ id: 'g', label: 'Goblin', hitPointsCurrent: 5, hitPointsMax: 12 });
      const state = new CombatState();
      state.apply(encounter({ id: 'e1', revision: 1, combatants: [goblin] }));
      const close = vi.fn();
      TestBed.configureTestingModule({
        providers: [
          { provide: CombatClient, useValue: fakeCombatClient({ adjustHitPoints }) },
          { provide: CastingClient, useValue: {} },
          { provide: MatDialogRef, useValue: { close } },
          {
            provide: MAT_DIALOG_DATA,
            useValue: { campaignId: 'c1', encounterId: 'e1', combatant: goblin, state },
          },
        ],
      });
      const fixture = TestBed.createComponent(AdjustNpc);
      fixture.detectChanges();
      const cmp = fixture.componentInstance as unknown as {
        amount: { set(v: number): void };
        save(): Promise<void>;
        close(): void;
      };
      return { cmp, close, state };
    }

    it('cannot be closed, so its answer is not lost', async () => {
      let answer!: (e: unknown) => void;
      const adjustHitPoints = vi.fn(() => new Promise((resolve) => (answer = resolve)));
      const { cmp, close, state } = open(adjustHitPoints);
      cmp.amount.set(3);
      const saving = cmp.save();
      cmp.close();
      expect(close).not.toHaveBeenCalled();
      answer({
        encounter: encounter({
          id: 'e1',
          revision: 2,
          combatants: [state.encounter()!.combatants[0]],
        }),
        concentrationDc: 0,
      });
      await saving;
      expect(close).toHaveBeenCalledWith(true);
    });

    it('sends the same key for the same numbers and a new one for other numbers', async () => {
      const adjustHitPoints = vi
        .fn()
        .mockRejectedValue(new Error('lost'))
        .mockRejectedValueOnce(new Error('lost'));
      const { cmp } = open(adjustHitPoints);
      cmp.amount.set(3);
      await cmp.save();
      await cmp.save();
      cmp.amount.set(4);
      await cmp.save();
      const keys = adjustHitPoints.mock.calls.map((c) => c[4] as string);
      expect(keys[1]).toBe(keys[0]);
      expect(keys[2]).not.toBe(keys[0]);
    });
  });

  describe('the concentration line (#1627)', () => {
    const spell = { concentrationSpell: 'spell:bless', concentrationSpellNamePt: 'Escudo da Fé' };
    const before = combatant({
      id: 'f',
      label: 'Fanático do culto',
      hitPointsCurrent: 33,
      hitPointsMax: 33,
      ...spell,
    });
    const after = { ...before, hitPointsCurrent: 23 };

    async function saved(
      dc: number,
      askConcentrationSave = vi.fn(),
      change: { mode?: string; amount?: number; temporary?: number; after?: typeof after } = {},
    ) {
      const state = new CombatState();
      state.apply(encounter({ id: 'e1', revision: 1, combatants: [before] }));
      const close = vi.fn();
      TestBed.configureTestingModule({
        providers: [
          {
            provide: CombatClient,
            useValue: fakeCombatClient({
              askConcentrationSave,
              adjustHitPoints: async () => ({
                encounter: encounter({
                  id: 'e1',
                  revision: 2,
                  combatants: [change.after ?? after],
                }),
                concentrationDc: dc,
              }),
            }),
          },
          { provide: CastingClient, useValue: {} },
          { provide: MatDialogRef, useValue: { close } },
          {
            provide: MAT_DIALOG_DATA,
            useValue: { campaignId: 'c1', encounterId: 'e1', combatant: before, state },
          },
        ],
      });
      const fixture = TestBed.createComponent(AdjustNpc);
      fixture.detectChanges();
      const el = fixture.nativeElement as HTMLElement;
      const cmp = fixture.componentInstance as unknown as {
        mode: { set(v: string): void };
        amount: { set(v: number): void };
        temporary: { set(v: number): void };
      };
      const settle = async () => {
        await fixture.whenStable();
        fixture.detectChanges();
      };
      const press = async (text: string) => {
        Array.from(el.querySelectorAll('button'))
          .find((b) => b.textContent?.trim() === text)!
          .click();
        await settle();
      };
      cmp.mode.set(change.mode ?? 'damage');
      cmp.amount.set(change.amount ?? 10);
      cmp.temporary.set(change.temporary ?? 0);
      await press('Salvar ajuste');
      return { el, press, close };
    }

    it('stays open with the line, and says what the creature rolled', async () => {
      const ask = vi.fn(async () => ({
        encounter: encounter({
          id: 'e1',
          revision: 3,
          combatants: [{ ...after, concentrationSpell: '', concentrationSpellNamePt: '' }],
        }),
        roll: { total: 7 },
        kept: false,
      }));
      const { el, press, close } = await saved(10, ask);
      expect(close).not.toHaveBeenCalled();
      expect(el.textContent).toContain('Agora: 23 de 33 PV');
      expect(el.textContent).toContain('Ajuste salvo.');
      expect(el.textContent).toContain('Fanático do culto se concentra em Escudo da Fé.');

      await press('Rolar o teste');
      expect(ask).toHaveBeenCalledWith('c1', 'e1', 'f', 10, expect.any(String));
      expect(el.textContent).toContain(
        'Fanático do culto rolou 7 contra CD 10: perdeu a concentração em Escudo da Fé.',
      );
      await press('Fechar');
      expect(close).toHaveBeenCalledWith(true);
    });

    it('says a refusal in an alert outside the status region, there before its text', async () => {
      const ask = vi.fn().mockRejectedValue(new ConnectError('down', Code.Unavailable));
      const { el, press } = await saved(10, ask);
      const alert = el.querySelector('[role=alert]')!;
      expect(alert.textContent?.trim()).toBe('');
      await press('Rolar o teste');
      expect(el.querySelector('[role=alert]')).toBe(alert);
      expect(alert.textContent).toContain('o servidor não respondeu');
      expect(el.querySelector('[role=status] [role=alert]')).toBeNull();
    });

    it('asks with what each pool fell, never netting a gain against it', async () => {
      // 33 to 23 hit points and 10 temporary ones gained: the server takes 10, not 0.
      const ask = vi.fn(async () => ({ encounter: encounter({ id: 'e1', revision: 2 }) }));
      const { press } = await saved(10, ask, {
        mode: 'exact',
        amount: 23,
        temporary: 10,
        after: { ...after, hitPointsTemporary: 10 },
      });
      await press('Rolar o teste');
      expect(ask).toHaveBeenCalledWith('c1', 'e1', 'f', 10, expect.any(String));
    });

    it('asks with the whole damage typed, past what the hit points had', async () => {
      const ask = vi.fn(async () => ({ encounter: encounter({ id: 'e1', revision: 2 }) }));
      const { press } = await saved(20, ask, {
        amount: 40,
        after: { ...after, hitPointsCurrent: 0 },
      });
      await press('Rolar o teste');
      expect(ask).toHaveBeenCalledWith('c1', 'e1', 'f', 40, expect.any(String));
    });

    it('closes as before with no DC', async () => {
      const { close } = await saved(0);
      expect(close).toHaveBeenCalledWith(true);
    });
  });
});

describe('"Dano/Cura" on a player\'s character (#1930)', () => {
  const toren = (over: Partial<Combatant> = {}) =>
    combatant({
      id: 't',
      label: 'Toren',
      kind: CombatantKind.PLAYER,
      hitPointsCurrent: 40,
      hitPointsMax: 44,
      ...over,
    });
  const folha = (over: Partial<Combatant> = {}) =>
    toren({
      id: 'f',
      label: 'Folha',
      hitPointsCurrent: 31,
      hitPointsMax: 31,
      wildShapeBeastKey: 'monster:wolf',
      wildShapeBeastNamePt: 'Lobo',
      wildShapeHitPointsCurrent: 8,
      wildShapeHitPointsMax: 11,
      ...over,
    });
  const vitals = (over: Partial<VitalsVm> = {}) =>
    ({
      characterId: 'c-t',
      name: 'Toren',
      spellSlots: [],
      pactSlots: null,
      hitDiceSizes: [{ faces: 10, total: 5, used: 0 }],
      resources: [{ key: 'r', namePt: 'Retomar o Fôlego', total: 1, used: 0 }],
      ...over,
    }) as VitalsVm;

  function open(c: Combatant, extra: Record<string, unknown> = {}, dc = 0, after = c) {
    const state = new CombatState();
    state.apply(
      encounter({ id: 'e1', revision: 1, status: EncounterStatus.ACTIVE, combatants: [c] }),
    );
    const close = vi.fn();
    const adjustHitPoints = vi.fn(async () => ({
      encounter: encounter({
        id: 'e1',
        revision: 2,
        status: EncounterStatus.ACTIVE,
        combatants: [after],
      }),
      concentrationDc: dc,
    }));
    TestBed.configureTestingModule({
      providers: [
        { provide: CombatClient, useValue: fakeCombatClient({ adjustHitPoints }) },
        { provide: CastingClient, useValue: {} },
        { provide: MatDialogRef, useValue: { close } },
        {
          provide: MAT_DIALOG_DATA,
          useValue: { campaignId: 'c1', encounterId: 'e1', combatant: c, state, ...extra },
        },
      ],
    });
    const fixture = TestBed.createComponent(AdjustNpc);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const cmp = fixture.componentInstance as unknown as {
      mode: { set(v: string): void };
      amount: { set(v: number): void };
      temporary: { set(v: number): void };
      save(): Promise<void>;
    };
    const type = (mode: string, amount: number) => {
      cmp.mode.set(mode);
      cmp.amount.set(amount);
      fixture.detectChanges();
    };
    const line = () => el.querySelector('.adj__sub')!.textContent!.replace(/\s+/g, ' ').trim();
    return { fixture, el, cmp, type, line, close, adjustHitPoints };
  }

  afterEach(() => TestBed.resetTestingModule());

  it.each([
    ['a damage', toren(), 'damage', 6, 'Depois: 34 de 44 PV'],
    [
      'a damage that takes the temporary ones',
      toren({ hitPointsTemporary: 5 }),
      'damage',
      6,
      'Depois: 39 de 44 PV · sem temporários',
    ],
    [
      'a damage that leaves temporary ones',
      toren({ hitPointsTemporary: 8 }),
      'damage',
      6,
      'Depois: 40 de 44 PV · 2 temporários',
    ],
    [
      'the beast surviving',
      folha(),
      'damage',
      6,
      'Depois: Lobo com 2 de 11 PV · Folha com 31 de 31',
    ],
    [
      'the form ending',
      folha(),
      'damage',
      14,
      'Depois: a forma de Lobo acaba · Folha com 25 de 31 PV',
    ],
    ['a heal in a form', folha(), 'heal', 5, 'Depois: Lobo com 11 de 11 PV · Folha com 31 de 31'],
    [
      'a damage at 0',
      toren({ hitPointsCurrent: 0 }),
      'damage',
      6,
      'Agora: 0 de 44 PV · não soma falha contra a morte',
    ],
    [
      'a heal on a dead character',
      toren({ hitPointsCurrent: 0, state: CombatantState.DEAD }),
      'heal',
      6,
      'Agora: 0 de 44 PV',
    ],
  ])('says what %s will do', (_, c, mode, amount, words) => {
    const sheet = open(c);
    sheet.type(mode, amount);
    expect(sheet.line()).toBe(words);
  });

  it('works the exact value of a druid in a form on the beast', async () => {
    const sheet = open(folha());
    sheet.type('exact', 8);
    expect(sheet.el.textContent).toContain('PV exatos do Lobo');
    expect(sheet.el.textContent).toContain('máximo 11, 0 encerra a forma');
    await sheet.cmp.save();
    expect(sheet.adjustHitPoints).not.toHaveBeenCalled();
  });

  it('says in a form that a damage leaves the beast first', () => {
    const sheet = open(folha());
    expect(sheet.el.textContent).toContain('sai do Lobo primeiro');
  });

  it.each([
    [[], null, 'Dados de vida e usos'],
    [[{ level: 1, total: 4, used: 0 }], null, 'Espaços, dados de vida e usos'],
    [[], { slotLevel: 3, total: 2, used: 0 }, 'Espaços, dados de vida e usos'],
  ])(
    'ends with the way to "Ajustar", in the groups it has (%#)',
    (spellSlots, pactSlots, words) => {
      const openFull = vi.fn();
      const sheet = open(toren(), {
        vitals: vitals({ spellSlots, pactSlots }),
        openFull,
      });
      sheet.type('damage', 6);
      expect(sheet.el.querySelector('.adj__rest span')?.textContent?.trim()).toBe(words);
      const button = sheet.el.querySelector<HTMLButtonElement>('.adj__rest button')!;
      expect(button.textContent?.trim()).toBe('Ajustar Toren');
      button.click();
      expect(sheet.close).toHaveBeenCalledWith('full'); // who opened this one opens it, once the focus is back
      expect(openFull).not.toHaveBeenCalled();
      expect(sheet.adjustHitPoints).not.toHaveBeenCalled();
    },
  );

  it('has no way to "Ajustar" on an NPC', () => {
    const sheet = open(
      combatant({ id: 'g', label: 'Goblin', hitPointsCurrent: 7, hitPointsMax: 7 }),
    );
    expect(sheet.el.querySelector('.adj__rest')).toBeNull();
  });

  const spell = { concentrationSpell: 'spell:bless', concentrationSpellNamePt: 'Bênção' };

  it('closes after a damage to a concentrating character: the save opened by itself', async () => {
    const c = toren(spell);
    const sheet = open(c, {}, 10, { ...c, hitPointsCurrent: 30 });
    sheet.type('damage', 10);
    await sheet.cmp.save();
    expect(sheet.close).toHaveBeenCalledWith(true);
  });

  it('offers the save after an exact value lowers a concentrating character', async () => {
    const c = toren(spell);
    const sheet = open(c, {}, 10, { ...c, hitPointsCurrent: 20 });
    sheet.type('exact', 20);
    await sheet.cmp.save();
    sheet.fixture.detectChanges();
    expect(sheet.close).not.toHaveBeenCalled();
    expect(sheet.el.textContent).toContain('Toren se concentra em Bênção.');
  });
});
