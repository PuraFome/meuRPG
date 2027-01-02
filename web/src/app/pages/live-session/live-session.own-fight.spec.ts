import { signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter } from '@angular/router';
import { create } from '@bufbuild/protobuf';
import { BehaviorSubject } from 'rxjs';

import { OutsideCastStatus } from '../../../gen/meurpg/play/v1/casting_pb';
import {
  type Combatant,
  CombatantKind,
  type Encounter,
  EncounterStatus,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { LastingEffectSchema } from '../../../gen/meurpg/play/v1/lasting_effects_pb';
import { nextTurn } from '../../../test-settle';
import { AuthService } from '../../core/auth/auth.service';
import { CampaignsService } from '../../core/campaigns/campaigns.service';
import { CastingClient } from '../../core/casting/casting-client';
import { FakeCastingClient, outsideCast } from '../../core/casting/casting-testing';
import { CombatClient } from '../../core/combat/combat-client';
import { combatant, encounter } from '../../core/combat/combat-testing';
import { ContestClient } from '../../core/combat/contest-client';
import { FakeContestClient } from '../../core/combat/contest-testing';
import { ConversationClient } from '../../core/conversation/conversation-client';
import { QuietConversationApi } from '../../core/conversation/conversation-testing';
import { MapsClient } from '../../core/maps/maps-client';
import { FakeMapsClient } from '../../core/maps/maps-testing';
import { RosterClient } from '../../core/maps/roster-client';
import { LiveSessionSource } from '../../core/play/live-session.types';
import { SceneClient } from '../../core/play/scene-client';
import { FakeSceneClient } from '../../core/play/scene-testing';
import { LiveSession } from './live-session';
import { FakeLiveSessionSource } from './live-session-testing';

/** jsdom's own `matchMedia`, which a spec that takes its place puts back. */
const jsdomMatchMedia = window.matchMedia;

const plain = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();

/** Pensantus, the player's own combatant. */
const own = (over: Partial<Combatant> = {}) =>
  combatant({
    id: 'me',
    label: 'Pensantus',
    mine: true,
    kind: CombatantKind.PLAYER,
    characterId: 'pensantus',
    ...over,
  });

const holding = (over: Partial<Combatant> = {}) =>
  own({
    concentrating: true,
    concentrationSpell: 'spell:web',
    concentrationSpellNamePt: 'Teia',
    ...over,
  });

const creature = (id: string, label: string, over: Partial<Combatant> = {}) =>
  combatant({ id, label, ...over });

const goblins = (count: number) =>
  Array.from({ length: count }, (_, i) => creature(`g${i + 1}`, `Goblin ${i + 1}`));

const on = (count: number) => goblins(count).map((g) => g.id);

const running = (combatants: Combatant[], status = EncounterStatus.ACTIVE) =>
  encounter({ id: 'e1', status, combatants });

const outside = outsideCast({
  id: 'bless',
  spellNamePt: 'Bênção',
  casterId: 'pensantus',
  status: OutsideCastStatus.ACTIVE,
  concentrating: true,
});

describe('LiveSession: "Ficha" in a fight (#1921)', () => {
  let casting: FakeCastingClient;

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
    // A phone: in a fight "Ficha" is one of the session's tabs there.
    window.matchMedia = ((query: string) => ({
      matches: query.includes('max-width'),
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

  async function ficha(fight: Encounter) {
    vi.spyOn(TestBed.inject(CombatClient).turn, 'get').mockResolvedValue(fight);
    const fixture = TestBed.createComponent(LiveSession);
    await settle(fixture);
    const el = fixture.nativeElement as HTMLElement;
    const buttons = () => Array.from(el.querySelectorAll('button'), (b) => plain(b.textContent));
    const offers = (name: string) => buttons().some((b) => b.includes(name));
    return {
      line: () => plain(el.querySelector('.casting__status')?.textContent),
      casts: () => offers('Conjurar fora do combate'),
      dice: () => offers('Gastar dados de vida'),
    };
  }

  it.each([
    ['one target', [holding({ concentrationTargetIds: on(1) }), ...goblins(1)], ', em Goblin 1'],
    [
      'two targets',
      [holding({ concentrationTargetIds: on(2) }), ...goblins(2)],
      ', em Goblin 1 e Goblin 2',
    ],
    [
      'three targets',
      [holding({ concentrationTargetIds: on(3) }), ...goblins(3)],
      ', em Goblin 1, Goblin 2 e mais 1',
    ],
    [
      'five targets',
      [holding({ concentrationTargetIds: on(5) }), ...goblins(5)],
      ', em Goblin 1, Goblin 2 e mais 3',
    ],
    [
      'the caster and another',
      [holding({ concentrationTargetIds: ['me', 'g1'] }), ...goblins(1)],
      ', em Pensantus e Goblin 1',
    ],
    [
      'a list in another order than the combatants',
      [holding({ concentrationTargetIds: ['g2', 'g1'] }), ...goblins(2)],
      ', em Goblin 1 e Goblin 2',
    ],
    ['only the caster', [holding({ concentrationTargetIds: ['me'] })], ''],
    [
      'a creature the reader has no combatant for',
      [holding({ concentrationTargetIds: ['gone', 'g1'] }), ...goblins(1)],
      ', em Goblin 1',
    ],
    ['nobody under it', [holding(), ...goblins(1)], ''],
    [
      'an effect card without the list',
      [
        holding(),
        creature('g1', 'Goblin 1', {
          effects: [create(LastingEffectSchema, { casterId: 'me', concentration: true })],
        }),
      ],
      '',
    ],
  ])('says on whom the concentration of the fight is: %s', async (_, combatants, on) => {
    const page = await ficha(running(combatants));
    expect(page.line()).toBe(`Concentração: Teia${on}.`);
    expect(page.casts()).toBe(false);
    expect(page.dice()).toBe(false);
  });

  it('says none when the fight holds none', async () => {
    const page = await ficha(running([own()]));
    expect(page.line()).toBe('Concentração: nenhuma.');
    expect(page.casts()).toBe(false);
    expect(page.dice()).toBe(false);
  });

  // The fight takes over a concentration begun before it, and the cast reads as concentrating until the fight ends.
  it('says none once the concentration begun before the fight is lost in it', async () => {
    casting.active = [outside];
    const page = await ficha(running([own()]));
    expect(page.line()).toBe('Concentração: nenhuma.');
  });

  it("puts the fight's concentration before the one from outside", async () => {
    casting.active = [outside];
    const page = await ficha(running([holding()]));
    expect(page.line()).toBe('Concentração: Teia.');
  });

  it.each([
    ['a fight being set up', running([holding()], EncounterStatus.SETUP)],
    ['a fight the character is not in', running([combatant({ id: 'g1', label: 'Goblin 1' })])],
    ['a fight that ended', running([holding()], EncounterStatus.ENDED)],
  ])('is as between fights in %s', async (_, fight) => {
    const page = await ficha(fight);
    expect(page.line()).toBe('Nada sendo conjurado agora. Concentração: nenhuma.');
    expect(page.casts()).toBe(true);
    expect(page.dice()).toBe(true);
  });
});
