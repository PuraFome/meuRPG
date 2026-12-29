import { TestBed } from '@angular/core/testing';
import { Code, ConnectError } from '@connectrpc/connect';

import { settle } from '../../../../test-settle';

import { SessionMessageSpeakerKind as Kind } from '../../../../gen/meurpg/play/v1/session_messages_pb';
import { ConversationState } from '../../../core/conversation/conversation-state';
import { FakeConversationApi } from '../../../core/conversation/conversation-testing';
import { PlayerComposer } from './player-composer';

describe('PlayerComposer', () => {
  /** `from`: the conversation of a composer that was on the page before. */
  function setup(
    characterId = 'pc1',
    from?: { api: FakeConversationApi; state: ConversationState },
  ) {
    const api = from?.api ?? new FakeConversationApi();
    const campaign = { id: 'c1' };
    const state =
      from?.state ??
      new ConversationState(
        api,
        () => campaign.id,
        () => 'u-p',
      );
    const fixture = TestBed.createComponent(PlayerComposer);
    fixture.componentRef.setInput('state', state);
    fixture.componentRef.setInput('characterId', characterId);
    fixture.componentRef.setInput('characterName', 'Pensantus');
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const area = () => el.querySelector('textarea') as HTMLTextAreaElement;
    const type = (text: string) => {
      area().value = text;
      area().dispatchEvent(new Event('input'));
      fixture.detectChanges();
    };
    const send = () => {
      (el.querySelector('button[type="submit"]') as HTMLButtonElement).click();
      fixture.detectChanges();
    };
    const radio = (name: string) =>
      Array.from(el.querySelectorAll<HTMLLabelElement>('label'))
        .find((l) => l.textContent?.includes(name))
        ?.querySelector('input') as HTMLInputElement;
    const lock = () => el.querySelector('.composer__private') as HTMLButtonElement;
    const press = (button: HTMLElement) => {
      button.click();
      fixture.detectChanges();
    };
    const locked = () => lock().getAttribute('aria-pressed');
    return { api, state, campaign, fixture, el, area, type, send, radio, lock, press, locked };
  }

  const refused = () => new ConnectError('x', Code.Unauthenticated);

  it('labels the field "Mensagem" and the send button "Enviar"', () => {
    const { el } = setup();
    const area = el.querySelector('textarea') as HTMLTextAreaElement;
    expect(el.querySelector(`label[for="${area.id}"]`)?.textContent?.trim()).toBe('Mensagem');
    expect(el.querySelector('button[type="submit"]')?.textContent).toContain('Enviar');
  });

  it('keeps the "Mensagem" label for a screen reader only, and shows the words of the two buttons (C6-08)', () => {
    const { el } = setup();
    expect(el.querySelector('.composer__label--hidden')?.textContent?.trim()).toBe('Mensagem');
    expect(el.querySelector('.composer__private')?.textContent).toContain('Só o mestre lê');
    expect(el.querySelector('.composer__private mat-icon')?.textContent).toContain('lock');
    expect(el.querySelector('.composer__send mat-icon')?.textContent).toContain('send');
  });

  it('offers "Como <personagem>" and "Fora do personagem" as one radio group', () => {
    const { el } = setup();
    const group = el.querySelector('[role="radiogroup"]');
    expect(group).not.toBeNull();
    const labels = Array.from(el.querySelectorAll('.seg__item'), (l) => l.textContent ?? '');
    expect(labels.some((l) => l.includes('Como Pensantus'))).toBe(true);
    expect(labels.some((l) => l.includes('Fora do personagem'))).toBe(true);
  });

  it('sends the line as the character, to everyone, and empties the field', () => {
    const { api, type, send, area } = setup();
    type('  Gente de quem?  ');
    send();
    expect(api.sent).toHaveLength(1);
    expect(api.sent[0]).toMatchObject({
      campaignId: 'c1',
      text: 'Gente de quem?',
      speakerKind: Kind.CHARACTER,
      speakerId: 'pc1',
      onlyMaster: false,
    });
    expect(area().value).toBe('');
  });

  it('sends out of character when that is chosen', () => {
    const { api, type, send, radio, fixture } = setup();
    radio('Fora do personagem').click();
    fixture.detectChanges();
    type('posso rolar Intuição?');
    send();
    expect(api.sent[0]).toMatchObject({ speakerKind: Kind.OUT_OF_CHARACTER, speakerId: '' });
  });

  it('sends only to the master when "Só o mestre lê" is pressed', () => {
    const { api, type, send, el, fixture } = setup();
    const toggle = el.querySelector('.composer__private') as HTMLButtonElement;
    expect(toggle.getAttribute('aria-pressed')).toBe('false');
    toggle.click();
    fixture.detectChanges();
    expect(toggle.getAttribute('aria-pressed')).toBe('true');
    type('Quero ver o anel de perto.');
    send();
    expect(api.sent[0].onlyMaster).toBe(true);
  });

  it('is ONE compact segmented switch (a rounded track), not two rows of toggles', () => {
    const { el } = setup();
    expect(el.querySelectorAll('[role="radiogroup"]')).toHaveLength(1);
    expect(el.querySelectorAll('input[type="radio"]')).toHaveLength(2);
    expect(el.querySelector('app-segmented')?.classList.contains('seg--track')).toBe(true);
  });

  it('tells an empty message, keeps what was typed and points the field at the error', () => {
    const { api, send, el, area } = setup();
    send();
    expect(api.sent).toHaveLength(0);
    const error = el.querySelector('.composer__error') as HTMLElement;
    expect(error.textContent).toContain('Escreva uma mensagem.');
    expect(area().getAttribute('aria-invalid')).toBe('true');
    expect(area().getAttribute('aria-describedby')).toContain(error.id);
  });

  it('clears the error as soon as the person types', () => {
    const { send, type, el } = setup();
    send();
    type('a');
    expect(el.querySelector('.composer__error')).toBeNull();
  });

  it('shows a counter near the limit and refuses a message over 2.000 characters', () => {
    const { api, type, send, el, area } = setup();
    type('a'.repeat(1700));
    expect(el.querySelector('.composer__count')).toBeNull();
    type('a'.repeat(1850));
    expect(el.querySelector('.composer__count')?.textContent?.trim()).toBe('1.850 / 2.000');
    type('a'.repeat(2001));
    expect(el.querySelector('.composer__error')?.textContent).toContain('2.000');
    expect(area().getAttribute('aria-describedby')).toContain('count');
    send();
    expect(api.sent).toHaveLength(0);
  });

  it('only offers out of character to a player with no living character', () => {
    const { radio, type, send, api } = setup('');
    expect(radio('Como Pensantus').disabled).toBe(true);
    type('oi');
    send();
    expect(api.sent[0].speakerKind).toBe(Kind.OUT_OF_CHARACTER);
  });

  it('sends with Ctrl+Enter', () => {
    const { api, type, area } = setup();
    type('oi');
    area().dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true }));
    expect(api.sent).toHaveLength(1);
  });

  describe('the audience stays with the text (#1848)', () => {
    it('keeps the lock and the voice in a composer built again, and sends with them', () => {
      const first = setup();
      first.press(first.radio('Fora do personagem'));
      first.press(first.lock());
      first.type('O anel é falso?');
      first.fixture.destroy();
      const next = setup('pc1', first);
      expect(next.area().value).toBe('O anel é falso?');
      expect(next.locked()).toBe('true');
      next.send();
      expect(next.api.sent[0]).toMatchObject({
        text: 'O anel é falso?',
        onlyMaster: true,
        speakerKind: Kind.OUT_OF_CHARACTER,
      });
    });

    it('brings a refused private line back to a box nobody touched', async () => {
      const { api, state, type, send, press, lock, locked, area, fixture } = setup();
      press(lock());
      type('O anel é falso?');
      send();
      api.failSend(refused());
      await settle(fixture, 2);
      expect(area().value).toBe('O anel é falso?');
      expect(locked()).toBe('true');
      expect(state.pending()).toEqual([]);
    });

    it.each([
      ['the lock', { onlyMaster: false }],
      ['the voice', { as: 'out-of-character' as const }],
    ])('keeps a refused line as not sent when %s was changed since', async (_, change) => {
      const { api, state, type, send, press, lock, area, fixture } = setup();
      press(lock());
      type('O anel é falso?');
      send();
      state.write(change);
      api.failSend(refused());
      await settle(fixture, 2);
      expect(area().value).toBe('');
      expect(state.form()).toMatchObject(change);
      expect(state.pending()).toMatchObject([
        { status: 'failed', request: { text: 'O anel é falso?', onlyMaster: true } },
      ]);
    });

    it('brings back the first of two refused lines, and keeps the second as not sent', async () => {
      const { api, state, type, send, press, lock, area, fixture } = setup();
      press(lock());
      type('O anel é falso?');
      send();
      type('Vamos embora.');
      send();
      api.failSend(refused());
      api.failSend(refused());
      await settle(fixture, 2);
      expect(area().value).toBe('O anel é falso?');
      expect(state.pending()).toMatchObject([
        { status: 'failed', request: { text: 'Vamos embora.', onlyMaster: true } },
      ]);
    });

    it('never joins two refused lines with different audiences', async () => {
      const { api, state, type, send, press, lock, locked, area, fixture } = setup();
      press(lock());
      type('O anel é falso?');
      send();
      press(lock());
      type('Vamos embora.');
      send();
      api.failSend(refused());
      api.failSend(refused());
      await settle(fixture, 2);
      expect(area().value).toBe('Vamos embora.');
      expect(locked()).toBe('false');
      expect(state.pending()).toMatchObject([
        {
          status: 'failed',
          error: 'Não foi enviada. Você saiu da conta. Entre de novo para continuar.',
          request: { text: 'O anel é falso?', onlyMaster: true },
        },
      ]);
      state.retry(state.pending()[0].key);
      expect(api.sent[2]).toMatchObject({ text: 'O anel é falso?', onlyMaster: true });
      send();
      expect(api.sent[3]).toMatchObject({ text: 'Vamos embora.', onlyMaster: false });
    });

    it('leaves the box as it is when something was typed while the line was refused', async () => {
      const { api, state, type, send, press, lock, locked, area, fixture } = setup();
      press(lock());
      type('O anel é falso?');
      send();
      press(lock());
      type('Vamos embora.');
      api.failSend(refused());
      await settle(fixture, 2);
      expect(area().value).toBe('Vamos embora.');
      expect(locked()).toBe('false');
      expect(state.pending()).toMatchObject([
        { status: 'failed', request: { text: 'O anel é falso?', onlyMaster: true } },
      ]);
    });

    it('clears the whole form for another campaign', () => {
      const { state, campaign, type, press, lock, locked, area, fixture } = setup();
      void state.sync();
      press(lock());
      type('O anel é falso?');
      campaign.id = 'c2';
      void state.sync();
      fixture.detectChanges();
      expect(area().value).toBe('');
      expect(locked()).toBe('false');
    });

    it('does not bring back in another campaign a line refused for the last one', async () => {
      const { api, state, campaign, type, send, area, fixture } = setup();
      void state.sync();
      type('Vamos embora.');
      send();
      campaign.id = 'c2';
      void state.sync();
      api.failSend(refused());
      await settle(fixture, 2);
      expect(area().value).toBe('');
    });
  });
});
