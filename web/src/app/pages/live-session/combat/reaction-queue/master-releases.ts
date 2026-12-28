import {
  DestroyRef,
  Injectable,
  Injector,
  computed,
  effect,
  inject,
  signal,
  untracked,
} from '@angular/core';

import type { ReactionWindow } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import type { CombatState } from '../../../../core/combat/combat-state';
import { MasterAnswering } from '../../../../core/combat/master-answering';
import { masterFoot } from '../../../../core/combat/release-text';
import { SpellCatalog } from '../../../../core/combat/spell-catalog';
import { RollAnimator } from '../../../../shared/roll-overlay/roll-animator';
import { MasterWarning } from '../../../../shared/rule-warning/master-warning';
import { sayAnswer } from './reaction-queue-text';
import type { MasterReleasePicked } from './master-release-picked';
import { MasterRelease, type ReleaseUnread } from './master-release';
import { MasterReleaseHold } from './master-release-hold';
import { AimPicks } from './readied-aim-state';

/**
 * The roll steps the master has open (#938), by window. The combat view provides it, so a step outlives the queue that opened it
 * (the queue is drawn somewhere else, the map takes the screen, the layout changes) and ends with the view, with the encounter or
 * by its own "Voltar" and "Fechar". While one waits for the dice, the server is told that the step is open, so it does not pass
 * that window (`MasterReleaseHold`), and the screen says the master answers it (`MasterAnswering`).
 */
@Injectable()
export class MasterReleases {
  private readonly open = signal<ReadonlyMap<string, MasterRelease>>(new Map());
  private readonly answering = inject(MasterAnswering);
  private readonly api = inject(CombatClient);
  private readonly catalog = inject(SpellCatalog);
  private readonly warning = inject(MasterWarning);
  private readonly animator = inject(RollAnimator);
  private readonly injector = inject(Injector);
  private readonly holds = new Map<string, MasterReleaseHold>();
  /** What the master picked in each row, kept across the queues that draw them. */
  readonly aimPicks = new AimPicks();
  /** What the last answer of a step did, for the queue's live region. */
  readonly said = signal('');

  readonly all = computed(() => [...this.open().values()]);

  /** The line under the queue while a player's step is open: the player may still answer. */
  readonly footNotes = computed(() =>
    this.all()
      .filter((r) => r.rolling() && r.window.reactorIsPlayer)
      .map((r) => masterFoot(r.window.reactorLabel)),
  );

  constructor() {
    // A step that was answered, or whose window went away, is no longer being answered.
    effect(() => {
      for (const release of this.all()) {
        const rolling = release.rolling();
        this.answering.set(release.window.id, rolling);
        untracked(() => this.holds.get(release.window.id)?.observe(rolling));
      }
    });
    // The steps of a combat that is over, or that gave way to another, go with it.
    effect(() => {
      const ended = this.all().filter((r) => r.ended());
      untracked(() => ended.forEach((r) => this.drop(r.window.id)));
    });
    // The steps go with the combat view: their clocks stop and nothing more is told to the server.
    inject(DestroyRef).onDestroy(() =>
      untracked(() => this.all().forEach((r) => this.drop(r.window.id))),
    );
  }

  of(windowId: string): MasterRelease | undefined {
    return this.open().get(windowId);
  }

  /** Opens the step of the window, with the focus on its first button. */
  start(
    window: ReactionWindow,
    picked: MasterReleasePicked,
    unread: ReleaseUnread | null,
    screen: { readonly campaignId: string; readonly state: CombatState },
  ): void {
    const release = new MasterRelease(window, picked, unread, {
      ...screen,
      api: this.api,
      catalog: this.catalog,
      warning: this.warning,
      animator: this.animator,
      injector: this.injector,
      answered: (answer, result) => this.said.set(sayAnswer(window, answer, result)),
      waits: (text) => this.said.set(text),
      nothing: () => this.drop(window.id),
    });
    this.open.update((m) => new Map(m).set(window.id, release));
    this.answering.set(window.id, true);
    const ids = {
      campaignId: screen.campaignId,
      encounterId: release.combat().id,
      windowId: window.id,
    };
    this.holds.get(window.id)?.stop();
    this.holds.set(window.id, new MasterReleaseHold(release, this.api.attacks, ids, screen.state));
  }

  /** The master's own "Voltar" or "Fechar": the server is told once more of a step left unanswered, and the step goes. */
  end(windowId: string): void {
    this.holds.get(windowId)?.back();
    this.drop(windowId);
  }

  private drop(windowId: string): void {
    this.holds.get(windowId)?.stop();
    this.holds.delete(windowId);
    this.open().get(windowId)?.close();
    this.open.update((m) => {
      const next = new Map(m);
      next.delete(windowId);
      return next;
    });
    this.answering.set(windowId, false);
  }
}
