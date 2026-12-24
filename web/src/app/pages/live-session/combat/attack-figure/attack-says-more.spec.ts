import { TestBed } from '@angular/core/testing';
import { create } from '@bufbuild/protobuf';
import { describe, expect, it } from 'vitest';

import {
  AttackSchema,
  CreatureSchema,
  DamageFigureKind,
} from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CreaturesClient } from '../../../../core/creatures/creatures-client';
import { creatureAction, creaturesProvider } from '../../../../core/combat/combat-testing';
import { settle } from '../../../../../test-settle';
import { AttackFigure } from './attack-figure';

const block = (key: string, namePt: string, text: string) =>
  create(CreatureSchema, { actions: [creatureAction({ key, namePt, text } as never)] });

async function open(
  attack: object,
  over: {
    campaignId?: string;
    creatureKey?: string;
    client?: { provide: unknown; useValue: unknown };
  } = {},
) {
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [
      over.client ??
        creaturesProvider({
          'monster:claw': create(CreatureSchema, {
            actions: [
              creatureAction({
                key: 'monster:claw#a',
                namePt: 'Garra',
                text: 'Hit: one.',
              } as never),
              creatureAction({
                key: 'monster:claw#b',
                namePt: 'Garra venenosa',
                text: 'Hit: two.',
              } as never),
            ],
          }),
          'monster:long': block('monster:long#a', 'x'.repeat(40) + 'yz', 'Hit: long.'),
          'monster:shadow': block('monster:shadow#drain', 'Drenar força', 'Hit: weakened.'),
          'creature:sombra@mesa': block('creature:sombra@mesa#dreno', 'Dreno', 'Fica fraco.'),
        }),
    ],
  });
  const fixture = TestBed.createComponent(AttackFigure);
  fixture.componentRef.setInput('attack', create(AttackSchema, attack));
  fixture.componentRef.setInput('kind', DamageFigureKind.UNSPECIFIED);
  fixture.componentRef.setInput('campaignId', over.campaignId ?? 'c');
  fixture.componentRef.setInput('creatureKey', over.creatureKey ?? '');
  await settle(fixture);
  await settle(fixture);
  const el = fixture.nativeElement as HTMLElement;
  const plain = () => (el.textContent ?? '').replace(/\s+/g, ' ').trim();
  return { fixture, el, plain, button: () => el.querySelector('button') };
}

const NOTE = 'O texto diz algo que o app não calcula: leia o lembrete.';

describe('AttackFigure: an attack whose text says more', () => {
  it('says so and opens the SRD text in place, the focus staying on the button', async () => {
    const t = await open({ key: 'monster:shadow#drain', textSaysMore: true });
    expect(t.plain()).toContain(NOTE);
    const button = t.button()!;
    expect(button.textContent).toContain('Texto do SRD');
    expect(button.getAttribute('aria-expanded')).toBe('false');
    document.body.appendChild(t.el);
    button.focus();
    button.click();
    await settle(t.fixture);
    expect(button.getAttribute('aria-expanded')).toBe('true');
    expect(t.el.querySelector(`#${button.getAttribute('aria-controls')}`)!.textContent).toContain(
      'Texto do SRD, em inglês',
    );
    expect(document.activeElement).toBe(button);
    t.el.remove();
  });

  it("finds a sheet's attack by its name in the creature's stat block", async () => {
    const t = await open(
      { key: 'basic:0', namePt: 'Drenar força', textSaysMore: true },
      { creatureKey: 'monster:shadow' },
    );
    expect(t.el.querySelector('[lang="en"]')!.textContent).toContain('weakened');
  });

  it("calls a table creature's text the sheet's", async () => {
    const t = await open({ key: 'creature:sombra@mesa#dreno', textSaysMore: true });
    expect(t.button()!.textContent).toContain('Texto da ficha');
    expect(t.plain()).not.toContain('SRD');
    expect(t.el.querySelector('[lang]')).toBeNull();
  });

  it('shows nothing when the text says no more, or with no campaign to read it (a player)', async () => {
    for (const t of [
      await open({ key: 'monster:shadow#drain' }),
      await open({ key: 'monster:shadow#drain', textSaysMore: true }, { campaignId: '' }),
    ]) {
      expect(t.plain()).toBe('');
      expect(t.button()).toBeNull();
    }
  });

  it('takes the whole name, cut as the sheet cuts it, never the start of one', async () => {
    const sheet = (namePt: string, creatureKey: string) =>
      open({ key: 'basic:0', namePt, textSaysMore: true }, { creatureKey });
    const claw = await sheet('Garra', 'monster:claw');
    expect(claw.el.querySelector('[lang="en"]')!.textContent).toContain('one');
    expect((await sheet('Drenar', 'monster:shadow')).button()).toBeNull();
    const long = await sheet('x'.repeat(40), 'monster:long');
    expect(long.el.querySelector('[lang="en"]')!.textContent).toContain('long');
  });

  it('says a failed read of the stat block where the button would be, and reads again', async () => {
    let fail = true;
    const client = {
      provide: CreaturesClient,
      useValue: {
        statBlock: async () => {
          if (fail) {
            throw new Error('down');
          }
          return block('monster:shadow#drain', 'Drenar força', 'Hit: weakened.');
        },
      },
    };
    const t = await open({ key: 'monster:shadow#drain', textSaysMore: true }, { client });
    expect(t.plain()).toContain('Não deu para ler a ficha da criatura.');
    expect(t.button()!.textContent).toContain('Tentar de novo');
    fail = false;
    t.button()!.click();
    await settle(t.fixture);
    await settle(t.fixture);
    expect(t.plain()).not.toContain('Não deu para ler');
    expect(t.button()!.textContent).toContain('Texto do SRD');
  });
});
