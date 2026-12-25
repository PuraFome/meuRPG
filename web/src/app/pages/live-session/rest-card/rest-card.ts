import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  Injector,
  afterNextRender,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import { type GetRestPreviewResponse, RestKind } from '../../../../gen/meurpg/play/v1/resources_pb';
import { ActionKey, answerLost } from '../../../core/connect/idempotency';
import { focusWithRing } from '../../../core/creatures/focus-ring';
import { dieName } from '../../../core/resources/hit-dice-text';
import {
  type HitDiceChoice,
  hitDiceChoices,
  restDoneText,
  restLabel,
  restSummary,
  type RechargeOf,
} from '../../../core/resources/rest-preview';
import { ResourceClient } from '../../../core/resources/resources-client';
import { restErrorMessage } from '../../../core/resources/resources-errors';
import { PartyCharges } from '../../../core/play/party-charges-state';
import { CheckBox } from '../../../shared/check-box/check-box';
import { CountStepper } from '../../../shared/count-stepper/count-stepper';
import { HiddenSwitch } from '../../../shared/hidden-switch/hidden-switch';
import { toVitalsVm } from '../../../core/play/live-session-source.live';
import type { VitalsVm } from '../../../core/play/live-session.types';
import { RestBefore } from './rest-before';
import { type RestBeforeRow, restChanges } from './rest-changes';

/** The die sizes' counts of each character that chooses which hit dice come back: character, then die size. */
type DiceCounts = Readonly<Record<string, Readonly<Record<number, number>>>>;

/**
 * "Descanso" (PM-07b 9, decision of the owner): the master's two buttons, "Descanso curto" and "Descanso longo". A tap
 * asks the server what the rest would give back (`GetRestPreview`, which writes nothing) and the card asks, in place
 * (an `alertdialog`, no dialog window: the board draws it inside the card), "Começar o descanso longo?" with the
 * list computed from the preview. The focus stays on the button that was tapped, with its ring; "Descansar" takes the
 * rest (`TakeRest`, one idempotency key for the request: the same request again is a retry, the next rest a new one) and
 * "Cancelar" or Esc closes the question and gives the focus back. A long rest of a character with dice of several sizes
 * spent, and room for fewer than are spent, asks which sizes come back (a small stepper per size, at most the limit in
 * all, the server's default to start with). The new vitals go to the page (`restTaken`), and the stream sends them to
 * the other screens. After a rest, "Como estava antes" keeps the numbers from before it (`RestBefore`) until the page is
 * read again, the card is put away, a fight starts or another rest is taken. Only the master's page draws this card.
 */
@Component({
  selector: 'app-rest-card',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [CheckBox, CountStepper, HiddenSwitch, MatButtonModule, MatIconModule, RestBefore],
  templateUrl: './rest-card.html',
  styleUrl: './rest-card.scss',
})
export class RestCard {
  readonly campaignId = input.required<string>();
  /** The party as the page has it: which resources also come back on a short rest. */
  readonly party = input<readonly VitalsVm[]>([]);
  /** A combat is being set up or is running: the numbers from before the last rest are dropped. */
  readonly fight = input(false);
  /** The vitals of every character the rest touched. */
  readonly restTaken = output<readonly VitalsVm[]>();

  private readonly api = inject(ResourceClient);
  private readonly charges = inject(PartyCharges);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);

  protected readonly kinds = [
    { kind: RestKind.SHORT, key: 'short', label: restLabel(RestKind.SHORT), icon: 'schedule' },
    { kind: RestKind.LONG, key: 'long', label: restLabel(RestKind.LONG), icon: 'bedtime' },
  ] as const;

  /** The rest being asked about; `null` while no question is open. */
  protected readonly asking = signal<RestKind | null>(null);
  private readonly preview = signal<GetRestPreviewResponse | null>(null);
  protected readonly loading = signal<RestKind | null>(null);
  protected readonly saving = signal(false);
  /** A refusal of the preview (above the buttons) or of the rest (inside the question). */
  protected readonly error = signal('');
  protected readonly done = signal('');
  private readonly counts = signal<DiceCounts>({});
  /** A long rest the table had no food or drink for: no level of exhaustion comes off (SRD 5.1, Resting). */
  protected readonly withoutFood = signal(false);

  /** The items a dawn would touch, which the long rest's "Amanhecer" row lists. */
  protected readonly dawnItems = this.charges.waiting;
  /** Whether the read of the sheets is done: the row says so when it is not, and never claims that no item waits. */
  protected readonly dawnRead = this.charges.status;
  /** The row is drawn when items wait, and also when the read failed or is not done (it cannot say none waits). */
  protected readonly dawnRow = computed(
    () =>
      this.asking() === RestKind.LONG &&
      (this.dawnItems().length > 0 || this.dawnRead() !== 'ready'),
  );
  /** "Amanhecer": the long rest also gives the magic items their dawn. On every time the question opens. */
  protected readonly dawnOn = signal(true);
  protected readonly dawnInfo = signal(false);

  /** What the last rest changed, as it was before; empty with no rest taken, or one that changed nobody. */
  protected readonly before = signal<readonly RestBeforeRow[]>([]);

  private readonly key = new ActionKey();
  /**
   * The party at the first tap of the rest under that key, kept while its answer is lost: the server may have taken the
   * rest, and a retry then answers with the numbers already on screen.
   */
  private unanswered: { readonly key: string; readonly party: readonly VitalsVm[] } | null = null;

  constructor() {
    effect(() => {
      if (this.fight()) {
        this.before.set([]);
        if (this.unanswered) {
          // The next try is another rest, after the fight: a key of its own, and the party read again.
          this.unanswered = null;
          this.key.renew();
        }
      }
    });
  }

  protected readonly summary = computed(() => {
    const kind = this.asking();
    const preview = this.preview();
    return kind === null || preview === null ? null : restSummary(kind, preview, this.rechargeOf);
  });

  /** Who chooses the hit dice that come back (a long rest only), with what each size may be. */
  protected readonly choices = computed(() =>
    this.asking() === RestKind.LONG && this.preview() ? hitDiceChoices(this.preview()!) : [],
  );

  protected readonly dieName = dieName;
  protected readonly long = RestKind.LONG;

  private readonly rechargeOf: RechargeOf = (characterId, key) => {
    const recharge = this.party()
      .find((v) => v.characterId === characterId)
      ?.resources?.find((r) => r.key === key)?.recharge;
    return recharge === 'short_rest' || recharge === 'long_rest' ? recharge : undefined;
  };

  /** How many of this size come back now: the master's choice, or the server's default. */
  protected countOf(characterId: string, faces: number, start: number): number {
    return this.counts()[characterId]?.[faces] ?? start;
  }

  /** The most this size can take: what is spent of it, and what the limit leaves after the other sizes. */
  protected maxOf(choice: HitDiceChoice, faces: number): number {
    const others = choice.sizes
      .filter((s) => s.faces !== faces)
      .reduce((sum, s) => sum + this.countOf(choice.characterId, s.faces, s.start), 0);
    const spent = choice.sizes.find((s) => s.faces === faces)?.spent ?? 0;
    return Math.max(0, Math.min(spent, choice.limit - others));
  }

  protected setCount(characterId: string, faces: number, value: number): void {
    this.counts.update((all) => ({
      ...all,
      [characterId]: { ...all[characterId], [faces]: value },
    }));
  }

  /** The buttons say what is happening, with the word the question will use. */
  protected pressed(kind: RestKind): boolean {
    return this.asking() === kind;
  }

  /** A tap on "Descanso curto" or "Descanso longo": the server says what comes back, then the question opens. */
  protected async ask(kind: RestKind): Promise<void> {
    if (this.loading() !== null || this.saving() || this.asking() === kind) {
      return;
    }
    this.loading.set(kind);
    this.error.set('');
    this.done.set('');
    try {
      // A long rest reads the sheets again first: the row and its lines come from what the items hold now.
      const [preview] = await Promise.all([
        this.api.restPreview(this.campaignId(), kind),
        kind === RestKind.LONG ? this.loadCharges() : Promise.resolve(),
      ]);
      this.preview.set(preview);
      this.counts.set({});
      this.withoutFood.set(false);
      this.dawnOn.set(true);
      this.dawnInfo.set(false);
      this.asking.set(kind);
      this.focusButton(kind);
    } catch (err) {
      this.asking.set(null);
      this.error.set(restErrorMessage(err));
    } finally {
      this.loading.set(null);
    }
  }

  private loadCharges(): Promise<void> {
    return this.charges.load(
      this.campaignId(),
      this.party().map((v) => ({ characterId: v.characterId, name: v.name })),
    );
  }

  protected cancel(): void {
    const kind = this.asking();
    if (kind === null || this.saving()) {
      return;
    }
    this.close();
    this.focusButton(kind);
  }

  /** "Descansar": takes the rest, shows the confirmation line and closes the question. */
  protected async rest(): Promise<void> {
    const kind = this.asking();
    if (kind === null || this.saving()) {
      return;
    }
    const hitDiceChoicesSent = this.choices().map((c) => ({
      characterId: c.characterId,
      dice: c.sizes.map((s) => ({
        faces: s.faces,
        count: this.countOf(c.characterId, s.faces, s.start),
      })),
    }));
    // Only a long rest has the question; a short one never takes a level of exhaustion off.
    const withoutFood = kind === RestKind.LONG && this.withoutFood();
    // The dawn is sent explicitly (the server's default is off): the row's answer when it is drawn, on for a long rest
    // with no row (the server gives nothing to an item that is full) and off for a short one.
    const restoreDawn = kind === RestKind.LONG && (!this.dawnRow() || this.dawnOn());
    const key = this.key.keyFor({ kind, hitDiceChoicesSent, withoutFood, restoreDawn });
    // The party as it is at the tap: the stream may bring the new numbers before the answer does.
    const partyBefore = this.unanswered?.key === key ? this.unanswered.party : this.party();
    this.unanswered = { key, party: partyBefore };
    this.saving.set(true);
    this.error.set('');
    try {
      const vitals = await this.api.takeRest(
        this.campaignId(),
        kind,
        key,
        hitDiceChoicesSent,
        withoutFood,
        restoreDawn,
      );
      this.key.renew();
      this.unanswered = null;
      if (restoreDawn) {
        void this.loadCharges();
      }
      const after = vitals.map(toVitalsVm);
      // Somebody who left the party while the answer was on its way is not listed.
      const here = new Set(this.party().map((v) => v.characterId));
      this.before.set(
        restChanges(
          partyBefore.filter((v) => here.has(v.characterId)),
          after,
        ),
      );
      this.restTaken.emit(after);
      this.close();
      this.done.set(restDoneText(kind));
      this.focusButton(kind);
    } catch (err) {
      // A refusal is an answer: nothing was taken, and the next try reads the party again.
      if (!answerLost(err)) {
        this.unanswered = null;
      }
      this.error.set(restErrorMessage(err));
    } finally {
      this.saving.set(false);
    }
  }

  private close(): void {
    this.asking.set(null);
    this.preview.set(null);
    this.counts.set({});
    this.withoutFood.set(false);
    this.dawnOn.set(true);
    this.dawnInfo.set(false);
    this.error.set('');
  }

  private focusButton(kind: RestKind): void {
    afterNextRender(
      () =>
        focusWithRing(
          this.host.nativeElement.querySelector<HTMLElement>(
            `[data-rest="${kind === RestKind.LONG ? 'long' : 'short'}"]`,
          ),
        ),
      { injector: this.injector },
    );
  }
}
