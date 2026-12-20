// The global test setup (src/test-setup.ts) restores every stubbed global after each test and gives every test a fresh
// scrollIntoView: the spec files are not isolated from each other, so a stub left behind would change how a later file
// behaves. The tests below run in order.
describe('the global test setup', () => {
  const original = window.matchMedia;

  it('lets a test stub a global', () => {
    vi.stubGlobal('matchMedia', () => ({ matches: true }));
    expect(window.matchMedia).not.toBe(original);
  });

  it('gives the next test the original back', () => {
    expect(window.matchMedia).toBe(original);
  });

  it('lets a test delete matchMedia, which jsdom defines on the window itself', () => {
    delete (window as unknown as Record<string, unknown>)['matchMedia'];
    expect(window.matchMedia).toBeUndefined();
  });

  it('gives the next test the matchMedia of jsdom back', () => {
    expect(window.matchMedia).toBe(original);
  });

  // The setup finishes jsdom's frames through this private scheduler; without it a fake clock could leave a frame behind.
  it("finds jsdom's rendering scheduler, which the setup watches before the real clock comes back", () => {
    const view = document.defaultView as unknown as { _renderingScheduler?: object };
    expect(view._renderingScheduler).toEqual(
      expect.objectContaining({ requestFrame: expect.any(Function) }),
    );
  });

  it('gives every test a scrollIntoView, which jsdom lacks and components call', () => {
    expect(() => document.createElement('div').scrollIntoView()).not.toThrow();
  });

  it('lets a test change scrollIntoView', () => {
    Element.prototype.scrollIntoView = () => {
      throw new Error('changed');
    };
    expect(() => document.createElement('div').scrollIntoView()).toThrow('changed');
  });

  it('lets a test fake the clock', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(2000, 0, 1));
    expect(new Date().getFullYear()).toBe(2000);
  });

  it('gives the next test the real clock back', () => {
    expect(new Date().getFullYear()).toBeGreaterThan(2000);
  });

  // A set-up step for the next test: jsdom starts its frame loop on this fake clock.
  it('lets a test focus an element and change a style on a fake clock', () => {
    vi.useFakeTimers();
    const field = document.createElement('input');
    document.body.appendChild(field);
    field.focus();
    field.style.color = 'red';
    expect(document.activeElement).toBe(field);
    field.remove();
  });

  // Same set-up step, with a clock that fakes only the timeout pair: jsdom's frame is a setTimeout, so it is on this clock.
  it('lets a test fake only setTimeout and start a frame', () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    const field = document.createElement('input');
    document.body.appendChild(field);
    field.focus();
    field.style.color = 'red';
    expect(document.activeElement).toBe(field);
    field.remove();
  });

  it('gives the next test a requestAnimationFrame that still fires', async () => {
    // A frame that never comes means jsdom kept the fake clock's timeout handle.
    const frame = await new Promise<boolean>((resolve) =>
      requestAnimationFrame(() => resolve(true)),
    );
    expect(frame).toBe(true);
  });

  // A frame that changes the page asks jsdom for the next one, as a component's change detection does.
  it('lets a test end on a fake setTimeout with a frame that asks for the next one', () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    requestAnimationFrame(() => requestAnimationFrame(() => undefined));
  });

  it('gives the next test a requestAnimationFrame that still fires after a chain of frames', async () => {
    const frame = await new Promise<boolean>((resolve) =>
      requestAnimationFrame(() => resolve(true)),
    );
    expect(frame).toBe(true);
  });

  // Vitest drops the first clock when a test fakes it again: the frames on it must finish first.
  it('lets a test fake the clock again while a frame waits on the first one', () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    requestAnimationFrame(() => undefined);
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
  });

  it('gives the next test a requestAnimationFrame that still fires after a clock faked twice', async () => {
    const frame = await new Promise<boolean>((resolve) =>
      requestAnimationFrame(() => resolve(true)),
    );
    expect(frame).toBe(true);
  });

  it('gives the next test a fresh one', () => {
    expect(vi.mocked(Element.prototype.scrollIntoView).mock.calls).toHaveLength(0);
    expect(() => document.createElement('div').scrollIntoView()).not.toThrow();
  });
});
