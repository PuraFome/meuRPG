// The player's notice of a corrected initiative (#1668), on the turn card.
import { TestBed } from '@angular/core/testing';

import { CombatantKind, FirstTurn } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { combatant } from '../../../../core/combat/combat-testing';
import { OwedDamages } from './owed-damages';

const toren = (over: object = {}) =>
  combatant({
    id: 't',
    label: 'Toren',
    kind: CombatantKind.PLAYER,
    mine: true,
    initiative: 13,
    initiativeCorrected: true,
    ...over,
  });

function said(own = toren()) {
  const fixture = TestBed.createComponent(OwedDamages);
  fixture.componentRef.setInput('notices', []);
  fixture.componentRef.setInput('joined', own);
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  return [...el.querySelectorAll('.mr-notice')].map((n) => ({
    icon: n.querySelector('mat-icon')!.textContent,
    lead: n.querySelector('strong')!.textContent,
    all: n.querySelector('p')!.textContent!.replace(/\s+/g, ' ').trim(),
  }));
}

const LEAD = 'O mestre corrigiu sua iniciativa para 13.';

describe('OwedDamages, a corrected initiative', () => {
  it.each([
    [FirstTurn.THIS_ROUND, 'Você age nesta rodada.'],
    [FirstTurn.UNSPECIFIED, 'Você já agiu nesta rodada.'],
    [FirstTurn.NEXT_ROUND, 'Você age na próxima rodada.'],
  ])('says at once when it acts (%s), in place of the latecomer notice', (firstTurn, rest) => {
    expect(said(toren({ firstTurn }))).toEqual([
      { icon: 'check_circle', lead: LEAD, all: `${LEAD} ${rest}` },
    ]);
  });

  it('says from which round a waiting one is worth, and what holds until then', () => {
    const [notice, ...others] = said(
      toren({ initiative: 9, initiativeNext: 19, initiativeNextRound: 3 }),
    );
    expect(others).toEqual([]);
    expect(notice.icon).toBe('schedule');
    expect(notice.all).toBe(
      'O mestre corrigiu sua iniciativa para 19. Vale a partir da rodada 3; até lá, continua 9.',
    );
  });

  it('says nothing without a correction', () => {
    expect(said(toren({ initiativeCorrected: false }))).toEqual([]);
  });
});
