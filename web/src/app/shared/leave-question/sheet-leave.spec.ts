import { Location } from '@angular/common';
import { provideLocationMocks } from '@angular/common/testing';
import { ChangeDetectionStrategy, Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { MatBottomSheet } from '@angular/material/bottom-sheet';
import { MatDialog } from '@angular/material/dialog';
import { Router, provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { firstValueFrom } from 'rxjs';

import { nextTurn } from '../../../test-settle';
import { CreaturesClient } from '../../core/creatures/creatures-client';
import {
  FakeCreaturesClient,
  familiarSpell,
  raven,
  summonAnswer,
} from '../../core/creatures/creatures-testing';
import { ImageGenClient } from '../../core/images/imagegen-client';
import { FakeImageGenClient, reference } from '../../core/images/imagegen-testing';
import { ImageRun } from '../../core/images/imagegen-run';
import { ShownImageClient } from '../../core/images/shown-client';
import { MapsClient } from '../../core/maps/maps-client';
import { RosterClient } from '../../core/maps/roster-client';
import { OpenSessionLookup } from '../../core/play/open-session';
import { openLastCharge } from '../../pages/character-sheet/charges/last-charge-sheet';
import { ImageGenerationKind } from '../../../gen/meurpg/maps/v1/imagegen_pb';
import { openImageGenerate } from '../image-generate/open-image-generate';
import { openSheet } from '../sheet/sheet-host';
import { SummonSheet, type SummonSheetData } from '../summon-sheet/summon-sheet';
import { askBeforeLeaving } from './leave-guard';

@Component({
  selector: 'app-probe-page',
  template: '',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
class Page {
  confirmLeave(): boolean {
    return true;
  }
}

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

/** What each sheet is, how it opens over the page, and what is typed in it. */
const sheets = [
  {
    tag: 'app-image-generate-dialog',
    where: 'no pedido de imagem',
    field: 'textarea',
    typed: 'Uma ponte de corda',
    open: () =>
      openImageGenerate(TestBed.inject(MatDialog), TestBed.inject(MatBottomSheet), {
        campaignId: 'camp-1',
        origin: { kind: 'map', mapId: 'map-1', name: 'Porão', hasGrid: true, revealed: true },
      }),
  },
  {
    tag: 'app-last-charge-sheet',
    where: 'em “Última carga”',
    field: 'input',
    typed: '7',
    open: () =>
      openLastCharge(TestBed.inject(MatDialog), TestBed.inject(MatBottomSheet), {
        itemName: 'Varinha de teia',
        max: 7,
        canApp: true,
        canType: true,
        preferApp: false,
        roll: () => new Promise(() => undefined),
      }),
  },
  {
    tag: 'app-summon-sheet',
    where: `em “${familiarSpell().namePt}”`,
    field: 'input[name=name]',
    typed: 'Nanquim',
    open: () =>
      openSheet<SummonSheet, SummonSheetData, unknown>(
        TestBed.inject(MatDialog),
        TestBed.inject(MatBottomSheet),
        SummonSheet,
        {
          data: { campaignId: 'camp-1', characterId: 'char-1', spellKey: familiarSpell().spellKey },
          ariaLabel: familiarSpell().namePt,
          labelledBy: 'summon-t',
          ...({ closeOnNavigation: false } as object),
        },
      ),
  },
];

describe('a sheet over a page that holds something typed asks before a navigation (#1641)', () => {
  beforeEach(() => {
    const creatures = new FakeCreaturesClient();
    creatures.options = summonAnswer([familiarSpell()]);
    creatures.blocks.set('monster:raven', raven());
    const images = new FakeImageGenClient();
    images.references.set(ImageGenerationKind.MAP_SCENE, reference({}));
    images.references.set(ImageGenerationKind.TEXTURED_MAP, reference({}));
    ImageRun.retryDelayMs = 0;
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: 'antes', component: Page },
          { path: 'pagina', component: Page, canDeactivate: [askBeforeLeaving] },
        ]),
        provideLocationMocks(),
        { provide: CreaturesClient, useValue: creatures },
        { provide: ImageGenClient, useValue: images },
        { provide: ShownImageClient, useValue: {} },
        { provide: OpenSessionLookup, useValue: { currentMap: async () => null } },
        { provide: RosterClient, useValue: { list: async () => [] } },
        { provide: MapsClient, useValue: { get: async () => ({ tokens: [] }) } },
      ],
    });
  });

  afterEach(async () => {
    ImageRun.retryDelayMs = 1000;
    TestBed.inject(MatDialog).closeAll();
    await turns();
  });

  const turns = async () => {
    for (let i = 0; i < 8; i++) {
      TestBed.tick();
      await nextTurn();
    }
    TestBed.tick();
  };

  async function onPage(open: () => unknown) {
    const router = TestBed.inject(Router);
    // With an outlet, so the route's guard is handed the page.
    const harness = await RouterTestingHarness.create();
    router.initialNavigation();
    await harness.navigateByUrl('/antes');
    await harness.navigateByUrl('/pagina');
    let closed = false;
    void firstValueFrom(open() as ReturnType<typeof openImageGenerate>, {
      defaultValue: undefined,
    }).then(() => (closed = true));
    await turns();
    return { router, closed: () => closed };
  }

  const back = async () => {
    TestBed.inject(Location).back();
    await turns();
  };
  const type = async (selector: string, value: string) => {
    const field = document.querySelector<HTMLInputElement>(
      `:is(mat-dialog-container, mat-bottom-sheet-container) ${selector}`,
    )!;
    field.value = value;
    field.dispatchEvent(new Event('input'));
    await turns();
    return field;
  };
  const question = () => document.querySelector('app-leave-question dialog');
  const press = async (label: string) => {
    Array.from(document.querySelectorAll<HTMLButtonElement>('app-leave-question button'))
      .find((b) => plain(b.textContent) === label)!
      .click();
    await turns();
  };

  for (const sheet of sheets) {
    describe(sheet.tag, () => {
      it('asks inside itself, and "Continuar editando" keeps the sheet and the text', async () => {
        const s = await onPage(sheet.open);
        await type(sheet.field, sheet.typed);
        await back();
        expect(question()?.closest(sheet.tag)).toBeTruthy();
        expect(plain(question()!.textContent)).toContain(
          `O que você escreveu ${sheet.where} ainda não foi salvo.`,
        );
        await press('Continuar editando');
        expect(question()).toBeNull();
        expect(s.router.url).toBe('/pagina');
        expect(s.closed()).toBe(false);
        expect(document.querySelector<HTMLInputElement>(`${sheet.tag} ${sheet.field}`)!.value).toBe(
          sheet.typed,
        );
      });

      it('leaves on "Sair e descartar", and the sheet is gone', async () => {
        const s = await onPage(sheet.open);
        await type(sheet.field, sheet.typed);
        await back();
        await press('Sair e descartar');
        expect(s.router.url).toBe('/antes');
        expect(s.closed()).toBe(true);
        expect(document.querySelector(sheet.tag)).toBeNull();
      });

      it('asks nothing when only opened, and closes with the navigation', async () => {
        const s = await onPage(sheet.open);
        await back();
        expect(question()).toBeNull();
        expect(s.router.url).toBe('/antes');
        expect(s.closed()).toBe(true);
      });
    });
  }

  it('keeps the sheet under the question when Esc answers it', async () => {
    const s = await onPage(sheets[1].open);
    await type(sheets[1].field, '7');
    await back();
    question()!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await turns();
    expect(s.closed()).toBe(false);
  });

  it('asks in the phone’s bottom sheet too', async () => {
    const none = () => undefined;
    vi.stubGlobal('matchMedia', (query: string) => ({
      matches: query.includes('max-width'),
      media: query,
      addListener: none,
      removeListener: none,
      addEventListener: none,
      removeEventListener: none,
    }));
    try {
      const s = await onPage(sheets[1].open);
      await type(sheets[1].field, '7');
      await back();
      expect(question()?.closest('mat-bottom-sheet-container')).toBeTruthy();
      await press('Sair e descartar');
      expect(s.router.url).toBe('/antes');
      expect(s.closed()).toBe(true);
    } finally {
      vi.unstubAllGlobals();
    }
  });
});
