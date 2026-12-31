// The dialog "Corrigir a iniciativa" (#1668): the states of the drawing, the late answer, the refused write.
import { Code, ConnectError } from '@connectrpc/connect';
import { create } from '@bufbuild/protobuf';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';

import {
  CombatantKind,
  InitiativeCorrection_Change as Change,
  InitiativeCorrectionSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { ASK_PAUSE_MS, CorrectInitiative } from './correct-initiative';

const toren = combatant({
  id: 't',
  label: 'Toren',
  kind: CombatantKind.PLAYER,
  initiative: 9,
  initiativeFace: 6,
  initiativeBonus: 3,
});
const waiting = { ...toren, initiativeFace: undefined, initiativeNext: 19, initiativeNextRound: 3 };

const answer = (over: object = {}) =>
  create(InitiativeCorrectionSchema, {
    change: Change.CORRECTS,
    fromRound: 3,
    together: 1,
    ...over,
  } as never);
const same = answer({ change: Change.SAME, fromRound: 0 });

function open(preview: ReturnType<typeof vi.fn>, correct = vi.fn(), me = toren) {
  const state = new CombatState();
  state.apply(encounter({ id: 'e1', revision: 1, combatants: [me] }));
  const close = vi.fn();
  const dialogRef = { close, disableClose: false };
  TestBed.configureTestingModule({
    providers: [
      {
        provide: CombatClient,
        useValue: fakeCombatClient({ previewInitiative: preview, correctInitiative: correct }),
      },
      { provide: MatDialogRef, useValue: dialogRef },
      {
        provide: MAT_DIALOG_DATA,
        useValue: { campaignId: 'c1', encounterId: 'e1', combatant: me, state },
      },
    ],
  });
  const fixture = TestBed.createComponent(CorrectInitiative);
  const el = fixture.nativeElement as HTMLElement;
  const text = (selector: string) =>
    (el.querySelector(selector)?.textContent ?? '').replace(/\s+/g, ' ').trim();
  const save = () => el.querySelector<HTMLButtonElement>('.fix__save')!;
  const off = () => save().getAttribute('aria-disabled') === 'true';
  return { fixture, el, state, close, text, save, off };
}

async function wait(fixture: ComponentFixture<unknown>, ms = 0) {
  fixture.detectChanges();
  await vi.advanceTimersByTimeAsync(ms);
  fixture.detectChanges();
}

async function type(fixture: ComponentFixture<unknown>, value: string) {
  const input = (fixture.nativeElement as HTMLElement).querySelector('input')!;
  input.value = value;
  input.dispatchEvent(new Event('input'));
  await wait(fixture);
}

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

describe('CorrectInitiative', () => {
  it('opens with the total of now, says the server waits and then its line, the button off', async () => {
    let come!: (a: unknown) => void;
    const preview = vi.fn(() => new Promise((resolve) => (come = resolve)));
    const { fixture, el, text, save, off } = open(preview);
    fixture.detectChanges();
    const status = el.querySelector('[role=status]')!;
    expect(text('h2')).toBe('Corrigir a iniciativa de Toren');
    expect(text('.fix__sub')).toBe('Agora: 1d20 (6) + 3 = 9');
    expect(el.querySelector('input')!.value).toBe('9');
    expect(status.textContent).toContain('Conferindo o lugar na ordem...');
    expect(off()).toBe(true);
    await wait(fixture);
    come(same);
    await wait(fixture);
    expect(preview).toHaveBeenCalledWith('c1', 'e1', 't', 9);
    expect(el.querySelector('[role=status]')).toBe(status);
    expect(text('[role=status] p')).toBe('Toren já tem 9. Digite o total certo.');
    expect(save().textContent!.trim()).toBe('Corrigir');
    expect(off()).toBe(true);
    expect(save().getAttribute('aria-describedby')).toBe(status.id);
  });

  it('asks after a pause, and drops the answer of an older number', async () => {
    const come: ((a: unknown) => void)[] = [];
    const preview = vi.fn(() => new Promise((resolve) => come.push(resolve)));
    const { fixture, text, save, off } = open(preview);
    await wait(fixture);
    await type(fixture, '1');
    await type(fixture, '13');
    expect(preview).toHaveBeenCalledTimes(1);
    await wait(fixture, ASK_PAUSE_MS);
    expect(preview).toHaveBeenCalledTimes(2);
    await type(fixture, '19');
    await wait(fixture, ASK_PAUSE_MS);
    come[2](answer());
    await wait(fixture);
    come[1](answer({ fromRound: 0 }));
    come[0](same);
    await wait(fixture);
    expect(text('[role=status] p')).toContain('Vale a partir da rodada 3.');
    expect(save().textContent!.trim()).toBe('Corrigir para 19');
    expect(off()).toBe(false);
  });

  it('asks nothing outside 1 to 99 and leaves the field say it', async () => {
    const preview = vi.fn(async () => same);
    const { fixture, el, off } = open(preview);
    await wait(fixture);
    await type(fixture, '119');
    await wait(fixture, ASK_PAUSE_MS);
    expect(preview).toHaveBeenCalledTimes(1);
    expect(el.textContent).toContain('Use um número de 1 a 99.');
    expect(el.querySelector('[role=status]')!.textContent!.trim()).toBe('');
    expect(off()).toBe(true);
  });

  it('asks again when the combat changes', async () => {
    const preview = vi.fn(async () => answer());
    const { fixture, state } = open(preview);
    await wait(fixture);
    state.apply(encounter({ id: 'e1', revision: 2, combatants: [toren] }));
    await wait(fixture);
    expect(preview).toHaveBeenCalledTimes(2);
  });

  it('keeps the line and the button while a combat change is asked about', async () => {
    const come: ((a: unknown) => void)[] = [];
    const preview = vi.fn(() => new Promise((resolve) => come.push(resolve)));
    const { fixture, state, text, off } = open(preview);
    await wait(fixture);
    come[0](answer());
    await wait(fixture);
    state.apply(encounter({ id: 'e1', revision: 2, combatants: [toren] }));
    await wait(fixture);
    expect(preview).toHaveBeenCalledTimes(2);
    expect(text('[role=status] p')).toContain('Vale a partir da rodada 3.');
    expect(off()).toBe(false);
    come[1](answer({ fromRound: 0 }));
    await wait(fixture);
    expect(text('[role=status] p')).toContain('Vale agora.');
  });

  it('asks the same number again after a failed preview', async () => {
    const preview = vi
      .fn()
      .mockRejectedValueOnce(new ConnectError('down', Code.Unavailable))
      .mockResolvedValue(answer());
    const { fixture, el, text, save, off } = open(preview);
    await wait(fixture);
    expect(save().textContent!.trim()).toBe('Tentar de novo');
    expect(off()).toBe(false);
    save().click();
    await wait(fixture);
    expect(preview).toHaveBeenCalledTimes(2);
    expect(preview).toHaveBeenLastCalledWith('c1', 'e1', 't', 9);
    expect(el.querySelector('[role=alert]')).toBeNull();
    expect(text('[role=status] p')).toContain('Vale a partir da rodada 3.');
    expect(save().textContent!.trim()).toBe('Corrigir para 9');
  });

  it.each([
    ['left the fight', []],
    ['is defeated', [{ ...toren, defeated: true }]],
  ])('closes when its combatant %s', async (_name, combatants) => {
    const { fixture, state, close } = open(vi.fn(async () => answer()));
    await wait(fixture);
    expect(close).not.toHaveBeenCalled();
    state.apply(encounter({ id: 'e1', revision: 2, combatants }));
    await wait(fixture);
    expect(close).toHaveBeenCalledWith(false);
  });

  it('opens with the total that waits and can take the correction back', async () => {
    const preview = vi.fn(async (_c: string, _e: string, _t: string, total: number) =>
      answer(
        total === 19
          ? { change: Change.SAME_AS_WAITING, fromRound: 0 }
          : { change: Change.TAKES_BACK, fromRound: 0 },
      ),
    );
    const { fixture, el, text, save, off } = open(preview, vi.fn(), waiting);
    await wait(fixture);
    expect(text('.fix__sub')).toBe('Agora: 9. Na rodada 3: 19.');
    expect(el.querySelector('input')!.value).toBe('19');
    expect(text('[role=status] p')).toBe('19 já espera a rodada 3. Digite o total certo.');
    expect(off()).toBe(true);
    await type(fixture, '9');
    await wait(fixture, ASK_PAUSE_MS);
    expect(text('[role=status] p')).toBe('Volta a valer 9. A correção para 19 sai.');
    expect(save().textContent!.trim()).toBe('Desistir da correção');
    expect(off()).toBe(false);
  });

  it('sends the answer read, holds the sheet while it goes and closes with true', async () => {
    const read = answer();
    let come!: (e: unknown) => void;
    const correct = vi.fn(() => new Promise((resolve) => (come = resolve)));
    const { fixture, save, close } = open(
      vi.fn(async () => read),
      correct,
    );
    await wait(fixture);
    save().click();
    await wait(fixture);
    save().click();
    const cancel = fixture.nativeElement.querySelector('.fix__buttons button:not(.fix__save)');
    expect(cancel.getAttribute('aria-disabled')).toBe('true');
    cancel.click();
    expect(TestBed.inject(MatDialogRef).disableClose).toBe(true);
    expect(close).not.toHaveBeenCalled();
    come(encounter({ id: 'e1', revision: 2, combatants: [toren] }));
    await wait(fixture);
    expect(correct).toHaveBeenCalledTimes(1);
    expect(correct).toHaveBeenCalledWith('c1', 'e1', 't', 9, read);
    expect(close).toHaveBeenCalledWith(true);
  });

  it('says a refused write outside the line, keeps the number and the focus, and asks again', async () => {
    const preview = vi.fn(async () => answer());
    const correct = vi.fn().mockRejectedValue(new ConnectError('moved', Code.Aborted));
    const { fixture, el, text, save, close } = open(preview, correct);
    document.body.appendChild(el);
    await wait(fixture);
    await type(fixture, '13');
    await wait(fixture, ASK_PAUSE_MS);
    save().focus();
    save().click();
    await wait(fixture);
    expect(text('[role=alert] p')).toBe(
      'O combate mudou enquanto você digitava. Nada foi corrigido: confira e toque de novo.',
    );
    expect(el.querySelector('[role=status] [role=alert]')).toBeNull();
    expect(preview).toHaveBeenCalledTimes(3);
    expect(el.querySelector('input')!.value).toBe('13');
    expect(document.activeElement).toBe(save());
    expect(close).not.toHaveBeenCalled();
    el.remove();
  });

  it('says other refusals in the app words', async () => {
    const correct = vi.fn().mockRejectedValue(new ConnectError('down', Code.Unavailable));
    const { fixture, text, save } = open(
      vi.fn(async () => answer()),
      correct,
    );
    await wait(fixture);
    save().click();
    await wait(fixture);
    expect(text('[role=alert] p')).toContain('o servidor não respondeu');
  });
});
