import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { create } from '@bufbuild/protobuf';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  CombatLogKind,
  CombatantKind,
  PendingDamageSchema,
  PendingDamageStatus,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { ActionEconomy } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { SpellCatalog } from '../../../../core/combat/spell-catalog';
import { damageIn, fakeLog, logEntry } from '../../../../core/combat/undone-testing';
import { textOf } from '../../../../core/format/text-testing';
import { CastSheet, type CastSheetData } from './cast-sheet';
import { watchStanding } from '../../../../shared/sheet/turn-standing-testing';

const pensantus = (over: object = {}) =>
  combatant({ id: 'p', label: 'Pensantus', kind: CombatantKind.PLAYER, mine: true, ...over });
const goblin = combatant({ id: 'g1', label: 'Goblin 1' });
const pending = create(PendingDamageSchema, {
  id: 'd1',
  attackerId: 'p',
  targetId: 'g1',
  diceCount: 1,
  diceSides: 8,
  castId: 'cast',
  status: PendingDamageStatus.AWAITING_ROLL,
});

/** The log's entry of the cast, with the damage of its one target as `status` says. */
const cast = (status: 'AWAITING_ROLL' | 'APPLIED') =>
  logEntry('a', {
    kind: CombatLogKind.SPELL_CAST,
    actorId: 'p',
    key: 'spell:fireball',
    targetId: '',
    spell: { slot: { level: 3 }, targets: [{ targetId: 'g1', damage: damageIn(status) }] },
  });

/** A cast sheet opened again at the damage it never rolled. */
async function open(over: Partial<CastSheetData> = {}, turn = 'p', owed = pending) {
  const state = new CombatState();
  let revision = 0;
  const listed = { now: [owed] };
  const fight = (self: object = {}, current = turn) =>
    state.apply(
      encounter({
        currentCombatantId: current,
        combatants: [pensantus(self), goblin],
        revision: ++revision,
      }),
    );
  fight({ actionUsed: true, reactionUsed: true });
  const { log, tell } = fakeLog();
  const turnOptions = vi.fn(async () => ({ pendingDamages: listed.now }));
  const rollDamage = vi.fn(async (...args: unknown[]) => ({
    encounter: state.encounter(),
    pending: { ...owed, id: args[2] as string, status: PendingDamageStatus.APPLIED },
    cast: [],
  }));
  const data = {
    campaignId: 'c',
    encounterId: 'enc',
    casterId: 'p',
    round: 2,
    spellKey: 'spell:fireball',
    name: 'Bola de Fogo',
    level: 3,
    concentration: false,
    cantripDice: '',
    economy: ActionEconomy.ACTION,
    slots: [],
    usage: [],
    pact: null,
    shieldFree: null,
    shieldName: '',
    attackBonus: 0,
    diceMode: DiceMode.APP,
    preference: DicePreference.APP,
    resume: [owed],
    state,
    undo: { log, turnLeft: state.turnLeft },
    ...over,
  } as unknown as CastSheetData;
  TestBed.configureTestingModule({
    providers: [
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close: () => undefined } },
      { provide: SpellCatalog, useValue: { details: () => Promise.resolve(null) } },
      {
        provide: CombatClient,
        useValue: fakeCombatClient({
          turnOptions,
          rollDamage,
        }),
      },
    ],
  });
  const fixture = TestBed.createComponent(CastSheet);
  const el = fixture.nativeElement as HTMLElement;
  const draw = async () => {
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  };
  await draw();
  const rollInApp = async () => {
    Array.from(el.querySelectorAll('button'))
      .find((b) => /Rolar .*no app/.test(textOf(b)))!
      .click();
    await draw();
  };
  const notice = () => textOf(el.querySelector('[data-testid=sheet-undone]'));
  return { el, draw, fight, listed, tell, notice, rollDamage, rollInApp, turnOptions };
}

describe('CastSheet: the master undoes', () => {
  beforeEach(() => {
    Element.prototype.scrollTo = vi.fn();
  });

  it('says the cast was undone, with the action and the slot back', async () => {
    const standing = watchStanding();
    const s = await open();
    s.tell(cast('AWAITING_ROLL'));
    await s.draw();
    s.fight({ reactionUsed: true });
    s.tell();
    await s.draw();
    expect(s.notice()).toContain(
      'O mestre desfez esta magia. Sua ação e o espaço de 3º nível voltaram.',
    );
    // The words stay readable: no turn closes the sheet under them.
    expect(standing()).toBe('apart');
  });

  it('names no slot for a release, whose slot was spent when the spell was readied', async () => {
    const s = await open({
      release: {
        windowId: 'w1',
        readiedId: 'r1',
        reactorLabel: 'Pensantus',
        trigger: 'Quando o ogro passar pela porta',
        slotLevel: 3,
      },
    } as Partial<CastSheetData>);
    s.tell(cast('AWAITING_ROLL'));
    await s.draw();
    s.fight({ actionUsed: true });
    s.tell();
    await s.draw();
    expect(s.notice()).toContain('O mestre desfez esta magia. Sua reação voltou.');
  });

  it('asks for the damage again when the damage alone was undone, and sends it with a new key', async () => {
    const s = await open();
    s.tell(cast('AWAITING_ROLL'));
    await s.draw();
    await s.rollInApp();
    s.tell(cast('APPLIED'));
    await s.draw();
    s.tell(cast('AWAITING_ROLL'));
    await s.draw();
    await s.draw();
    expect(textOf(s.el)).toContain('O mestre desfez o dano. Role de novo.');
    await s.rollInApp();
    const keys = s.rollDamage.mock.calls.map((c) => c[4]);
    expect(keys).toHaveLength(2);
    expect(keys[1]).not.toBe(keys[0]);
  });

  it('says the heal was undone when what waits again is a heal', async () => {
    const s = await open({}, 'p', { ...pending, healing: true });
    s.tell(cast('AWAITING_ROLL'));
    await s.draw();
    s.tell(cast('APPLIED'));
    await s.draw();
    s.tell(cast('AWAITING_ROLL'));
    await s.draw();
    await s.draw();
    expect(textOf(s.el)).toContain('O mestre desfez a cura. Role de novo.');
  });

  it('closes with "Fechar" when the turn is not the reader\'s', async () => {
    const s = await open({}, 'g1');
    s.tell(cast('AWAITING_ROLL'));
    await s.draw();
    s.fight({ reactionUsed: true });
    s.tell();
    await s.draw();
    expect(textOf(s.el.querySelector('app-undone-button button')!)).toBe('Fechar');
  });

  it('reads no options for a caster that left the fight, and goes on waiting for its damage', async () => {
    const standing = watchStanding();
    const s = await open({ casterId: 'gone' }, 'g1', { ...pending, attackerId: 'gone' });
    s.fight({}, 'g1');
    await s.draw();

    expect(s.turnOptions).not.toHaveBeenCalled();
    expect(standing()).toBe('waits');
  });

  it.each([
    ['rolled it', [{ ...pending, status: PendingDamageStatus.ROLLED }]],
    ['applied or discarded it', []],
  ])('waits past the turn for a damage only while it does: the master %s', async (_, after) => {
    const standing = watchStanding();
    const s = await open();
    s.fight({}, 'g1');
    await s.draw();
    expect(standing()).toBe('waits');

    s.listed.now = after;
    s.fight({}, 'g1');
    await s.draw();

    expect(standing()).toBe('settled');
  });
  it('tells the turn where it stands: unsent, waiting for its damage, then with its result', async () => {
    const standing = watchStanding();
    await open({ resume: undefined });
    expect(standing()).toBe('unsent');
    TestBed.resetTestingModule();

    const later = await open();
    expect(standing()).toBe('waits');
    await later.rollInApp();
    expect(standing()).toBe('result');
  });
});
