import { onTestFinished, vi } from 'vitest';

import { FightSheets } from './fight-sheets';
import type { Standing } from './turn-standing';

/** Where the last sheet built after this call says it stands, read as often as asked. */
export function watchStanding(): () => Standing | undefined {
  const tell = vi.spyOn(FightSheets.prototype, 'tell');
  onTestFinished(() => tell.mockRestore());
  return () => tell.mock.calls.at(-1)?.[1]();
}
