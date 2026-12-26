import { TestBed, type ComponentFixture } from '@angular/core/testing';

/**
 * A part's button while the turn's options are read again, one attack after the other: nothing is asked or ended on
 * the old number. `root` holds the `app-end-part`, and `settling` is the host's input for it.
 */
export function expectPartWaits(
  fixture: ComponentFixture<unknown>,
  settling: string,
  [before, after]: readonly [number, number],
): void {
  const root = fixture.nativeElement as HTMLElement;
  const set = (attacksLeft: number, reading: boolean) => {
    fixture.componentRef.setInput('attacksLeft', attacksLeft);
    fixture.componentRef.setInput(settling, reading);
    fixture.detectChanges();
  };
  const tap = (selector: string) => {
    root.querySelector<HTMLButtonElement>(selector)!.click();
    TestBed.tick();
  };
  const question = () => root.querySelector('app-end-part [role="alertdialog"]');
  const text = () => question()!.textContent!.replace(/\s+/g, ' ');

  set(before, true);
  tap('app-end-part button');
  expect(question()).toBeNull();

  set(after, false);
  tap('app-end-part button');
  if (after > 0) {
    expect(text()).toContain(`Ainda falta ${after} ataque desta ação.`);
  } else {
    expect(text()).not.toContain('desta ação');
  }

  set(after, true);
  expect(root.querySelector<HTMLButtonElement>('app-end-part .btn--go')!.disabled).toBe(true);
}
