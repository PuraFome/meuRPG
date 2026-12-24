import { create, type MessageInitShape } from '@bufbuild/protobuf';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { By } from '@angular/platform-browser';
import { Code, ConnectError } from '@connectrpc/connect';

import {
  CombatantKind,
  CombatantState,
  EncounterBlockedReason,
  EncounterBlockedSchema,
  PreviewSpellZoneMoveResponseSchema,
  SpellZoneMovement,
  type PreviewSpellZoneMoveResponse,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { combatant, encounter, spellZone } from '../../../../core/combat/combat-testing';
import { CombatMap } from '../../../../shared/combat-map/combat-map';
import { settle } from '../../../../../test-settle';
import { ZoneMoveSheet, type ZoneMoveSheetData } from './zone-move-sheet';

const plain = (t: string | null | undefined) =>
  (t ?? '')
    .replace(/\u00a0/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();

const answer = (init: MessageInitShape<typeof PreviewSpellZoneMoveResponseSchema>) =>
  create(PreviewSpellZoneMoveResponseSchema, init);

const zone = spellZone({
  id: 'z1',
  spellKey: 'spell:flaming-sphere',
  spellNamePt: 'Esfera Flamejante',
  ownerCombatantId: 'brisa',
  ownerLabel: 'Brisa',
  origin: { col: 4, row: 4 },
  squares: [{ col: 4, row: 4 }],
  moveRangeFt: 30,
  movement: SpellZoneMovement.BONUS_ACTION,
  saveAbility: 'DEX',
  saveAbilityNamePt: 'Destreza',
});

const combatants = [
  combatant({ id: 'brisa', label: 'Brisa', kind: CombatantKind.PLAYER }),
  combatant({ id: 'bento', label: 'Bento', kind: CombatantKind.PLAYER }),
  combatant({ id: 'g2', label: 'Goblin 2', kind: CombatantKind.NPC, state: CombatantState.HURT }),
];

async function open(
  opts: {
    mover?: ZoneMoveSheetData['mover'];
    map?: boolean;
    preview?: (col: number) => Promise<PreviewSpellZoneMoveResponse>;
    move?: () => Promise<never>;
  } = {},
) {
  TestBed.resetTestingModule();
  const preview = vi.fn(
    async (_c: string, _e: string, _z: string, to: { col: number }, _by?: boolean) =>
      opts.preview ? opts.preview(to.col) : answer({ origin: { col: to.col, row: 4 } }),
  );
  const move = vi.fn(async (..._args: unknown[]) =>
    opts.move ? opts.move() : encounter({ id: 'enc', revision: 7 }),
  );
  const combat = signal(encounter({ combatants, zones: [zone], revision: 1 }));
  const data: ZoneMoveSheetData = {
    campaignId: 'c',
    encounterId: 'enc',
    zoneId: 'z1',
    mover: opts.mover ?? 'player',
    map:
      opts.map === false
        ? null
        : {
            image: { url: 'cave.png', width: 1200, height: 800 },
            mapName: 'A caverna',
            columns: 20,
            rows: 8,
            layers: null,
            fog: null,
          },
    state: {
      encounter: combat,
      apply: vi.fn(),
    } as never,
  };
  TestBed.configureTestingModule({
    providers: [
      {
        provide: CombatClient,
        useValue: fakeCombatClient({ moveSpellZone: move, previewSpellZoneMove: preview }),
      },
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close: vi.fn() } },
    ],
  });
  const fixture = TestBed.createComponent(ZoneMoveSheet);
  await settle(fixture);
  const el = fixture.nativeElement as HTMLElement;
  const confirm = () => el.querySelector<HTMLButtonElement>('.foot button')!;
  const off = () => confirm().getAttribute('aria-disabled') === 'true';
  const summary = () => plain(el.querySelector('app-move-summary')?.textContent);
  const status = () => plain(el.querySelector('.status[role="status"]')?.textContent);
  const alert = () => plain(el.querySelector('[role="alert"]')?.textContent);
  const pick = async (col: number) => {
    fixture.debugElement
      .query(By.directive(CombatMap))
      .triggerEventHandler('choose', { col, row: 4 });
    await settle(fixture);
  };
  const tap = async (i: number) => {
    el.querySelectorAll<HTMLInputElement>('.target input')[i].click();
    await settle(fixture);
  };
  const send = async () => {
    confirm().click();
    await settle(fixture);
  };
  const update = async (over: Parameters<typeof encounter>[0]) => {
    combat.set(encounter({ combatants, zones: [zone], ...over }));
    await settle(fixture);
  };
  return {
    fixture,
    el,
    preview,
    move,
    confirm,
    off,
    summary,
    status,
    alert,
    pick,
    tap,
    send,
    update,
  };
}

describe('ZoneMoveSheet for the sphere on a map', () => {
  it('has the summary region in the page before the first pick, empty, with the button off', async () => {
    const s = await open();
    expect(s.el.querySelector('app-move-summary [role="status"]')).not.toBeNull();
    expect(s.summary()).toBe('');
    expect(s.off()).toBe(true);
    expect(plain(s.confirm().textContent)).toBe('Mover a zona');
    expect(plain(s.el.querySelector('.frame__sub')?.textContent)).toBe(
      'Para onde? Até 9 m do ponto atual. Gasta a ação bônus de Brisa. As setas movem o quadrado.',
    );
  });

  it('asks the server at each pick and says the free square, then sends the picked square', async () => {
    const s = await open();
    await s.pick(8);
    expect(s.preview).toHaveBeenCalledWith('c', 'enc', 'z1', { col: 8, row: 4 }, false);
    expect(s.summary()).toContain('6 m · 4 quadrados');
    expect(s.summary()).toContain('Dentro do alcance, até 9 m.');
    await s.send();
    expect(s.move).toHaveBeenCalledWith('c', 'enc', 'z1', { col: 8, row: 4 });
  });

  it('keeps the button off until the answer comes', async () => {
    const s = await open({ preview: () => new Promise(() => undefined) });
    await s.pick(8);
    expect(s.off()).toBe(true);
    expect(s.summary()).toBe('');
    await s.send();
    expect(s.move).not.toHaveBeenCalled();
  });

  it('asks again when the combat changes, and says whom it now hits', async () => {
    let held = false;
    const s = await open({
      preview: async (col) =>
        held
          ? answer({ origin: { col: col - 1, row: 4 }, rammedId: 'bento' })
          : answer({ origin: { col, row: 4 } }),
    });
    await s.pick(8);
    expect(plain(s.confirm().textContent)).toBe('Mover a zona');
    held = true;
    await s.update({ revision: 2 });
    expect(s.preview).toHaveBeenCalledTimes(2);
    expect(plain(s.confirm().textContent)).toBe('Mover e bater');
    expect(s.summary()).toContain('Bento está nesse espaço.');
  });

  it('scrolls to a new summary, not at every update of the combat', async () => {
    const scroll = vi.fn();
    Element.prototype.scrollIntoView = scroll;
    const s = await open();
    await s.pick(8);
    expect(scroll).toHaveBeenCalledTimes(1);
    await s.update({});
    expect(scroll).toHaveBeenCalledTimes(1);
    Reflect.deleteProperty(Element.prototype, 'scrollIntoView');
  });

  it("says the server's refusal of the move with the sphere's words and keeps the pick", async () => {
    const s = await open({
      move: () =>
        Promise.reject(
          new ConnectError('far', Code.FailedPrecondition, undefined, [
            {
              desc: EncounterBlockedSchema,
              value: create(EncounterBlockedSchema, {
                reason: EncounterBlockedReason.TARGET_OUT_OF_REACH,
                missingFt: 5,
              }),
            },
          ]),
        ),
    });
    await s.pick(8);
    await s.send();
    expect(s.alert()).toContain('Longe demais: a esfera anda até 9 m do ponto atual.');
    expect(s.summary()).toContain('6 m · 4 quadrados');
  });

  it('asks nothing on the square it stands on, or past the range', async () => {
    const s = await open();
    await s.pick(4);
    await s.pick(19);
    expect(s.preview).not.toHaveBeenCalled();
    expect(s.off()).toBe(true);
    expect(s.summary()).toBe('');
    expect(s.alert()).toContain('Longe demais: a esfera anda até 9 m do ponto atual.');
  });

  it('rams: "Mover e bater", the save asked now and the ally warning inside the status', async () => {
    const s = await open({
      preview: async () => answer({ origin: { col: 7, row: 4 }, rammedId: 'bento' }),
    });
    await s.pick(8);
    expect(plain(s.confirm().textContent)).toBe('Mover e bater');
    expect(s.summary()).toContain('A esfera bate em Bento e para ao lado.');
    expect(s.summary()).toContain('Bento faz o teste de Destreza agora.');
    expect(plain(s.el.querySelector('[role="status"] app-area-notice')?.textContent)).toContain(
      'Bento está nesse espaço. A esfera atinge aliados também.',
    );
  });

  it("shows the server's sentence when the preview fails, keeps the pick and asks again", async () => {
    let calls = 0;
    const s = await open({
      preview: async (col) => {
        if (++calls === 1) {
          throw new ConnectError('gone', Code.NotFound);
        }
        return answer({ origin: { col, row: 4 } });
      },
    });
    await s.pick(8);
    expect(s.alert()).toContain('não existe mais');
    expect(s.off()).toBe(true);
    await s.pick(7);
    expect(s.alert()).toBe('');
    expect(s.off()).toBe(false);
  });

  it('asks with by_caster when the master acts for the caster, and without for his own move', async () => {
    const acting = await open({ mover: 'actFor' });
    await acting.pick(8);
    expect(acting.preview.mock.calls[0][4]).toBe(true);
    const own = await open({ mover: 'master' });
    await own.pick(8);
    expect(own.preview.mock.calls[0][4]).toBe(false);
    expect(own.summary()).not.toContain('alcance');
  });
});

describe('ZoneMoveSheet for the sphere without a map', () => {
  it('asks for one, with "Em ninguém" chosen at the start', async () => {
    const s = await open({ map: false });
    expect(plain(s.el.querySelector('.cap')?.textContent)).toBe(
      'A esfera bate em alguém? Escolha um.',
    );
    expect([...s.el.querySelectorAll('.target__name')].map((n) => plain(n.textContent))).toEqual([
      'Em ninguém',
      'Brisa (você)',
      'Bento',
      'Goblin 2',
    ]);
    expect(s.el.querySelector<HTMLInputElement>('.target input')!.checked).toBe(true);
    expect(s.status()).toBe('A esfera muda de lugar e não bate em ninguém.');
    expect(plain(s.confirm().textContent)).toBe('Mover a esfera');
    expect(plain(s.el.querySelector('.body')?.textContent)).toContain(
      'O mestre confere quem está perto da esfera.',
    );
    await s.send();
    expect(s.move).toHaveBeenCalledWith('c', 'enc', 'z1', { rammedId: '' });
    expect(s.preview).not.toHaveBeenCalled();
  });

  it('draws nobody as a dashed ring and goes back to it when the one chosen leaves', async () => {
    const s = await open({ map: false });
    expect(plain(s.el.querySelector('.target .nobody')?.textContent)).toBe('–');
    await s.tap(3);
    await s.update({ combatants: combatants.slice(0, 2) });
    expect(s.status()).toBe('A esfera muda de lugar e não bate em ninguém.');
    await s.send();
    expect(s.move).toHaveBeenCalledWith('c', 'enc', 'z1', { rammedId: '' });
  });

  it('rams the one chosen', async () => {
    const s = await open({ map: false });
    await s.tap(3);
    expect(s.status()).toBe(
      'A esfera bate em Goblin 2 e para ao lado. Goblin 2 faz o teste de Destreza agora.',
    );
    expect(plain(s.confirm().textContent)).toBe('Mover e bater');
    await s.send();
    expect(s.move).toHaveBeenCalledWith('c', 'enc', 'z1', { rammedId: 'g2' });
  });
});
