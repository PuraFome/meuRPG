import {
  computed,
  type Injector,
  linkedSignal,
  runInInjectionContext,
  signal,
} from '@angular/core';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  type Encounter,
  type GetTurnOptionsResponse,
  type HeldRollOffer,
  type ReactionWindow,
  type ReadiedAction,
  ReadiedKind,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { EffectRollKind } from '../../../../../gen/meurpg/play/v1/lasting_effects_pb';
import type { SpellDetails } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import type { CombatClient } from '../../../../core/combat/combat-client';
import type { AnswerResult, ReactionAnswer } from '../../../../core/combat/combat-client-types';
import type { CombatState } from '../../../../core/combat/combat-state';
import {
  type ReleasePick,
  type ReleasePlan,
  aimedUse,
} from '../../../../core/combat/readied-release';
import { readiedRefusalText } from '../../../../core/combat/readied-refusal';
import {
  type ReleaseRoll,
  type ReleaseTyped,
  releaseAnswerOf,
  releaseRollOf,
  singleDiceRefusal,
} from '../../../../core/combat/release-roll';
import { ReleaseWatch } from '../../../../core/combat/release-watch';
import { RULE_CANCELLED } from '../../../../core/combat/rule-warning';
import { ActionKey } from '../../../../core/connect/idempotency';
import { dieFields, rollDiceOf } from '../../../../core/effects/effects';
import { ExtraDiceState } from '../../../../core/effects/extra-dice-state';
import type { RollAnimator } from '../../../../shared/roll-overlay/roll-animator';
import type { MasterWarning } from '../../../../shared/rule-warning/master-warning';
import { answerWarned } from '../answer-warned';
import { extraDiceProblem } from '../attack-sheet/attack-sheet-view';
import { watchGroupSum } from '../attack-sheet/group-sum-follow';
import { askDice } from '../readied-window-sheet/readied-ask-dice';
import { readiedRays } from '../readied-window-sheet/readied-rays';
import { ReleaseResult, type ReleaseRolled } from '../readied-window-sheet/release-result';

/** What the list of creatures of the row held when the master asked to use the readied action. */
export interface MasterReleasePicked {
  readonly readied: ReadiedAction;
  readonly options: GetTurnOptionsResponse | null;
  readonly plan: ReleasePlan | null;
  readonly pick: ReleasePick;
  readonly target: string | null;
  readonly details: SpellDetails | null;
}

/** What one step needs of the queue that opened it. */
export interface MasterReleaseHost {
  readonly campaignId: string;
  readonly encounter: () => Encounter;
  readonly state: () => CombatState;
  readonly api: CombatClient;
  readonly warning: MasterWarning;
  readonly animator: RollAnimator;
  readonly injector: Injector;
  /** The answer went through with nothing to show here: the roll waits for a question or for reactions, or nothing was rolled. */
  readonly settled: (held: HeldRollOffer | undefined) => void;
  /** The answer went through: what the live region says of it. */
  readonly answered: (
    answer: ReactionAnswer,
    result: NonNullable<AnswerResult['result']>['result'] | undefined,
  ) => void;
}

/**
 * The roll step of a readied action the master releases for its player, inside the row of the queue (#938, board 938-05): the same
 * dice as the player's window (`releaseRollOf`, the rays, the effect's die), the answer with the master's warning and the result
 * with the damage a hit asks. The window leaves the queue once answered, so this state outlives the row that opened it. What was
 * picked in the row is kept as it was when the step opened.
 */
export class MasterRelease {
  readonly extra = new ExtraDiceState();
  /** The d20 the server said the one attack takes, once it refused the number sent. */
  private readonly asked = linkedSignal<ReadiedAction, 1 | 2 | null>({
    source: () => this.picked.readied,
    computation: () => null,
  });
  readonly roll = computed(() => releaseRollOf({ ...this.picked, faces: this.asked() }));
  readonly rays;
  readonly busy = signal(false);
  readonly error = signal('');
  readonly result = signal<ReleaseResult | null>(null);
  private readonly watch: ReleaseWatch;
  private readonly key = new ActionKey();

  /** The window went away while the step was open: the player answered, the wait ran out, or the trigger was undone. */
  readonly gone = computed(() => !this.result() && !this.busy() && this.watch.gone());
  readonly goneText = computed(() => {
    const view = this.watch.view();
    if (!view) {
      return '';
    }
    // The words of a spell or a move that did not happen do not fit a weapon: the sentence stops at "A janela fechou.".
    const spell = this.picked.readied.kind === ReadiedKind.SPELL;
    const rest = !spell && view.lead === 'A janela fechou.' ? '' : view.rest;
    return rest ? `${view.lead} ${rest}` : view.lead;
  });
  /** The step is on screen and not answered yet: this screen's automatic pass of the window waits. */
  readonly rolling = computed(() => !this.result() && !this.watch.gone());

  constructor(
    readonly window: ReactionWindow,
    readonly picked: MasterReleasePicked,
    private readonly host: MasterReleaseHost,
  ) {
    this.rays = readiedRays(window.id, this.roll);
    const { readied } = picked;
    this.watch = runInInjectionContext(
      host.injector,
      () =>
        new ReleaseWatch(
          () => host.encounter(),
          (id) => host.state().passedAlone(id),
          {
            windowId: window.id,
            readiedId: readied.id,
            reactorId: window.reactorId,
            spellName: readied.actionNamePt,
            move: false,
            masterOf: window.reactorLabel,
          },
        ),
    );
    const roll = this.roll();
    if (roll?.kind === 'attack' && !roll.cast) {
      const reactor = host.encounter().combatants.find((c) => c.id === window.reactorId);
      this.extra.asked.set(dieFields(rollDiceOf(reactor?.effects, EffectRollKind.ATTACK)));
    }
  }

  /** The combat as the queue has it now. */
  combat(): Encounter {
    return this.host.encounter();
  }

  /** The step is done with: its clock stops. */
  close(): void {
    this.watch.destroy();
  }

  /** "Rolar no app", or the d20, its pair or the pool's sum as typed. */
  async answer(how: 'app' | readonly number[], stepElement: HTMLElement): Promise<void> {
    const roll = this.roll();
    const base = this.base();
    if (!roll || !base || this.busy()) {
      return;
    }
    const typed: ReleaseTyped =
      how === 'app'
        ? 'app'
        : { typed: how, extra: this.extra.fields().length ? (this.extra.faces() as number[]) : [] };
    if (typed !== 'app' && roll.kind === 'attack') {
      const problem = extraDiceProblem(this.extra.fields(), this.extra.faces());
      if (problem) {
        this.error.set(problem);
        return;
      }
    }
    await this.send(releaseAnswerOf(base, roll, typed), roll, stepElement);
  }

  /** The d20 of each ray, in the order of the rays. */
  async answerRays(rays: readonly (readonly number[])[], stepElement: HTMLElement): Promise<void> {
    const roll = this.roll();
    const base = this.base();
    if (roll?.kind === 'rays' && base && !this.busy()) {
      await this.send({ ...base, die: { rays } }, roll, stepElement);
    }
  }

  private base(): ReactionAnswer | null {
    const { plan, pick, target } = this.picked;
    return aimedUse(plan, pick, target);
  }

  private async send(
    answer: ReactionAnswer,
    roll: ReleaseRoll,
    stepElement: HTMLElement,
  ): Promise<void> {
    this.busy.set(true);
    this.error.set('');
    const { host, window } = this;
    try {
      const res = await answerWarned(
        host.warning,
        host.api.attacks,
        () => host.encounter(),
        'Reação',
        {
          campaignId: host.campaignId,
          encounterId: host.encounter().id,
          window,
          answer,
          key: this.key.keyFor({ window: window.id, answer }),
        },
      );
      if (res === RULE_CANCELLED) {
        return;
      }
      this.key.renew();
      host.state().apply(res.encounter);
      host.answered(answer, res.result?.result);
      if (!res.held && res.result?.used !== false && (res.attackRoll || res.cast)) {
        this.show(res);
      } else {
        host.settled(res.held);
      }
    } catch (err) {
      this.refused(err, roll, stepElement);
    } finally {
      this.busy.set(false);
    }
  }

  private refused(err: unknown, roll: ReleaseRoll, stepElement: HTMLElement): void {
    const count = roll.kind === 'attack' ? singleDiceRefusal(err) : null;
    if (count) {
      this.asked.set(count);
      this.error.set(askDice(count, stepElement, this.host.injector));
    } else if (!this.rays.refused(err)) {
      this.error.set(
        this.extra.fromRefusal(err) ||
          readiedRefusalText(err, this.picked.readied, 'responder a reação', this.picked.plan),
      );
    }
  }

  private show(rolled: ReleaseRolled): void {
    const { host, window, picked } = this;
    // A spell at more than one creature has no single name.
    const aimed = [...new Set(rolled.cast?.targets.map((t) => t.combatantId))];
    const chosen = [...new Set(picked.pick.chosen)];
    const named =
      aimed.length > 1 ? '' : (aimed[0] ?? picked.target ?? (chosen.length === 1 ? chosen[0] : ''));
    const encounter = host.encounter();
    const combatants = host.state().encounter()?.combatants ?? encounter.combatants;
    const result = new ReleaseResult({
      campaignId: host.campaignId,
      encounterId: encounter.id,
      round: encounter.round,
      attackerId: window.reactorId,
      actionKey: picked.readied.actionKey,
      name: picked.readied.actionNamePt,
      targetLabel: combatants.find((c) => c.id === named)?.label ?? '',
      rolled,
      diceMode: DiceMode.PLAYERS_CHOOSE,
      preference: DicePreference.APP,
      state: host.state(),
      canApp: true,
      api: host.api,
      animator: host.animator,
    });
    runInInjectionContext(host.injector, () => watchGroupSum(result.state, host.api));
    this.result.set(result);
  }
}
