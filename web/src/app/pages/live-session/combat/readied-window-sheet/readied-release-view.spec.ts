import { TestBed } from '@angular/core/testing';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import { AttackOutcome, type AttackRoll } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { ReadiedReleaseView } from './readied-release-view';
import { ReleaseResult } from './release-result';

describe('ReadiedReleaseView: the release of a hidden creature (#1916)', () => {
  function draw(master: string) {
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
      rolled: {
        attackRoll: { outcome: AttackOutcome.MISS, sources: [] } as unknown as AttackRoll,
        pendingDamage: undefined,
        cast: undefined,
      },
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
    return (fixture.nativeElement as HTMLElement).querySelector(
      'app-hidden-reminder .mr-notice--neutral:not([hidden])',
    );
  }

  it('reminds the master who released it', () => {
    expect(draw('Goblin 2')).not.toBeNull();
  });

  it("reminds nothing in the player's own window", () => {
    expect(draw('')).toBeNull();
  });
});
