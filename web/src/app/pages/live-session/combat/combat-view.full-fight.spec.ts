import { afterEach, describe, expect, it, vi } from 'vitest';

import { CombatantKind, EncounterStatus } from '../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { mapMessage } from '../../../core/maps/map-builders-testing';
import { MapState } from '../../../core/maps/map-state';
import { stubFullscreen } from '../../../core/ui/fullscreen-testing';
import { PHONE_QUERY } from '../../../shared/map-view/media-query';
import { settle } from '../../../../test-settle';
import { mountCombatView } from './combat-view-testing';

const WIDE = ['(min-width: 1024px)', '(min-width: 1280px)'];
const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

const running = (over: Record<string, unknown> = {}) =>
  encounter({
    mapId: 'm1',
    round: 2,
    currentCombatantId: 'g',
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

async function mount(matches: readonly string[] = WIDE, browser = true) {
  fs = stubFullscreen(browser);
  const scrollTo = vi.spyOn(window, 'scrollTo').mockImplementation(() => undefined);
  const mapState = new MapState(async () => ({}) as never);
  mapState.map.set(mapMessage('m1', 'Cripta', { gridColumns: 24, gridRows: 16 }));
  const mounted = mountCombatView({ enc: running(), master: true, matches, mapState });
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
  const esc = async (target: Element = document.body, prevented = false) => {
    const event = new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true });
    if (prevented) {
      event.preventDefault();
    }
    target.dispatchEvent(event);
    await settle(fixture);
  };
  return { ...mounted, q, button, click, open, leave, esc, scrollTo };
}

describe('CombatView, "Ver mapa" of the master', () => {
  it('asks full screen of the whole fight, errors included, and draws no second page', async () => {
    const m = await mount();
    await m.open();
    expect(fs!.request).toHaveBeenCalledTimes(1);
    expect(m.el.querySelector('.mr-live[role="alert"]')).not.toBeNull();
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
    // Esc belongs to what is above: an open dialog, or whoever took the key.
    overlay.innerHTML = '<div role="dialog"></div>';
    await m.esc();
    overlay.innerHTML = '';
    await m.esc(document.body, true);
    m.el.dispatchEvent(new Event('pointerdown', { bubbles: true }));
    await m.esc();
    expect(m.el.classList).toContain('full-fight');
    m.el.dispatchEvent(new Event('pointerup', { bubbles: true }));
    await m.esc();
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
    const map = m.q('app-combat-map');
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
    expect(map).not.toBeNull();
  });
});
