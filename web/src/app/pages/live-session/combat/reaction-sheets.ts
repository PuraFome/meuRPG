import { signal, untracked } from '@angular/core';
import { finalize, type Observable } from 'rxjs';
import {
  type Combatant,
  type Encounter,
  EncounterStatus,
  HeldRollKind,
  type HeldRollOffer,
  type ReactionWindow,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { type CastWait, castWaitState, releaseWaits } from '../../../core/combat/cast-wait';
import { ReleaseAsking } from '../../../core/combat/release-question';
import { playerLabels } from '../../../core/combat/combat-view';
import { dieBeforeWindow } from '../../../core/combat/die-first';
import { openWindows, promptView, sheetWindow } from '../../../core/combat/reactions';
import { featureWindowView, isFeatureWindow } from '../../../core/combat/reaction-feature';
import {
  isReadiedWindow,
  readiedOfWindow,
  readiedPrompt,
} from '../../../core/combat/reaction-readied';
import { zoneCasterLabel, zoneSaveTitle } from '../../../core/effects/zone-save';
import { openSheet, trackOpen } from '../../../shared/sheet/sheet-host';
import {
  EffectSaveSheet,
  type EffectSaveSheetData,
} from '../effects/effect-save-sheet/effect-save-sheet';
import {
  FeatureWindowSheet,
  type FeatureWindowSheetData,
} from './feature-window-sheet/feature-window-sheet';
import {
  ReadiedWindowSheet,
  type ReadiedWindowSheetData,
} from './readied-window-sheet/readied-window-sheet';
import { THROW_BACK_KEY, throwBackAttack } from './attack-sheet/attack-sheet-data';
import {
  ReactionSheet,
  type ReactionSheetData,
  type ReactionSheetResult,
} from './reaction-sheet/reaction-sheet';
import type { AttackOpen, CombatSheetsContext } from './combat-sheets-context';

/**
 * The sheets that answer a reaction window: the reactions (Escudo, Contramágica... and the saving throw of an effect) and
 * the missile the monk caught. It keeps the windows whose sheet already opened by itself; which question is on screen is
 * `state.questions`, the same for every host.
 */
export class ReactionSheets {
  /** The reaction sheet is on screen: no second one opens over it. */
  readonly reactionOpen = signal(false);
  /** The reaction windows whose sheet already opened by itself: it opens once for each, never again after it closed. */
  readonly reactionHandled = new Set<string>();

  /** The player's releases the server answered as held, by window id, until the wait of each ends. */
  private readonly heldReleases = new Map<string, CastWait>();

  /** Something to open again: a sheet the reopening waited for closed, or a window is asked once more. */
  private readonly again = signal(0);
  private waitingForOther = false;

  /** The readier of the readied window's sheet and what it asks, while it is the one on screen. */
  private releasing: { readonly reactorId: string; readonly asking: ReleaseAsking } | null = null;

  constructor(
    private readonly ctx: CombatSheetsContext,
    /** The attack sheet of the screen (the throw-back attack opens it). */
    private readonly openAttack: (req: AttackOpen) => void,
    /** "Soltar no mapa" and "Mover agora": the map opens for the readied action the window holds (#857, #856). */
    private readonly openRelease: (windowId: string) => void = () => undefined,
  ) {}

  /** The first window the player answers opens its sheet by itself, once. A held spell's question that comes after its
   * window's sheet was closed brings the sheet back, once and over no other sheet: no other place asks it. Call it from
   * an effect. */
  openOwn(e: Encounter, own: Combatant): void {
    this.again();
    const questions = this.ctx.state().questions;
    questions.source('window', () => this.windowWaits());
    const window = this.openable(e);
    if (!window || this.reactionOpen() || questions.onScreen()) {
      return;
    }
    const spell = this.releaseSpellHold(e, own, window);
    if (this.reactionHandled.has(window.id)) {
      if (!spell || this.reactionHandled.has(spell) || this.anotherSheetOpen()) {
        return;
      }
    }
    this.reactionHandled.add(window.id);
    if (spell) {
      this.reactionHandled.add(spell);
    }
    untracked(() => this.reaction(window));
  }

  /** The player asks for the window's sheet again, after closing it. */
  openAgain(): void {
    const e = this.ctx.encounter();
    const window = e && this.openable(e);
    if (window) {
      this.reactionHandled.delete(window.id);
      this.again.update((n) => n + 1);
    }
  }

  /** The window `openOwn` will open by itself and has not opened yet. */
  private windowWaits(): boolean {
    const e = this.ctx.encounter();
    if (this.ctx.isMaster() || !e || e.status !== EncounterStatus.ACTIVE || !this.ctx.own()) {
      return false;
    }
    const window = this.openable(e);
    return !!window && !this.reactionHandled.has(window.id);
  }

  /** The window whose sheet opens by itself now: one that needs a d20 of the character waits for a held die, and the
   * window of a held release waits for the end of its wait. */
  private openable(e: Encounter): ReactionWindow | undefined {
    return sheetWindow(e, (w) => !!dieBeforeWindow(e, w) || this.keptClosed(e, w));
  }

  /** A sheet with the screen taken while it is up (`state.questions`). One that gave way to a die is asked again. */
  private ask<R>(
    window: ReactionWindow,
    sheet: Observable<R | undefined>,
  ): Observable<R | undefined> {
    const gaveWay = () => {
      const e = this.ctx.encounter();
      if (e && dieBeforeWindow(e, window)) {
        this.reactionHandled.delete(window.id);
      }
    };
    return this.ctx.state().questions.hold(sheet.pipe(finalize(gaveWay)));
  }

  /** The held spell's question of the release the window of the player's own character holds, if one waits. */
  private releaseSpellHold(e: Encounter, own: Combatant, window: ReactionWindow): string | null {
    const held = own.heldRollOffer;
    if (
      held?.kind !== HeldRollKind.SPELL_ATTACK ||
      !isReadiedWindow(window) ||
      window.reactorId !== own.id
    ) {
      return null;
    }
    const readied = readiedOfWindow(e, window);
    return new ReleaseAsking(readied, window).owns(held, e) ? held.holdId : null;
  }

  /** A dialog or a bottom sheet is on screen; `openOwn` runs again once it closes. */
  private anotherSheetOpen(): boolean {
    const closed =
      this.ctx.dialog.openDialogs?.at(-1)?.afterClosed() ??
      this.ctx.bottomSheet._openedBottomSheetRef?.afterDismissed();
    if (!closed) {
      return false;
    }
    if (!this.waitingForOther) {
      this.waitingForOther = true;
      closed.subscribe({
        complete: () => {
          this.waitingForOther = false;
          this.again.update((n) => n + 1);
        },
      });
    }
    return true;
  }

  /** "Você foi atingido: usar Escudo?" and the other reactions: opens by itself, and has to be answered. */
  reaction(window: ReactionWindow): void {
    const e = this.ctx.encounter();
    const own = this.ctx.own();
    const vitals = this.ctx.vitals().find((v) => v.characterId === own?.characterId);
    if (!e) {
      return;
    }
    this.releasing = null;
    if (window.prompt.case === 'effectSave') {
      this.effectSave(window);
      return;
    }
    if (isFeatureWindow(window)) {
      this.featureWindow(window, e.id, e.round);
      return;
    }
    if (isReadiedWindow(window)) {
      this.readiedWindow(window, e);
      return;
    }
    const reactor = e.combatants.find((c) => c.id === window.reactorId);
    const data: ReactionSheetData = {
      campaignId: this.ctx.campaignId(),
      encounterId: e.id,
      window,
      round: e.round,
      usage: vitals?.spellSlots ?? [],
      pact: vitals?.pactSlots ?? null,
      state: this.ctx.state(),
      armorClass: this.ctx.armorClass(),
      armorClassMin: reactor?.armorClassMin,
      armorClassBonus: reactor?.armorClassBonus,
      diceMode: this.ctx.diceMode(),
      preference: this.ctx.preference(),
      rollDice: this.ctx.rollDice?.() ?? [],
    };
    trackOpen(
      this.reactionOpen,
      this.ask(
        window,
        openSheet<ReactionSheet, ReactionSheetData, ReactionSheetResult>(
          this.ctx.dialog,
          this.ctx.bottomSheet,
          ReactionSheet,
          {
            data,
            ariaLabel: promptView(window, e.round, playerLabels(e))?.ariaLabel ?? 'Reação',
            alert: true,
          },
        ),
      ),
      {
        next: (result) => {
          if (result?.throwWindowId) {
            this.reactionHandled.add(result.throwWindowId);
            this.throwBack(result.throwWindowId);
          }
        },
      },
    );
  }

  /** The prompt of a reaction feature whose trigger happened (#743): "O Zumbi 1 chegou a 1,5 m de você. Usar o Halo de esporos?". Opens by itself, and has to be answered. */
  private featureWindow(window: ReactionWindow, encounterId: string, round: number): void {
    const data: FeatureWindowSheetData = {
      campaignId: this.ctx.campaignId(),
      encounterId,
      window,
      round,
      load: () =>
        this.ctx.api.moves.turnOptions(this.ctx.campaignId(), encounterId, window.reactorId),
      state: this.ctx.state(),
    };
    const view = featureWindowView(window, round);
    trackOpen(
      this.reactionOpen,
      this.ask(
        window,
        openSheet<FeatureWindowSheet, FeatureWindowSheetData, void>(
          this.ctx.dialog,
          this.ctx.bottomSheet,
          FeatureWindowSheet,
          { data, ariaLabel: view.ariaLabel, alert: true },
        ),
      ),
    );
  }

  /** A held roll a sheet of this class asks itself; the page does not open the attack sheet at it. */
  onHeld: (holdId: string) => void = () => undefined;

  /** The prompt of a readied action the master fired (#582): "O mestre disse que o gatilho aconteceu: ... Atacar com a Espada longa agora?". Opens by itself, and has to be answered. */
  private readiedWindow(window: ReactionWindow, e: Encounter): void {
    const readied = readiedOfWindow(e, window);
    const asking = new ReleaseAsking(readied, window);
    const data: ReadiedWindowSheetData = {
      campaignId: this.ctx.campaignId(),
      encounterId: e.id,
      window,
      round: e.round,
      readied,
      reactorLabel: window.reactorLabel,
      state: this.ctx.state(),
      toMap: () => this.openRelease(window.id),
      diceMode: this.ctx.diceMode(),
      preference: this.ctx.preference(),
      onHeld: (holdId) => this.onHeld(holdId),
      asking,
    };
    this.releasing = { reactorId: window.reactorId, asking };
    trackOpen(
      this.reactionOpen,
      this.ask(
        window,
        openSheet<ReadiedWindowSheet, ReadiedWindowSheetData, void>(
          this.ctx.dialog,
          this.ctx.bottomSheet,
          ReadiedWindowSheet,
          {
            data,
            ariaLabel: readiedPrompt(data.readied, e.round, window.reactorLabel).ariaLabel,
            alert: true,
          },
        ),
      ),
    );
  }

  /** The readied window's sheet is on screen and the question is its release's, or its own call is in the air and the answer
   * will say: no attack sheet opens over it. It reads `reactionOpen`, so an effect that asks runs again when the sheet closes. */
  asksHeld(reactorId: string, offer: HeldRollOffer): boolean {
    const releasing = this.releasing;
    if (!this.reactionOpen() || releasing?.reactorId !== reactorId) {
      return false;
    }
    return releasing.asking.inAir() || releasing.asking.owns(offer, this.ctx.encounter());
  }

  /** The server held the release of the window: `reaction_wait` may name another hold, so it is remembered here. */
  releaseHeld(windowId: string, wait: CastWait): void {
    this.heldReleases.set(windowId, wait);
  }

  /** The window of a held release is not shown: both answers to it are refused until its wait ends. */
  private keptClosed(e: Encounter, window: ReactionWindow): boolean {
    const held = this.heldReleases.get(window.id);
    if (held && castWaitState(held, e).kind === 'waiting') {
      return true;
    }
    this.heldReleases.delete(window.id);
    return releaseWaits(e, window); // what the combat says, after a reload
  }

  /** The player went back from the map of a release: the window of the readied action shows again, if it is still open. */
  reopenReadied(windowId: string): void {
    const e = this.ctx.encounter();
    const window = e?.reactionWindows.find((w) => w.id === windowId);
    if (!e || !window) {
      return;
    }
    if (this.keptClosed(e, window)) {
      this.reactionHandled.delete(windowId); // openOwn shows it if it is still listed when the wait ends
      return;
    }
    if (!isReadiedWindow(window) || this.reactionOpen()) {
      return;
    }
    const state = this.ctx.state();
    if (state.questions.onScreen() || dieBeforeWindow(e, window)) {
      // A die or another question comes first: this one waits its turn, as one not opened yet.
      this.reactionHandled.delete(windowId);
      this.again.update((n) => n + 1);
      return;
    }
    this.readiedWindow(window, e);
  }

  /** The saving throw an effect asks at the end or the start of this player's turn (RN-22): opens by itself, and again from "Rolar o teste". */
  effectSave(window: ReactionWindow): void {
    const e = this.ctx.encounter();
    const waits = !e || !!dieBeforeWindow(e, window) || this.ctx.state().questions.onScreen();
    if (!e || waits || this.reactionOpen()) {
      return;
    }
    this.reactionHandled.add(window.id);
    const data: EffectSaveSheetData = {
      campaignId: this.ctx.campaignId(),
      encounterId: e.id,
      window,
      round: e.round,
      state: this.ctx.state(),
      diceMode: this.ctx.diceMode(),
      preference: this.ctx.preference(),
      rollDice: this.ctx.rollDice?.() ?? [],
    };
    // A dialog is named by its title; the phone's bottom sheet by this label, so a zone's save reads the same on both.
    const prompt = window.prompt.case === 'effectSave' ? window.prompt.value : null;
    const ariaLabel = prompt?.zoneId
      ? zoneSaveTitle(prompt, zoneCasterLabel(e, prompt.zoneId))
      : 'Teste de resistência do fim do turno';
    trackOpen(
      this.reactionOpen,
      this.ask(
        window,
        openSheet<EffectSaveSheet, EffectSaveSheetData, void>(
          this.ctx.dialog,
          this.ctx.bottomSheet,
          EffectSaveSheet,
          { data, ariaLabel, labelledBy: 'sheet-t' },
        ),
      ),
    );
  }

  /**
   * "Devolver (1 de chi)": the ranged attack with the missile the monk caught, part of the same reaction (see
   * `throwBackAttack`). Closing the sheet without the roll keeps the missile (the window is passed), so the combat never
   * waits on it.
   */
  private throwBack(windowId: string): void {
    const window = this.ctx.encounter()?.reactionWindows.find((x) => x.id === windowId);
    const thrown = throwBackAttack(window, this.ctx.options());
    if (thrown) {
      this.openAttack({
        key: THROW_BACK_KEY,
        asReaction: true,
        catchWindowId: windowId,
        thrown,
      });
    }
  }

  /** The throw-back sheet closed without a roll: the missile is kept, so the window does not hang. */
  keepMissile(windowId: string): void {
    const e = this.ctx.encounter();
    if (!e || !openWindows(e).some((w) => w.id === windowId)) {
      return;
    }
    const answer = { use: false };
    void this.ctx.api.attacks
      .answerReaction(this.ctx.campaignId(), e.id, windowId, answer, `keep-${windowId}`)
      .then((r) => this.ctx.state().apply(r.encounter))
      .catch(() => undefined);
  }
}
