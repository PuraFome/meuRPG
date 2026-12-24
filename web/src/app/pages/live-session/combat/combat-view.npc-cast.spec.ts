import { By } from '@angular/platform-browser';
import { create } from '@bufbuild/protobuf';

import {
  AreaPlacement,
  CombatantKind,
  CombatantSide,
  EncounterMode,
  GetTurnOptionsResponseSchema,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { MapSchema } from '../../../../gen/meurpg/maps/v1/maps_pb';
import { DisabledReasonCode } from '../../../../gen/meurpg/rules/v1/rules_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { MapState } from '../../../core/maps/map-state';
import { settle } from '../../../../test-settle';
import { MasterAreaCast } from './area-cast/master-area-cast';
import { CastSheet } from './cast-sheet/cast-sheet';
import { type MountOptions, mountCombatView } from './combat-view-testing';
import { NpcCard } from './npc-card/npc-card';
import { off, slot, spell } from './npc-card/npc-spells-testing';
import { RevivifySheet } from './revivify-sheet/revivify-sheet';

// The card's spell rows open the cast flow with the NPC on turn as the caster (#1586).

const cultist = combatant({
  id: 'g',
  label: 'Fanático do culto',
  kind: CombatantKind.NPC,
  characterId: 'npc-c',
  placed: false,
} as never);
const toren = combatant({
  id: 't',
  label: 'Toren',
  kind: CombatantKind.PLAYER,
  side: CombatantSide.PARTY,
  characterId: 'toren-c',
  placed: false,
} as never);

const enc = (mapped = false) =>
  encounter({
    mode: mapped ? EncounterMode.UNSPECIFIED : EncounterMode.THEATRE,
    mapId: mapped ? 'map' : '',
    gridColumns: mapped ? 20 : 0,
    gridRows: mapped ? 14 : 0,
    currentCombatantId: 'g',
    combatants: [cultist, toren],
  } as never);

const holdPerson = spell('spell:hold-person', 'Imobilizar Pessoa', 2, { concentration: true });
const holdTargets = { spellKey: 'spell:hold-person', targets: [{ combatantId: 't' }] };

async function mount(
  spells: unknown[],
  spellTargets: unknown[] = [],
  extra: Partial<MountOptions> = {},
  mapped = false,
) {
  const mapState = new MapState(async () => ({}) as never);
  mapState.map.set(
    create(MapSchema, { id: 'map', image: { url: '/m.png', width: 1000, height: 700 } }),
  );
  const m = mountCombatView({
    enc: enc(mapped),
    master: true,
    turnOptions: (id) =>
      id === 'g'
        ? create(GetTurnOptionsResponseSchema, {
            options: { spells },
            spellTargets,
            npcSpellSlots: [slot(1, 2, 4), slot(2, 0, 3), slot(3, 1, 1)],
            npcSpellAttackBonus: 5,
          } as never)
        : undefined,
    ...(mapped ? { mapState } : {}),
    ...extra,
  });
  await settle(m.fixture, 3);
  return m;
}
type Mounted = Awaited<ReturnType<typeof mount>>;
const card = (m: Mounted) => m.fixture.debugElement.query(By.directive(NpcCard));
const tap = async (m: Mounted, ref: string) => {
  (card(m).componentInstance as NpcCard).castSpell.emit(ref);
  await settle(m.fixture, 3);
};

describe("CombatView sheets: casting from the NPC's card", () => {
  it('opens the cast sheet with the NPC as the caster, its slots and its attack bonus', async () => {
    const m = await mount([holdPerson], [holdTargets]);
    await tap(m, 'spell:hold-person');
    expect(m.opened).toHaveLength(1);
    expect(m.opened[0].component).toBe(CastSheet);
    expect(m.opened[0].config.data).toMatchObject({
      casterId: 'g',
      npcName: 'Fanático do culto',
      master: true,
      usage: [
        { level: 1, total: 4, used: 2 },
        { level: 2, total: 3, used: 3 },
        { level: 3, total: 1, used: 0 },
      ],
      pact: null,
      attackBonus: 5,
      targets: { spellKey: 'spell:hold-person' },
    });
  });

  it('gives focus back to the spell’s row when the sheet closes', async () => {
    const m = await mount([holdPerson], [holdTargets]);
    const npc = card(m).componentInstance as NpcCard;
    const focus = vi.spyOn(npc, 'focusSpell');
    await tap(m, 'spell:hold-person');
    m.opened[0].close(true);
    expect(focus).toHaveBeenCalledWith('spell:hold-person');
  });

  it('keeps the targets of a spell only the turn’s economy turns off', async () => {
    const used = { ...holdPerson, ...off(DisabledReasonCode.ACTION_USED) };
    const m = await mount([used], [holdTargets]);
    await tap(m, 'spell:hold-person');
    expect(m.opened[0].config.data).toMatchObject({ targets: { spellKey: 'spell:hold-person' } });
  });

  it('opens the area picker for an area spell on a map, with the gavel too', async () => {
    const fireball = spell('spell:fireball', 'Bola de Fogo', 3, {
      ...off(DisabledReasonCode.ACTION_USED),
    });
    const targets = { spellKey: 'spell:fireball', placement: AreaPlacement.POINT };
    const m = await mount([fireball], [targets], {}, true);
    await tap(m, 'spell:fireball');
    expect(m.opened[0].component).toBe(MasterAreaCast);
    expect(m.opened[0].config.data).toMatchObject({
      slot: { level: 3, pact: false },
      slotRows: [{ level: 3, total: 1 }],
    });
  });

  it('opens the area picker for a spell whose area stays around the NPC too', async () => {
    const guardians = spell('spell:spirit-guardians', 'Guardiões Espirituais', 3, {
      concentration: true,
    });
    const targets = {
      spellKey: 'spell:spirit-guardians',
      placement: AreaPlacement.CASTER,
      keepsArea: true,
    };
    const m = await mount([guardians], [targets], {}, true);
    await tap(m, 'spell:spirit-guardians');
    expect(m.opened[0].component).toBe(MasterAreaCast);
  });

  it('opens the cast sheet for a single target spell on a map', async () => {
    const m = await mount([holdPerson], [holdTargets], {}, true);
    await tap(m, 'spell:hold-person');
    expect(m.opened[0].component).toBe(CastSheet);
  });

  it('opens the cast sheet for a summoning spell, asking nothing about creatures', async () => {
    const summonOptions = vi.fn();
    const animals = spell('spell:conjure-animals', 'Conjurar Animais', 3);
    const targets = { spellKey: 'spell:conjure-animals', targets: [{ combatantId: 't' }] };
    const m = await mount([animals], [targets], { creatures: { summonOptions } });
    await tap(m, 'spell:conjure-animals');
    expect(m.opened[0].component).toBe(CastSheet);
    expect(m.opened[0].config.data['targets']).toBeUndefined();
    expect(summonOptions).not.toHaveBeenCalled();
  });

  it('opens Revivificar with the NPC as the caster', async () => {
    const revivify = spell('spell:revivify', 'Revivificar', 3);
    const m = await mount([revivify]);
    await tap(m, 'spell:revivify');
    expect(m.opened[0].component).toBe(RevivifySheet);
    expect(m.opened[0].config.data).toMatchObject({
      casterName: 'Fanático do culto',
      combat: { casterId: 'g' },
      casterCharacterId: 'npc-c',
    });
  });

  it('takes the pact slots apart and falls back on the table for a spell with no slots listed', async () => {
    const hex = spell('spell:hex', 'Bruxaria', 1, { slots: [] });
    const pact = { ...slot(2, 1, 2), pact: true };
    const m = await mount([hex], [], {
      turnOptions: () =>
        create(GetTurnOptionsResponseSchema, {
          options: { spells: [hex] },
          npcSpellSlots: [slot(1, 2, 4), pact],
        } as never),
    });
    await tap(m, 'spell:hex');
    expect(m.opened[0].config.data).toMatchObject({
      usage: [{ level: 1, total: 4, used: 2 }],
      pact: { slotLevel: 2, total: 2, used: 1 },
      slots: [
        { level: 1, pact: false, free: 2 },
        { level: 2, pact: true, free: 1 },
      ],
    });
  });

  it('casts a granted spell through the grant, with the grant’s attack bonus', async () => {
    const grant = { sourceKey: 'feat:x', sourceNamePt: 'Dom', usesLeft: 1, attackBonus: 7 };
    const granted = spell('spell:bless', 'Bênção', 1, { slots: [], grant });
    const m = await mount([granted]);
    await tap(m, 'spell:bless#granted=feat:x');
    expect(m.opened[0].config.data).toMatchObject({
      casterId: 'g',
      grant: { sourceKey: 'feat:x', usesLeft: 1 },
      attackBonus: 7,
    });
  });

  it('opens the sheet from a tap on a stat block’s attack cantrip', async () => {
    const fireBolt = spell('spell:fire-bolt', 'Raio de Fogo', 0);
    const m = await mount([fireBolt], [], {});
    m.el.querySelector<HTMLButtonElement>('button[data-ref="spell:fire-bolt"]')!.click();
    await settle(m.fixture, 3);
    expect(m.opened[0].component).toBe(CastSheet);
    expect(m.opened[0].config.data).toMatchObject({
      casterId: 'g',
      spellKey: 'spell:fire-bolt',
      attackBonus: 5,
    });
  });

  it.each([
    ['the area picker', 'spell:fireball', true],
    ['Revivificar', 'spell:revivify', false],
  ])('gives focus back to the row when %s closes', async (_what, ref, mapped) => {
    const spells = [
      spell('spell:fireball', 'Bola de Fogo', 3),
      spell('spell:revivify', 'Revivificar', 3),
    ];
    const targets = [{ spellKey: 'spell:fireball', placement: AreaPlacement.POINT }];
    const m = await mount(spells, targets, {}, mapped);
    const focus = vi.spyOn(card(m).componentInstance as NpcCard, 'focusSpell');
    await tap(m, ref);
    m.opened[0].close(true);
    expect(focus).toHaveBeenCalledWith(ref);
  });

  it('leaves the master acting for a character with that character as the caster', async () => {
    const own = combatant({
      id: 't',
      label: 'Toren',
      kind: CombatantKind.PLAYER,
      characterId: 'toren-c',
      mine: true,
      placed: false,
    } as never);
    const m = mountCombatView({
      enc: encounter({
        mode: EncounterMode.THEATRE,
        currentCombatantId: 't',
        combatants: [own, cultist],
      } as never),
      master: true,
      turnOptions: () =>
        create(GetTurnOptionsResponseSchema, { options: { spells: [holdPerson] } } as never),
    });
    m.view.actFor.set('t');
    await settle(m.fixture, 3);
    m.view.sheets.castSheet('spell:hold-person');
    expect(m.opened[0].config.data).toMatchObject({ casterId: 't', master: true });
    expect(m.opened[0].config.data['npcName']).toBeUndefined();
  });
});

/** A joint turn: the group's first is `current_combatant_id`, the card is of the NPC that still acts. */
describe("CombatView sheets: casting from the NPC's card in a joint turn", () => {
  const spells = [
    spell('spell:hold-person', 'Imobilizar Pessoa', 2),
    spell('spell:fireball', 'Bola de Fogo', 3),
    spell('spell:revivify', 'Revivificar', 3),
  ];
  const spellTargets = [
    holdTargets,
    { spellKey: 'spell:fireball', placement: AreaPlacement.POINT },
  ];
  const first = combatant({
    id: 'f',
    label: 'Cultista 1',
    kind: CombatantKind.NPC,
    characterId: 'f-c',
    placed: false,
    turnPartEnded: true,
  } as never);

  const groups = [
    { name: 'a player and an NPC', members: [toren, cultist] },
    { name: 'two NPCs, the first done', members: [first, cultist] },
  ];

  async function joint(members: (typeof toren)[], mapped: boolean) {
    return mount(
      [],
      [],
      {
        enc: encounter({
          ...enc(mapped),
          currentCombatantId: members[0].id,
          turnGroupIds: members.map((c) => c.id),
          combatants: members,
        } as never),
        turnOptions: (id) =>
          id === 'g'
            ? create(GetTurnOptionsResponseSchema, {
                options: { spells },
                spellTargets,
                npcSpellSlots: [slot(2, 1, 3), slot(3, 1, 1)],
              } as never)
            : undefined,
      },
      mapped,
    );
  }

  for (const { name, members } of groups) {
    it(`casts as the card's NPC with its name and slots: ${name}`, async () => {
      const m = await joint(members, false);
      await tap(m, 'spell:hold-person');
      expect(m.opened[0].config.data).toMatchObject({
        casterId: 'g',
        npcName: 'Fanático do culto',
        usage: [
          { level: 2, total: 3, used: 2 },
          { level: 3, total: 1, used: 0 },
        ],
      });
    });

    it(`places an area as the card's NPC: ${name}`, async () => {
      const m = await joint(members, true);
      await tap(m, 'spell:fireball');
      expect(m.opened[0].component).toBe(MasterAreaCast);
      expect(m.opened[0].config.data).toMatchObject({
        caster: { id: 'g' },
        slot: { level: 3, pact: false },
      });
    });

    it(`revives as the card's NPC: ${name}`, async () => {
      const m = await joint(members, false);
      await tap(m, 'spell:revivify');
      expect(m.opened[0].config.data).toMatchObject({
        casterName: 'Fanático do culto',
        casterCharacterId: 'npc-c',
        combat: { casterId: 'g' },
      });
    });

    it(`uses a creature's shaped action as the card's NPC: ${name}`, async () => {
      const m = await joint(members, true);
      (card(m).componentInstance as NpcCard).creatureArea.emit({
        action: { key: 'breath', name: 'Sopro', namePt: 'Sopro' },
        placement: AreaPlacement.POINT,
        done: () => undefined,
      } as never);
      await settle(m.fixture, 3);
      expect(m.opened[0].config.data).toMatchObject({ actor: { id: 'g' } });
    });
  }
});
