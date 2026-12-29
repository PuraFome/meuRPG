import { Code, ConnectError } from '@connectrpc/connect';

import {
  EncounterBlockedReason,
  EncounterBlockedSchema,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { fearRefusal } from './commanded-words';

describe('commanded words', () => {
  it('names the source a frightened creature may not approach, and who is frightened when it is not the reader', () => {
    const refused = (...combatantIds: string[]) =>
      new ConnectError('refused', Code.FailedPrecondition, undefined, [
        {
          desc: EncounterBlockedSchema,
          value: { reason: EncounterBlockedReason.FRIGHTENED, combatantIds },
        },
      ]);
    const e = {
      combatants: [
        { id: 'm', label: 'Múmia' },
        { id: 'me', label: 'Toren', mine: true },
        { id: 'owl', label: 'Coruja' },
        { id: 'ogre', label: 'Ogro' },
      ],
    } as never;
    expect(fearRefusal(refused('m', 'me'), e)).toBe(
      'Você está amedrontado: não pode se aproximar de Múmia.',
    );
    expect(fearRefusal(refused('m', 'owl'), e)).toContain(
      'Coruja está amedrontado: não pode se aproximar de Múmia.',
    );
    expect(fearRefusal(refused('m', 'ogre'), e)).toBe(
      'O Ogro está amedrontado: não pode se aproximar de Múmia.',
    );
    expect(fearRefusal(new ConnectError('x', Code.Aborted), e)).toBe('');
  });
});
