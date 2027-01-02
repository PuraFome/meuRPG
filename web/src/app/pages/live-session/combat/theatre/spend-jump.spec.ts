import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { vi } from 'vitest';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';

import {
  type Combatant,
  CombatantKind,
  CombatantSide,
  EncounterBlockedReason,
  EncounterBlockedSchema,
  EncounterMode,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { type JumpLimits, JumpLimitsSchema } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import type { SpendJump } from '../../../../core/combat/combat-client-types';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { MasterSpend } from './master-spend';
import { SpendSheet, type SpendSheetData } from './spend-sheet';
import { watchStanding } from '../../../../shared/sheet/turn-standing-testing';

// The states of the board "Saltar e rastejar sem mapa" (#1170, #1164), one test each. Força 16 and 9,0 m: a long jump of 4,8 m
// with a running start and 2,4 m standing, a high one of 1,8 m and 0,9 m.

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();
const button = (el: HTMLElement, name: string) =>
  Array.from(el.querySelectorAll('button')).find(
    (b) => plain(b.textContent).includes(name) || b.getAttribute('aria-label') === name,
  ) as HTMLButtonElement;
const radio = (el: HTMLElement, label: string) =>
  Array.from(el.querySelectorAll('label'))
    .find((l) => plain(l.textContent).endsWith(label))
    ?.querySelector('input') as HTMLInputElement;
const output = (el: HTMLElement) => plain(el.querySelector('output')?.textContent);
const after = (el: HTMLElement) => plain(el.querySelector('.sum__row--after dd')?.textContent);
const go = (el: HTMLElement) => plain(el.querySelector('.actions .btn--go')?.textContent);
const stop = (el: HTMLElement) => plain(el.querySelector('.limit')?.textContent);

const limits = (over: Partial<Omit<JumpLimits, '$typeName' | '$unknown'>> = {}) =>
  create(JumpLimitsSchema, {
    longRunningDft: 160,
    longStandingDft: 80,
    highRunningDft: 60,
    highStandingDft: 30,
    ...over,
  });

const toren = combatant({
  id: 't',
  label: 'Toren',
  kind: CombatantKind.PLAYER,
  mine: true,
  side: CombatantSide.PARTY,
});
const spentSome = (leftDft: number, over: Partial<Combatant> = {}): Combatant => ({
  ...toren,
  movementLeftFt: Math.floor(leftDft / 10),
  movementLeftDft: leftDft,
  movementUsedDft: 300 - leftDft,
  ...over,
});
const theatre = (c: Combatant, revision = 1) =>
  encounter({
    mode: EncounterMode.THEATRE,
    currentCombatantId: c.id,
    combatants: [c],
    revision,
  });

interface Call {
  ft: number;
  jump?: SpendJump;
  key: string;
}

function client(c: Combatant, calls: Call[], fail?: () => unknown) {
  return fakeCombatClient({
    spendMovement: async (
      _c: string,
      _e: string,
      _id: string,
      ft: number,
      key: string,
      jump?: SpendJump,
    ) => {
      if (fail) {
        throw fail();
      }
      calls.push({ ft, jump, key });
      return { encounter: theatre(c, 2), movementLeftDft: c.movementLeftDft };
    },
    get: async () => theatre(c, 3),
  });
}

function sheet(c: Combatant, jumps?: JumpLimits, fail?: () => unknown) {
  const state = new CombatState();
  state.apply(theatre(c));
  const calls: Call[] = [];
  const data: SpendSheetData = {
    campaignId: 'c',
    encounterId: 'enc',
    combatantId: c.id,
    state,
    jumps: () => jumps,
  };
  TestBed.configureTestingModule({
    providers: [
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close: () => undefined } },
      { provide: CombatClient, useValue: client(c, calls, fail) },
    ],
  });
  const fixture = TestBed.createComponent(SpendSheet);
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const press = (name: string, times = 1) => {
    for (let i = 0; i < times; i++) {
      button(el, name).click();
      fixture.detectChanges();
    }
  };
  const pick = (label: string) => {
    radio(el, label).click();
    fixture.detectChanges();
  };
  return { fixture, el, calls, press, pick };
}

describe('"Gastar movimento" without a map: "Saltar" and the crawl', () => {
  it('opens in "Andar", the sheet of today with one row more', () => {
    const { el } = sheet(spentSome(60), limits());
    expect(radio(el, 'Andar').checked).toBe(true);
    expect(radio(el, 'Saltar').checked).toBe(false);
    expect(el.querySelectorAll('app-segmented').length).toBe(1);
    expect(plain(el.querySelector('.amount__cap')?.textContent)).toBe('Em passos de 1,5 m');
    expect(go(el)).toBe('Gastar 1,5 m');
    expect(el.querySelector('mat-checkbox')).toBeNull();
  });

  it('is exactly the sheet of today for a creature with no jump limits', () => {
    const { el } = sheet(spentSome(300));
    expect(el.querySelector('app-segmented')).toBeNull();
    expect(go(el)).toBe('Gastar 1,5 m');
  });

  it('starts "Saltar" on "Parado" without a map, and sends the long jump with a running start and a landing', async () => {
    const { fixture, el, calls, press, pick } = sheet(spentSome(200), limits());
    pick('Saltar');
    expect(radio(el, 'Distância').checked).toBe(true);
    expect(radio(el, 'Parado').checked).toBe(true);
    pick('Com corrida');
    expect(plain(el.querySelector('.amount__cap')?.textContent)).toBe(
      'Até 4,8 m com corrida · em passos de 1,5 m',
    );
    press('Mais 1,5 m');
    expect(output(el)).toBe('3,0 m');
    expect(after(el)).toBe('3,0 m');
    expect(go(el)).toBe('Saltar 3,0 m');
    expect(el.querySelector('[role="group"]')?.getAttribute('aria-label')).toBe(
      'Distância do salto',
    );
    expect(plain(el.textContent)).toContain('Cai em terreno difícil');
    (el.querySelector('mat-checkbox input') as HTMLInputElement).click();
    fixture.detectChanges();
    press('Saltar 3,0 m');
    await fixture.whenStable();
    expect(calls).toEqual([
      {
        ft: 0,
        jump: { kind: 'long', dft: 100, runningStart: true, landingDifficult: true },
        key: expect.any(String),
      },
    ]);
  });

  it('starts a high jump at its maximum and steps 0,3 m', async () => {
    const { fixture, el, calls, press, pick } = sheet(spentSome(300), limits());
    pick('Saltar');
    pick('Altura');
    pick('Com corrida');
    pick('Parado');
    pick('Com corrida');
    expect(output(el)).toBe('1,8 m');
    press('Diminuir a altura em 0,3 m');
    expect(output(el)).toBe('1,5 m');
    press('Aumentar a altura em 0,3 m');
    expect(output(el)).toBe('1,8 m');
    pick('Parado');
    expect(output(el)).toBe('0,9 m');
    expect(stop(el)).toBe('Seu salto vai até 0,9 m parado.');
    pick('Com corrida');
    expect(plain(el.querySelector('.amount__cap')?.textContent)).toBe(
      'Até 1,8 m com corrida · em passos de 0,3 m',
    );
    expect(button(el, 'Aumentar a altura em 0,3 m').getAttribute('aria-disabled')).toBe('true');
    expect(stop(el)).toBe('Seu salto vai até 1,8 m com corrida.');
    expect(el.querySelector('mat-checkbox')).toBeNull();
    expect(go(el)).toBe('Saltar 1,8 m para cima');
    press('Saltar 1,8 m para cima');
    await fixture.whenStable();
    expect(calls[0].jump).toEqual({
      kind: 'high',
      dft: 60,
      runningStart: true,
      landingDifficult: false,
    });
  });

  it('opens a high jump already at its maximum', () => {
    const { el, pick } = sheet(spentSome(300), limits({ runningStart: true }));
    pick('Saltar');
    pick('Altura');
    expect(output(el)).toBe('1,8 m');
  });

  it('stops at the standing limit with its line, lowering a longer jump', () => {
    const { el, press, pick } = sheet(spentSome(300), limits());
    pick('Saltar');
    pick('Com corrida');
    press('Mais 1,5 m');
    expect(output(el)).toBe('3,0 m');
    pick('Parado');
    expect(output(el)).toBe('2,4 m');
    expect(button(el, 'Mais 1,5 m').getAttribute('aria-disabled')).toBe('true');
    expect(stop(el)).toBe('Seu salto vai até 2,4 m parado.');
    expect(el.querySelector('.limit')?.parentElement?.getAttribute('role')).toBe('status');
    press('Menos 1,5 m');
    expect(output(el)).toBe('1,5 m');
  });

  it('says "Só restam" when the movement ends before the limit', () => {
    const { el, pick } = sheet(spentSome(50), limits());
    pick('Saltar');
    pick('Com corrida');
    expect(output(el)).toBe('1,5 m');
    expect(button(el, 'Menos 1,5 m').getAttribute('aria-disabled')).toBe('true');
    expect(button(el, 'Mais 1,5 m').getAttribute('aria-disabled')).toBe('true');
    expect(stop(el)).toBe('Só restam 1,5 m.');
  });

  it("says a refused jump with the map's sentence, and a new choice clears it and makes a new key", async () => {
    const blocked = create(EncounterBlockedSchema, {
      reason: EncounterBlockedReason.TOO_FAR,
      jumpLimitDft: 80,
      missingDft: 20,
    });
    const err = new ConnectError('x', Code.FailedPrecondition, undefined, [
      { desc: EncounterBlockedSchema, value: blocked },
    ]);
    const { fixture, el, press, pick } = sheet(spentSome(300), limits(), () => err);
    pick('Saltar');
    press('Saltar 1,5 m');
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(plain(el.querySelector('[role="alert"]')?.textContent)).toContain(
        'Longe demais para o seu salto: ele vai até 2,4 m parado. Faltam 0,6 m.',
      );
    });
    pick('Com corrida');
    expect(el.querySelector('[role="alert"]')).toBeNull();
  });

  it('keeps the key for a retry of the same jump and makes another for a new choice', async () => {
    const { fixture, calls, press, pick } = sheet(spentSome(300), limits());
    pick('Saltar');
    press('Saltar 1,5 m');
    await fixture.whenStable();
    fixture.detectChanges();
    press('Saltar 1,5 m');
    await fixture.whenStable();
    fixture.detectChanges();
    pick('Com corrida');
    press('Saltar 1,5 m');
    await fixture.whenStable();
    fixture.detectChanges();
    expect(calls[0].key).toBe(calls[1].key);
    expect(calls[2].key).not.toBe(calls[1].key);
  });

  it('crawls at double cost up to half of what is left, with "Saltar" off and its reason', async () => {
    const { fixture, el, calls, press } = sheet(
      spentSome(300, { crawling: true }),
      limits({ standUpFirst: true }),
    );
    const jump = radio(el, 'Saltar');
    expect(jump.disabled).toBe(true);
    const why = el.querySelector(`[id="${jump.getAttribute('aria-describedby')}"]`);
    expect(plain(why?.textContent)).toContain('Levante-se antes de saltar.');
    expect(why?.parentElement?.getAttribute('role')).toBe('status');
    expect(radio(el, 'Andar').hasAttribute('aria-describedby')).toBe(false);
    expect(plain(el.querySelector('.amount__cap')?.textContent)).toBe(
      'Rastejando: o dobro · em passos de 1,5 m',
    );
    expect(plain(el.querySelectorAll('.sum__row dd')[1].textContent)).toBe('3,0 m');
    expect(after(el)).toBe('6,0 m');
    expect(go(el)).toBe('Rastejar 1,5 m');
    press('Mais 1,5 m', 5);
    expect(output(el)).toBe('4,5 m');
    expect(after(el)).toBe('0,0 m');
    press('Rastejar 4,5 m');
    await fixture.whenStable();
    expect(calls).toEqual([{ ft: 15, jump: undefined, key: expect.any(String) }]);
  });

  it('reads a crawl with less than one step left as no movement left', () => {
    const { el } = sheet(spentSome(10, { crawling: true }), limits({ standUpFirst: true }));
    expect(stop(el)).toBe('Você já gastou todo o movimento deste turno.');
    expect(button(el, 'Rastejar 0,0 m').getAttribute('aria-disabled')).toBe('true');
  });

  it('turns "Saltar" into the crawl when the creature falls prone with the sheet open', () => {
    let jumps = limits();
    const c = spentSome(300);
    const state = new CombatState();
    state.apply(theatre(c));
    TestBed.configureTestingModule({
      providers: [
        {
          provide: MAT_DIALOG_DATA,
          useValue: {
            campaignId: 'c',
            encounterId: 'enc',
            combatantId: c.id,
            state,
            jumps: () => jumps,
          },
        },
        { provide: MatDialogRef, useValue: { close: () => undefined } },
        { provide: CombatClient, useValue: client(c, []) },
      ],
    });
    const fixture = TestBed.createComponent(SpendSheet);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    radio(el, 'Saltar').click();
    fixture.detectChanges();
    const wrapper = el.querySelector('.mode [role="status"]');
    expect(plain(wrapper?.textContent)).toBe('');
    jumps = limits({ standUpFirst: true });
    state.apply(theatre({ ...c, crawling: true }, 2));
    fixture.detectChanges();
    expect(el.querySelector('.mode [role="status"]')).toBe(wrapper);
    expect(plain(wrapper?.textContent)).toContain('Levante-se antes de saltar.');
    expect(el.querySelectorAll('app-segmented').length).toBe(1);
    expect(go(el)).toBe('Rastejar 1,5 m');
  });

  it('lowers the limit and the number after a refusal read the combat again', async () => {
    const jumps = signal(limits({ longStandingDft: 80 }));
    const c = spentSome(300);
    const state = new CombatState();
    state.apply(theatre(c));
    const err = new ConnectError('x', Code.FailedPrecondition, undefined, [
      {
        desc: EncounterBlockedSchema,
        value: create(EncounterBlockedSchema, {
          reason: EncounterBlockedReason.TOO_FAR,
          jumpLimitDft: 50,
          missingDft: 30,
        }),
      },
    ]);
    const api = fakeCombatClient({
      spendMovement: async () => {
        jumps.set(limits({ longStandingDft: 50 }));
        throw err;
      },
      get: async () => theatre(c, 3),
    });
    TestBed.configureTestingModule({
      providers: [
        {
          provide: MAT_DIALOG_DATA,
          useValue: {
            campaignId: 'c',
            encounterId: 'enc',
            combatantId: c.id,
            state,
            jumps: () => jumps(),
          },
        },
        { provide: MatDialogRef, useValue: { close: () => undefined } },
        { provide: CombatClient, useValue: api },
      ],
    });
    const fixture = TestBed.createComponent(SpendSheet);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    radio(el, 'Saltar').click();
    fixture.detectChanges();
    button(el, 'Mais 1,5 m').click();
    fixture.detectChanges();
    expect(output(el)).toBe('2,4 m');
    button(el, 'Saltar 2,4 m').click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[role="alert"]')).not.toBeNull();
    });
    expect(output(el)).toBe('1,5 m');
    expect(plain(el.querySelector('.amount__cap')?.textContent)).toContain('Até 1,5 m parado');
  });

  it('holds the choices while a call is in the air, and reads the combat again after a lost answer', async () => {
    const c = spentSome(300);
    const state = new CombatState();
    state.apply(theatre(c));
    let lose: (e: unknown) => void = () => undefined;
    const get = vi.fn(async () => theatre(c, 3));
    const api = fakeCombatClient({
      spendMovement: () => new Promise<never>((_, reject) => (lose = reject)),
      get,
    });
    TestBed.configureTestingModule({
      providers: [
        {
          provide: MAT_DIALOG_DATA,
          useValue: {
            campaignId: 'c',
            encounterId: 'enc',
            combatantId: c.id,
            state,
            jumps: () => limits(),
          },
        },
        { provide: MatDialogRef, useValue: { close: () => undefined } },
        { provide: CombatClient, useValue: api },
      ],
    });
    const fixture = TestBed.createComponent(SpendSheet);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    radio(el, 'Saltar').click();
    fixture.detectChanges();
    button(el, 'Saltar 1,5 m').click();
    fixture.detectChanges();
    const inputs = Array.from(el.querySelectorAll('input'));
    expect(inputs.length).toBeGreaterThan(0);
    expect(inputs.every((i) => i.disabled)).toBe(true);
    lose(new ConnectError('gone', Code.Unavailable));
    await vi.waitFor(() => expect(get).toHaveBeenCalled());
    await fixture.whenStable();
    fixture.detectChanges();
    expect(inputs.every((i) => !i.disabled)).toBe(true);
  });
});

function master(c: Combatant, jumps?: JumpLimits) {
  const state = new CombatState();
  state.apply(theatre(c));
  const calls: Call[] = [];
  TestBed.configureTestingModule({
    providers: [{ provide: CombatClient, useValue: client(c, calls) }],
  });
  const fixture = TestBed.createComponent(MasterSpend);
  fixture.componentRef.setInput('campaignId', 'c');
  fixture.componentRef.setInput('encounterId', 'enc');
  fixture.componentRef.setInput('subject', c);
  fixture.componentRef.setInput('state', state);
  fixture.componentRef.setInput('jumps', jumps);
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const press = (name: string, times = 1) => {
    for (let i = 0; i < times; i++) {
      button(el, name).click();
      fixture.detectChanges();
    }
  };
  const pick = (label: string) => {
    radio(el, label).click();
    fixture.detectChanges();
  };
  return { fixture, el, calls, press, pick };
}

describe('the master\'s "Movimento" without a map', () => {
  const wight = combatant({
    id: 'w',
    label: 'Wight',
    movementLeftFt: 20,
    movementLeftDft: 200,
  });
  const wightJumps = limits({ longRunningDft: 150, longStandingDft: 70 });

  it('reads the jump limit and lets the number pass it, up to the movement left', async () => {
    const { fixture, el, calls, press, pick } = master(wight, wightJumps);
    expect(button(el, 'Gastar movimento')).toBeTruthy();
    pick('Saltar');
    pick('Com corrida');
    const limit = el.querySelector('.move__limit');
    expect(plain(limit?.textContent)).toBe(
      'Limite do Wight: 4,5 m com corrida. Para você, vale o número que escolher.',
    );
    expect(limit?.getAttribute('role')).toBe('status');
    expect(plain(el.querySelector('.move__cap')?.textContent)).toBe('Em passos de 1,5 m');
    press('Mais 1,5 m', 6);
    expect(output(el)).toBe('6,0 m');
    expect(el.querySelector('[role="group"]')?.getAttribute('aria-label')).toBe(
      'Quanto Wight saltou',
    );
    press('Saltar');
    await fixture.whenStable();
    expect(calls[0].jump).toEqual({
      kind: 'long',
      dft: 200,
      runningStart: true,
      landingDifficult: false,
    });
  });

  it('crawls a prone NPC at double cost and keeps "Saltar" on', async () => {
    // A prone creature's answer as the server gives it to the master: never held.
    const { fixture, el, calls, press } = master(
      { ...wight, crawling: true },
      { ...wightJumps, standUpFirst: false },
    );
    expect(radio(el, 'Saltar').disabled).toBe(false);
    expect(plain(el.querySelector('.move__cap')?.textContent)).toBe(
      'Rastejando: o dobro · em passos de 1,5 m',
    );
    press('Mais 1,5 m', 5);
    expect(output(el)).toBe('3,0 m');
    press('Gastar movimento');
    await fixture.whenStable();
    expect(calls).toEqual([{ ft: 10, jump: undefined, key: expect.any(String) }]);
  });

  it('sends a high jump from its maximum, and past the limit of the creature', async () => {
    const { fixture, calls, press, pick } = master(wight, wightJumps);
    pick('Saltar');
    pick('Altura');
    press('Aumentar a altura em 0,3 m', 2);
    press('Saltar');
    await fixture.whenStable();
    expect(calls[0].jump).toEqual({
      kind: 'high',
      dft: 50,
      runningStart: false,
      landingDifficult: false,
    });
  });

  it("says the server's sentence for a refused jump", async () => {
    const state = new CombatState();
    state.apply(theatre(wight));
    const err = new ConnectError('x', Code.FailedPrecondition, undefined, [
      {
        desc: EncounterBlockedSchema,
        value: create(EncounterBlockedSchema, { reason: EncounterBlockedReason.MOUNTED }),
      },
    ]);
    TestBed.configureTestingModule({
      providers: [
        {
          provide: CombatClient,
          useValue: fakeCombatClient({
            spendMovement: async () => {
              throw err;
            },
            get: async () => theatre(wight, 3),
          }),
        },
      ],
    });
    const fixture = TestBed.createComponent(MasterSpend);
    fixture.componentRef.setInput('campaignId', 'c');
    fixture.componentRef.setInput('encounterId', 'enc');
    fixture.componentRef.setInput('subject', wight);
    fixture.componentRef.setInput('state', state);
    fixture.componentRef.setInput('jumps', wightJumps);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    radio(el, 'Saltar').click();
    fixture.detectChanges();
    button(el, 'Saltar').click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(plain(el.querySelector('[role="alert"]')?.textContent)).toContain(
        'Quem está montado anda com a montaria.',
      );
    });
  });

  it('reads a crawl with less than one step left as no movement left', () => {
    const { el } = master({ ...wight, movementLeftFt: 1, movementLeftDft: 10, crawling: true });
    expect(
      button(el, 'Gastar movimento').disabled ||
        button(el, 'Gastar movimento').getAttribute('aria-disabled') === 'true',
    ).toBe(true);
    expect(plain(el.querySelector('.move__why')?.textContent)).toBe(
      'Wight já gastou todo o movimento.',
    );
  });
});

describe('"Gastar movimento": what it tells the turn', () => {
  it('is unsent, then waiting for its answer', () => {
    const standing = watchStanding();
    const s = sheet(spentSome(60), limits());
    expect(standing()).toBe('unsent');
    s.fixture.nativeElement.querySelector('.btn--go').click();
    expect(standing()).toBe('waits');
  });
});
