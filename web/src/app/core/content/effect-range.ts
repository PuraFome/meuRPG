import { feetToMeters, metersToFeet } from '../units';
import { rangeFeet } from './effect-writers';
import { WHOLE_MAX } from './whole-number';

/** The metres a range field shows, from the feet it stores. */
export function rangeMeters(ft: number): string {
  return ft > 0 ? String(feetToMeters(ft)).replace('.', ',') : '';
}

/** Whether a range field holds something that is not a number of metres the server can store (empty is fine: it means none). The text is
 * a plain decimal ("18", "4,5"), and its feet are a whole number within int32. */
export function unreadableRange(text: string): boolean {
  const t = text.trim();
  if (t === '') {
    return false;
  }
  if (!/^\d+([.,]\d+)?$/.test(t)) {
    return true;
  }
  const ft = metersToFeet(Number(t.replace(',', '.')));
  return !Number.isSafeInteger(ft) || ft > WHOLE_MAX;
}

/** What the editor says of a range field it cannot read. */
export const UNREADABLE_RANGE = 'Escreva só o número de metros, como 18 ou 4,5.';

/** Like rangeFeet, but unreadable text is NaN instead of 0, so a field where 0 is valid cannot save it by accident. */
export function strictRangeFeet(text: string): number {
  return unreadableRange(text) ? Number.NaN : rangeFeet(text);
}
