import { signal } from '@angular/core';
import { Subject } from 'rxjs';

import { QuestionQueue } from './question-queue';

describe('QuestionQueue', () => {
  it('is on screen while a sheet that holds it is open, however many there are', () => {
    const queue = new QuestionQueue();
    const release = queue.take();
    const other = queue.take();
    release();
    release();
    expect(queue.onScreen()).toBe(true);
    other();
    expect(queue.onScreen()).toBe(false);
  });

  it('holds from the subscription until the sheet closes or fails', () => {
    const queue = new QuestionQueue();
    for (const end of [(s: Subject<void>) => s.complete(), (s: Subject<void>) => s.error('x')]) {
      const sheet = new Subject<void>();
      queue.hold(sheet).subscribe({ error: () => undefined });
      expect(queue.onScreen()).toBe(true);
      end(sheet);
      expect(queue.onScreen()).toBe(false);
    }
  });

  it('waits when any host says so, and a host that joins again replaces what it said', () => {
    const queue = new QuestionQueue();
    const offer = signal(false);
    expect(queue.waits()).toBe(false);
    queue.source('window', () => false);
    queue.source('offer', offer);
    offer.set(true);
    expect(queue.waits()).toBe(true);
    queue.source('offer', () => false);
    expect(queue.waits()).toBe(false);
  });
});
