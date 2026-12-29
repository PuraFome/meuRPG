// What an area did at the change of turn, told on the master's page (#1977).
import { ChangeDetectionStrategy, Component, TemplateRef, viewChild } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { create } from '@bufbuild/protobuf';
import { onTestFinished } from 'vitest';

import {
  CombatantKind,
  CombatLogEffectChange,
  CombatLogEntrySchema,
  CombatLogKind,
  type Encounter,
  EncounterMode,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { settle } from '../../../../test-settle';
import { mountCombatView } from './combat-view-testing';

@Component({
  template: '<ng-template #t><textarea aria-label="Mensagem"></textarea></ng-template>',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
class ChatHost {
  readonly template = viewChild.required<TemplateRef<unknown>>('t');
}

const skeleton = combatant({ id: 's2', label: 'Esqueleto 2', placed: false, hidden: true });
const goblin = combatant({ id: 'g', label: 'Goblin', placed: false });
const toren = combatant({
  id: 't',
  label: 'Toren',
  kind: CombatantKind.PLAYER,
  characterId: 'toren-c',
  mine: true,
} as never);

const turn = (who: string, round = 1, revision = 1): Encounter =>
  encounter({
    mode: EncounterMode.THEATRE,
    mapId: '',
    gridColumns: 0,
    gridRows: 0,
    round,
    revision,
    currentCombatantId: who,
    combatants: [skeleton, goblin, toren],
  });

const caught = (id: string, reason: string, target: string, label: string, saved = false) =>
  create(CombatLogEntrySchema, {
    id,
    kind: CombatLogKind.EFFECT,
    round: 1,
    targetId: target,
    targetLabel: label,
    effect: {
      sourceKey: 'spell:grease',
      sourceNamePt: 'Área Escorregadia',
      change: saved ? CombatLogEffectChange.SAVED : CombatLogEffectChange.SAVE_FAILED,
      targetLabels: [label],
      abilityNamePt: 'Destreza',
      reason,
    },
  });

const fell = caught('l1', 'zone_end', 's2', 'Esqueleto 2');
const stood = caught('l2', 'zone_start', 'g', 'Goblin', true);
const ownFall = caught('l3', 'zone_start', 't', 'Toren');

async function mount(
  master = true,
  start: Parameters<typeof caught>[0][] = [],
  first = turn('s2'),
  matches: readonly string[] = [],
) {
  let entries = start.map((id) => (id === 'l1' ? fell : stood));
  const m = mountCombatView({
    enc: first,
    master,
    matches,
    api: { log: () => ({ rounds: [{ round: 1, entries }], full: true, undoableEventId: '' }) },
  });
  await settle(m.fixture);
  const tell = async (next: Encounter, log: typeof entries) => {
    entries = log;
    m.state.apply(next);
    m.state.touchLog(true);
    m.fixture.detectChanges();
    await settle(m.fixture);
  };
  const notice = () =>
    (m.el.querySelector('[data-testid="area-notice"]')?.textContent ?? '')
      .replace(/\s+/g, ' ')
      .trim();
  return { ...m, tell, notice };
}

const SKELETON =
  'O Esqueleto 2 terminou o turno na Área Escorregadia e falhou no teste de Destreza';

describe('the master reads what an area did at the change of turn (#1977)', () => {
  it('says it of the turn that passed and of the new one, saves passed too, naming a hidden creature', async () => {
    const m = await mount();
    await m.tell(turn('g', 1, 2), [stood, fell]);
    expect(m.notice()).toContain(SKELETON);
    expect(m.notice()).toContain(
      'O Goblin começou o turno na Área Escorregadia e passou no teste de Destreza',
    );
  });

  it('says it whichever comes first, the log or the turn', async () => {
    const m = await mount();
    await m.tell(turn('s2', 1, 2), [fell]);
    expect(m.notice()).toBe('');
    await m.tell(turn('g', 1, 3), [fell]);
    expect(m.notice()).toContain(SKELETON);
  });

  it('stays until it is touched', async () => {
    const m = await mount();
    await m.tell(turn('g', 1, 2), [fell]);
    await m.tell(turn('g', 1, 3), [fell]);
    expect(m.notice()).toContain(SKELETON);
    const ok = m.el.querySelector<HTMLButtonElement>('[data-testid="area-notice"] button')!;
    expect(ok.textContent?.trim()).toBe('Entendi');
    ok.focus();
    ok.click();
    await settle(m.fixture);
    expect(m.notice()).toBe('');
    // The button left with the notice: the focus goes on, not to the page.
    expect(document.activeElement).not.toBe(document.body);
  });

  it('is gone at the next change of turn', async () => {
    const m = await mount();
    await m.tell(turn('g', 1, 2), [fell]);
    await m.tell(turn('t', 1, 3), [fell]);
    expect(m.notice()).toBe('');
  });

  it('is gone when the turn is undone', async () => {
    const m = await mount();
    await m.tell(turn('g', 1, 2), [stood, fell]);
    await m.tell(turn('s2', 1, 3), []);
    expect(m.notice()).toBe('');
  });

  it('is not told again after a reload', async () => {
    const m = await mount(true, ['l2', 'l1']);
    expect(m.notice()).toBe('');
  });

  it("says nothing of a player's character, which its player reads", async () => {
    const m = await mount();
    await m.tell(turn('t', 1, 2), [ownFall]);
    expect(m.notice()).toBe('');
  });

  const joint = (who: string, members: string[], revision: number): Encounter => ({
    ...turn(who, 1, revision),
    turnGroupIds: members,
  });
  const dismiss = async (m: Awaited<ReturnType<typeof mount>>) => {
    m.el.querySelector<HTMLButtonElement>('[data-testid="area-notice"] button')!.click();
    await settle(m.fixture);
  };

  it('takes the group that the full read brings as the same turn (a joint turn)', async () => {
    const m = await mount();
    await m.tell(turn('g', 1, 2), [fell]);
    await m.tell(joint('g', ['g', 't'], 2), [stood, fell]);
    expect(m.notice()).toContain(SKELETON);
    expect(m.notice()).toContain('O Goblin começou o turno');
  });

  it('keeps a dismissed notice away while the group of the turn shrinks or grows', async () => {
    const m = await mount();
    await m.tell(joint('g', ['g', 't'], 2), [stood, fell]);
    await dismiss(m);
    await m.tell(turn('g', 1, 3), [stood, fell]);
    expect(m.notice()).toBe('');
    await m.tell(joint('g', ['g', 't'], 4), [stood, fell]);
    expect(m.notice()).toBe('');
  });

  const opened = caught('l4', 'zone_start', 's2', 'Esqueleto 2');

  it('tells nothing of a second undo either', async () => {
    const m = await mount();
    await m.tell(turn('g', 1, 2), [fell]);
    await m.tell(turn('t', 1, 3), [fell]);
    await m.tell(turn('g', 1, 4), [opened]);
    await m.tell(turn('s2', 1, 5), [opened]);
    expect(m.notice()).toBe('');
  });

  it('tells nothing of an undo past the turn the page first read', async () => {
    const m = await mount(true, [], turn('t'));
    await m.tell(turn('g', 1, 2), [stood]);
    expect(m.notice()).toBe('');
  });

  it('takes a turn held for a save, with nobody on turn, for no turn: the end line is told once', async () => {
    const m = await mount();
    await m.tell(turn('', 1, 2), []);
    await m.tell(turn('g', 1, 3), [fell]);
    expect(m.notice().split(SKELETON)).toHaveLength(2);
  });

  it('keeps its region on the page, out of the flow while it says nothing', async () => {
    const m = await mount();
    const host = m.el.querySelector<HTMLElement>('app-area-turn-notice')!;
    expect(host.querySelector('[role="status"]')).not.toBeNull();
    expect(getComputedStyle(host).position).toBe('absolute');
    await m.tell(turn('g', 1, 2), [fell]);
    expect(getComputedStyle(host).position).not.toBe('absolute');
  });

  it('stands as far from what is under it as from the top of the rail, only while it says something', async () => {
    const m = await mount(true, [], turn('s2'), ['(min-width: 1024px)']);
    const host = m.el.querySelector<HTMLElement>('app-area-turn-notice')!;
    expect(getComputedStyle(host).paddingBottom).toBe('0px');
    await m.tell(turn('g', 1, 2), [fell]);
    const style = getComputedStyle(host);
    expect(style.paddingBottom).not.toBe('0px');
    expect(style.paddingBottom).toBe(style.paddingTop);
  });

  const onMap = (who: string, revision: number): Encounter => ({
    ...turn(who, 1, revision),
    mode: EncounterMode.GRID,
    mapId: 'map',
    gridColumns: 20,
    gridRows: 20,
  });

  for (const { tab, matches, home } of [
    { tab: 'Mapa', matches: [], home: '.phone__bar' },
    { tab: 'Ordem', matches: [], home: '.phone__bar' },
    { tab: 'Conversa', matches: ['(min-width: 1024px)'], home: 'app-session-rail' },
  ]) {
    it(`is in sight with "${tab}" open, and "Entendi" leaves that tab open with the focus in it`, async () => {
      const m = await mount(true, [], onMap('s2', 1), matches);
      const host = TestBed.createComponent(ChatHost);
      host.detectChanges();
      // The second component takes the first one's element off the page: focus needs it back.
      document.body.appendChild(m.el);
      onTestFinished(() => m.el.remove());
      m.fixture.componentRef.setInput('chat', host.componentInstance.template());
      await settle(m.fixture);
      const open = () =>
        [...m.el.querySelectorAll<HTMLButtonElement>('[role="tab"]')].find((t) =>
          t.textContent!.includes(tab),
        )!;
      if (open()) {
        open().click();
        await settle(m.fixture);
      }
      await m.tell(onMap('g', 2), [fell]);
      const notices = m.el.querySelectorAll('[data-testid="area-notice"]');
      expect(notices).toHaveLength(1);
      expect(notices[0].closest('[hidden]')).toBeNull();
      expect(notices[0].closest(home)).not.toBeNull();
      expect(open().getAttribute('aria-selected')).toBe('true');

      const ok = notices[0].querySelector('button')!;
      ok.focus();
      ok.click();
      await settle(m.fixture);
      expect(m.notice()).toBe('');
      expect(open().getAttribute('aria-selected')).toBe('true');
      const panel = m.el.querySelector(`#${open().getAttribute('aria-controls')}`)!;
      expect(panel.contains(document.activeElement)).toBe(true);
    });
  }

  it("never shows on a player's page", async () => {
    const m = await mount(false);
    await m.tell(turn('g', 1, 2), [stood, fell]);
    expect(m.el.querySelector('[data-testid="area-notice"]')).toBeNull();
  });
});
