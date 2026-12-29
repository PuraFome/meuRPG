import {
  Component,
  ElementRef,
  Injector,
  afterNextRender,
  computed,
  effect,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MAT_BOTTOM_SHEET_DATA, MatBottomSheetRef } from '@angular/material/bottom-sheet';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { MatIconModule } from '@angular/material/icon';

import { EncounterStatus } from '../../../../gen/meurpg/play/v1/combat_pb';
import { AuthService } from '../../../core/auth/auth.service';
import { CastingClient } from '../../../core/casting/casting-client';
import { isPlayer } from '../../../core/combat/combat-view';
import { focusWithRing } from '../../../core/creatures/focus-ring';
import { isStaleVitals } from '../../../core/play/live-error';
import {
  AdjustedVitalsVm,
  LiveSessionSource,
  VitalsChange,
  VitalsVm,
} from '../../../core/play/live-session.types';
import { dieName } from '../../../core/resources/hit-dice-text';
import {
  HIT_POINTS_LABEL,
  PACT_SLOTS_LABEL,
  TEMPORARY_HIT_POINTS_LABEL,
  beastHitPointsLabel,
  hitDiceLabel,
  resourceName,
  slotLevelLabel,
  spellSlotsLabel,
  usedWords,
  whoSeesTheChange,
} from '../../../core/play/vitals';
import { ConcentrationLine } from '../concentration-line/concentration-line';
import {
  ConcentrationLineData,
  askDamage,
  castSpellName,
} from '../concentration-line/concentration-line.types';
import { VitalsStepper } from '../vitals-stepper/vitals-stepper';
import {
  AdjustVitalsData,
  AdjustVitalsResult,
  MAX_TEMPORARY_HP,
  VitalsDraft,
  changeBetween,
  draftFrom,
  sameChange,
} from './adjust-vitals.types';

type SaveState =
  | { status: 'idle' }
  | { status: 'saving' }
  | { status: 'error'; title: string; detail: string }
  | { status: 'ended' }
  /** Saved, and somebody who concentrates lost hit points: the sheet stays with the line. */
  | { status: 'saved'; vitals: VitalsVm; line: ConcentrationLineData };

/**
 * "Ajustar Brisa" (RN-02, artboard E5-05): the master's correction of a
 * character's hit points, temporary hit points, spell slots, hit dice,
 * resource uses and a beast form's hit points during the session. One component in two containers: a bottom sheet on
 * a phone, a dialog of 480px from a tablet up (the page picks).
 *
 * Every number is absolute ("9", not "−5"), and "Salvar ajuste" sends one
 * `AdjustCharacterVitals` with only what changed, under one idempotency key
 * (a UUID) per save: a retry after a failure sends the same key, so it
 * can't apply twice. It is the screen's one filled button.
 *
 * When the answer brings a concentration DC the sheet does not close: the numbers give way to what was saved, the
 * concentration line and "Fechar" (#1627).
 */
@Component({
  selector: 'app-adjust-vitals',
  imports: [ConcentrationLine, MatButtonModule, MatIconModule, VitalsStepper],
  templateUrl: './adjust-vitals.html',
  styleUrl: './adjust-vitals.scss',
})
export class AdjustVitals {
  private readonly source = inject(LiveSessionSource);
  private readonly auth = inject(AuthService);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly casting = inject(CastingClient);
  private readonly injector = inject(Injector);
  private readonly title = viewChild<ElementRef<HTMLElement>>('title');
  private readonly dialogRef = inject<MatDialogRef<AdjustVitals, AdjustVitalsResult>>(
    MatDialogRef,
    {
      optional: true,
    },
  );
  private readonly sheetRef = inject<MatBottomSheetRef<AdjustVitals, AdjustVitalsResult>>(
    MatBottomSheetRef,
    { optional: true },
  );
  protected readonly data: AdjustVitalsData =
    inject<AdjustVitalsData | null>(MAT_DIALOG_DATA, { optional: true }) ??
    inject<AdjustVitalsData>(MAT_BOTTOM_SHEET_DATA);

  protected readonly v = this.data.vitals;
  protected readonly inSheet = this.sheetRef !== null;
  protected readonly maxTemporary = MAX_TEMPORARY_HP;
  protected readonly slotLevelLabel = slotLevelLabel;
  protected readonly spellSlotsLabel = spellSlotsLabel;
  protected readonly beastHitPointsLabel = beastHitPointsLabel;
  protected readonly hitPointsLabel = HIT_POINTS_LABEL;
  protected readonly temporaryLabel = TEMPORARY_HIT_POINTS_LABEL;
  protected readonly pactSlotsLabel = PACT_SLOTS_LABEL;
  protected readonly note = whoSeesTheChange(this.data.playerName, this.data.vitals.name);

  private readonly initial = draftFrom(this.v);
  protected readonly hp = signal(this.initial.hitPointsCurrent);
  protected readonly temp = signal(this.initial.hitPointsTemporary);
  /** One row per die size (SRD "Multiclassing": hit dice of different sizes are kept apart). */
  protected readonly dice = this.v.hitDiceSizes.map((d) => ({
    faces: d.faces,
    total: d.total,
    used: signal(d.used),
  }));
  protected readonly manySizes = this.v.hitDiceSizes.length > 1;
  protected readonly pact = signal(this.initial.pactSlotsUsed ?? 0);
  protected readonly slots = this.v.spellSlots.map((s) => ({
    level: s.level,
    total: s.total,
    used: signal(s.used),
  }));

  protected readonly resources = (this.v.resources ?? [])
    .filter((r) => r.total > 0)
    .map((r) => ({
      key: r.key,
      name: resourceName(r.namePt),
      total: r.total,
      used: signal(r.used),
    }));
  protected readonly beast = this.v.wildShape ?? null;
  protected readonly beastHp = signal(this.initial.wildShapeHitPoints ?? 0);

  protected readonly saveState = signal<SaveState>({ status: 'idle' });
  protected readonly saved = computed(() => {
    const s = this.saveState();
    return s.status === 'saved' ? s : null;
  });
  /** The concentration line's button is in the air. */
  protected readonly lineBusy = signal(false);
  /** Why the line's button was refused. */
  protected readonly refusal = signal('');
  /** A request in the air: Esc and the backdrop do not close the sheet under it. */
  protected readonly lockWhileSaving = effect(() => {
    const saving = this.saveState().status === 'saving' || this.lineBusy();
    if (this.dialogRef) {
      this.dialogRef.disableClose = saving;
    }
    if (this.sheetRef) {
      this.sheetRef.disableClose = saving;
    }
  });

  /** The idempotency key of the last correction tried, with its numbers:
   * trying the same numbers again reuses it (a retry); new numbers get a
   * new key (a new correction). */
  private lastTry: { key: string; change: VitalsChange } | null = null;

  protected readonly hpLabel = (step: number) =>
    step < 0 ? `Tirar ${-step} PV` : `Somar ${step} PV`;
  protected readonly tempLabel = (step: number) =>
    step < 0 ? 'Tirar 1 PV temporário' : 'Somar 1 PV temporário';
  protected diceName(faces: number): string {
    return hitDiceLabel(faces, this.manySizes);
  }
  protected diceHint(d: { faces: number; total: number; used: () => number }): string {
    return `${d.total}${dieName(d.faces)}, ${usedWords(d.used(), d.total)}`;
  }
  protected diceStepLabel(faces: number): (step: number) => string {
    const of = this.manySizes ? ` ${dieName(faces)}` : '';
    return (step) => (step < 0 ? `Devolver 1 dado de vida${of}` : `Usar 1 dado de vida${of}`);
  }
  protected slotLabel(level: number): (step: number) => string {
    const name = slotLevelLabel(level);
    return (step) => (step < 0 ? `Devolver 1 espaço de ${name}` : `Usar 1 espaço de ${name}`);
  }
  protected readonly pactLabel = (step: number) =>
    step < 0 ? 'Devolver 1 espaço de pacto' : 'Usar 1 espaço de pacto';

  protected resourceLabel(name: string): (step: number) => string {
    return (step) => (step < 0 ? `Devolver 1 uso de ${name}` : `Usar 1 uso de ${name}`);
  }
  protected readonly beastLabel = (step: number) =>
    step < 0 ? 'Tirar 1 PV da fera' : 'Somar 1 PV da fera';

  protected usedWords = usedWords;

  private draft(): VitalsDraft {
    return {
      hitPointsCurrent: this.hp(),
      hitPointsTemporary: this.temp(),
      slotsUsed: Object.fromEntries(this.slots.map((s) => [s.level, s.used()])),
      pactSlotsUsed: this.v.pactSlots ? this.pact() : null,
      hitDiceUsed: Object.fromEntries(this.dice.map((d) => [d.faces, d.used()])),
      resourcesUsed: Object.fromEntries(this.resources.map((r) => [r.key, r.used()])),
      wildShapeHitPoints: this.beast ? this.beastHp() : null,
    };
  }

  private allValid(): boolean {
    const whole = (n: number, max: number) => Number.isInteger(n) && n >= 0 && n <= max;
    return (
      whole(this.hp(), this.v.hitPointsMax) &&
      whole(this.temp(), MAX_TEMPORARY_HP) &&
      this.dice.every((d) => whole(d.used(), d.total)) &&
      this.slots.every((s) => whole(s.used(), s.total)) &&
      this.resources.every((r) => whole(r.used(), r.total)) &&
      (!this.beast || whole(this.beastHp(), this.beast.hitPointsMax)) &&
      (!this.v.pactSlots || whole(this.pact(), this.v.pactSlots.total))
    );
  }

  protected async save(): Promise<void> {
    if (this.saveState().status === 'saving') {
      return;
    }
    if (!this.allValid()) {
      // Each field already says what's allowed; take the person there.
      this.host.nativeElement.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
      return;
    }
    const change = changeBetween(this.v, this.draft());
    if (!change) {
      this.close(undefined);
      return;
    }
    if (!this.lastTry || !sameChange(this.lastTry.change, change)) {
      this.lastTry = { key: crypto.randomUUID(), change };
    }
    this.saveState.set({ status: 'saving' });
    try {
      const answer = await this.source.adjustVitals(
        this.data.campaignId,
        this.v.characterId,
        this.lastTry.key,
        change,
        this.v.revision,
      );
      const line = answer.concentrationDc > 0 ? await this.concentrationLine(answer) : null;
      if (!line) {
        this.close({ kind: 'saved', vitals: answer.vitals });
        return;
      }
      this.data.onSaved?.(answer.vitals);
      this.saveState.set({ status: 'saved', vitals: answer.vitals, line });
      this.focusTitle();
    } catch (err) {
      this.saveState.set(this.describe(err));
    }
  }

  /**
   * The line of a damage that asks a save: the spell cast outside a combat when the answer names it, else the one of the
   * character's combatant in the running combat. `null` when that combatant is not on the page.
   */
  private async concentrationLine(answer: AdjustedVitalsVm): Promise<ConcentrationLineData | null> {
    const { concentrationDc: dc, concentrationCastId: castId, vitals } = answer;
    const campaignId = this.data.campaignId;
    if (castId) {
      const spell = await castSpellName(this.casting, campaignId, castId);
      return { name: vitals.name, spell, dc, target: { mode: 'outside', campaignId, castId } };
    }
    const state = this.data.combat;
    const encounter = state?.encounter();
    const combatant = encounter?.combatants.find(
      (c) => isPlayer(c) && c.characterId === vitals.characterId,
    );
    if (!state || encounter?.status !== EncounterStatus.ACTIVE || !combatant?.concentrationSpell) {
      return null;
    }
    // What each pool fell, as the server counts it: a gain in one never takes from another's loss.
    const fell = (was = 0, is = 0) => Math.max(was - is, 0);
    const lost =
      fell(this.v.hitPointsCurrent, vitals.hitPointsCurrent) +
      fell(this.v.hitPointsTemporary, vitals.hitPointsTemporary) +
      fell(this.v.wildShape?.hitPointsCurrent, vitals.wildShape?.hitPointsCurrent);
    return {
      name: vitals.name,
      spell: combatant.concentrationSpellNamePt || 'uma magia',
      dc,
      target: {
        mode: 'character',
        campaignId,
        encounterId: encounter.id,
        combatantId: combatant.id,
        damage: askDamage(lost, dc),
        state,
      },
    };
  }

  /** The title, never "Fechar": a stray Enter closes nothing. */
  protected focusTitle(): void {
    afterNextRender(() => focusWithRing(this.title()?.nativeElement), { injector: this.injector });
  }

  /** "Fechar" of the saved state: the page already has the new vitals. */
  protected closeSaved(): void {
    if (!this.lineBusy()) {
      this.close(undefined);
    }
  }

  private describe(err: unknown): SaveState {
    if (isStaleVitals(err)) {
      // The numbers on this sheet are older than the character's: a combat, a rest or another correction changed them.
      this.data.onStale?.();
      return {
        status: 'error',
        title: `Os números de ${this.v.name} mudaram desde que você abriu o "Ajustar".`,
        detail:
          'A tela foi atualizada. Feche, abra "Ajustar" de novo e confira os números antes de salvar.',
      };
    }
    switch (this.source.classifyError(err)) {
      case 'no-session':
        return { status: 'ended' };
      case 'invalid':
        return {
          status: 'error',
          title: 'Algum número passou do limite da ficha.',
          detail: 'A ficha pode ter mudado. Feche, abra "Ajustar" de novo e confira os números.',
        };
      case 'no-access':
        return {
          status: 'error',
          title: `${this.v.name} não está mais no grupo.`,
          detail: 'O personagem morreu ou saiu da campanha. Feche e confira o grupo.',
        };
      case 'forbidden':
        return {
          status: 'error',
          title: 'Só o mestre da campanha ajusta esses números.',
          detail: '',
        };
      case 'signed-out':
        // The live page says it: the sheet makes way.
        this.close(undefined);
        this.auth.noteSignedOut();
        return { status: 'idle' };
      default:
        return {
          status: 'error',
          title: 'Não foi possível salvar o ajuste.',
          detail: 'Confira a conexão e toque em "Salvar ajuste" de novo.',
        };
    }
  }

  protected close(result: AdjustVitalsResult | undefined): void {
    this.dialogRef?.close(result);
    this.sheetRef?.dismiss(result);
  }

  protected closeEnded(): void {
    this.close({ kind: 'ended' });
  }
}
