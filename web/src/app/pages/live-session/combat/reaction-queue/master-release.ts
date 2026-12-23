import {
  computed,
  effect,
  type EffectRef,
  type Injector,
  runInInjectionContext,
  signal,
  untracked,
  type WritableSignal,
} from '@angular/core';

import {
  type Encounter,
  EncounterStatus,
  type ReactionWindow,
  ReadiedKind,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { EffectRollKind } from '../../../../../gen/meurpg/play/v1/lasting_effects_pb';
import type { CombatClient } from '../../../../core/combat/combat-client';
import type { AnswerResult, ReactionAnswer } from '../../../../core/combat/combat-client-types';
import type { CombatState } from '../../../../core/combat/combat-state';
import { aimedUse, releaseComplete } from '../../../../core/combat/readied-release';
import type { SpellCatalog } from '../../../../core/combat/spell-catalog';
import { heldOfferOf } from '../../../../core/held-rolls/held-roll-offer';
import type { MasterReleasePicked } from './master-release-picked';
import { masterResult } from './master-release-result';
import { heldWaitText } from './reaction-queue-text';
import {
  damagesLeft,
  needsDetails,
  pickedWithOptions,
  type ReleaseOf,
  goneSentence,
  passWasLogged,
  RESOLVED_TEXT,
  wasUsed,
} from './master-release-reads';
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
import type { ReleaseResult, ReleaseRolled } from '../readied-window-sheet/release-result';

/** What did not load when the step opened: the turn options of the readier, or the details of the held spell. */
export type ReleaseUnread = 'options' | 'spell';

/** The roll is out and has no result yet: held for the roller's question, or for other reactions. */
interface ReleaseWaiting {
  readonly kind: 'held' | 'reactions';
  readonly text: string;
}

/** What one step needs of the screen that opened it. */
export interface MasterReleaseHost {
  readonly campaignId: string;
  readonly state: CombatState;
  readonly api: CombatClient;
  readonly catalog: SpellCatalog;
  readonly warning: MasterWarning;
  readonly animator: RollAnimator;
  readonly injector: Injector;
  /** The answer went through: what the live region says of it. */
  readonly answered: (
    answer: ReactionAnswer,
    result: NonNullable<AnswerResult['result']>['result'] | undefined,
  ) => void;
  /** The answer went through and its roll waits: what the live region says in the place of that. */
  readonly waits: (text: string) => void;
  /** The answer went through and nothing was rolled: the step has nothing to show. */
  readonly nothing: () => void;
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
  private readonly asked = signal<1 | 2 | null>(null);
  /** What the row had picked when the step opened; "Tentar de novo" fills in what did not load. */
  private readonly chosen: WritableSignal<MasterReleasePicked>;
  /** What did not load; while set, nothing is typed and only the master's tap rolls in the app. */
  readonly unread: WritableSignal<ReleaseUnread | null>;
  readonly roll = computed(() => releaseRollOf({ ...this.chosen(), faces: this.asked() }));
  readonly rays;
  readonly busy = signal(false);
  readonly error = signal('');
  readonly result = signal<ReleaseResult | null>(null);
  /** The fields are open ("Digitar por X"), and the numbers typed in them: kept here, so a step drawn again has them. */
  readonly typing = signal(false);
  readonly castTyping = signal(false);
  readonly drafts = new Map<'roll' | 'damage', readonly string[]>();
  /** The typed field the master is in, by its place in the step: a step drawn again takes the focus back to it. */
  field: number | null = null;
  /** Where the focus goes the next time the step is drawn. */
  readonly focusWanted = signal<'first' | 'result' | 'close' | null>('first');
  private readonly waiting = signal<ReleaseWaiting | null>(null);
  /** The roll that waited left nothing this screen can read: it was resolved elsewhere, or the window left with no roll. */
  private readonly lost = signal(false);
  /** Whether the readied action was used when the window went away; `null` while it is open. Kept: a new turn frees the reaction. */
  private readonly used = signal<boolean | null>(null);
  /** The window went away unanswered here and the log has the pass. */
  private readonly passed = signal(false);
  /** This step sent an answer the server took. */
  private sent = false;
  private readonly watch: ReleaseWatch;
  private readonly key = new ActionKey();
  private readonly encounterId: string;
  private readonly first: Encounter;
  /** The damages owed before this release; `null` when they could not be read, and then none found is taken for its own. */
  private owed: readonly string[] | null = [];
  /** The combat as the answer left it: only a later one says what became of a roll that waits. */
  private heldSince: Encounter | null = null;
  private reading = false;

  /** The window went away before the step was answered: the player answered, the wait ran out, or the trigger was undone. */
  private readonly gone = computed(
    () => !this.result() && !this.waiting() && !this.lost() && !this.busy() && this.watch.gone(),
  );
  private readonly goneText = computed(() => {
    if (this.used()) {
      return RESOLVED_TEXT;
    }
    if (this.passed() && !this.host.state.passedAlone(this.window.id)) {
      return `${this.window.reactorLabel} respondeu no próprio aparelho.`;
    }
    return goneSentence(this.watch.view(), this.chosen().readied.kind === ReadiedKind.SPELL);
  });
  /** The sentence that stands in the place of the dice: what the roll waits for, or why there is nothing to roll. */
  readonly note = computed(() => {
    if (this.lost()) {
      return this.goneText();
    }
    return this.waiting()?.text ?? (this.gone() ? this.goneText() : '');
  });
  /** "Fechar" is offered: nothing more comes to this step, and no damage is owed to it. */
  readonly closable = computed(() => {
    const result = this.result();
    if (result) {
      return !result.asksDamage() && !result.waiting() && !result.castWaits();
    }
    return this.lost() || this.gone();
  });
  /** The step is on screen and not answered yet: this screen's automatic pass of the window waits. */
  readonly rolling = computed(
    () => !this.result() && !this.waiting() && !this.lost() && !this.watch.gone(),
  );

  /** The master is in a typed field of a step with something still to send. */
  beingTyped(): boolean {
    return this.field !== null && !this.closable();
  }

  constructor(
    readonly window: ReactionWindow,
    picked: MasterReleasePicked,
    unread: ReleaseUnread | null,
    private readonly host: MasterReleaseHost,
  ) {
    this.chosen = signal(picked);
    this.unread = signal(unread);
    this.first = host.state.shown()!;
    this.encounterId = this.first.id;
    this.rays = readiedRays(window.id, this.roll);
    const { readied } = picked;
    runInInjectionContext(host.injector, () => {
      this.watching = [effect(() => this.follow()), effect(() => this.focusClose())];
    });
    this.watch = runInInjectionContext(
      host.injector,
      () =>
        new ReleaseWatch(
          () => this.combat(),
          (id) => host.state.passedAlone(id),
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
    runInInjectionContext(host.injector, () => {
      this.watching = [...this.watching, effect(() => this.seeGone())];
    });
    this.askExtraDice();
  }

  private watching: readonly EffectRef[] = [];
  private owes = false;

  get picked(): MasterReleasePicked {
    return this.chosen();
  }

  /** The window left the combat: whether the action was used, and, when nothing was sent from here, whether the player passed. */
  private seeGone(): void {
    if (!this.watch.gone()) {
      return;
    }
    untracked(() => {
      if (this.used() !== null) {
        return;
      }
      const { readied } = this.chosen();
      const used = wasUsed(this.combat(), this.window.reactorId, readied.id);
      this.used.set(used);
      if (!used && !this.sent && this.window.reactorIsPlayer) {
        const { api, campaignId } = this.host;
        void passWasLogged(api, campaignId, this.encounterId, readied.id).then((passed) =>
          this.passed.set(passed),
        );
      }
    });
  }

  private askExtraDice(): void {
    const roll = this.roll();
    if (roll?.kind === 'attack' && !roll.cast) {
      const reactor = this.combat().combatants.find((c) => c.id === this.window.reactorId);
      this.extra.asked.set(dieFields(rollDiceOf(reactor?.effects, EffectRollKind.ATTACK)));
    }
  }

  /** The result follows the combat (a hit waiting for a reaction, a damage rolled elsewhere), and so does a roll that waits. */
  private follow(): void {
    const encounter = this.host.state.shown();
    const result = this.result();
    const waiting = this.waiting();
    untracked(() => {
      if (result) {
        void result.follow();
      } else if (waiting && encounter && encounter !== this.heldSince) {
        this.reconcile(encounter, waiting);
      }
    });
  }

  /** Once the damage is in, the focus goes to "Fechar". */
  private focusClose(): void {
    const owes = !!this.result()?.asksDamage();
    if (this.owes && !owes) {
      untracked(() => this.focusWanted.set('close'));
    }
    this.owes = owes;
  }

  private reconcile(encounter: Encounter, waiting: ReleaseWaiting): void {
    const reactor = encounter.combatants.find((c) => c.id === this.window.reactorId);
    const offer = reactor ? heldOfferOf(reactor) : undefined;
    const { readied } = this.chosen();
    const mine =
      !!offer &&
      (offer.attackKey
        ? offer.attackKey === readied.actionKey
        : readied.kind === ReadiedKind.SPELL);
    const window = encounter.reactionWindows.find((w) => w.id === this.window.id);
    if (offer && mine) {
      const text = heldWaitText(offer);
      if (text !== waiting.text) {
        this.waiting.set({ kind: 'held', text });
      }
    } else if (!window) {
      void this.recover();
    } else if (window.answerNow) {
      this.giveBack();
    } else if (waiting.kind === 'held') {
      // The question was answered and the roll still waits for others: the window takes no answer yet.
      this.waiting.set({ kind: 'reactions', text: this.othersText() });
    }
  }

  private othersText(): string {
    return `A jogada de ${this.window.reactorLabel} espera as reações de outros. Assim que responderem, ela acontece.`;
  }

  /** The server took the roll and then dropped it (the target fell meanwhile): the window takes an answer again, and so does the step. */
  private giveBack(): void {
    this.waiting.set(null);
    this.error.set(`A jogada de ${this.window.reactorLabel} não aconteceu. Dá para enviar de novo.`);
    this.focusWanted.set('first');
  }

  /** The roll is out and this screen has no answer of it: the damage it left, or the sentence that it was answered. */
  private async recover(): Promise<void> {
    if (this.reading) {
      return;
    }
    this.reading = true;
    try {
      const { actionKey } = this.chosen().readied;
      const made = this.owed ? await damagesLeft(this.readsOf(), actionKey, this.owed) : [];
      if (made.length === 0) {
        this.lost.set(true);
      } else {
        const one = this.roll()?.kind === 'rays' || made.length > 1 ? undefined : made[0];
        this.show({
          attackRoll: undefined,
          pendingDamage: one,
          cast: undefined,
          castResume: one ? [] : made,
        });
      }
      this.waiting.set(null);
      this.focusWanted.set('result');
    } catch {
      // The step keeps waiting; the next change of the combat reads again.
    } finally {
      this.reading = false;
    }
  }

  private async owedNow(): Promise<readonly string[] | null> {
    try {
      const made = await damagesLeft(this.readsOf(), this.chosen().readied.actionKey, []);
      return made.map((p) => p.id);
    } catch {
      return null;
    }
  }

  private readsOf(): ReleaseOf {
    const { api, campaignId } = this.host;
    return { api, campaignId, encounterId: this.encounterId, reactorId: this.window.reactorId };
  }

  /** "Tentar de novo": what did not load is read again. `false` when the row has to take over: there is a pick to make, or
   * nothing to type. */
  async retry(): Promise<boolean> {
    if (this.busy()) {
      return true;
    }
    this.busy.set(true);
    try {
      let picked = this.chosen();
      if (this.unread() === 'options') {
        picked = await pickedWithOptions(this.readsOf(), picked, this.combat());
        // Kept even if the details then fail: the next try and "Rolar no app" start from what was read.
        this.chosen.set(picked);
      }
      if (needsDetails(picked)) {
        this.unread.set('spell');
        const { campaignId, catalog } = this.host;
        picked = {
          ...picked,
          details: await catalog.details(campaignId, picked.readied.actionKey),
        };
        if (!picked.details) {
          return true;
        }
      }
      this.chosen.set(picked);
      if ((picked.plan && !releaseComplete(picked.plan, picked.pick)) || !this.roll()) {
        return false;
      }
      this.unread.set(null);
      this.askExtraDice();
      this.focusWanted.set('first');
      return true;
    } catch {
      return true;
    } finally {
      this.busy.set(false);
    }
  }

  /** The combat as the screen has it now; the one the step opened in once there is none. */
  combat(): Encounter {
    return this.host.state.shown() ?? this.first;
  }

  /** The combat of the step is over, or gave way to another. */
  ended(): boolean {
    const e = this.host.state.shown();
    return !e || e.id !== this.encounterId || e.status === EncounterStatus.ENDED;
  }

  /** The step is done with: its clock and its watch stop. */
  close(): void {
    this.watch.destroy();
    this.watching.forEach((e) => e.destroy());
  }

  /** "Rolar no app", or the d20, its pair or the pool's sum as typed. */
  async answer(how: 'app' | readonly number[], stepElement: HTMLElement): Promise<void> {
    const roll = this.roll();
    const base = this.base();
    if (!base || this.busy()) {
      return;
    }
    // What did not load has no fields to type in: the app rolls, on the master's tap.
    if (!roll || this.unread()) {
      if (how === 'app') {
        await this.send(base, roll, stepElement);
      }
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
    const { plan, pick, target } = this.chosen();
    return aimedUse(plan, pick, target);
  }

  private async send(
    answer: ReactionAnswer,
    roll: ReleaseRoll | null,
    stepElement: HTMLElement,
  ): Promise<void> {
    this.busy.set(true);
    this.error.set('');
    const { host, window } = this;
    const known = this.chosen().options?.pendingDamages.map((p) => p.id);
    this.owed = known ?? (await this.owedNow());
    try {
      const res = await answerWarned(
        host.warning,
        host.api.attacks,
        () => this.combat(),
        'Reação',
        {
          campaignId: host.campaignId,
          encounterId: this.encounterId,
          window,
          answer,
          key: this.key.keyFor({ window: window.id, answer }),
        },
      );
      if (res === RULE_CANCELLED) {
        return;
      }
      this.key.renew();
      this.sent = true;
      host.state.apply(res.encounter);
      this.heldSince = host.state.shown();
      if (res.held || res.result?.used === false) {
        const waiting: ReleaseWaiting = res.held
          ? { kind: 'held', text: heldWaitText(res.held) }
          : { kind: 'reactions', text: this.othersText() };
        // With the options never loaded and no read before the use: what is owed now is older than the roll that waits.
        this.owed ??= await this.owedNow();
        this.waiting.set(waiting);
        host.waits(waiting.text);
      } else {
        host.answered(answer, res.result?.result);
        if (!res.attackRoll && !res.cast) {
          host.nothing();
          return;
        }
        this.show(res);
      }
      this.focusWanted.set('result');
    } catch (err) {
      this.refused(err, roll, stepElement);
    } finally {
      this.busy.set(false);
    }
  }

  private refused(err: unknown, roll: ReleaseRoll | null, stepElement: HTMLElement): void {
    const count = roll?.kind === 'attack' ? singleDiceRefusal(err) : null;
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
    const { campaignId, state, api, animator } = host;
    const encounter = this.combat();
    const of = { window, picked, encounter, rolled, campaignId, state, api, animator };
    const result = masterResult(of);
    runInInjectionContext(host.injector, () => watchGroupSum(result.state, api));
    this.result.set(result);
  }
}
