import { create } from '@bufbuild/protobuf';

import { EncounterBlockedReason, type SpellZone } from '../../../gen/meurpg/play/v1/combat_pb';
import {
  type DisabledReason,
  DisabledReasonCode,
  DisabledReasonSchema,
} from '../../../gen/meurpg/rules/v1/rules_pb';
import { metersText } from '../units';
import { zoneMoveCost, zoneMoveTitle } from './zone-move';

/** One row of "Sua vez" that moves an area the caster keeps on the map. */
export interface ZoneMoveRow {
  readonly zoneId: string;
  readonly name: string;
  readonly button: string;
  readonly detail: string;
  readonly economy: 'action' | 'bonus';
  readonly enabled: boolean;
  /** The part of the turn already spent, as `MasterRows` reads it; absent while the move can be made. */
  readonly reason?: DisabledReason;
  /** The sentence under a spent row; empty while the move can be made. */
  readonly why: string;
}

interface Words {
  readonly button: string;
  readonly detail: (range: string) => string;
}

/** The words of each spell's row; a spell with none reads the general ones. */
const WORDS: Readonly<Record<string, Words>> = {
  'spell:moonbeam': {
    button: 'Mover o raio',
    detail: (range) => `Até ${range} do ponto atual. Quem ficar na nova área faz o teste.`,
  },
  'spell:flaming-sphere': {
    button: 'Mover a esfera',
    detail: (range) => `Até ${range}. Se bater numa criatura, ela faz o teste e a esfera para.`,
  },
};
/** The button is the row's own name, so what is read and what is spoken agree. */
const generalWords = (name: string): Words => ({
  button: name,
  detail: (range) => `Até ${range} do ponto atual.`,
});

const SPENT: ReadonlyMap<EncounterBlockedReason, readonly [DisabledReasonCode, string]> = new Map([
  [
    EncounterBlockedReason.ACTION_USED,
    [DisabledReasonCode.ACTION_USED, 'Você já usou a sua ação neste turno.'],
  ],
  [
    EncounterBlockedReason.BONUS_ACTION_USED,
    [DisabledReasonCode.BONUS_ACTION_USED, 'Ação bônus já usada'],
  ],
]);

function rowOf(zone: SpellZone, economy: 'action' | 'bonus'): ZoneMoveRow {
  const name = zoneMoveTitle(zone.spellNamePt);
  const words = WORDS[zone.spellKey] ?? generalWords(name);
  const spent = SPENT.get(zone.moveBlocked);
  return {
    zoneId: zone.id,
    name,
    button: words.button,
    detail: words.detail(metersText(zone.moveRangeFt)),
    economy,
    enabled: !spent,
    reason: spent && create(DisabledReasonSchema, { code: spent[0] }),
    why: spent?.[1] ?? '',
  };
}

/** The rows of `casterId`: the zones it cast that the server offers to move now (`move_offered`). */
export function zoneMoveRows(zones: readonly SpellZone[], casterId: string): ZoneMoveRow[] {
  return zones.flatMap((z) => {
    const economy = zoneMoveCost(z);
    return z.moveOffered && z.ownerCombatantId === casterId && economy ? [rowOf(z, economy)] : [];
  });
}
