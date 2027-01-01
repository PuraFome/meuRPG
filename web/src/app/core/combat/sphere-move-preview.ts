import { signal } from '@angular/core';

import type { PreviewSpellZoneMoveResponse } from '../../../gen/meurpg/play/v1/combat_pb';
import type { Square } from './combat-grid';
import { zoneMoveError } from './zone-errors';

/** The server's word on where the sphere would stop, for the square picked now: an older answer is dropped. */
export class SphereMovePreview {
  readonly answer = signal<PreviewSpellZoneMoveResponse | null>(null);
  /** The server's refusal of the preview, until another square is picked. */
  readonly error = signal('');
  /** An answer is on its way. */
  readonly asking = signal(false);

  private seq = 0;

  constructor(
    private readonly call: (to: Square) => Promise<PreviewSpellZoneMoveResponse>,
    private readonly rangeFt: () => number,
  ) {}

  /** A new square (or none to ask about): the old answer is dropped and the new one asked for. */
  async ask(to: Square | null): Promise<void> {
    const seq = ++this.seq;
    this.answer.set(null);
    this.error.set('');
    this.asking.set(!!to);
    if (!to) {
      return;
    }
    try {
      const res = await this.call(to);
      if (seq === this.seq) {
        this.answer.set(res);
      }
    } catch (err) {
      if (seq === this.seq) {
        this.error.set(zoneMoveError(err, this.rangeFt(), 'a esfera'));
      }
    }
    if (seq === this.seq) {
      this.asking.set(false);
    }
  }
}
