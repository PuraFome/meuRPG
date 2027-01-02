import { type Signal, effect, signal, untracked, computed } from '@angular/core';
import type { MatBottomSheet } from '@angular/material/bottom-sheet';
import type { MatDialog } from '@angular/material/dialog';
import type { Observable } from 'rxjs';

import type { DiceMode, DicePreference } from '../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  type Combatant,
  type Encounter,
  type GetTurnOptionsResponse,
  EncounterStatus,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import {
  type ContestAttackOption,
  ContestAttackOptionKind,
  ContestPurpose,
  type ContestView,
  ContestStatus,
  HideAttemptStatus,
} from '../../../../gen/meurpg/play/v1/contest_types_pb';
import { ActionEconomy } from '../../../../gen/meurpg/rules/v1/rules_pb';
import type { CombatState } from '../../../core/combat/combat-state';
import type { ContestClient } from '../../../core/combat/contest-client';
import { ContestState } from '../../../core/combat/contest-state';
import { contestAsk, firstContestAsk } from '../../../core/combat/contest-ask';
import { isSettled } from '../../../core/combat/contest-view';
import { saidName } from '../../../core/combat/combat-view';
import { helpAllies, helpTargets } from '../../../core/combat/help-view';
import { openContestAnswerSheet } from './contest-answer-sheet/contest-answer-sheet';
import { liveOptionsOf, readingOptionsOf } from './combat-sheets-context';
import { openContestSheet } from './contest-sheet/contest-sheet';
import { openHelpSheet } from './help-sheet/help-sheet';
import { openHideSheet } from './hide-sheet/hide-sheet';
import type { TargetFlow } from './target-mode/target-flow';
import { trackOpen } from '../../../shared/sheet/sheet-host';

/** What the host reads from the combat page. */
export interface ContestHostDeps {
  readonly dialog: MatDialog;
  readonly bottomSheet: MatBottomSheet;
  readonly api: ContestClient;
  readonly campaignId: () => string;
  readonly isMaster: () => boolean;
  readonly encounter: Signal<Encounter | null>;
  readonly own: Signal<Combatant | null>;
  /** The player's `GetTurnOptions` (the special attacks, the contest facts of the turn). */
  readonly options: Signal<GetTurnOptionsResponse | null>;
  /** What `liveOptionsOf` and `readingOptionsOf` read. */
  readonly reads: Parameters<typeof readingOptionsOf>[0];
  readonly state: () => CombatState;
  readonly diceMode: () => DiceMode;
  readonly preference: () => DicePreference;
  /** The player's choice of a target on the map (C7-04); absent where the sheet keeps its list. */
  readonly target?: () => TargetFlow;
}

/** The creature the player tapped on the map goes first in the sheet's list (C7-04). */
function tappedFirst(option: ContestAttackOption, id: string): ContestAttackOption {
  const tapped = option.targets.filter((t) => t.combatantId === id);
  return { ...option, targets: [...tapped, ...option.targets.filter((t) => t.combatantId !== id)] };
}

/**
 * The player's side of the contests of a combat (W7-X): reads the contest facts again whenever the combat changes (every contest
 * change reaches the table as `encounter_changed`), opens the sheets the player asks for ("Agarrar", "Empurrar", "Escapar",
 * "Esconder", "Ajudar") and the ones the combat asks of them (the defender's answer, the winner's choice of a shove), once each,
 * and brings back a sheet that was only hidden ("Fechar a folha") when its contest is decided. Nothing here is kept in the
 * browser: the contest lives on the server, and a reload opens the same questions again. The master's cards are not here.
 */
export class ContestHost {
  readonly contests = new ContestState();
  /** A contest sheet is on screen: no second one opens over it. */
  readonly sheetOpen = signal(false);
  /** The questions the player already got a sheet for (this page's life): each opens by itself once. */
  private readonly handled = new Set<string>();
  /** The sheets that were closed while their contest still waited: they come back with the result. */
  private readonly waiting = new Set<string>();

  /** The contests that wait for this player's answer or choice, as the server reads them. */
  readonly pending = computed(() =>
    this.deps.isMaster() ? [] : this.contests.contests().filter((c) => contestAsk(c) !== null),
  );
  /** The keys of the Hide actions the character has ("standard:hide", the rogue's Cunning Action). */
  readonly hideKeys = computed(
    () => this.deps.options()?.contestState?.hideActions.map((a) => a.key) ?? [],
  );

  constructor(private readonly deps: ContestHostDeps) {
    effect(() => {
      const e = deps.encounter();
      const campaignId = deps.campaignId();
      if (deps.isMaster() || !e || e.status !== EncounterStatus.ACTIVE) {
        untracked(() => this.contests.clear());
        return;
      }
      void e.revision;
      untracked(() => void this.contests.load(deps.api, campaignId, e.id));
    });
    // The question a contest asks of this player opens its sheet by itself, once; a reload asks it again. No sheet opens
    // while another question has the screen (`state.questions`).
    effect(() => {
      const list = this.contests.contests();
      void this.contests.attempts();
      const questions = deps.state().questions;
      questions.source('contest', () => this.questionWaits());
      if (this.sheetOpen() || questions.onScreen() || deps.isMaster()) {
        return;
      }
      untracked(() => this.openNext(list));
    });
  }

  /** The key of the question a pending contest asks: the defender's answer or the winner's choice. */
  private questionKey(c: ContestView): string {
    return `${c.status === ContestStatus.AWAITING_DEFENDER ? 'answer' : 'choose'}:${c.id}`;
  }

  /** A question of a contest that `openNext` will open and has not opened yet. */
  private questionWaits(): boolean {
    const active = this.deps.encounter()?.status === EncounterStatus.ACTIVE;
    return active && this.pending().some((c) => !this.handled.has(this.questionKey(c)));
  }

  private openNext(list: ReturnType<ContestState['contests']>): void {
    const next = firstContestAsk(list, (c) => this.handled.has(this.questionKey(c)));
    if (next) {
      this.handled.add(this.questionKey(next.contest));
      this.ask(next.contest);
      return;
    }
    this.reopenDecided(list);
  }

  /** The sheet of a pending contest, with the screen taken while it asks. */
  private ask(c: ContestView): void {
    if (c.status === ContestStatus.AWAITING_DEFENDER) {
      this.openAnswer(c.id, true);
    } else {
      this.openContest(c.purpose, c.initiatorId, c.id, true);
    }
  }

  /** A sheet that was hidden while its contest waited comes back once the contest is decided. */
  private reopenDecided(list: ReturnType<ContestState['contests']>): void {
    for (const key of [...this.waiting]) {
      const [kind, id] = key.split(':');
      const contest = list.find((c) => c.id === id);
      if (kind === 'contest' && contest && isSettled(contest)) {
        this.waiting.delete(key);
        this.openContest(contest.purpose, contest.initiatorId, contest.id);
        return;
      }
      if (kind === 'answer' && contest && isSettled(contest)) {
        this.waiting.delete(key);
        this.openAnswer(contest.id);
        return;
      }
      const attempt = this.contests.attempt(id);
      if (kind === 'hide' && attempt && attempt.status !== HideAttemptStatus.PENDING) {
        this.waiting.delete(key);
        const creature = this.deps.reads.creatureOptions().has(attempt.hiderId);
        this.openHideAt(attempt.hiderId, creature, attempt.id, '');
        return;
      }
    }
  }

  /** Runs a sheet: no other opens meanwhile, and what it answers is told to `onResult`. */
  private track<R>(sheet: Observable<R | undefined>, onResult: (r: R) => void, asks = false): void {
    trackOpen(this.sheetOpen, asks ? this.deps.state().questions.hold(sheet) : sheet, {
      next: (r) => {
        if (r !== undefined) {
          onResult(r);
        }
      },
    });
  }

  // ---- what the player asks for ----

  /** "Agarrar" or "Empurrar": the target, the roll and the wait. */
  openAttack(kind: ContestAttackOptionKind): void {
    const own = this.deps.own();
    const e = this.deps.encounter();
    if (!own || !e) {
      return;
    }
    const options = liveOptionsOf(this.deps.reads, own.id, false);
    const reading = readingOptionsOf(this.deps.reads, own.id, false);
    const find = () => options()?.contestAttackOptions.find((o) => o.kind === kind);
    const option = find();
    if (!option) {
      return;
    }
    const shove = kind === ContestAttackOptionKind.SHOVE;
    const labelOf = (id: string) => {
      const c = this.deps.encounter()?.combatants.find((x) => x.id === id);
      return c ? saidName(c) : 'Alguém';
    };
    // The target is tapped on the map first (C7-04); the sheet then opens with it chosen.
    const mapped = this.deps
      .target?.()
      ?.contest(
        find,
        reading,
        shove ? 'Empurrar' : 'Agarrar',
        labelOf,
        (target) => this.startContest(own.id, e.id, option.kind, find, reading, target),
        { id: own.id, all: () => this.deps.encounter()?.combatants ?? [] },
      );
    if (!mapped) {
      this.startContest(own.id, e.id, option.kind, find, reading, null);
    }
  }

  /** The grapple or shove sheet for the target chosen on the map, or the list's own first one. */
  private startContest(
    initiatorId: string,
    encounterId: string,
    kind: ContestAttackOptionKind,
    find: () => ContestAttackOption | undefined,
    reading: () => string,
    target: string | null,
  ): void {
    this.track(
      openContestSheet(this.deps.dialog, this.deps.bottomSheet, {
        campaignId: this.deps.campaignId(),
        encounterId,
        initiatorId,
        master: this.deps.isMaster(),
        purpose:
          kind === ContestAttackOptionKind.SHOVE ? ContestPurpose.SHOVE : ContestPurpose.GRAPPLE,
        attack: () => {
          const option = find();
          return option && target ? tappedFirst(option, target) : option;
        },
        reading,
        ...(target ? { target } : {}),
        diceMode: this.deps.diceMode(),
        preference: this.deps.preference(),
        state: this.deps.state(),
        contests: this.contests,
      }),
      (r) => this.waitFor('contest', r.contestId),
    );
  }

  /** "Escapar": the action, Atletismo or Acrobacia against whoever holds the character. */
  openEscape(): void {
    const own = this.deps.own();
    const e = this.deps.encounter();
    if (!own || !e) {
      return;
    }
    const options = liveOptionsOf(this.deps.reads, own.id, false);
    if (!options()?.contestState) {
      return;
    }
    this.track(
      openContestSheet(this.deps.dialog, this.deps.bottomSheet, {
        campaignId: this.deps.campaignId(),
        encounterId: e.id,
        initiatorId: own.id,
        purpose: ContestPurpose.ESCAPE,
        escape: () => options()?.contestState?.escapeOptions ?? [],
        holderId: () => options()?.contestState?.grapplerId ?? '',
        reading: readingOptionsOf(this.deps.reads, own.id, false),
        diceMode: this.deps.diceMode(),
        preference: this.deps.preference(),
        state: this.deps.state(),
        contests: this.contests,
      }),
      (r) => this.waitFor('contest', r.contestId),
    );
  }

  /** A contest that already exists: the shove's choice, or the result. */
  private openContest(
    purpose: ContestPurpose,
    initiatorId: string,
    contestId: string,
    asks = false,
  ): void {
    const e = this.deps.encounter();
    if (!e) {
      return;
    }
    this.track(
      openContestSheet(this.deps.dialog, this.deps.bottomSheet, {
        campaignId: this.deps.campaignId(),
        encounterId: e.id,
        initiatorId,
        purpose,
        reading: () => '',
        diceMode: this.deps.diceMode(),
        preference: this.deps.preference(),
        state: this.deps.state(),
        contests: this.contests,
        contestId,
      }),
      (r) => this.waitFor('contest', r.contestId),
      asks,
    );
  }

  /** The defender's sheet: the skill and the roll. */
  private openAnswer(contestId: string, asks = false): void {
    const e = this.deps.encounter();
    if (!e) {
      return;
    }
    const contest = this.contests.contest(contestId);
    const initiator = e.combatants.find((c) => c.id === contest?.initiatorId)?.label ?? 'Alguém';
    this.track(
      openContestAnswerSheet(
        this.deps.dialog,
        this.deps.bottomSheet,
        {
          campaignId: this.deps.campaignId(),
          encounterId: e.id,
          contestId,
          diceMode: this.deps.diceMode(),
          preference: this.deps.preference(),
          state: this.deps.state(),
          contests: this.contests,
        },
        `${initiator} tenta ${contest?.purpose === ContestPurpose.SHOVE ? 'empurrar' : 'agarrar'} você`,
      ),
      (r) => this.waitFor('answer', r.contestId),
      asks,
    );
  }

  /** "Esconder": the Dexterity (Stealth) check, spending the action or the bonus action the key says. */
  openHide(actionKey: string): void {
    const own = this.deps.own();
    if (own) {
      this.openHideAt(own.id, false, '', actionKey);
    }
  }

  /** "Esconder" of one of the player's creatures (with the creature's own turn options), or of the master's NPC. */
  openHideFor(combatantId: string, actionKey: string, creature: boolean): void {
    this.openHideAt(combatantId, creature, '', actionKey);
  }

  private openHideAt(
    combatantId: string,
    creature: boolean,
    attemptId: string,
    actionKey: string,
  ): void {
    const e = this.deps.encounter();
    if (!e) {
      return;
    }
    const options = liveOptionsOf(this.deps.reads, combatantId, creature);
    const key = actionKey || 'standard:hide';
    const spends = () => options()?.contestState?.hideActions.find((a) => a.key === key)?.economy;
    this.track(
      openHideSheet(this.deps.dialog, this.deps.bottomSheet, {
        campaignId: this.deps.campaignId(),
        encounterId: e.id,
        combatantId,
        actionKey: key,
        economy: () => (spends() === ActionEconomy.BONUS_ACTION ? 'Ação bônus' : 'Ação'),
        option: () => options()?.contestState?.hideOption,
        reading: readingOptionsOf(this.deps.reads, combatantId, creature),
        diceMode: this.deps.diceMode(),
        preference: this.deps.preference(),
        state: this.deps.state(),
        contests: this.contests,
        master: this.deps.isMaster(),
        ...(attemptId ? { attemptId } : {}),
      }),
      (r) => {
        const attempt = this.contests.attempt(r.attemptId);
        if (attempt?.status === HideAttemptStatus.PENDING) {
          this.waiting.add(`hide:${r.attemptId}`);
        }
      },
    );
  }

  /** "Ajudar": an ally's next check of a task, or their first attack on a creature within 1,5 m. */
  openHelp(): void {
    const own = this.deps.own();
    if (own) {
      this.openHelpFor(own.id, false);
    }
  }

  /** "Ajudar" of a combatant of the player's: the character, or a creature with its own turn options (a familiar can't
   * attack, but it can take the Help action: SRD 5.1, Find Familiar). */
  openHelpFor(helperId: string, creature: boolean): void {
    const e = this.deps.encounter();
    if (!e) {
      return;
    }
    const options = liveOptionsOf(this.deps.reads, helperId, creature);
    this.track(
      openHelpSheet(this.deps.dialog, this.deps.bottomSheet, {
        campaignId: this.deps.campaignId(),
        encounterId: e.id,
        helperId,
        master: this.deps.isMaster(),
        allies: helpAllies(e, helperId),
        targets: () => helpTargets(options(), this.deps.encounter() ?? e, helperId),
        reading: readingOptionsOf(this.deps.reads, helperId, creature),
        state: this.deps.state(),
      }),
      () => undefined,
    );
  }

  /** "Responder": the question a contest still asks of the player (the sheet was closed without answering). */
  answerPending(): void {
    const c = this.pending()[0];
    if (!c || this.sheetOpen() || this.deps.state().questions.onScreen()) {
      return;
    }
    this.ask(c);
  }

  /** A contest that still waits when its sheet closes comes back with the result. */
  private waitFor(kind: 'contest' | 'answer', contestId: string): void {
    const key = `${kind}:${contestId}`;
    const c = this.contests.contest(contestId);
    this.waiting.delete(key);
    if (c && !isSettled(c)) {
      this.waiting.add(key);
    }
  }
}
