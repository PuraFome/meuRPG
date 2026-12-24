import {
  type CombatLogEntry,
  HitRiderChoice,
  HitRiderLogResult,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { dcLabel } from '../format/save-dc';
import { d20TotalText, type TreatedD20 } from './combat-dice';
import { pushText } from './combat-log-words';

/** The words of a rider's roll and of the line of what a feature offered on a hit. */

/**
 * The line of what a feature offered on a hit: "usou Puxão Sombrio em Goblin: puxão de 3 m", or "usou Frio nos Ossos em
 * Goblin: aplicado". The feature's name is empty for who may not read it (an NPC's); the roll and why an effect gave
 * nothing come for the master alone, and a stop never says what stopped the creature. A ward's refusal says "não teve
 * efeito" to who reads the condition.
 */
export function featureRiderText(
  e: CombatLogEntry,
  r: NonNullable<CombatLogEntry['hitRider']>,
): string {
  const target = e.targetLabel || 'alguém';
  const name = r.sourceNamePt || 'uma característica';
  if (r.choice === HitRiderChoice.DECLINE) {
    return ` dispensou ${name} em ${target}`;
  }
  const roll = rollText(r);
  const effect = r.choice === HitRiderChoice.APPLY;
  const why = r.noEffectPt ? `, sem efeito (${r.noEffectPt})` : '';
  const reason = r.noEffectReasonMaster ? ` (${r.noEffectReasonMaster})` : '';
  const gave = r.noEffect ? `não teve efeito${reason}` : `aplicado${why}`;
  const done = effect ? gave : pushText(r) || 'não saiu do lugar';
  let result = done;
  if (r.result === HitRiderLogResult.SAVED) {
    const stayed = effect ? '' : ' e não saiu do lugar';
    result = r.resisted
      ? resistedRiderSave(target, roll, r.resistedLeft)
      : `${target} passou no teste${roll}${stayed}${why}`;
  } else if (r.result === HitRiderLogResult.FAILED) {
    result = `${target} falhou no teste${roll}; ${done}`;
  }
  return ` usou ${name} em ${target}: ${result}`;
}

/** The master's words for a rider's save he made a success (the server sends `resisted` to nobody else): "Dragão falhou no teste (d20 1, total 14 contra CD 16) e usou Resistência Lendária: sucesso (restam 2)". */
export function resistedRiderSave(target: string, roll: string, left: number): string {
  return `${target} falhou no teste${roll} e usou Resistência Lendária: sucesso (restam ${left})`;
}

/** The target's roll of a rider's save, for who reads it: " (d20 12, total 15 contra CD 14)", or "". */
export function rollText(r: NonNullable<CombatLogEntry['hitRider']>): string {
  if (!r.numbers) {
    return '';
  }
  const dc = r.dc > 0 ? ` contra ${dcLabel(r.dc)}` : '';
  return ` (${d20TotalText(r.d20, r.saveTotal, treatedOf(r))}${dc})`;
}

/** The d20 a table feature's floor raised, from the fields the server sets beside the d20: `undefined` when it counted as it came up. */
export function treatedOf(r: {
  treatedAs?: number;
  treatedAsSource: string;
  treatedAsSourceName: string;
}): TreatedD20 | undefined {
  return r.treatedAs === undefined
    ? undefined
    : { as: r.treatedAs, source: r.treatedAsSource, name: r.treatedAsSourceName };
}
