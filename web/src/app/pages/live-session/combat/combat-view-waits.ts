import { type Signal, effect, untracked } from '@angular/core';

import {
  type Combatant,
  CombatLogKind,
  type Encounter,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import type { ContestView } from '../../../../gen/meurpg/play/v1/contest_types_pb';
import type { CombatLogState } from '../../../core/combat/combat-log-state';
import type { CombatState } from '../../../core/combat/combat-state';
import { WAIT_WORDS, pageQuestion, tableWaits } from '../../../core/combat/waiting-question';
import type { TabItem } from '../../../shared/tab-list/tab-list';

/** What the session page reads of the fight on its other tabs. */
export interface WaitsSource {
  readonly isMaster: () => boolean;
  readonly encounter: Signal<Encounter | null>;
  readonly own: Signal<Combatant | null>;
  readonly contests: Signal<readonly ContestView[]>;
  readonly log: CombatLogState;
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

/** Says what waits, and the master's corrections of the player's hit points. Call it in the injection context. */
export function followWaits(page: WaitsSource): void {
  effect(() => {
    const contests = page.contests();
    const asked = page.isMaster() ? null : pageQuestion(page.encounter(), contests);
    untracked(() => page.state().asked.set(asked));
  });
  // A correction new since the log was first read: the vitals cannot tell it from a cure.
  let seen: Set<string> | null = null;
  let seenIn = '';
  effect(() => {
    const id = page.encounter()?.id ?? '';
    const ownId = page.own()?.id ?? '';
    const entries = page.log.rounds().flatMap((r) => r.entries);
    if (!page.log.loaded() || page.isMaster()) {
      return;
    }
    const mine = entries.filter(
      (l) => l.kind === CombatLogKind.HIT_POINTS_ADJUSTED && l.targetId === ownId,
    );
    const news = seenIn === id ? mine.find((l) => !seen!.has(l.id)) : undefined;
    seen = new Set(mine.map((l) => l.id));
    seenIn = id;
    if (news) {
      untracked(() => page.state().corrected.set(news.id));
    }
  });
}
