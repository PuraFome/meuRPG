// What an area did at the change of turn, told on the master's page (#1977).
import { create } from '@bufbuild/protobuf';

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

async function mount(master = true, start: Parameters<typeof caught>[0][] = []) {
  let entries = start.map((id) => (id === 'l1' ? fell : stood));
  const m = mountCombatView({
    enc: turn('s2'),
    master,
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
    ok.click();
    await settle(m.fixture);
    expect(m.notice()).toBe('');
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

  it("never shows on a player's page", async () => {
    const m = await mount(false);
    await m.tell(turn('g', 1, 2), [stood, fell]);
    expect(m.el.querySelector('[data-testid="area-notice"]')).toBeNull();
  });
});
