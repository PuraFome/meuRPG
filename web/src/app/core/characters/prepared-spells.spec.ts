import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';
import { Code, ConnectError, createRouterTransport } from '@connectrpc/connect';

import {
  CharacterBlockedReason,
  CharacterBlockedSchema,
  CharacterSchema,
  CharacterService,
} from '../../../gen/meurpg/characters/v1/characters_pb';
import { ContentService } from '../../../gen/meurpg/rules/v1/rules_pb';
import { CONNECT_TRANSPORT } from '../connect/transport';
import { OutsideCastStatus } from '../../../gen/meurpg/play/v1/casting_pb';
import { CombatService, EncounterStatus } from '../../../gen/meurpg/play/v1/combat_pb';
import { CastingClient } from '../casting/casting-client';
import { PreparedSpellsClient, preparedRefusal } from './prepared-spells';

const spell = (key: string, namePt: string, level: number) => ({
  key,
  namePt,
  level,
  schoolNamePt: 'Evocação',
});

function clientWith(sent: unknown[] = []) {
  const transport = createRouterTransport(({ service }) => {
    service(CharacterService, {
      getCharacter: () => ({
        character: create(CharacterSchema, {
          name: 'Bruna',
          revision: 7,
          sheet: {
            content: {
              case: 'full',
              value: {
                preparedSpellKeys: ['spell:cure-wounds', 'spell:away'],
                knownSpellKeys: [],
              },
            },
          },
          derived: {
            classes: [
              { classKey: 'class:druid', namePt: 'Druida', level: 5 },
              { classKey: 'class:wizard', namePt: 'Mago', level: 2 },
            ],
            spellcasting: [
              { classKey: 'class:druid', preparedMax: 9 },
              { classKey: 'class:wizard', preparedMax: 3, spellbook: true },
            ],
            preparedSpellsCounted: 2,
            spells: [
              {
                spell: spell('spell:barkskin', 'Pele de Árvore', 2),
                alwaysPrepared: true,
                alwaysPreparedSourcePt: 'Círculo da Terra',
              },
              { spell: spell('spell:away', 'Fora da Lista', 1), prepared: true },
            ],
          },
        }),
      }),
      setPreparedSpells: (req) => {
        sent.push(req);
        return {};
      },
    });
    service(ContentService, {
      listSpells: (req) =>
        req.classKey === 'class:druid'
          ? {
              spells: [
                spell('spell:cure-wounds', 'Curar Ferimentos', 1),
                spell('spell:barkskin', 'Pele de Árvore', 2),
              ],
            }
          : { spells: [spell('spell:shield', 'Escudo Arcano', 1)] },
    });
  });
  TestBed.configureTestingModule({
    providers: [{ provide: CONNECT_TRANSPORT, useValue: transport }],
  });
  return TestBed.inject(PreparedSpellsClient);
}

describe('PreparedSpellsClient', () => {
  it('reads the classes, the limit, the options and the always-prepared apart', async () => {
    const vm = await clientWith().load('camp', 'c1');
    expect(vm.characterName).toBe('Bruna');
    expect(vm.classLine).toBe('Druida 5 / Mago 2');
    expect(vm.revision).toBe(7);
    expect(vm.limit).toBe(12);
    expect(vm.counted).toBe(2);
    expect(vm.stored).toEqual(['spell:cure-wounds', 'spell:away']);
    expect(vm.always.map((a) => [a.key, a.sourcePt])).toEqual([
      ['spell:barkskin', 'Círculo da Terra'],
    ]);
    // The wizard offers only the book (empty here); a stored spell off the lists still shows.
    expect(vm.options.map((o) => o.key)).toEqual(['spell:cure-wounds', 'spell:away']);
    expect(vm.book).toBeNull();
  });

  it('saves the whole list at the revision read', async () => {
    const sent: unknown[] = [];
    await clientWith(sent).save('camp', 'c1', ['spell:cure-wounds'], 7);
    expect(sent).toMatchObject([
      {
        campaignId: 'camp',
        characterId: 'c1',
        preparedSpellKeys: ['spell:cure-wounds'],
        revision: 7,
      },
    ]);
  });
});

describe('PreparedSpellsClient.concentrating', () => {
  function client(encounter: { status: EncounterStatus; combatants: object[] } | null) {
    const transport = createRouterTransport(({ service }) => {
      service(CombatService, { getEncounter: () => ({ encounter: encounter ?? undefined }) });
    });
    TestBed.configureTestingModule({
      providers: [
        { provide: CONNECT_TRANSPORT, useValue: transport },
        {
          provide: CastingClient,
          useValue: {
            list: () =>
              Promise.resolve({
                active: [
                  {
                    casterId: 'c1',
                    concentrating: true,
                    status: OutsideCastStatus.ACTIVE,
                    spellKey: 'spell:outside',
                  },
                ],
              }),
          },
        },
      ],
    });
    return TestBed.inject(PreparedSpellsClient);
  }
  const fighter = (concentrationSpell: string) => ({ characterId: 'c1', concentrationSpell });

  it("tells the combatant's spell in a combat, started there", async () => {
    const c = client({ status: EncounterStatus.ACTIVE, combatants: [fighter('spell:fight')] });
    expect(await c.concentrating('camp', 'c1')).toBe('spell:fight');
  });

  it('tells none when the combatant lost it, though the cast still says it', async () => {
    const c = client({ status: EncounterStatus.ACTIVE, combatants: [fighter('')] });
    expect(await c.concentrating('camp', 'c1')).toBe('');
  });

  it('reads the casts once the combat ended, and without one', async () => {
    const ended = client({ status: EncounterStatus.ENDED, combatants: [fighter('spell:fight')] });
    expect(await ended.concentrating('camp', 'c1')).toBe('spell:outside');
  });

  it('asks whether the caller may prepare now', async () => {
    const transport = createRouterTransport(({ service }) => {
      service(CharacterService, {
        getCharacter: () => ({ character: create(CharacterSchema, { canPrepareSpells: true }) }),
      });
    });
    TestBed.configureTestingModule({
      providers: [{ provide: CONNECT_TRANSPORT, useValue: transport }],
    });
    expect(await TestBed.inject(PreparedSpellsClient).mayPrepare('camp', 'c1')).toBe(true);
  });
});

describe('preparedRefusal', () => {
  const blocked = (reason: CharacterBlockedReason) =>
    new ConnectError('no', Code.FailedPrecondition, undefined, [
      { desc: CharacterBlockedSchema, value: { reason } },
    ]);

  it('says the stale revision and the window already used in the board’s words', () => {
    expect(preparedRefusal(new ConnectError('old', Code.Aborted))).toEqual({
      kind: 'stale',
      text: 'A ficha mudou enquanto você escolhia. Nada foi salvo: confira a lista e salve de novo.',
    });
    expect(preparedRefusal(blocked(CharacterBlockedReason.PREPARE_NEEDS_LONG_REST))).toEqual({
      kind: 'used',
      text: 'Você já trocou as magias depois deste descanso longo. Nada foi salvo.',
    });
  });

  it('says the other refusals in the app’s words, and that offline nothing answered', () => {
    expect(preparedRefusal(blocked(CharacterBlockedReason.PREPARE_IN_COMBAT)).text).toBe(
      'Não dá para trocar as magias preparadas durante um combate.',
    );
    expect(preparedRefusal(new ConnectError('offline', Code.Unavailable)).text).toContain(
      'Não foi possível falar com o servidor',
    );
  });
});
