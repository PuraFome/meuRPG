import { metersText } from '../units';

/** A target the attack or the spell does not reach. Without a map the server sends no number: the words are said alone. */
export function outOfReachText(blocked: { readonly missingFt: number }): string {
  return blocked.missingFt > 0
    ? `Longe demais: a distância ultrapassa o limite em ${metersText(blocked.missingFt)}.`
    : 'Longe demais.';
}
