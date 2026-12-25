import { create } from '@bufbuild/protobuf';
import { NO_ERRORS_SCHEMA } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, Router, convertToParamMap, provideRouter } from '@angular/router';
import { Code, ConnectError } from '@connectrpc/connect';
import { BehaviorSubject } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import {
  MapBlockedReason,
  MapBlockedSchema,
  MapSchema,
} from '../../../../gen/meurpg/maps/v1/maps_pb';
import { AuthService } from '../../../core/auth/auth.service';
import { CampaignsService } from '../../../core/campaigns/campaigns.service';
import { CombatOnMap } from '../../../core/maps/combat-on-map';
import { MapsClient } from '../../../core/maps/maps-client';
import { OpenSessionLookup } from '../../../core/play/open-session';
import { fakeSession, stubAssign } from '../../../shared/leave-question/sign-out-testing';
import { MapPointKind } from '../../../../gen/meurpg/maps/v1/maps_pb';
import { DungeonsClient } from '../../../core/maps/dungeons-client';
import { FakeDungeonsClient, roomsResponse } from '../../../core/maps/dungeons-testing';
import { LightPresets } from '../../../core/maps/light-presets';
import { FakeMapsClient, mapPoint } from '../../../core/maps/maps-testing';
import { RosterClient } from '../../../core/maps/roster-client';
import { TrapPresets } from '../../../core/traps/trap-presets';
import { PHONE_QUERY } from '../../../shared/map-view/media-query';
import { nextTurn } from '../../../../test-settle';
import { MapManage } from '../map-manage/map-manage';
import { MapLiveClient } from './map-live';
import { MapPage } from './map-page';

describe('MapPage, "Apagar mapa"', () => {
  /** The refusal exactly as DeleteMap sends it: failed_precondition + MapBlocked detail. */
  function refusal(reason: MapBlockedReason): ConnectError {
    return new ConnectError('refused', Code.FailedPrecondition, undefined, [
      { desc: MapBlockedSchema, value: create(MapBlockedSchema, { reason }) },
    ]);
  }

  async function deleteMessage(reason: MapBlockedReason): Promise<string> {
    const api = { delete: vi.fn().mockRejectedValue(refusal(reason)), get: vi.fn() };
    TestBed.configureTestingModule({
      providers: [
        { provide: MapsClient, useValue: api },
        { provide: CampaignsService, useValue: {} },
        { provide: CombatOnMap, useValue: {} },
        { provide: OpenSessionLookup, useValue: {} },
        { provide: MapLiveClient, useValue: {} },
        { provide: Router, useValue: { navigate: vi.fn() } },
        {
          provide: ActivatedRoute,
          useValue: {
            paramMap: new BehaviorSubject(convertToParamMap({})),
            queryParamMap: new BehaviorSubject(convertToParamMap({})),
          },
        },
      ],
    });
    const page = TestBed.createComponent(MapPage).componentInstance as unknown as {
      state: { setMap(m: unknown): void };
      campaignId: { set(v: string): void };
      deleteMap: () => Promise<void>;
    };
    page.campaignId.set('c1');
    page.state.setMap(create(MapSchema, { id: 'm1', name: 'Cripta' }));
    try {
      await page.deleteMap();
    } catch (e) {
      return (e as Error).message;
    }
    return '';
  }

  for (const [name, reason, words] of [
    ['COMBAT_RUNNING', MapBlockedReason.COMBAT_RUNNING, 'Há um combate neste mapa'],
    ['TREASURE_CONVERTED', MapBlockedReason.TREASURE_CONVERTED, 'virou XP'],
    ['TREASURE_FOUND', MapBlockedReason.TREASURE_FOUND, 'Desmarque-o antes de apagar o mapa'],
  ] as const) {
    it(`says why a refusal for ${name} cannot be done, not that the server is unreachable`, async () => {
      const message = await deleteMessage(reason);
      expect(message).toContain(words);
      expect(message).not.toMatch(/falar com o servidor/);
    });
  }
});

describe('MapPage, leaving (#1641)', () => {
  let location: ReturnType<typeof stubAssign>;
  beforeEach(() => (location = stubAssign()));
  afterEach(() => location.restore());

  for (const [button, leave] of [
    ['Continuar editando', false],
    ['Sair e descartar', true],
  ] as const) {
    it(`asks its "may I go?" before "Sair": "${button}"`, async () => {
      const session = fakeSession();
      TestBed.configureTestingModule({
        providers: [
          session.provider,
          { provide: MapsClient, useValue: {} },
          { provide: CampaignsService, useValue: {} },
          { provide: CombatOnMap, useValue: {} },
          { provide: OpenSessionLookup, useValue: {} },
          { provide: MapLiveClient, useValue: {} },
          { provide: Router, useValue: {} },
          {
            provide: ActivatedRoute,
            useValue: {
              paramMap: new BehaviorSubject(convertToParamMap({})),
              queryParamMap: new BehaviorSubject(convertToParamMap({})),
            },
          },
        ],
      });
      const auth = TestBed.inject(AuthService);
      await auth.refresh();
      const page = TestBed.createComponent(MapPage).componentInstance;
      const ask = vi.spyOn(page, 'confirmLeave').mockResolvedValue(leave);
      await auth.signOut();
      expect(ask).toHaveBeenCalledTimes(1);
      expect(session.calls.includes('SignOut')).toBe(leave);
    });
  }
});

describe('MapPage, the name typed in "Renomear" on a phone (#1641)', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('asks before leaving', async () => {
    const none = () => undefined;
    vi.stubGlobal('matchMedia', (query: string) => ({
      matches: query.includes('max-width'),
      media: query,
      addListener: none,
      removeListener: none,
      addEventListener: none,
      removeEventListener: none,
    }));
    TestBed.configureTestingModule({
      providers: [
        fakeSession().provider,
        { provide: MapsClient, useValue: {} },
        { provide: CampaignsService, useValue: {} },
        { provide: CombatOnMap, useValue: {} },
        { provide: OpenSessionLookup, useValue: {} },
        { provide: MapLiveClient, useValue: {} },
        { provide: Router, useValue: {} },
        {
          provide: ActivatedRoute,
          useValue: {
            paramMap: new BehaviorSubject(convertToParamMap({})),
            queryParamMap: new BehaviorSubject(convertToParamMap({})),
          },
        },
      ],
    });
    // The head alone: the lists under it read the server.
    TestBed.overrideComponent(MapPage, {
      remove: { imports: [MapManage] },
      add: { schemas: [NO_ERRORS_SCHEMA] },
    });
    const fixture = TestBed.createComponent(MapPage);
    const page = fixture.componentInstance as unknown as {
      state: { setMap(m: unknown): void };
      campaignId: { set(v: string): void };
      phase: { set(v: string): void };
      isMaster: { set(v: boolean): void };
      confirmLeave(): boolean | Promise<boolean>;
    };
    page.campaignId.set('c1');
    page.state.setMap(create(MapSchema, { id: 'm1', name: 'Cripta' }));
    page.isMaster.set(true);
    page.phase.set('ready');
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    el.querySelector<HTMLButtonElement>('.title__rename')!.click();
    fixture.detectChanges();
    const field = el.querySelector('input')!;
    field.value = 'Cripta funda';
    field.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    void page.confirmLeave();
    fixture.detectChanges();
    expect(el.querySelector('app-leave-question')?.textContent).toContain(
      'O que você escreveu no nome do mapa ainda não foi salvo.',
    );
  });
});

describe('MapPage, the layout changed with something half filled (#1811)', () => {
  afterEach(() => vi.unstubAllGlobals());

  /** A page on a computer or a phone, which `turn` rotates; `lists` draws the phone's own panels too. */
  async function open(phone: boolean, lists = false, revealed = false) {
    let isPhone = phone;
    const listeners = new Set<(e: { matches: boolean }) => void>();
    const none = () => undefined;
    vi.stubGlobal('matchMedia', (query: string) => ({
      get matches() {
        return query === PHONE_QUERY && isPhone;
      },
      media: query,
      addListener: none,
      removeListener: none,
      removeEventListener: none,
      addEventListener: (_: string, listener: (e: { matches: boolean }) => void) => {
        if (query === PHONE_QUERY) {
          listeners.add(listener);
        }
      },
    }));
    const api = new FakeMapsClient();
    const dungeons = new FakeDungeonsClient();
    dungeons.roomsAnswer = roomsResponse();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        fakeSession().provider,
        { provide: MapsClient, useValue: api },
        { provide: DungeonsClient, useValue: dungeons },
        { provide: RosterClient, useValue: { list: () => Promise.resolve([]) } },
        { provide: LightPresets, useValue: { list: () => Promise.resolve([]) } },
        {
          provide: TrapPresets,
          useValue: { list: () => Promise.resolve({ presets: [], severities: [] }) },
        },
        { provide: CampaignsService, useValue: {} },
        { provide: CombatOnMap, useValue: {} },
        { provide: OpenSessionLookup, useValue: {} },
        { provide: MapLiveClient, useValue: {} },
        {
          provide: ActivatedRoute,
          useValue: {
            paramMap: new BehaviorSubject(convertToParamMap({})),
            queryParamMap: new BehaviorSubject(convertToParamMap({})),
          },
        },
      ],
    });
    if (!lists) {
      TestBed.overrideComponent(MapPage, {
        remove: { imports: [MapManage] },
        add: { schemas: [NO_ERRORS_SCHEMA] },
      });
    }
    const fixture = TestBed.createComponent(MapPage);
    const page = fixture.componentInstance as unknown as {
      state: { setMap(m: unknown): void; upsertPoint(p: unknown): void };
      campaignId: { set(v: string): void };
      phase: { set(v: string): void };
      isMaster: { set(v: boolean): void };
      confirmLeave(): boolean | Promise<boolean>;
    };
    page.campaignId.set('c1');
    page.state.setMap(create(MapSchema, { id: 'm1', name: 'Cripta' }));
    const tavern = { mapId: 'm1', kind: MapPointKind.SCENE, revealed };
    page.state.upsertPoint(mapPoint('p1', 'Taverna', tavern));
    page.state.upsertPoint(mapPoint('p2', 'Poço', { mapId: 'm1', kind: MapPointKind.SCENE }));
    page.isMaster.set(true);
    page.phase.set('ready');
    const el = fixture.nativeElement as HTMLElement;
    const settle = async () => {
      for (let i = 0; i < 3; i++) {
        fixture.detectChanges();
        await nextTurn();
        await fixture.whenStable();
      }
    };
    await settle();
    const turn = async (toPhone: boolean) => {
      isPhone = toPhone;
      listeners.forEach((l) => l({ matches: toPhone }));
      await settle();
    };
    const type = async (selector: string, value: string) => {
      const field = el.querySelector<HTMLInputElement>(selector)!;
      field.value = value;
      field.dispatchEvent(new Event('input'));
      await settle();
    };
    const press = async (name: string) => {
      Array.from(el.querySelectorAll<HTMLElement>('button'))
        .find((b) => b.textContent?.trim().endsWith(name))!
        .click();
      await settle();
    };
    const question = () => el.querySelector('app-leave-question')?.textContent ?? '';
    return { page, el, api, settle, turn, type, press, question };
  }

  async function halfClue(view: Awaited<ReturnType<typeof open>>) {
    Array.from(view.el.querySelectorAll<HTMLElement>('button.pl__row'))
      .find((r) => r.textContent?.includes('Taverna'))!
      .click();
    await view.settle();
    await view.press('Adicionar pista');
    await view.type('app-clue-form textarea', 'Uma moeda de prata');
  }

  for (const [button, goes] of [
    ['Continuar editando', false],
    ['Sair e descartar', true],
  ] as const) {
    it(`keeps the question open from a computer to a phone: "${button}"`, async () => {
      const view = await open(false);
      await halfClue(view);
      let answer: boolean | undefined;
      void Promise.resolve(view.page.confirmLeave()).then((go) => (answer = go));
      await view.settle();
      await view.turn(true);
      expect(view.question()).toContain('O que você escreveu em Taverna ainda não foi salvo.');
      expect(answer).toBeUndefined();
      await view.press(button);
      expect(answer).toBe(goes);
    });

    it(`keeps the question open from a phone to a computer: "${button}"`, async () => {
      const view = await open(true);
      await view.press('Renomear');
      await view.type('input', 'Cripta funda');
      let answer: boolean | undefined;
      void Promise.resolve(view.page.confirmLeave()).then((go) => (answer = go));
      await view.settle();
      await view.turn(false);
      expect(view.question()).toContain('O que você escreveu no nome do mapa ainda não foi salvo.');
      expect(answer).toBeUndefined();
      await view.press(button);
      expect(answer).toBe(goes);
    });
  }

  for (const [button, revealed] of [
    ['Revelar aos jogadores Taverna', false],
    ['Esconder Taverna', true],
  ] as const) {
    it(`takes "${button}" made on the phone into the point open on the computer`, async () => {
      const view = await open(false, true, revealed);
      Array.from(view.el.querySelectorAll<HTMLElement>('button.pl__row'))
        .find((r) => r.textContent?.includes('Taverna'))!
        .click();
      await view.settle();
      await view.turn(true);
      view.api.setPointRevealed = () =>
        Promise.resolve(
          mapPoint('p1', 'Taverna', {
            mapId: 'm1',
            kind: MapPointKind.SCENE,
            revealed: !revealed,
          }),
        );
      view.el.querySelector<HTMLButtonElement>(`[aria-label="${button}"]`)!.click();
      await view.settle();
      await view.turn(false);
      let left: boolean | undefined;
      void Promise.resolve(view.page.confirmLeave()).then((go) => (left = go));
      await view.settle();
      expect(left).toBe(true);
      const save = Array.from(view.el.querySelectorAll('button')).find(
        (b) => b.textContent?.trim() === 'Salvar ponto',
      )!;
      expect(save.disabled).toBe(true);
      const switches = view.el.querySelectorAll('app-point-panel [role="switch"]');
      expect(switches[switches.length - 1].getAttribute('aria-checked')).toBe(String(!revealed));
    });
  }

  for (const mode of ['Pontos', 'Pintar']) {
    it(`gives an id to one element only with both layouts on "${mode}"`, async () => {
      const view = await open(false, true);
      view.page.state.setMap(
        create(MapSchema, {
          id: 'm1',
          name: 'Cripta',
          gridColumns: 24,
          gridRows: 16,
          generatedDungeon: true,
        }),
      );
      await view.settle();
      Array.from(view.el.querySelectorAll<HTMLElement>('[role="radio"]'))
        .find((r) => r.textContent?.trim().endsWith(mode))!
        .click();
      await view.turn(true);
      const ids = Array.from(view.el.querySelectorAll('[id]'), (e) => e.id);
      expect(ids.filter((id, i) => ids.indexOf(id) !== i)).toEqual([]);
    });
  }

  it('keeps the question in the panel across two turns', async () => {
    const view = await open(false);
    await halfClue(view);
    Array.from(view.el.querySelectorAll<HTMLElement>('[role="radio"]'))
      .find((r) => r.textContent?.trim().endsWith('Pintar'))!
      .click();
    await view.settle();
    await view.turn(true);
    await view.turn(false);
    expect(view.el.querySelector('app-map-ask')?.textContent).toContain(
      'O que você escreveu em “Nova pista” ainda não foi salvo.',
    );
    expect(view.question().trim()).toBe('');
  });

  it('turned twice, keeps what was typed and asks nothing', async () => {
    const view = await open(false);
    await halfClue(view);
    await view.turn(true);
    expect(view.question().trim()).toBe('');
    await view.turn(false);
    expect(view.el.querySelector<HTMLTextAreaElement>('app-clue-form textarea')!.value).toBe(
      'Uma moeda de prata',
    );
    expect(view.question().trim()).toBe('');
  });

  it('is not left without a question by the phone layout', async () => {
    const view = await open(false);
    await halfClue(view);
    await view.turn(true);
    void view.page.confirmLeave();
    await view.settle();
    expect(view.question()).toContain('O que você escreveu em Taverna ainda não foi salvo.');
  });
});
