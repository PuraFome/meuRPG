import { ChangeDetectionStrategy, Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { ReadMark } from './read-mark';

@Component({ template: '', changeDetection: ChangeDetectionStrategy.OnPush })
class Page {}

/** The mark of the last line read, in this entry of `history.state` (#1920). */
describe('ReadMark', () => {
  const line = { id: 'l2' };

  beforeEach(() => {
    history.replaceState({ other: 1 }, '');
    TestBed.configureTestingModule({
      providers: [provideRouter([{ path: 'mesa', component: Page }])],
    });
  });
  afterEach(() => history.replaceState(null, ''));

  it('has no mark in a new tab', () => {
    expect(TestBed.inject(ReadMark).read('c1')).toBeNull();
  });

  it('keeps the mark beside the other keys of the entry, for its campaign only', () => {
    const marks = TestBed.inject(ReadMark);
    marks.keep('c1', line);
    expect(history.state.other).toBe(1);
    expect(marks.read('c1')).toEqual({ line: 'l2' });
    expect(marks.read('c2')).toBeNull();
  });

  it('keeps an empty mark for an empty conversation, one for each campaign', () => {
    const marks = TestBed.inject(ReadMark);
    marks.keep('c1', undefined);
    expect(marks.read('c1')).toEqual({ line: '' });
    marks.keep('c2', undefined);
    expect(marks.read('c2')).toEqual({ line: '' });
  });

  it('reads the mark that the entry holds when the app starts', () => {
    history.replaceState({ readMark: { campaign: 'c1', line: 'l9' } }, '');
    const marks = TestBed.inject(ReadMark);
    // The router rewrites the entry before the session page asks.
    history.replaceState({ navigationId: 1 }, '');
    expect(marks.read('c1')).toEqual({ line: 'l9' });
  });

  it('puts the mark back after a navigation, `?vista=` too, and keeps the keys of the router', async () => {
    TestBed.inject(ReadMark).keep('c1', line);
    // The test's router has its own location: the rewrite it makes in a browser is made here by hand.
    history.replaceState({ navigationId: 2 }, '');
    await TestBed.inject(Router).navigateByUrl('/mesa?vista=grupo');
    expect(history.state.readMark).toEqual({ campaign: 'c1', line: 'l2' });
    expect(history.state.navigationId).toBe(2);
  });
});
