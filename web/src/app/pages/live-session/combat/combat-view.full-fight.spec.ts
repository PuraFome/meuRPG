import { afterEach, describe, expect, it, vi } from 'vitest';

import { CombatantKind, EncounterStatus } from '../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { mapMessage } from '../../../core/maps/map-builders-testing';
import { MapState } from '../../../core/maps/map-state';
import { stubFullscreen } from '../../../core/ui/fullscreen-testing';
import { PHONE_QUERY } from '../../../shared/map-view/media-query';
import { settle } from '../../../../test-settle';
import { type MountOptions, mountCombatView } from './combat-view-testing';

const WIDE = ['(min-width: 1024px)', '(min-width: 1280px)'];
const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

const aimOptions = {
  options: {
    attacks: [
      {
        attack: {
          key: 'a1',
          namePt: 'Clava',
          damage: '1d8',
          attackBonus: 4,
          rangeFt: 5,
          saveDc: 0,
        },
      },
    ],
  },
  attackTargets: [
    {
      attackKey: 'a1',
      targets: [
        { combatantId: 'p', label: 'Pensantus', distanceFt: 5 },
        { combatantId: 't', label: 'Toren', distanceFt: 5 },
      ],
    },
  ],
  pendingDamages: [],
} as never;

const running = (over: Record<string, unknown> = {}) =>
  encounter({
    mapId: 'm1',
    round: 2,
    currentCombatantId: 'g',
    gridColumns: 40,
    gridRows: 16,
    combatants: [
      combatant({ id: 'g', label: 'Ogro', initiative: 14, placed: true, col: 1, row: 1 }),
      combatant({
        id: 'p',
        label: 'Pensantus',
        kind: CombatantKind.PLAYER,
        characterId: 'pen-c',
        initiative: 12,
        placed: true,
        col: 3,
        row: 3,
      }),
    ],
    ...over,
  } as never);

let fs: ReturnType<typeof stubFullscreen> | undefined;
afterEach(() => {
  fs?.restore();
  fs = undefined;
  vi.restoreAllMocks();
  document.documentElement.style.overflow = '';
});

async function mount(
  matches: readonly string[] = WIDE,
  browser = true,
  extra: Partial<MountOptions> = {},
) {
  fs = stubFullscreen(browser);
  const scrollTo = vi.spyOn(window, 'scrollTo').mockImplementation(() => undefined);
  const mapState = new MapState(async () => ({}) as never);
  mapState.map.set(mapMessage('m1', 'Cripta', { gridColumns: 24, gridRows: 16 }));
  const mounted = mountCombatView({ enc: running(), master: true, matches, mapState, ...extra });
  fs.track(mounted.el);
  await settle(mounted.fixture);
  const { fixture, el } = mounted;
  const q = <T extends Element = HTMLElement>(s: string) => el.querySelector<T>(s);
  const button = (name: string) =>
    Array.from(el.querySelectorAll('button')).find((b) =>
      (b.getAttribute('aria-label') ?? plain(b.textContent)).includes(name),
    );
  const click = async (name: string) => {
    button(name)!.click();
    await settle(fixture);
  };
  /** "Ver mapa", and the browser answering it where it has full screen. */
  const open = async () => {
    await click('Ver mapa');
    if (browser) {
      fs!.enter(el);
      await settle(fixture);
    }
  };
  const leave = async () => {
    fs!.leave();
    await settle(fixture);
  };
  return { ...mounted, q, button, click, open, leave, scrollTo };
}

describe('CombatView, "Ver mapa" of the master', () => {
  it('asks full screen of the whole fight, errors included, and draws no second page', async () => {
    const m = await mount(WIDE, true, {
      enc: running({
        combatants: [...running().combatants, combatant({ id: 'u', label: 'Lobo', placed: false })],
      }),
      api: {
        place: () => {
          throw new Error('recusado');
        },
      },
    });
    await m.open();
    expect(fs!.request).toHaveBeenCalledTimes(1);
    expect(fs!.request.mock.contexts[0]).toBe(m.el);
    await m.click('Colocar Lobo');
    expect(plain(m.q('.mr-live[role="alert"]')!.textContent).length).toBeGreaterThan(5);
    expect(m.state.mapOpen()).toBe(false);
    expect(m.q('app-move-page')).toBeNull();
    expect(m.el.classList).toContain('full-fight');
    expect(m.el.classList).not.toContain('full-fight--cover');
    expect(m.button('Sair da tela cheia')!.getAttribute('aria-pressed')).toBe('true');
    await m.click('Sair da tela cheia');
    expect(fs!.exit).toHaveBeenCalled();
  });

  it('folds "Ordem" and gives back the fold and the scroll, however the mode ends', async () => {
    const m = await mount();
    vi.spyOn(window, 'scrollY', 'get').mockReturnValue(340);
    const card = m.q('app-combat-map-card');
    const map = m.q('app-combat-map');
    const turn = m.q('app-combat-master-turn');
    await m.open();
    expect(m.q('.tri--folded')).not.toBeNull();
    // Unfolded by hand while full, and folded again as it was before on the way out.
    await m.click('Abrir a ordem de iniciativa');
    expect(m.q('.tri--folded')).toBeNull();
    await m.leave();
    expect(m.q('.tri--folded')).toBeNull();
    expect(m.scrollTo).toHaveBeenLastCalledWith(0, 340);
    expect(m.el.classList).not.toContain('full-fight');
    expect(m.button('Ver mapa')!.getAttribute('aria-pressed')).toBe('false');
    await m.click('Recolher a ordem de iniciativa');
    await m.open();
    await m.click('Abrir a ordem de iniciativa');
    await m.leave();
    expect(m.q('.tri--folded')).not.toBeNull();
    expect(m.q('app-combat-map-card')).toBe(card);
    expect(m.q('app-combat-map')).toBe(map);
    expect(m.q('app-combat-master-turn')).toBe(turn);
  });

  it('keeps full through "Mover" and "Voltar"', async () => {
    const m = await mount();
    m.state.apply(running({ currentCombatantId: 'p', revision: 3 }));
    await settle(m.fixture);
    await m.open();
    m.view.actFor.set('p');
    m.state.moving.set(true);
    await settle(m.fixture);
    expect(m.q('app-move-page')).not.toBeNull();
    expect(m.el.classList).toContain('full-fight');
    m.state.moving.set(false);
    await settle(m.fixture);
    expect(m.q('app-move-page')).toBeNull();
    expect(m.el.classList).toContain('full-fight');
  });

  it('leaves when the combat ends', async () => {
    const m = await mount();
    await m.open();
    m.state.apply(running({ status: EncounterStatus.ENDED, revision: 9 }));
    await settle(m.fixture);
    expect(fs!.exit).toHaveBeenCalled();
  });

  it('without a browser full screen covers the window, sets the rest aside and puts it back', async () => {
    const m = await mount(WIDE, false);
    const other = document.body.appendChild(document.createElement('nav'));
    const was = document.body.appendChild(document.createElement('aside'));
    was.setAttribute('inert', '');
    const overlay = document.body.appendChild(document.createElement('div'));
    overlay.className = 'cdk-overlay-container';
    await m.open();
    expect(fs!.request).not.toHaveBeenCalled();
    expect(m.el.classList).toContain('full-fight--cover');
    expect(m.button('Sair da tela cheia')!.getAttribute('aria-pressed')).toBe('true');
    expect(other.hasAttribute('inert')).toBe(true);
    expect(overlay.hasAttribute('inert')).toBe(false);
    expect(m.el.closest('[inert]')).toBeNull();
    expect(document.documentElement.style.overflow).toBe('hidden');
    await m.click('Sair da tela cheia');
    expect(m.el.classList).not.toContain('full-fight');
    expect(other.hasAttribute('inert')).toBe(false);
    expect(was.hasAttribute('inert')).toBe(true);
    expect(document.documentElement.style.overflow).toBe('');
    await m.open();
    m.fixture.destroy();
    expect(other.hasAttribute('inert')).toBe(false);
    expect(document.documentElement.style.overflow).toBe('');
    for (const node of [other, was, overlay]) {
      node.remove();
    }
  });
});

describe('CombatView, "Ver mapa" of the master under 1024 px', () => {
  const PHONE = [PHONE_QUERY];

  it('draws the turn over the map and "Turno" under it, with no tabs', async () => {
    const m = await mount(PHONE);
    await m.click('Ordem');
    await m.click('Mapa');
    const turn = m.q('app-combat-master-turn');
    await m.open();
    const head = m.q('.phone__head')!;
    expect(plain(head.querySelector('b')!.textContent)).toBe('Vez do Ogro');
    expect(plain(head.textContent)).toContain('Rodada 2 · em seguida: Pensantus');
    expect(head.querySelector('app-combatant-token')).not.toBeNull();
    expect(m.q('[role="tablist"][aria-label="Combate"]')).toBeNull();
    expect(m.q('#ptab-panel-turn')!.hidden).toBe(false);
    expect(m.q('#ptab-panel-map')!.hidden).toBe(false);
    expect(m.q('#ptab-panel-order')!.hidden).toBe(true);
    expect(m.q('.phone > [role="tabpanel"]')).toBeNull();
    expect(m.q('#ptab-panel-turn')!.getAttribute('aria-labelledby')).toBeNull();
    // The whole map with the zoom's steps and the switches in the row under it.
    expect(m.q('app-area-window [aria-label="Zoom do mapa"]')).not.toBeNull();
    expect(plain(m.q('.below__legend')!.textContent)).toContain('Movimento forçado');
    expect(m.q('app-combat-map-card .card--split')).not.toBeNull();
    expect(m.q('app-map-layers-legend')).toBeNull();
    expect(m.q('.card__preview')).toBeNull();
    expect(m.button('Ver mapa')).toBeUndefined();
    expect(m.q('app-combat-master-turn')).toBe(turn);
    await m.click('Fechar o mapa');
    await m.leave();
    expect(m.q('[role="tabpanel"]#ptab-panel-map')!.hidden).toBe(false);
    expect(m.q('#ptab-panel-turn')!.hidden).toBe(true);
    expect(m.q('app-area-window [aria-label="Zoom do mapa"]')).toBeNull();
    expect(m.q('app-combat-master-turn')).toBe(turn);
  });

  it('leaves the focus on "Fechar o mapa" after the last "Colocar", with no tab or order on screen', async () => {
    const [ogre, hero] = running().combatants;
    let enc = running({ combatants: [{ ...ogre, placed: false }, hero] });
    const place = () => (enc = { ...enc, revision: enc.revision + 1, combatants: [ogre, hero] });
    const m = await mount(PHONE, false, { enc, api: { place, get: () => enc } });
    await m.click('Mapa');
    await m.open();
    m.button('Colocar Ogro')!.focus();
    await m.click('Colocar Ogro');
    expect(m.button('Colocar Ogro')).toBeUndefined();
    expect(document.activeElement).toBe(m.button('Fechar o mapa'));
  });
});

describe('CombatView, "Ver mapa" of the master: around the full fight', () => {
  const PHONE = [PHONE_QUERY];
  const nodes: Element[] = [];
  const add = (tag: string, parent: Element = document.body) => {
    const node = parent.appendChild(document.createElement(tag));
    nodes.push(node);
    return node;
  };
  afterEach(() => {
    nodes.splice(0).forEach((node) => node.remove());
  });

  it('sets aside what the page adds behind the cover, and gives it back', async () => {
    const m = await mount(PHONE, false);
    await m.click('Mapa');
    await m.open();
    const nav = add('nav');
    const beside = add('header', m.el.parentElement!);
    const overlay = add('div');
    overlay.className = 'cdk-overlay-container';
    await settle(m.fixture);
    expect(nav.hasAttribute('inert')).toBe(true);
    expect(beside.hasAttribute('inert')).toBe(true);
    expect(overlay.hasAttribute('inert')).toBe(false);
    await m.click('Fechar o mapa');
    expect(nav.hasAttribute('inert')).toBe(false);
    expect(beside.hasAttribute('inert')).toBe(false);
    const later = add('nav');
    await settle(m.fixture);
    expect(later.hasAttribute('inert')).toBe(false);
  });

  it('under 1024 px gives the focus to "Fechar o mapa", and back to "Ver mapa"', async () => {
    for (const browser of [true, false]) {
      const m = await mount(PHONE, browser);
      await m.click('Mapa');
      m.button('Ver mapa')!.focus();
      await m.open();
      expect(document.activeElement).toBe(m.button('Fechar o mapa'));
      // The browser's Esc, or the button where the page covers the window.
      if (browser) {
        await m.leave();
      } else {
        await m.click('Fechar o mapa');
      }
      expect(m.button('Ver mapa')).toBeDefined();
      expect(document.activeElement).toBe(m.button('Ver mapa'));
      fs!.restore();
    }
  });

  it('from 1024 px leaves the focus on the button', async () => {
    const m = await mount();
    const button = m.button('Ver mapa')!;
    button.focus();
    await m.open();
    await m.leave();
    expect(document.activeElement).toBe(button);
  });

  it('says a lost connection only while full, and leaves full when signed out', async () => {
    const m = await mount();
    const words = 'Reconectando… Não dá para rolar sem conexão.';
    m.fixture.componentRef.setInput('offline', words);
    await settle(m.fixture);
    expect(plain(m.el.textContent)).not.toContain(words);
    await m.open();
    expect(plain(m.q('app-combat-master-page > [role="status"]')!.textContent)).toContain(words);
    m.fixture.componentRef.setInput('offline', '');
    await settle(m.fixture);
    expect(plain(m.el.textContent)).not.toContain(words);
    m.fixture.componentRef.setInput('signedOut', true);
    await settle(m.fixture);
    expect(fs!.exit).toHaveBeenCalled();
  });

  it('keeps the tab and the focus when an answer would go to the order', async () => {
    const m = await mount(PHONE);
    await m.click('Mapa');
    await m.open();
    const focused = document.activeElement;
    m.view.focusOrder();
    await settle(m.fixture);
    expect(document.activeElement).toBe(focused);
    await m.leave();
    expect(m.q('#ptab-panel-map')!.hidden).toBe(false);
  });

  it('wears in the head the token of who is on turn', async () => {
    const m = await mount(PHONE);
    const who = (id: string, label: string, kind: CombatantKind) =>
      combatant({ id, label, kind, placed: true });
    const combatants = [
      who('g', 'Goblin 1', CombatantKind.NPC),
      who('n', 'Nanquim', CombatantKind.CREATURE),
    ];
    m.state.apply(running({ revision: 3, combatants }));
    await m.click('Mapa');
    await m.open();
    const token = () => m.q('.phone__head app-combatant-token')!;
    expect(plain(token().textContent)).toBe('G1');
    expect(token().className).toContain('tk--npc');
    m.state.apply(running({ revision: 4, combatants, currentCombatantId: 'n' }));
    await settle(m.fixture);
    expect(token().className).toContain('tk--creature');
    expect(token().className).not.toContain('tk--npc');
  });

  it('zooms no map outside "Ver mapa": the laptop, the setup and the player', async () => {
    const cases: [string[], Partial<MountOptions>][] = [
      [WIDE, {}],
      [WIDE, { enc: running({ status: EncounterStatus.SETUP }) }],
      [PHONE, { master: false }],
    ];
    for (const [matches, extra] of cases) {
      const m = await mount(matches, true, extra);
      expect(m.q('app-area-window app-combat-map')).not.toBeNull();
      expect(m.q('app-area-window [aria-label="Zoom do mapa"]')).toBeNull();
      fs!.restore();
    }
  });

  it('keeps the target picked in "Alvo"', async () => {
    const m = await mount(WIDE, true, { turnOptions: () => aimOptions });
    await settle(m.fixture, 3);
    m.q('.aim__field .mat-mdc-select-trigger')!.click();
    await settle(m.fixture);
    Array.from(document.querySelectorAll<HTMLElement>('mat-option'))
      .find((o) => o.textContent!.includes('Toren'))!
      .click();
    await settle(m.fixture);
    const picked = () => plain(m.q('.aim__field mat-select')!.textContent);
    expect(picked()).toContain('Toren');
    await m.open();
    await m.leave();
    expect(picked()).toContain('Toren');
  });

  it('in the cover puts all back when the combat ends, the scroll too', async () => {
    const m = await mount(PHONE, false);
    vi.spyOn(window, 'scrollY', 'get').mockReturnValue(210);
    const nav = add('nav');
    await m.click('Mapa');
    await m.open();
    m.state.apply(running({ status: EncounterStatus.ENDED, revision: 9 }));
    await settle(m.fixture);
    expect(m.el.classList).not.toContain('full-fight');
    expect(nav.hasAttribute('inert')).toBe(false);
    expect(document.documentElement.style.overflow).toBe('');
    expect(m.scrollTo).toHaveBeenLastCalledWith(0, 210);
  });

  it('stays full when the window crosses 1024 px', async () => {
    const m = await mount(WIDE, false);
    const nav = add('nav');
    await m.open();
    m.resize(PHONE);
    await settle(m.fixture);
    expect(m.q('.phone__head')).not.toBeNull();
    expect(m.el.classList).toContain('full-fight--cover');
    expect(nav.hasAttribute('inert')).toBe(true);
    m.resize(WIDE);
    await settle(m.fixture);
    expect(m.q('.phone__head')).toBeNull();
    expect(m.q('.tri--folded')).not.toBeNull();
    await m.click('Sair da tela cheia');
    expect(m.q('.tri--folded')).toBeNull();
    expect(nav.hasAttribute('inert')).toBe(false);
  });
});
