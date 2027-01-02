import { signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter } from '@angular/router';
import { BehaviorSubject } from 'rxjs';

import { type Encounter, EncounterStatus } from '../../../gen/meurpg/play/v1/combat_pb';
import { nextTurn } from '../../../test-settle';
import { AuthService } from '../../core/auth/auth.service';
import { CampaignsService } from '../../core/campaigns/campaigns.service';
import { CastingClient } from '../../core/casting/casting-client';
import { FakeCastingClient } from '../../core/casting/casting-testing';
import { CombatClient } from '../../core/combat/combat-client';
import type { CombatState } from '../../core/combat/combat-state';
import { combatant, encounter } from '../../core/combat/combat-testing';
import { ContestClient } from '../../core/combat/contest-client';
import { FakeContestClient } from '../../core/combat/contest-testing';
import { ConversationClient } from '../../core/conversation/conversation-client';
import { QuietConversationApi } from '../../core/conversation/conversation-testing';
import { MapsClient } from '../../core/maps/maps-client';
import { FakeMapsClient } from '../../core/maps/maps-testing';
import { RosterClient } from '../../core/maps/roster-client';
import { type LiveSnapshotVm, LiveSessionSource } from '../../core/play/live-session.types';
import { pensantusVitals } from '../../core/play/live-testing';
import { SceneClient } from '../../core/play/scene-client';
import { FakeSceneClient } from '../../core/play/scene-testing';
import { LiveSession } from './live-session';
import { FakeLiveSessionSource } from './live-session-testing';

/** jsdom's own `matchMedia`, which a spec that takes its place puts back. */
const jsdomMatchMedia = window.matchMedia;

const plain = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();

const own = combatant({ id: 'me', label: 'Pensantus', mine: true, characterId: 'pensantus' });
const goblin = combatant({ id: 'g', label: 'Goblin 1' });
const running = (current: string) =>
  encounter({
    id: 'e1',
    status: EncounterStatus.ACTIVE,
    combatants: [own, goblin],
    currentCombatantId: current,
  });

/** The strip over "Conversa" and "Ficha" on the session page (#1920). */
describe('LiveSession: the strip of what waits', () => {
  let casting: FakeCastingClient;
  let width: 'phone' | 'desktop';

  beforeEach(async () => {
    casting = new FakeCastingClient();
    const contests = new FakeContestClient();
    contests.group = null;
    TestBed.configureTestingModule({
      imports: [LiveSession],
      providers: [
        provideRouter([]),
        { provide: LiveSessionSource, useClass: FakeLiveSessionSource },
        { provide: MapsClient, useClass: FakeMapsClient },
        { provide: CastingClient, useValue: casting },
        { provide: SceneClient, useValue: new FakeSceneClient() },
        { provide: ConversationClient, useValue: new QuietConversationApi() },
        { provide: ContestClient, useValue: contests.as() },
        { provide: RosterClient, useValue: { list: () => Promise.resolve([]) } },
        {
          provide: CampaignsService,
          useValue: { listMembers: () => Promise.resolve({ members: [] }) },
        },
        {
          provide: AuthService,
          useValue: { state: signal({ status: 'signed-in', user: { id: 'u' } }) },
        },
        {
          provide: ActivatedRoute,
          useValue: {
            paramMap: new BehaviorSubject(convertToParamMap({ id: 'mirathel' })),
            queryParamMap: new BehaviorSubject(convertToParamMap({})),
          },
        },
      ],
    });
    await TestBed.compileComponents();
    width = 'phone';
    window.matchMedia = ((query: string) => ({
      matches: width === 'phone' ? query.includes('max-width') : query.includes('min-width'),
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    })) as unknown as typeof window.matchMedia;
  });

  afterEach(() => {
    window.matchMedia = jsdomMatchMedia;
  });

  async function settle(fixture: ComponentFixture<LiveSession>): Promise<void> {
    fixture.detectChanges();
    for (let i = 0; i < 4; i++) {
      await fixture.whenStable();
      await nextTurn();
      fixture.detectChanges();
    }
  }

  async function page(fight: Encounter) {
    vi.spyOn(TestBed.inject(CombatClient).turn, 'get').mockResolvedValue(fight);
    const fixture = TestBed.createComponent(LiveSession);
    await settle(fixture);
    const inside = fixture.componentInstance as unknown as {
      combat: CombatState;
      slot: { choose(tab: string): void; tab(): string };
      state: { isMaster: () => boolean };
    };
    const el = fixture.nativeElement as HTMLElement;
    const strip = () => el.querySelector<HTMLElement>('app-table-strip app-waiting-strip');
    const open = async (tab: string) => {
      inside.slot.choose(tab);
      await settle(fixture);
    };
    return { fixture, inside, el, strip, open };
  }

  it('says the turn on "Ficha", and "Jogar" leads to the first tab', async () => {
    const p = await page(running('me'));
    expect(p.strip()).toBeNull();
    await p.open('sheet');
    expect(plain(p.strip()?.textContent)).toContain('Sua vez');
    const button = [...p.strip()!.querySelectorAll('button')].find(
      (b) => plain(b.textContent) === 'Jogar',
    )!;
    button.click();
    await settle(p.fixture);
    expect(p.inside.slot.tab()).toBe('scene');
    expect(p.strip()).toBeNull();
  });

  it('says a question before the turn, with "Responder"', async () => {
    const p = await page(running('me'));
    p.inside.combat.asked.set({ icon: 'shield', title: 'Você foi atingido', line: 'Usar Escudo?' });
    await p.open('sheet');
    const said = plain(p.strip()?.textContent);
    expect(said).toContain('Você foi atingido');
    expect(said).toContain('Usar Escudo?');
    expect(said).toContain('Responder');
    expect(said).not.toContain('Jogar');
  });

  it('says a hit off the turn, and nothing off the turn without one', async () => {
    const p = await page(running('g'));
    await p.open('sheet');
    expect(plain(p.strip()?.textContent)).toBe('');
    p.inside.combat.hurt.set({ id: 'h', text: 'O Goblin 1 acertou você: 5 de dano cortante.' });
    await settle(p.fixture);
    const said = plain(p.strip()?.textContent);
    expect(said).toContain('O Goblin 1 acertou você');
    expect(said).toContain('5 de dano cortante.');
    expect(said).toContain('Restam');
  });

  it('says the hit points of the beast after a hit on a druid in a Wild Shape form', async () => {
    const source = TestBed.inject(LiveSessionSource) as FakeLiveSessionSource;
    const snapshot = source.snapshot as LiveSnapshotVm;
    const wildShape = {
      beastKey: 'monster:brown-bear',
      beastNamePt: 'Urso-pardo',
      hitPointsCurrent: 24,
      hitPointsMax: 34,
    };
    source.snapshot = { ...snapshot, vitals: [pensantusVitals({ wildShape })] };
    const p = await page(running('g'));
    await p.open('sheet');
    p.inside.combat.hurt.set({ id: 'h', text: 'O Goblin 1 acertou você: 5 de dano cortante.' });
    await settle(p.fixture);
    expect(plain(p.strip()?.textContent)).toContain('Restam 24 de 34 PV.');
  });

  it('has no strip for the master', async () => {
    const source = TestBed.inject(LiveSessionSource) as FakeLiveSessionSource;
    source.campaign = { ...source.campaign, isMaster: true };
    const p = await page(running('me'));
    await p.open('sheet');
    expect(p.inside.state.isMaster()).toBe(true);
    expect(p.strip()).toBeNull();
  });

  it('does not count the chat as on screen from 1024px until the fight is read', async () => {
    width = 'desktop';
    vi.spyOn(TestBed.inject(CombatClient).turn, 'get').mockReturnValue(
      new Promise(() => undefined),
    );
    const fixture = TestBed.createComponent(LiveSession);
    await settle(fixture);
    const inside = fixture.componentInstance as unknown as { slot: { railShown(): boolean } };
    expect(inside.slot.railShown()).toBe(false);
  });

  it('has no strip from 1024px', async () => {
    width = 'desktop';
    const p = await page(running('me'));
    await p.open('sheet');
    expect(p.strip()).toBeNull();
  });
});
