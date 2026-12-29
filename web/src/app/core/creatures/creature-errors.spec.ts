import { create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';

import {
  CharacterBlockedReason,
  CharacterBlockedSchema,
} from '../../../gen/meurpg/characters/v1/characters_pb';
import { creatureErrorMessage } from './creature-errors';

const blocked = (reason: CharacterBlockedReason) =>
  new ConnectError('x', Code.FailedPrecondition, undefined, [
    { desc: CharacterBlockedSchema, value: create(CharacterBlockedSchema, { reason }) },
  ]);

describe('creatureErrorMessage: the two limits of a summon', () => {
  it('says there is one of the summon already, and that it is dismissed on the sheet', () => {
    expect(creatureErrorMessage(blocked(CharacterBlockedReason.SUMMON_LIVE_LIMIT), 'cast')).toBe(
      'O personagem já tem todas as criaturas que esta opção permite ao mesmo tempo. Dispense uma na ficha antes.',
    );
  });

  it('keeps the words of the 40 creatures', () => {
    expect(creatureErrorMessage(blocked(CharacterBlockedReason.CREATURE_LIMIT), 'cast')).toBe(
      'O personagem já tem 40 criaturas. Dispense uma antes.',
    );
  });
});
