import { sheetStands } from '../../../../shared/sheet/turn-standing';

/** Tells `FightSheets` where the grapple, shove or escape sheet stands (`Standing`). Call it in the sheet's injection context. */
export function contestStands(
  busy: () => boolean,
  /** The held d20 that asks. */
  held: { offer(): unknown },
  /** What the body shows. */
  view: () => string,
  contest: () => unknown,
  close: () => void,
): void {
  sheetStands(() => {
    if (busy() || held.offer()) {
      return 'waits';
    }
    // The winner's choice is a question the contest asks, not something of the turn.
    if (view() === 'choice') {
      return 'apart';
    }
    // The other side has still to answer.
    if (view() === 'wait') {
      return 'waits';
    }
    return contest() || view() === 'unheld' ? 'result' : 'unsent';
  }, close);
}
