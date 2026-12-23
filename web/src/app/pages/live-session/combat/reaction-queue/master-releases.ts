import {
  computed,
  DestroyRef,
  effect,
  inject,
  afterNextRender,
  signal,
  untracked,
} from '@angular/core';

import type { ReactionWindow } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { MasterAnswering } from '../../../../core/combat/master-answering';
import { masterFoot } from '../../../../core/combat/release-text';
import { heldWaitText, sayAnswer } from './reaction-queue-text';
import { MasterRelease, type MasterReleaseHost, type MasterReleasePicked } from './master-release';

/** What the steps need of the queue that draws them. */
export interface MasterReleasesQueue {
  readonly host: Omit<MasterReleaseHost, 'answered' | 'settled'>;
  readonly element: HTMLElement;
  /** The ids of the windows the queue lists now. */
  readonly listed: () => ReadonlySet<string>;
  /** Says it in the live region. */
  readonly say: (text: string) => void;
  /** The roll waits for the roller's own question. */
  readonly held: (windowId: string, text: string) => void;
}

/**
 * The roll steps open in the master's queue, by window (#938): each stays after its window closed, for what it rolled or to say why.
 * While one still waits for the dice, this screen holds back that window's automatic pass (`MasterAnswering`).
 */
export class MasterReleases {
  private readonly open = signal<ReadonlyMap<string, MasterRelease>>(new Map());
  private readonly answering = inject(MasterAnswering);

  constructor(private readonly queue: MasterReleasesQueue) {
    // A step that was answered, or whose window went away, no longer holds the pass of its window.
    effect(() => {
      for (const [id, release] of this.open()) {
        this.answering.set(id, release.rolling());
      }
    });
    // The steps go with the screen: their clocks stop and nothing is held back.
    inject(DestroyRef).onDestroy(() =>
      untracked(() => {
        for (const id of [...this.open().keys()]) {
          this.drop(id);
        }
      }),
    );
  }

  of(windowId: string): MasterRelease | undefined {
    return this.open().get(windowId);
  }

  /** The steps whose window left the queue: a card of its own, below the others. */
  readonly leftOver = computed(() => {
    const listed = this.queue.listed();
    return [...this.open().values()].filter((r) => !listed.has(r.window.id));
  });

  /** The line under the queue while a player's step is open: the player may still answer. */
  readonly footNotes = computed(() =>
    [...this.open().values()]
      .filter((r) => r.rolling() && r.window.reactorIsPlayer)
      .map((r) => masterFoot(r.window.reactorLabel)),
  );

  /** Opens the step in the window's row, with the focus on its first button. */
  start(window: ReactionWindow, picked: MasterReleasePicked): void {
    const release = new MasterRelease(window, picked, {
      ...this.queue.host,
      answered: (answer, result) => this.queue.say(sayAnswer(window, answer, result)),
      settled: (held) => {
        this.end(window.id);
        if (held) {
          this.queue.held(window.id, heldWaitText(held));
        }
      },
    });
    this.open.update((m) => new Map(m).set(window.id, release));
    this.answering.set(window.id, true);
    this.focus(`[data-release="${window.id}"] button`);
  }

  /** "Voltar", "Fechar" or an answer with nothing to show: the step goes, and the row's use has the focus back. */
  end(windowId: string): void {
    this.drop(windowId);
    this.focus(`[data-use="${windowId}"]`);
  }

  private drop(windowId: string): void {
    this.open().get(windowId)?.close();
    this.open.update((m) => {
      const next = new Map(m);
      next.delete(windowId);
      return next;
    });
    this.answering.set(windowId, false);
  }

  private focus(selector: string): void {
    afterNextRender(() => this.queue.element.querySelector<HTMLElement>(selector)?.focus(), {
      injector: this.queue.host.injector,
    });
  }
}
