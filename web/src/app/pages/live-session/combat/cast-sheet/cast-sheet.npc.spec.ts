import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { create } from '@bufbuild/protobuf';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  CombatantKind,
  SpellCastSchema,
  SpellTargetsSchema,
  TargetInReachSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import {
  ActionEconomy,
  SpellAttackType,
  SpellDetailsSchema,
} from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { SpellCatalog } from '../../../../core/combat/spell-catalog';
import { nextTurn, settle } from '../../../../../test-settle';
import { CastSheet, type CastSheetData } from './cast-sheet';

/** The cast sheet with an NPC as the caster (#1586), and the same sheet for a player, which reads as it did. */
describe('CastSheet: an NPC casts', () => {
  const combatants = [
    combatant({
      id: 'g',
      label: 'Fanático do culto',
      kind: CombatantKind.NPC,
      concentrationSpell: 'spell:shield-of-faith',
      concentrationSpellNamePt: 'Escudo da Fé',
    } as never),
    combatant({ id: 't', label: 'Toren', kind: CombatantKind.PLAYER } as never),
    combatant({ id: 'c', label: 'Cultista 2', kind: CombatantKind.NPC, hidden: true } as never),
  ];
  const targets = (rows: string[]) =>
    create(SpellTargetsSchema, {
      spellKey: 'spell:hold-person',
      maxTargets: 1,
      targets: rows.map((id) =>
        create(TargetInReachSchema, {
          combatantId: id,
          label: combatants.find((c) => c.id === id)!.label,
        }),
      ),
    });

  async function open(over: Record<string, unknown> = {}, details: object = {}, castSpell = vi.fn()) {
    TestBed.resetTestingModule();
    const data = {
      campaignId: 'c',
      encounterId: 'enc',
      casterId: 'g',
      npcName: 'Fanático do culto',
      round: 3,
      spellKey: 'spell:hold-person',
      name: 'Imobilizar Pessoa',
      level: 2,
      concentration: true,
      cantripDice: '',
      economy: ActionEconomy.ACTION,
      slots: [{ level: 2, free: 2, pact: false }],
      usage: [
        { level: 2, total: 3, used: 1 },
        { level: 3, total: 1, used: 1 },
      ],
      pact: null,
      targets: targets(['t', 'c', 'g']),
      shieldFree: null,
      shieldName: '',
      attackBonus: 5,
      master: true,
      theatre: true,
      diceMode: DiceMode.PLAYERS_CHOOSE,
      preference: DicePreference.APP,
      state: { encounter: signal(encounter({ combatants })), apply: vi.fn() },
      ...over,
    } as unknown as CastSheetData;
    TestBed.configureTestingModule({
      providers: [
        { provide: CombatClient, useValue: fakeCombatClient({ castSpell }) },
        {
          provide: SpellCatalog,
          useValue: {
            details: () => Promise.resolve(create(SpellDetailsSchema, details as never)),
          },
        },
        { provide: MAT_DIALOG_DATA, useValue: data },
        { provide: MatDialogRef, useValue: { close: vi.fn() } },
      ],
    });
    const fixture = TestBed.createComponent(CastSheet);
    await settle(fixture);
    const el = fixture.nativeElement as HTMLElement;
    const text = () => el.textContent!.replace(/\s+/g, ' ');
    return { fixture, el, text, castSpell };
  }
  const player = { npcName: undefined, master: false };
  const press = async (s: Awaited<ReturnType<typeof open>>, words: string) => {
    const button = Array.from(s.el.querySelectorAll('button')).find((b) =>
      b.textContent?.includes(words),
    )!;
    button.click();
    await nextTurn();
    await settle(s.fixture);
  };
  const pick = async (s: Awaited<ReturnType<typeof open>>, i = 0) => {
    s.el.querySelectorAll<HTMLInputElement>('app-cast-targets input')[i].click();
    await settle(s.fixture);
  };

  it('puts the NPC first in bold, its own slots, and what the cast ends', async () => {
    const s = await open();
    expect(s.el.querySelector('.frame__sub b')?.textContent).toBe('Fanático do culto');
    expect(s.text()).toContain('2 livres de 3');
    expect(s.text()).toContain('Sem espaço livre');
    expect(s.text()).toContain('Imobilizar Pessoa encerra a concentração em Escudo da Fé.');
  });

  it('lists everybody the master sees, hidden ones tagged and the caster named', async () => {
    const s = await open();
    expect(s.text()).toContain('Escolha o alvo (você vê todos)');
    expect(s.text()).toContain('Escondido');
    expect(s.text()).toContain('quem conjura');
    expect(s.text()).toContain(
      'Você decide quem está ao alcance. Sem mapa, o app não mostra distância.',
    );
  });

  it('says the same as before to a player', async () => {
    const s = await open(player);
    expect(s.text()).toContain('Escolha o alvo (só quem você vê)');
    expect(s.text()).not.toContain('Escondido');
    expect(s.text()).not.toContain('quem conjura');
    expect(s.text()).not.toContain('Você decide quem está ao alcance');
    expect(s.el.querySelector('.frame__sub b')).toBeNull();
  });

  const cast = (concentrating: boolean) =>
    vi.fn().mockResolvedValue({
      encounter: encounter(),
      cast: create(SpellCastSchema, {
        spellKey: 'spell:hold-person',
        slot: { level: 2 },
        concentrating,
        targets: [{ combatantId: 't' }],
      }),
    });

  it('ends on the NPC’s own lines, "você resolve o efeito" and "Fechar"', async () => {
    const s = await open({}, {}, cast(true));
    await pick(s);
    await press(s, 'Conjurar Imobilizar Pessoa');
    expect(s.el.querySelector('h2')?.textContent).toContain('Imobilizar Pessoa conjurada');
    expect(s.text()).toContain('Fanático do culto · 2º nível');
    expect(s.text()).toContain('Fanático do culto está concentrado em Imobilizar Pessoa.');
    expect(s.text()).toContain('A ação do Fanático do culto foi usada.');
    expect(s.text()).toContain('A magia foi conjurada: você resolve o efeito.');
    expect(s.text()).not.toContain('Adicionar combatentes');
    expect(s.text()).toContain('Fechar');
    expect(s.text()).not.toContain('Voltar à sua vez');
  });

  it('adds where the creatures come from, for a summoning alone', async () => {
    const s = await open(
      { spellKey: 'spell:conjure-woodland-beings', targets: undefined, level: 0 },
      {},
      cast(false),
    );
    await press(s, 'Conjurar Imobilizar Pessoa');
    expect(s.text()).toContain('As criaturas entram por “Adicionar combatentes”.');
  });

  it('says the player’s words as before after a cast', async () => {
    const s = await open(player, {}, cast(true));
    await pick(s);
    await press(s, 'Conjurar Imobilizar Pessoa');
    expect(s.text()).toContain('Você conjurou Imobilizar Pessoa');
    expect(s.text()).toContain('Sua ação foi usada.');
    expect(s.text()).toContain('A magia foi conjurada: o mestre resolve o efeito.');
    expect(s.text()).toContain('Voltar à sua vez');
  });

  it('rolls the d20 of a stat block’s attack cantrip, with the NPC’s bonus', async () => {
    const s = await open(
      {
        spellKey: 'spell:fire-bolt',
        name: 'Raio de Fogo',
        level: 0,
        concentration: false,
        slots: [],
        cantripDice: '2d10',
        targets: targets(['t']),
      },
      { attackType: SpellAttackType.RANGED },
      cast(false),
    );
    await pick(s);
    await press(s, 'Conjurar e rolar no app');
    expect(s.castSpell).toHaveBeenCalledTimes(1);
  });
});
