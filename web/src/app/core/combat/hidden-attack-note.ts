import { hiddenWord } from './contest-view';

/**
 * The note under the attacks of a hidden combatant: the advantage, and that the attack gives the position away for everyone.
 * A `master` acting for the character reads the skill's name: "escondido" is the player's word for their own.
 */
export function hiddenAttackNote(label: string, master: boolean): string {
  const hidden = hiddenWord(label);
  return master
    ? 'Atacar em Furtividade dá vantagem ao ataque. Depois do ataque, acertando ou errando, a Furtividade acaba para todos.'
    : `Atacar de onde você está ${hidden} dá vantagem ao ataque. Depois do ataque, acertando ou errando, você deixa de estar ${hidden} para todos.`;
}
