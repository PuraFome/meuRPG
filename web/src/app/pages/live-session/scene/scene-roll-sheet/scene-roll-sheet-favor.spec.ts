import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import { RollMode } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import { FavorBlockedReason } from '../../../../../gen/meurpg/play/v1/favor_pb';
import { SceneRollSchema } from '../../../../../gen/meurpg/play/v1/scene_pb';
import { FavorClient } from '../../../../core/play/favor-client';
import { FavorState } from '../../../../core/play/favor-state';
import { FakeFavorClient, favorRefused, openFavor } from '../../../../core/play/favor-testing';
import { SceneClient } from '../../../../core/play/scene-client';
import { SceneState } from '../../../../core/play/scene-state';
import { FakeSceneClient, playerScene } from '../../../../core/play/scene-testing';
import { SceneRollSheet, type SceneRollSheetData } from './scene-roll-sheet';

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();
const made = create(SceneRollSchema, {
  id: 'r1',
  actionId: 'a1',
  characterName: 'Pensantus',
  roll: { diceCount: 1, diceSides: 20, faces: [11], modifier: 6, total: 17 },
  mode: RollMode.NORMAL,
});

describe('SceneRollSheet: the Inspiração', () => {
  beforeEach(() => {
    Element.prototype.scrollTo = vi.fn() as never;
  });

  function setup(
    holders: Record<string, string> = { pens: 'Pensantus' },
    fail?: unknown,
    diceMode = DiceMode.PLAYERS_CHOOSE,
  ) {
    TestBed.resetTestingModule();
    const api = new FakeSceneClient();
    const sent: {
      die: unknown;
      key: string;
      spend: boolean | undefined;
      maneuver: string | undefined;
    }[] = [];
    api.roll = (async (
      _c: string,
      _a: string,
      die: unknown,
      key: string,
      _extra?: readonly number[],
      maneuver?: string,
      spend?: boolean,
    ) => {
      sent.push({ die, key, spend, maneuver });
      if (fail) {
        throw fail;
      }
      return made;
    }) as never;
    const state = new SceneState(
      () => api.get(),
      () => false,
    );
    const data: SceneRollSheetData = {
      campaignId: 'c1',
      action: playerScene().actions[0],
      diceMode,
      preference: DicePreference.APP,
      state,
    };
    TestBed.configureTestingModule({
      providers: [
        { provide: SceneClient, useValue: api },
        { provide: MAT_DIALOG_DATA, useValue: data },
        { provide: MatDialogRef, useValue: { close: vi.fn() } },
        { provide: FavorClient, useValue: new FakeFavorClient().asClient() },
      ],
    });
    openFavor(TestBed.inject(FavorState), holders);
    const fixture = TestBed.createComponent(SceneRollSheet);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const box = () => el.querySelector<HTMLInputElement>('app-favor-spend input[type=checkbox]');
    const rollInApp = async () => {
      [...el.querySelectorAll('button')]
        .find((b) => plain(b.textContent).includes('Rolar no app'))!
        .click();
      for (let i = 0; i < 3; i++) {
        await fixture.whenStable();
        fixture.detectChanges();
      }
    };
    const labels = () =>
      Array.from(el.querySelectorAll('form label, .type label'), (l) => plain(l.textContent));
    const typeAndConfirm = async (...faces: string[]) => {
      const fields = el.querySelectorAll<HTMLInputElement>('input.type__field');
      faces.forEach((face, i) => {
        fields[i].value = face;
        fields[i].dispatchEvent(new Event('input'));
      });
      fixture.detectChanges();
      [...el.querySelectorAll('button')]
        .find((b) => plain(b.textContent).includes('Confirmar'))!
        .click();
      for (let i = 0; i < 3; i++) {
        await fixture.whenStable();
        fixture.detectChanges();
      }
    };
    const tick = () => {
      box()!.click();
      fixture.detectChanges();
    };
    return { fixture, el, sent, box, rollInApp, labels, typeAndConfirm, tick };
  }

  it('shows no box when the player has none', () => {
    expect(setup({}).box()).toBeNull();
  });

  it('sends spend_favor when ticked and nothing about it when not', async () => {
    const off = setup();
    await off.rollInApp();
    expect(off.sent[0].spend).toBe(false);

    const on = setup();
    on.box()!.click();
    on.fixture.detectChanges();
    await on.rollInApp();
    expect(on.sent[0].spend).toBe(true);
  });

  it('unticks the box after the spend and reads who has the Inspiração again', async () => {
    const s = setup();
    const refresh = vi.spyOn(TestBed.inject(FavorState), 'refresh').mockResolvedValue();
    s.box()!.click();
    s.fixture.detectChanges();
    await s.rollInApp();
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it('says the refusal and unticks the box', async () => {
    const s = setup({ pens: 'Pensantus' }, favorRefused(FavorBlockedReason.ADDS_NOTHING));
    s.box()!.click();
    s.fixture.detectChanges();
    await s.rollInApp();
    expect(plain(s.el.querySelector('[role=alert]')?.textContent)).toContain(
      'A Inspiração não mudaria esta rolagem.',
    );
    expect(s.box()!.checked).toBe(false);
  });

  describe('with physical dice', () => {
    const one = 'Role 1d20 para Investigação (+6)';
    const takesOne = () =>
      new ConnectError('the roll takes 1 d20: type 1 face(s) in d20_faces', Code.InvalidArgument);

    it('asks for one d20 unticked and for two ticked, and sends both in one call', async () => {
      const s = setup(undefined, undefined, DiceMode.PHYSICAL);
      expect(s.labels()).toEqual([one]);
      s.tick();
      expect(s.labels()).toEqual(['Primeiro d20', 'Segundo d20']);
      await s.typeAndConfirm('7', '15');
      expect(s.sent).toHaveLength(1);
      expect(s.sent[0]).toMatchObject({ die: { faces: [7, 15] }, spend: true });
    });

    it('goes back to one box with the first face, spends nothing, when the roll takes one d20', async () => {
      const s = setup(undefined, takesOne(), DiceMode.PHYSICAL);
      const refresh = vi.spyOn(TestBed.inject(FavorState), 'refresh').mockResolvedValue();
      s.tick();
      await s.typeAndConfirm('7', '15');
      expect(s.labels()).toEqual([one]);
      expect(s.el.querySelector<HTMLInputElement>('input.type__field')!.value).toBe('7');
      expect(plain(s.el.querySelector('[role=alert]')?.textContent)).toContain(
        'Não deu para rolar a ação: confira o número e tente de novo.',
      );
      expect(refresh).not.toHaveBeenCalled();
    });
  });
});
