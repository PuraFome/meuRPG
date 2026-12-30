import { TestBed } from '@angular/core/testing';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  AttackOutcome,
  type AttackRoll,
  type PendingDamage,
  PendingDamageStatus,
  ReadiedKind,
  type SpellCast,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { ReadiedReleaseView } from './readied-release-view';
import { ReleaseResult, type ReleaseRolled } from './release-result';

describe('ReadiedReleaseView: the release of a hidden creature (#1916)', () => {
  const shot = { outcome: AttackOutcome.MISS, sources: [] } as unknown as AttackRoll;
  const cast = (outcome: AttackOutcome) =>
    ({
      spellKey: 'spell:ray-of-frost',
      targets: [{ combatantId: 't', outcome }],
      pendingDamages: [],
    }) as unknown as SpellCast;

  async function draw(
    master: string,
    over: Partial<ReleaseRolled> = {},
    kind = ReadiedKind.ATTACK,
  ) {
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [{ provide: CombatClient, useValue: fakeCombatClient({}) }],
    });
    const state = new CombatState();
    state.apply(
      encounter({ combatants: [combatant({ id: 'g', label: 'Goblin 2', hidden: true })] }),
    );
    const result = new ReleaseResult({
      campaignId: 'c',
      encounterId: 'enc',
      round: 2,
      attackerId: 'g',
      actionKey: 'a1',
      name: 'Cimitarra',
      targetLabel: 'Toren',
      rolled: { attackRoll: shot, pendingDamage: undefined, cast: undefined, ...over },
      kind,
      diceMode: DiceMode.PLAYERS_CHOOSE,
      preference: DicePreference.APP,
      state,
      canApp: true,
      api: fakeCombatClient({}),
      animator: { play: () => undefined },
    });
    const fixture = TestBed.createComponent(ReadiedReleaseView);
    fixture.componentRef.setInput('result', result);
    fixture.componentRef.setInput('master', master);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    return (fixture.nativeElement as HTMLElement).querySelector(
      'app-hidden-reminder .mr-notice--neutral:not([hidden])',
    );
  }

  it('reminds the master who released it', async () => {
    expect(await draw('Goblin 2')).not.toBeNull();
  });

  it('reminds after a readied spell that rolled to hit, not after a saving throw alone', async () => {
    const spell = (o: AttackOutcome) => ({ attackRoll: undefined, cast: cast(o) });
    expect(await draw('Goblin 2', spell(AttackOutcome.MISS), ReadiedKind.SPELL)).not.toBeNull();
    expect(await draw('Goblin 2', spell(AttackOutcome.UNSPECIFIED), ReadiedKind.SPELL)).toBeNull();
  });

  it('reminds after a readied attack that was held for a reaction, once it is told', async () => {
    const found = {
      id: 'p',
      targetId: 't',
      status: PendingDamageStatus.APPLIED,
      amount: 5,
      parts: [],
    } as unknown as PendingDamage;
    const late = { attackRoll: undefined, castResume: [found] };
    expect(await draw('Goblin 2', late)).not.toBeNull();
  });

  it('reminds nothing while the d20 is still held', async () => {
    const attackRoll = { heldForReaction: true, sources: [] } as unknown as AttackRoll;
    expect(await draw('Goblin 2', { attackRoll })).toBeNull();
  });

  it("reminds nothing in the player's own window", async () => {
    expect(await draw('')).toBeNull();
  });
});
