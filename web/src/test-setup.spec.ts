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

  it('lets a test focus an element and change a style on a fake clock', () => {
    vi.useFakeTimers();
    const field = document.createElement('input');
    document.body.appendChild(field);
    field.focus();
    field.style.color = 'red';
    expect(getComputedStyle(field).color).toBeTypeOf('string');
    field.style.color = 'blue';
    field.remove();
  });

  it('gives the next test a requestAnimationFrame that still fires', async () => {
    // Without the fix the frame never comes and the test ends on its own timeout.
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
