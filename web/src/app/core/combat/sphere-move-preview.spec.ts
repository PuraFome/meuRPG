import { create, type MessageInitShape } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';

import {
  EncounterBlockedReason,
  EncounterBlockedSchema,
  PreviewSpellZoneMoveResponseSchema,
  type PreviewSpellZoneMoveResponse,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { SphereMovePreview } from './sphere-move-preview';

const plain = (t: string) => t.replace(/\u00a0/g, ' ');
const res = (col: number) =>
  create(PreviewSpellZoneMoveResponseSchema, { origin: { col, row: 0 } });

const refused = (init: MessageInitShape<typeof EncounterBlockedSchema>) =>
  new ConnectError('refused', Code.FailedPrecondition, undefined, [
    { desc: EncounterBlockedSchema, value: create(EncounterBlockedSchema, init) },
  ]);

function deferred() {
  const calls: {
    resolve: (r: PreviewSpellZoneMoveResponse) => void;
    reject: (e: unknown) => void;
  }[] = [];
  const ask = () =>
    new Promise<PreviewSpellZoneMoveResponse>((resolve, reject) => calls.push({ resolve, reject }));
  return { calls, preview: new SphereMovePreview(ask, () => 30) };
}

describe('the preview of the sphere move', () => {
  it('keeps only the answer of the latest square', async () => {
    const { calls, preview } = deferred();
    const first = preview.ask({ col: 1, row: 0 });
    const second = preview.ask({ col: 2, row: 0 });
    calls[1].resolve(res(2));
    await second;
    calls[0].resolve(res(1));
    await first;
    expect(preview.answer()?.origin?.col).toBe(2);
  });

  it('drops the answer at once for another square, and for none', async () => {
    const { calls, preview } = deferred();
    const first = preview.ask({ col: 1, row: 0 });
    calls[0].resolve(res(1));
    await first;
    const second = preview.ask({ col: 2, row: 0 });
    expect(preview.answer()).toBeNull();
    await preview.ask(null);
    calls[1].resolve(res(2));
    await second;
    expect(preview.answer()).toBeNull();
  });

  it('says why the server refused, with the sphere in the words, until another pick', async () => {
    const { calls, preview } = deferred();
    const first = preview.ask({ col: 1, row: 0 });
    calls[0].reject(refused({ reason: EncounterBlockedReason.TARGET_OUT_OF_REACH, missingFt: 5 }));
    await first;
    expect(plain(preview.error())).toBe(
      'Longe demais: a esfera anda até 9 m do ponto atual. Faltam 1,5 m.',
    );
    void preview.ask({ col: 2, row: 0 });
    expect(preview.error()).toBe('');
  });

  it('drops the refusal of an older square', async () => {
    const { calls, preview } = deferred();
    const first = preview.ask({ col: 1, row: 0 });
    void preview.ask({ col: 2, row: 0 });
    calls[0].reject(new ConnectError('no', Code.Unavailable));
    await first;
    expect(preview.error()).toBe('');
  });
});
