import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import { SpellTargetsSchema } from '../../../../../gen/meurpg/play/v1/combat_pb';
import {
  ActionEconomy,
  SpellAttackType,
  SpellDetailsSchema,
} from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { encounter } from '../../../../core/combat/combat-testing';
import { SpellCatalog } from '../../../../core/combat/spell-catalog';
import { flat } from '../../../../core/creatures/creatures-testing';
import { CastSheet, type CastSheetData } from './cast-sheet';

const TWINNED = 'feature:metamagic-twinned-spell';
const target = (combatantId: string) => ({ combatantId, label: `Alvo ${combatantId}` });

async function open(spell: 'missile' | 'ray' | 'twinned') {
  const spellKey = `spell:${spell}`;
  const list = (ids: string[]) =>
    create(SpellTargetsSchema, {
      spellKey,
      maxTargets: spell === 'twinned' ? 1 : 3,
      darts: spell === 'twinned' ? [] : [{ slotLevel: 0, darts: 3 }],
      targets: ids.map(target),
    });
  const live = signal(list(['a', 'b', 'c']));
  /** The same list with `far` still on it, too far now. */
  const tooFar = async (far: string) => {
    const now = list(['a', 'b', 'c']);
    now.targets.filter((t) => t.combatantId === far).forEach((t) => (t.tooFar = true));
    live.set(now);
    await draw();
  };
  const castSpell = vi.fn((..._: unknown[]): Promise<unknown> => new Promise(() => {}));
  const data = {
    campaignId: 'c',
    encounterId: 'enc',
    casterId: 's',
    round: 1,
    spellKey,
    name: 'Magia',
    level: 0,
    economy: ActionEconomy.ACTION,
    slots: [],
    usage: [],
    pact: null,
    targets: live(),
    liveTargets: () => live(),
    reading: () => false,
    shieldFree: null,
    attackBonus: 5,
    diceMode: DiceMode.PLAYERS_CHOOSE,
    preference: DicePreference.APP,
    state: { encounter: signal(encounter({ combatants: [] })), apply: vi.fn() },
    ...(spell === 'twinned'
      ? {
          metamagic: [{ key: TWINNED, namePt: 'Magia Duplicada', cost: 1, allowed: true }],
          sorceryPoints: { left: 5, total: 5 },
        }
      : {}),
  } as unknown as CastSheetData;
  const details = create(
    SpellDetailsSchema,
    spell === 'ray' ? { attackType: SpellAttackType.RANGED } : {},
  );
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close: () => undefined } },
      { provide: CombatClient, useValue: fakeCombatClient({ castSpell }) },
      { provide: SpellCatalog, useValue: { details: () => Promise.resolve(details) } },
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
  const sheet = fixture.componentInstance as unknown as {
    caller: { cast(die: unknown): Promise<void> };
    ch: {
      deal(c: { id: string; delta: 1 | -1 }): void;
      toggle(id: string): void;
      toggleMeta(key: string): void;
      setPicks(p: object): void;
      missing(): string;
    };
  };
  const listed = async (...ids: string[]) => {
    live.set(list(ids));
    await draw();
  };
  const deal = async (...ids: string[]) => {
    for (const id of ids) {
      sheet.ch.deal({ id, delta: 1 });
      await draw();
    }
  };
  /** The ids the cast number `n` sent. */
  const sent = (n: number) =>
    (castSpell.mock.calls[n][5] as { combatantId: string }[]).map((t) => t.combatantId);
  const cast = async (die: unknown = null) => {
    void sheet.caller.cast(die);
    await draw();
  };
  /** A cast the server answers (or refuses) at once: waited for, so the sheet is free again. */
  const answered = async (die: unknown) => {
    await sheet.caller.cast(die);
    await draw();
  };
  return { el, sheet, answered, draw, tooFar, listed, deal, sent, cast, castSpell };
}

describe('CastSheet: a target that leaves the list takes its picks with it', () => {
  it('takes back the darts of Magic Missile', async () => {
    const t = await open('missile');
    await t.deal('a', 'a', 'b');
    await t.listed('b', 'c');
    expect(t.sheet.ch.missing()).toContain('1 de 3');
    await t.cast();
    expect(t.castSpell).not.toHaveBeenCalled();
    await t.deal('c', 'c');
    await t.cast();
    expect(t.sent(0)).toEqual(['b', 'c']);
  });

  it('takes back the rays of Raio Ardente', async () => {
    const t = await open('ray');
    await t.deal('a', 'a', 'b');
    await t.listed('b', 'c');
    expect(t.sheet.ch.missing()).toContain('1 de 3');
    await t.cast({ inApp: true });
    expect(t.castSpell).not.toHaveBeenCalled();
  });

  it('takes back the darts of Magic Missile from a target that stays listed, too far now', async () => {
    const t = await open('missile');
    await t.deal('a', 'a', 'b');
    await t.tooFar('a');
    expect(t.sheet.ch.missing()).toContain('1 de 3');
    await t.cast();
    expect(t.castSpell).not.toHaveBeenCalled();
  });

  it('takes back the rays of Raio Ardente from a target that stays listed, too far now', async () => {
    const t = await open('ray');
    await t.deal('a', 'a', 'b');
    await t.tooFar('a');
    expect(t.sheet.ch.missing()).toContain('1 de 3');
    await t.cast({ inApp: true });
    expect(t.castSpell).not.toHaveBeenCalled();
  });

  it('drops the second target of Twinned Spell', async () => {
    const t = await open('twinned');
    t.sheet.ch.toggle('a');
    t.sheet.ch.toggleMeta(TWINNED);
    t.sheet.ch.setPicks({ twinned: 'b', careful: [], heightened: '' });
    await t.draw();
    expect(t.sheet.ch.missing()).toBe('');
    await t.listed('a', 'c');
    expect(t.sheet.ch.missing()).toBe('Escolha o segundo alvo da Magia Duplicada.');
    await t.cast();
    expect(t.castSpell).not.toHaveBeenCalled();
  });

  it('leaves a sent cast as it was, and unfreezes it for other ray dice', async () => {
    const t = await open('ray');
    t.castSpell.mockRejectedValue(new ConnectError('lost', Code.Unavailable));
    await t.deal('a', 'a', 'b');
    const first = { rays: [[5], [6], [7]] };
    await t.answered(first);
    await t.listed('b', 'c');
    expect(flat(t.el)).toContain('Alvo a');
    await t.answered(first);
    expect(t.sent(1)).toEqual(['a', 'b']);
    await t.answered({ rays: [[8], [9], [10]] });
    expect(t.castSpell).toHaveBeenCalledTimes(2);
    expect(flat(t.el)).not.toContain('Alvo a');
    expect(t.sheet.ch.missing()).toContain('1 de 3');
  });
});
