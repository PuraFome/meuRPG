import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  computed,
  effect,
  Injector,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { MatBottomSheet } from '@angular/material/bottom-sheet';
import { MatButtonModule } from '@angular/material/button';
import { MatDialog } from '@angular/material/dialog';
import { MatIconModule } from '@angular/material/icon';
import type { Observable } from 'rxjs';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  type HideAttemptView,
  type CheckOption,
  HideAttemptStatus,
  RollModeKind,
} from '../../../../../gen/meurpg/play/v1/contest_types_pb';
import { ActionKey } from '../../../../core/connect/idempotency';
import { sheetFollow } from '../../../../core/combat/live-distances';
import { HeldRollController } from '../../../../core/held-rolls/held-roll-controller';
import { ResourceClient } from '../../../../core/resources/resources-client';
import { HeldRollPrompt } from '../../../../shared/held-roll-prompt/held-roll-prompt';
import { waysOf } from '../contest-held';
import { article } from '../../../../core/combat/combat-log';
import { showOfCheck } from '../../../../shared/roll-overlay/roll-animator';
import { combatErrorMessage } from '../../../../core/combat/combat-errors';
import type { CombatState } from '../../../../core/combat/combat-state';
import { type CheckDie, ContestClient } from '../../../../core/combat/contest-client';
import type { ContestState } from '../../../../core/combat/contest-state';
import {
  contestSteps,
  hiddenWord,
  refusalParts,
  signed,
} from '../../../../core/combat/contest-view';
import { AttackSteps } from '../attack-sheet/attack-steps';
import { CheckRollForm } from '../check-roll-form/check-roll-form';
import { ContestRoll } from '../contest-roll/contest-roll';
import { SheetFrame } from '../../../../shared/sheet/sheet-frame/sheet-frame';
import { injectSheet, openSheet } from '../../../../shared/sheet/sheet-host';
import { givesWayWhenSettled, holdsQuestionWhile } from '../settled-sheet';
import { FavorSpend, circumstancesOfNotes } from '../../../../core/play/favor-spend';
import { FavorState } from '../../../../core/play/favor-state';
import { isPlayer } from '../../../../core/combat/combat-view';
import { ofThe } from '../../../../core/combat/move-plan';
import { npcActorName } from '../../../../core/combat/npc-actor';
import { combatSubject, RULE_CANCELLED } from '../../../../core/combat/rule-warning';
import { MasterWarning } from '../../../../shared/rule-warning/master-warning';
import { FightSheets } from '../../../../shared/sheet/fight-sheets';
import { sheetSends } from '../../../../shared/sheet/turn-standing';

/** What the page hands the Hide sheet. */
export interface HideSheetData {
  readonly campaignId: string;
  readonly encounterId: string;
  readonly combatantId: string;
  /** The action that gives Hide: "standard:hide", or the rogue's Cunning Action (a bonus action). */
  readonly actionKey: string;
  /** "Ação" or "Ação bônus": what the Hide spends, as the options have it now. */
  readonly economy: () => string;
  /** What the Dexterity (Stealth) check rolls (`contest_state.hide_option`), as the options have it now. */
  readonly option: () => CheckOption | undefined;
  /** Why nothing is sent by those options now (they are being read again, or the turn passed), or `''`. */
  readonly reading: () => string;
  readonly diceMode: DiceMode;
  readonly preference: DicePreference;
  readonly state: CombatState;
  readonly contests: ContestState;
  /** Opens at an attempt that already exists: the wait or the master's answer. */
  readonly attemptId?: string;
  /** The reader is the master, who may act for a player's character: he reads the state in the third person. */
  readonly master?: boolean;
}

/** The attempt the sheet made or follows, so the page can bring it back with the master's answer. */
export interface HideSheetResult {
  readonly attemptId: string;
}

const STEPS = ['Teste', 'Resultado'] as const;
/** The Dexterity (Stealth) check, as the sheet names it. */
const CHECK = 'Furtividade';

export function openHideSheet(
  dialog: MatDialog,
  bottomSheet: MatBottomSheet,
  data: HideSheetData,
): Observable<HideSheetResult | undefined> {
  return openSheet<HideSheet, HideSheetData, HideSheetResult>(dialog, bottomSheet, HideSheet, {
    data,
    ariaLabel: 'Esconder-se',
    labelledBy: 'hide-t',
  });
}

/**
 * "Esconder-se" (W7-X, board W7-Xc 8): a Dexterity (Stealth) check, with the action or, for the rogue's Cunning Action, the
 * bonus action. The roll waits for the master, who says whether there is somewhere to hide and what each creature notices; the
 * player reads only "Você está escondida." (never who noticed, never a Perception, RN-10 and RN-20) or the master's refusal, and
 * the action is spent either way. It reads the attempt the page keeps; "Fechar a folha" only hides it, and the page brings it
 * back with the master's answer.
 */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-hide-sheet',
  imports: [
    AttackSteps,
    CheckRollForm,
    ContestRoll,
    HeldRollPrompt,
    MatButtonModule,
    MatIconModule,
    SheetFrame,
  ],
  templateUrl: './hide-sheet.html',
  styleUrl: '../contest-sheet/contest-sheet.scss',
})
export class HideSheet {
  private readonly api = inject(ContestClient);
  private readonly animator = inject(FightSheets).rollDice();
  private readonly sheet = injectSheet<HideSheetData, HideSheetResult>();
  protected readonly data = this.sheet.data;
  protected readonly inSheet = this.sheet.inSheet;
  protected readonly busy = signal(false);
  protected readonly error = signal('');
  private readonly started = signal(this.data.attemptId ?? '');
  private readonly follow = sheetFollow(
    this.busy,
    this.data.reading,
    () => !!this.started() || !!this.held.offer(),
  );
  protected readonly reading = this.follow.reading;
  private readonly economy = this.follow.keep(this.data.economy);
  private readonly option = this.follow.keep(this.data.option);
  private readonly warning = inject(MasterWarning);
  private readonly injector = inject(Injector);
  /** The question of the Stealth roll when the d20 was kept for one: Lucky's 1, then the Bardic Inspiration die. */
  protected readonly held = new HeldRollController({
    send: (holdId, answer, key) =>
      this.injector.get(ResourceClient).answerHeldRoll(this.data.campaignId, holdId, answer, key),
    settle: (res) => {
      const done = res.result.case === 'hide' ? res.result.value : null;
      // An NPC's Hide may wait for another's answer (a reaction window): no attempt and no question then.
      if (!done?.encounter || (!done.attempt && !res.next && !this.actor)) {
        throw new Error('AnswerHeldRoll answered without its Hide');
      }
      this.data.state.apply(done.encounter);
      if (done.attempt) {
        this.keys.renew();
        this.attempted(done.attempt);
      } else if (!res.next) {
        this.sheet.close();
      }
    },
    busy: this.busy,
    error: this.error,
  });
  protected readonly ways = waysOf(this.data);
  private readonly keys = new ActionKey();
  private readonly frame = viewChild(SheetFrame);
  private readonly done = viewChild('done', { read: ElementRef<HTMLButtonElement> });

  protected readonly checkName = CHECK;
  /** The NPC that hides (the master's, spoken of in the third person); `''` for a player's own. */
  protected readonly actor = npcActorName(this.data.state.encounter(), this.data.combatantId);
  /** The character the master acts for, by name; `''` for the player's own. */
  private readonly actedFor = this.data.master
    ? (this.data.state.encounter()?.combatants.find((c) => c.id === this.data.combatantId)?.label ??
      '')
    : '';
  protected readonly who = this.actor || this.actedFor || 'Você';
  protected readonly checkOf = this.actor
    ? `Teste de ${CHECK} ${ofThe([this.actor])}`
    : this.actedFor
      ? `O teste de ${CHECK} de ${this.actedFor}`
      : `Seu teste de ${CHECK}`;
  protected readonly steps = computed(() => contestSteps(STEPS, this.attempt() ? 1 : 0));
  protected readonly own = computed(() =>
    this.data.state.encounter()?.combatants.find((c) => c.id === this.data.combatantId),
  );
  protected readonly attempt = computed(() => {
    const id = this.started();
    return id ? this.data.contests.attempt(id) : undefined;
  });
  /** The master's Inspiração (RN-43) for the Dexterity (Stealth) d20. */
  protected readonly fav = new FavorSpend({
    favor: inject(FavorState),
    who: () => {
      const me = this.own();
      return me && isPlayer(me) ? { characterId: me.characterId, name: me.label } : null;
    },
    circumstances: () => circumstancesOfNotes(this.mode(), this.notes()),
    sent: () => this.follow.sent(),
  });
  protected readonly mode = computed(() => this.option()?.mode ?? RollModeKind.NORMAL);
  protected readonly notes = computed(() => this.option()?.notes ?? []);
  protected readonly modifier = computed(() => this.option()?.modifier ?? 0);
  protected readonly modifierText = computed(() => signed(this.modifier()));
  protected readonly subtitle = computed(() => `${this.economy()} · Destreza (${CHECK})`);
  /** "quem a vê claramente" / "quem o vê claramente", by the character's name. */
  protected readonly seen = computed(() => (article(this.own()?.label ?? '') === 'a' ? 'a' : 'o'));
  /** "vista" or "visto": the player's own sheet keeps its words. */
  protected readonly sighted = computed(() =>
    this.actor || this.actedFor ? `vist${this.seen()}` : 'vista',
  );
  protected readonly status = computed(() => this.attempt()?.status);
  protected readonly Pending = HideAttemptStatus.PENDING;
  protected readonly Applied = HideAttemptStatus.APPLIED;
  /** "Você está escondida." for the player's own; the master reads the state by name, "Brisa está em Furtividade.". */
  protected readonly hiddenText = computed(() => {
    const label = this.own()?.label ?? '';
    return this.data.master ? `${label} está em ${CHECK}.` : `Você está ${hiddenWord(label)}.`;
  });
  protected readonly refusal = computed(() => refusalParts(this.attempt()?.refusal ?? ''));

  constructor() {
    sheetSends(
      () => this.busy() || this.held.offer(),
      () => this.close(),
      () => this.started(),
    );
    effect(() => this.sheet.lock(this.busy()));
    // Once the attempt is made the sheet asks nothing: it gives way to a question, and holds the screen until then.
    const made = () => !!this.started() && !this.busy() && !this.held.offer();
    holdsQuestionWhile(this.data.state, made);
    givesWayWhenSettled({ close: () => this.close() }, this.data.state, made);
    effect(() => {
      if (this.error()) {
        this.frame()?.scrollToTop();
      }
    });
    effect(() => this.done()?.nativeElement.focus());
  }

  protected async roll(die: CheckDie): Promise<void> {
    if (this.busy()) {
      return;
    }
    this.busy.set(true);
    this.error.set('');
    const spend = this.fav.spend();
    try {
      const res = await this.warning.send(
        () => combatSubject(this.data.state.encounter(), this.data.combatantId, 'Esconder-se'),
        this.keys.keyFor({
          who: this.data.combatantId,
          action: this.data.actionKey,
          die,
          favor: spend,
        }),
        (rules, key) =>
          this.api.hide(
            this.data.campaignId,
            this.data.encounterId,
            this.data.combatantId,
            this.data.actionKey,
            die,
            key,
            spend,
            ...(rules ? ([rules] as const) : ([] as const)),
          ),
      );
      this.follow.lost.set(false);
      if (res === RULE_CANCELLED) {
        return;
      }
      this.fav.spent();
      this.data.state.apply(res.encounter);
      if (!res.attempt && !res.held && this.actor) {
        // Another's answer comes first (a reaction window): the master's queue shows it, and the attempt reaches his card later.
        this.sheet.close();
        return;
      }
      if (!res.attempt) {
        // The d20 is kept for a question (a halfling's 1, a Bardic Inspiration die): the player decides before the attempt is made.
        this.held.ask(res.held);
        return;
      }
      this.attempted(res.attempt);
    } catch (err) {
      this.follow.failed(err);
      this.error.set(this.fav.refused(err) ?? combatErrorMessage(err, 'se esconder'));
    } finally {
      this.busy.set(false);
    }
  }

  /** The attempt is made: the Dexterity (Stealth) d20; whether it worked waits for the master, so no word is told. */
  private attempted(attempt: HideAttemptView): void {
    this.data.contests.applyAttempt(attempt);
    const show = showOfCheck('Teste de Furtividade', attempt.roll, { withTotal: true });
    if (show) {
      this.animator.play(show);
    }
    this.started.set(attempt.id);
    // The master decides an NPC's Hide on his own card: the sheet is done once it rolled.
    if (this.actor) {
      this.sheet.close({ attemptId: attempt.id });
    }
  }

  protected close(): void {
    if (!this.busy()) {
      const id = this.started();
      this.sheet.close(id ? { attemptId: id } : undefined);
    }
  }
}
