import { TestBed } from '@angular/core/testing';

import { EncounterMode } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter, spellZone } from '../../../../core/combat/combat-testing';
import { zoneViews } from '../../../../core/combat/zones';
import { ZonesPanel } from './zones-panel';

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

const people = [
  combatant({ id: 'g1', label: 'Goblin 1' }),
  combatant({ id: 'g3', label: 'Goblin 3', hidden: true }),
];
const noMap = (zones: ReturnType<typeof spellZone>[], master: boolean) =>
  zoneViews(encounter({ mode: EncounterMode.THEATRE, combatants: people, zones }), master);

async function mount(master = true, over: Parameters<typeof spellZone>[0] = { id: 'z' }) {
  const zone = spellZone({ occupantIds: ['g1', 'g3'], catches: ['enter', 'start'], ...over });
  const fixture = TestBed.createComponent(ZonesPanel);
  fixture.componentRef.setInput('zones', noMap([zone], master));
  fixture.componentRef.setInput('combatants', people);
  fixture.componentRef.setInput('master', master);
  const el = fixture.nativeElement as HTMLElement;
  document.body.appendChild(el);
  fixture.componentInstance.edit.subscribe((id) => fixture.componentRef.setInput('editing', id));
  fixture.detectChanges();
  await fixture.whenStable();
  return { fixture, el };
}

const button = (el: HTMLElement, text: string) =>
  [...el.querySelectorAll('button')].find((b) => plain(b.textContent).includes(text))!;

describe('ZonesPanel without a map', () => {
  afterEach(() => document.body.replaceChildren());

  it("shows the caster's token, when the app asks and who is listed, with the eye on a hidden one", async () => {
    const { el } = await mount();
    expect(el.querySelector('.zp__mark app-combatant-token')).not.toBeNull();
    expect(el.querySelector('app-zone-letter, app-zone-swatch')).toBeNull();
    expect(plain(el.textContent)).toContain('Pega quem entra e quem começa o turno ali.');
    expect(plain(el.querySelector('.zp__chip--here')?.textContent)).toContain('Goblin 3');
    expect(el.querySelector('.zp__chip--here')?.textContent).toContain('escondido');
  });

  it('gives another player the names alone, without the hidden one and with no button', async () => {
    const { el } = await mount(false, { id: 'z', detailsHidden: true, catches: [] });
    const chips = plain(el.querySelector('.zp__chips')?.textContent);
    expect(chips).toBe('Aqui: Goblin 1');
    expect(el.querySelector('.zp__card button')).toBeNull();
  });

  it('opens the edit in place, says what saving does and sends the list with the one it read', async () => {
    const { fixture, el } = await mount();
    button(el, 'Quem está na área').click();
    fixture.detectChanges();
    await fixture.whenStable();
    expect(plain(el.querySelector('h4')?.textContent)).toBe('Quem está na área do Raio Lunar?');
    expect(el.querySelector('.zp__chips')).toBeNull();
    const boxes = el.querySelectorAll<HTMLInputElement>('input[type="checkbox"]');
    expect(document.activeElement).toBe(boxes[0]);
    expect(plain(el.querySelector('[role="status"].ed__live')?.textContent)).toContain(
      'Nada mudou.',
    );
    expect(button(el, 'Salvar').disabled).toBe(true);
    const saved: unknown[] = [];
    fixture.componentInstance.save.subscribe((s) => saved.push(s));
    boxes[0].click();
    fixture.detectChanges();
    expect(plain(el.querySelector('.ed__live')?.textContent)).toContain('Goblin 1 sai.');
    // Put back, the row follows the list again, also when it changes meanwhile.
    boxes[0].click();
    fixture.componentRef.setInput(
      'zones',
      noMap([spellZone({ id: 'z', occupantIds: ['g3'], catches: ['enter', 'start'] })], true),
    );
    fixture.detectChanges();
    expect(button(el, 'Salvar').disabled).toBe(true);
    fixture.componentRef.setInput(
      'zones',
      noMap([spellZone({ id: 'z', occupantIds: ['g1', 'g3'], catches: ['enter', 'start'] })], true),
    );
    fixture.detectChanges();
    boxes[0].click();
    fixture.detectChanges();
    button(el, 'Salvar').click();
    expect(saved).toEqual([
      {
        zoneId: 'z',
        members: [{ combatantId: 'g3', near: false }],
        seen: [
          { combatantId: 'g1', near: false },
          { combatantId: 'g3', near: false },
        ],
      },
    ]);
  });

  it('says a refusal and gives the focus back to the button when it closes', async () => {
    const { fixture, el } = await mount();
    button(el, 'Quem está na área').click();
    fixture.componentRef.setInput('editError', 'Quem está na área mudou.');
    fixture.detectChanges();
    expect(plain(el.querySelector('[role="alert"]')?.textContent)).toBe('Quem está na área mudou.');
    button(el, 'Cancelar').click();
    fixture.detectChanges();
    await fixture.whenStable();
    expect(document.activeElement).toBe(button(el, 'Quem está na área'));
  });

  it('gives the focus back to "Salvar" after a refusal, which found it off', async () => {
    const { fixture, el } = await mount();
    button(el, 'Quem está na área').click();
    fixture.detectChanges();
    await fixture.whenStable();
    el.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click();
    fixture.detectChanges();
    fixture.componentRef.setInput('busy', true);
    fixture.detectChanges();
    (document.activeElement as HTMLElement).blur(); // what a browser does when the focused button turns off
    fixture.componentRef.setInput('editError', 'Quem está na área mudou.');
    fixture.componentRef.setInput('busy', false);
    fixture.detectChanges();
    await fixture.whenStable();
    expect(document.activeElement).toBe(button(el, 'Salvar'));
  });

  it('tells the page when the zone under the edit is gone, and focuses the notice', async () => {
    const { fixture, el } = await mount();
    let gone = 0;
    fixture.componentInstance.editGone.subscribe(() => {
      gone++;
      fixture.componentRef.setInput('editing', null);
      fixture.componentRef.setInput('gone', 'Essa zona não existe mais.');
    });
    fixture.componentRef.setInput('editing', 'z');
    fixture.detectChanges();
    fixture.componentRef.setInput('zones', []);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    await fixture.whenStable();
    expect(gone).toBe(1);
    expect(document.activeElement).toBe(el.querySelector('.zp__gone'));
  });
});
