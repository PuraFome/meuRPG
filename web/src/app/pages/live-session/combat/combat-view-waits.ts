import { type Signal, effect, untracked } from '@angular/core';

import type { Encounter } from '../../../../gen/meurpg/play/v1/combat_pb';
import type { ContestView } from '../../../../gen/meurpg/play/v1/contest_types_pb';
import type { CombatState } from '../../../core/combat/combat-state';
import { WAIT_WORDS, pageQuestion, tableWaits } from '../../../core/combat/waiting-question';
import type { TabItem } from '../../../shared/tab-list/tab-list';

/** What the session page reads of the fight on its other tabs. */
export interface WaitsSource {
  readonly isMaster: () => boolean;
  readonly encounter: Signal<Encounter | null>;
  readonly contests: Signal<readonly ContestView[]>;
  readonly state: () => CombatState;
}

/** The rail's "Ações" tab, with the pill of what the table waits of the player. */
export function actionsTab(e: Encounter | null, state: CombatState): TabItem {
  const waits = tableWaits(e, state.asked(), state.questions.onScreen());
  const tab = { id: 'actions', label: 'Ações', icon: 'swords' };
  if (!waits) {
    return tab;
  }
  const badge = WAIT_WORDS[waits];
  return { ...tab, badge, tone: 'wait', name: `${tab.label}, ${badge.toLowerCase()}` };
}

/** Says what waits. Call it in the injection context. */
export function followWaits(page: WaitsSource): void {
  effect(() => {
    const contests = page.contests();
    const asked = page.isMaster() ? null : pageQuestion(page.encounter(), contests);
    untracked(() => page.state().asked.set(asked));
  });
}
