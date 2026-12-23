import {
  type WritableSignal,
  afterNextRender,
  computed,
  effect,
  inject,
  Injector,
  runInInjectionContext,
  signal,
  untracked,
} from '@angular/core';

import type { HeldRollOffer, PendingDamage } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { AnswerHeldRollResponse } from '../../../../../gen/meurpg/play/v1/resources_pb';
import type { CombatClient } from '../../../../core/combat/combat-client';
import { attackResult } from '../../../../core/combat/combat-client-wire';
import { HeldFollow } from '../../../../core/held-rolls/held-follow';
import { HeldRollController } from '../../../../core/held-rolls/held-roll-controller';
import { heldOfferOf } from '../../../../core/held-rolls/held-roll-offer';
import { ResourceClient } from '../../../../core/resources/resources-client';
import { RollAnimator } from '../../../../shared/roll-overlay/roll-animator';
import type { SheetHandle } from '../../../../shared/sheet/sheet-host';
import { watchGroupSum } from '../attack-sheet/group-sum-follow';
import type { ReadiedWindowSheetData } from './readied-window-data';
import type { ReadiedWindowWait } from './readied-window-wait';
import { ReleaseResult, type ReleaseRolled } from './release-result';

export type ReadiedStage = 'ask' | 'roll' | 'held' | 'question' | 'result';

/** What `ReadiedAfter` reads of the sheet it works for. */
export interface ReadiedAfterHost {
  readonly data: ReadiedWindowSheetData;
  readonly api: CombatClient;
  readonly wait: ReadiedWindowWait;
  readonly stage: WritableSignal<ReadiedStage>;
  readonly sheet: Pick<SheetHandle<unknown, void>, 'close' | 'allowDismiss'>;
  readonly host: HTMLElement;
  /** The answer of the window is on its way. */
  readonly busy: WritableSignal<boolean>;
  readonly canApp: boolean;
  /** The held action is released ray by ray. */
  readonly rays: () => boolean;
  /** The creature the release is aimed at. */
  readonly target: () => string | undefined;
}

/** What was known when the use was sent. */
export interface ReadiedSent {
  readonly use: boolean;
  /** The held action rolls here. */
  readonly rolls: boolean;
  /** The damages already owed. */
  readonly owed: readonly string[];
}

/**
 * What becomes of the use of a readied action once it was sent (#938): the question of a held roll (the attack sheet's and the cast
 * sheet's own pieces), the wait for other reactions and the result, which follows the combat as the attack sheet does. Build it in
 * an injection context.
 */
export class ReadiedAfter {
  private readonly injector = inject(Injector);
  private readonly animator = inject(RollAnimator);

  readonly question = new HeldRollController({
    send: (holdId, answer, key) =>
      this.injector.get(ResourceClient).answerHeldRoll(this.h.data.campaignId, holdId, answer, key),
    settle: (res) => this.settled(res),
  });
  /** The master answered for the player: the question goes and a line takes its place. */
  readonly follow = new HeldFollow(this.question);
  /** What the release rolled: the attack with its damage, or the cast. */
  readonly result = signal<ReleaseResult | null>(null);
  /** The use was sent and its roll is held for other windows: the window leaving the combat is then the use. */
  readonly useHeld = signal(false);
  /** A sheet closed before the damage leaves it waiting: while it is owed the result can be closed. */
  readonly dismissable = computed(() => !!this.result()?.asksDamage());
  readonly busy = computed(() => this.question.busy() || !!this.result()?.state.busy());
  private sent: ReadiedSent | null = null;
  private owed = false;
  private recovering = false;

  constructor(private readonly h: ReadiedAfterHost) {
    effect(() => {
      const me = this.reactor();
      this.question.offer();
      if (me) {
        untracked(() => this.follow.see(heldOfferOf(me)));
      }
    });
    effect(() => {
      if (this.dismissable()) {
        h.sheet.allowDismiss();
      }
    });
    effect(() => {
      h.data.state.encounter();
      const result = this.result();
      if (result) {
        untracked(() => void result.follow());
      }
    });
    // A held use went through: its result comes in this sheet, or the sheet closes when it cannot be had.
    effect(() => {
      const waiting = this.useHeld() && h.stage() !== 'result' && h.stage() !== 'question';
      if (waiting && h.wait.gone() && !h.busy()) {
        untracked(() => void this.recover());
      }
    });
    // After the damage the focus goes to "Voltar à sessão", once it is drawn.
    effect(() => {
      const owes = !!this.result()?.asksDamage();
      if (this.owed && !owes) {
        untracked(() => this.focus('[data-testid=release-done]'));
      }
      this.owed = owes;
    });
  }

  /** The answer of the window: what the sheet does next. */
  answered(
    res: ReleaseRolled & {
      readonly held?: HeldRollOffer;
      readonly result?: { readonly used: boolean };
    },
    sent: ReadiedSent,
  ): void {
    if (sent.use && res.held) {
      // No outcome yet: this sheet asks the question, and shows the result once it is answered.
      this.ask(res.held);
    } else if (sent.use && res.result?.used === false) {
      // The roll waits for other reactions: the window stays open, and so does this prompt.
      this.sent = sent;
      if (this.h.stage() === 'roll') {
        this.h.wait.finish();
        this.h.stage.set('held');
      }
      this.useHeld.set(true);
    } else if (sent.use && (res.attackRoll || (res.cast && sent.rolls))) {
      this.show(res);
    } else {
      this.h.sheet.close();
    }
  }

  private reactor() {
    const { data } = this.h;
    return data.state.encounter()?.combatants.find((c) => c.id === data.window.reactorId);
  }

  private ask(offer: HeldRollOffer): void {
    this.h.data.onHeld?.(offer.holdId);
    this.h.wait.finish();
    this.question.ask(offer);
    this.h.stage.set('question');
  }

  /** The answer to the held question: another question follows it, or the attack or the cast it held. */
  private settled(res: AnswerHeldRollResponse): void {
    if (res.result.case === 'attack') {
      const attack = attackResult(res.result.value);
      this.h.data.state.apply(attack.encounter);
      if (!res.next) {
        this.show({ attackRoll: attack.roll, pendingDamage: attack.pending, cast: undefined });
      }
      return;
    }
    const held = res.result.case === 'spellCast' ? res.result.value : null;
    if (held?.encounter) {
      this.h.data.state.apply(held.encounter);
    }
    if (res.next) {
      return;
    }
    if (held?.cast) {
      this.show({ attackRoll: undefined, pendingDamage: undefined, cast: held.cast });
    } else {
      this.h.sheet.close();
    }
  }

  /** The hold ended with no answer to this sheet: a question for the roller, or the damage the hit left; else it closes. */
  private async recover(): Promise<void> {
    if (this.recovering) {
      return;
    }
    if (!this.sent?.rolls) {
      this.h.sheet.close();
      return;
    }
    this.recovering = true;
    const me = this.reactor();
    const offer = me ? heldOfferOf(me) : null;
    if (offer && offer.attackKey === this.h.data.readied?.actionKey) {
      this.ask(offer);
      return;
    }
    const made = await this.damagesMade(this.sent.owed);
    if (made.length === 0) {
      this.h.sheet.close();
      return;
    }
    const one = this.h.rays() || made.length > 1 ? undefined : made[0];
    this.show(
      { attackRoll: undefined, pendingDamage: one, cast: undefined, castResume: one ? [] : made },
      made[0].targetId,
    );
  }

  /** The damages the held release left, read from the readier's turn options; none when they cannot be read. */
  private async damagesMade(owed: readonly string[]): Promise<readonly PendingDamage[]> {
    const { data, api } = this.h;
    try {
      const res = await api.moves.turnOptions(
        data.campaignId,
        data.encounterId,
        data.window.reactorId,
      );
      return res.pendingDamages.filter(
        (p) =>
          p.attackerId === data.window.reactorId &&
          p.attackKey === data.readied?.actionKey &&
          !owed.includes(p.id),
      );
    } catch {
      return [];
    }
  }

  /** The same sheet shows what was rolled and, for a hit, asks the damage right there. */
  private show(rolled: ReleaseRolled, targetId = this.h.target()): void {
    const { data } = this.h;
    const combatants = data.state.encounter()?.combatants ?? [];
    this.h.wait.finish();
    const result = new ReleaseResult({
      campaignId: data.campaignId,
      encounterId: data.encounterId,
      round: data.round,
      attackerId: data.window.reactorId,
      actionKey: data.readied?.actionKey ?? '',
      name: data.readied?.actionNamePt ?? '',
      targetLabel: combatants.find((c) => c.id === targetId)?.label ?? '',
      rolled,
      diceMode: data.diceMode,
      preference: data.preference,
      state: data.state,
      canApp: this.h.canApp,
      api: this.h.api,
      animator: this.animator,
    });
    runInInjectionContext(this.injector, () => watchGroupSum(result.state, this.h.api));
    this.result.set(result);
    this.h.stage.set('result');
    this.focus('h2');
  }

  private focus(selector: string): void {
    afterNextRender(() => (this.h.host.querySelector(selector) as HTMLElement | null)?.focus(), {
      injector: this.injector,
    });
  }
}
