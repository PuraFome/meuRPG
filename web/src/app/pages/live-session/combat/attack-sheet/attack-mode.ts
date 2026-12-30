import { computed, linkedSignal } from '@angular/core';

import type {
  AttackDistance,
  OpportunityAttack,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { RollMode } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import type { ModeChoice } from '../../../../core/combat/combat-client-types';
import { withDistance } from '../../../../core/combat/reach-mark';
import {
  d20Count,
  isUnmarked,
  modeStatus,
  modeWord,
  orNormal,
} from '../../../../core/combat/roll-mode';
import { modeChoiceOf } from './attack-sheet-view';
import type { AttackState } from './attack-state';
import type { ModeRequests } from './mode-requests';
import type { FavorSpend } from '../../../../core/play/favor-spend';

/** The roll mode of the d20: what the server suggests for the target, what the player picked or the master decided. */
export class AttackMode {
  readonly approval: 'free' | 'request';
  /**
   * The attack of the offer that an opportunity attack answers: its mode and why are the server's, as the fight has them now.
   * Once the offer or the attack left the fight, the last read holds: the refusal of the roll says the rest.
   */
  private readonly offered = linkedSignal<OpportunityAttack | null, OpportunityAttack | null>({
    source: () => {
      const id = this.s.data.opportunity?.offerId;
      const offer = this.s.data.state.encounter()?.opportunityOffers.find((o) => o.id === id);
      return offer?.attacks.find((a) => a.key === this.s.data.attack.key) ?? null;
    },
    computation: (found, last) => found ?? last?.value ?? null,
  });
  /** The target's circumstances from the options: the suggested mode and why. */
  private readonly reach = computed(() => {
    const id = this.s.targetId();
    const found = this.s.far().targets.find((t) => t.combatantId === id);
    return found ? withDistance(found, this.distance()) : null;
  });
  readonly hasMode = computed(() => !this.s.data.opportunity && this.reach() !== null);
  // An opportunity attack's mover row reads the square it stands on now; the offer reads the square it left.
  private readonly from = computed(() => (this.s.data.opportunity ? this.offered() : this.reach()));
  readonly suggested = computed(() => orNormal(this.from()?.rollMode ?? RollMode.NORMAL));
  readonly sources = computed(() => this.from()?.sources ?? []);
  readonly withoutMark = computed(() => this.reach()?.modeWithoutMark ?? RollMode.UNSPECIFIED);
  /** The sources listed on their own, where there is no picker to list them: an opportunity attack's. */
  readonly offerSources = computed(() => (this.s.data.opportunity ? this.sources() : []));
  /** The name of the list of sources. */
  readonly why = computed(() => `Por que o app sugere ${modeWord(this.rollMode())}`);
  readonly criticalOnHit = computed(() => this.reach()?.criticalOnHit ?? false);
  readonly chosen = computed<RollMode>(() => this.requests.picked() ?? this.suggested());
  /** The mode the d20 rolls with: the master's decision on a request, else the player's choice. */
  readonly rollMode = computed(
    () => this.fav.mode() ?? this.requests.answered()?.decidedMode ?? this.chosen(),
  );
  private readonly state = computed(() =>
    modeStatus(
      this.approval,
      this.suggested(),
      this.chosen(),
      this.requests.reason(),
      this.requests.request(),
      this.withoutMark(),
    ),
  );
  /** The dice may be rolled: the mode is settled (or the server picks it, for an opportunity attack). */
  readonly ready = computed(
    () => !this.hasMode() || this.fav.mode() !== null || this.state() === 'ready',
  );
  readonly faceCount = computed(() =>
    this.hasMode() || this.s.data.opportunity ? d20Count(this.rollMode()) : 1,
  );
  readonly combine = computed(() =>
    this.rollMode() === RollMode.DISADVANTAGE ? 'lower' : 'higher',
  );

  constructor(
    private readonly s: AttackState,
    private readonly requests: ModeRequests,
    private readonly fav: FavorSpend,
    /** Without a map: the distance on the screen, whose entry gives the mode. */
    private readonly distance: () => AttackDistance | undefined = () => undefined,
  ) {
    this.approval = s.data.master ? 'free' : 'request';
  }

  set(mode: RollMode): void {
    this.requests.picked.set(mode);
    this.s.error.set('');
  }

  /** What the roll sends about the mode: nothing when the suggestion stands, else the mode, why, and the answered request. */
  choice(): ModeChoice | undefined {
    // The Inspiração is spent: the server gives the mode, and refuses a worse one beside it.
    if (this.fav.spend()) {
      return undefined;
    }
    return modeChoiceOf({
      hasMode: this.hasMode(),
      answered: this.requests.answered(),
      chosen: this.chosen(),
      suggested: this.suggested(),
      reason: this.requests.reason(),
      unmarked: isUnmarked(this.approval, this.chosen(), this.withoutMark()),
    });
  }
}
