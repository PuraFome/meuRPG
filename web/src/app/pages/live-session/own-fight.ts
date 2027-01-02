import {
  type Combatant,
  CombatantKind,
  type Encounter,
  EncounterStatus,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { joinNames } from '../../core/play/stage-view';
import { concentrationMark } from './combat/combatant-tags/combatant-tags';

/** What the "Ficha" tab reads of the running fight the player's character is in. */
export interface OwnFight {
  /** The concentration the fight holds, with the targets the reader may see; `null` when it holds none. */
  readonly concentration: { readonly spell: string; readonly targets: readonly string[] } | null;
}

/** The labels the line names: the server's list of who is under it; the caster alone is nobody to name. */
function targetsOf(own: Combatant, combatants: readonly Combatant[]): string[] {
  const ids = own.concentrationTargetIds;
  if (ids.length === 1 && ids[0] === own.id) {
    return [];
  }
  // The list comes in no order that means anything: the names follow the fight's combatants.
  const labels = combatants.filter((c) => ids.includes(c.id)).map((c) => c.label);
  return labels.length > 2 ? [...labels.slice(0, 2), `mais ${labels.length - 2}`] : labels;
}

/** The running fight that has this character as a combatant; `null` with none, while one is set up and after it ends. */
export function ownFightOf(encounter: Encounter | null, characterId: string): OwnFight | null {
  if (encounter?.status !== EncounterStatus.ACTIVE) {
    return null;
  }
  const own = encounter.combatants.find(
    (c) => c.kind === CombatantKind.PLAYER && c.characterId === characterId,
  );
  if (!own) {
    return null;
  }
  const spell = concentrationMark(own);
  return {
    concentration: spell ? { spell, targets: targetsOf(own, encounter.combatants) } : null,
  };
}

/**
 * The player's line under "Magias": the cast going on, and the concentration held. A fight takes over the concentration
 * begun before it, so in one only the fight's counts, and with no cast going on nothing is said of casts.
 */
export function castingStatus(
  going: string | undefined,
  outside: string | undefined,
  fight: OwnFight | null,
): string {
  const held = fight ? fight.concentration : { spell: outside, targets: [] };
  const on = held?.targets.length ? `, em ${joinNames(held.targets)}` : '';
  const concentration = `Concentração: ${held?.spell ? held.spell + on : 'nenhuma'}.`;
  if (going) {
    return `Conjurando ${going}. ${concentration}`;
  }
  return fight ? concentration : `Nada sendo conjurado agora. ${concentration}`;
}
