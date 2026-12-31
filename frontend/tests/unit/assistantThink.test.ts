import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { api } from '../../src/api/client'
import Assistant from '../../src/views/portal/Assistant.vue'

afterEach(() => vi.restoreAllMocks())

const global = { stubs: { RouterLink: RouterLinkStub }, plugins: [createPinia()] }
async function page() {
  vi.spyOn(api, 'get').mockImplementation(async (path: string) => (path === '/portal/contacts' ? { available: true, contacts: [] } : { ready: true, think: true, contacts: true }))
  const w = mount(Assistant, { global })
  await flushPromises()
  return w
}
const ask = async (w: ReturnType<typeof mount>, text: string) => {
  await w.get('textarea').setValue(text)
  await w.get('form').trigger('submit')
  await flushPromises()
}
function stream() {
  let emit: (e: object) => void = () => {}
  let end: () => void = () => {}
  const spy = vi.spyOn(api, 'stream').mockImplementation((_p, _b, onEvent, signal) => {
    emit = onEvent as (e: object) => void
    return new Promise<void>((resolve, reject) => {
      end = resolve
      signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))
    })
  })
  return {
    spy,
    send: async (...events: object[]) => {
      events.forEach(emit)
      await flushPromises()
    },
    end: async () => {
      end()
      await flushPromises()
    },
  }
}

const found = { type: 'facts', tool: 'wiki', facts: [{ n: 1, tool: 'wiki', status: 'info', code: 'wiki_page', params: { title: 'Leave', text: 'Two weeks before.' } }] }

it('shows what it looks at, then the answer with what it used', async () => {
  const post = vi.spyOn(api, 'post')
  const s = stream()
  const w = await page()
  await ask(w, 'how do I ask for leave?')
  expect(s.spy.mock.calls[0][0]).toBe('/portal/ai/think')
  expect(s.spy.mock.calls[0][1]).toMatchObject({ question: 'how do I ask for leave?', history: [] })
  await s.send({ type: 'step', tool: 'wiki' }, found)
  expect(w.text()).toContain('Wiki pages')
  expect(w.find('button.stop').exists()).toBe(true)
  await s.send({ type: 'opinion', text: 'Two weeks before [1].' }, { type: 'done' })
  await s.end()
  expect(w.text()).toContain('Two weeks before [1].')
  expect(w.get('details').text()).toContain('Wiki page Leave: Two weeks before.')
  expect(w.find('button.stop').exists()).toBe(false)
  await ask(w, 'and part-time?')
  expect(s.spy.mock.calls[1][1]).toMatchObject({ history: [{ question: 'how do I ask for leave?', answer: 'Two weeks before [1].' }] })
  expect(post).not.toHaveBeenCalled()
})

it('stops, and says so', async () => {
  const s = stream()
  const w = await page()
  await ask(w, 'q')
  await s.send({ type: 'step', tool: 'wiki' })
  await w.get('button.stop').trigger('click')
  await flushPromises()
  expect(w.text()).toContain('Stopped.')
})

it('still offers the contact card', async () => {
  const s = stream()
  const w = await page()
  await ask(w, 'add Sara 403 555 0100')
  await s.send({ type: 'offer', contact: { name: 'Sara', phones: ['403 555 0100'], emails: [], book: 'personal' }, request: 'add Sara 403 555 0100' }, { type: 'done' })
  await s.end()
  expect(w.get('.contact').text()).toContain('403 555 0100')
})

it('says when nothing was found, or the model failed', async () => {
  const s = stream()
  const w = await page()
  await ask(w, 'q')
  await s.send({ type: 'no_facts' }, { type: 'done' })
  await s.end()
  expect(w.text()).toContain('found nothing to check')
  await ask(w, 'q2')
  await s.send({ type: 'error', code: 'model' }, { type: 'done' })
  await s.end()
  expect(w.text()).toContain('model stopped')
})

it('links the wiki pages it read, and says what it is for', async () => {
  const s = stream()
  const w = await page()
  expect(w.text()).not.toContain('about the company wiki')
  await ask(w, 'leave?')
  await s.send({ type: 'facts', tool: 'wiki', facts: [{ n: 1, tool: 'wiki', status: 'info', code: 'wiki_page', params: { title: 'Leave', path: 'hr/leave', text: 'Two weeks before. ' + 'x'.repeat(2000) } }] }, { type: 'opinion', text: 'Two weeks [1].' }, { type: 'done' })
  await s.end()
  expect(w.findComponent(RouterLinkStub).props('to')).toEqual({ name: 'portal-wiki', params: { pathMatch: ['hr', 'leave'] } })
  expect(w.get('details').text().length).toBeLessThan(600)
})

it('marks an answer that is not from company data', async () => {
  const s = stream()
  const w = await page()
  await ask(w, 'write a reminder')
  await s.send({ type: 'opinion', text: 'Dear Ben.', general: true }, { type: 'done' })
  await s.end()
  expect(w.text()).toContain('Dear Ben.')
  expect(w.text()).toContain('not from your company')
  expect(w.find('details').exists()).toBe(false)
})

it('links only the wiki pages the answer cites', async () => {
  const s = stream()
  const w = await page()
  await ask(w, 'where is my contract?')
  await s.send(found, { type: 'facts', tool: 'files', facts: [{ n: 2, tool: 'files', status: 'info', code: 'file_found', params: { path: 'ann/contract.pdf' } }] }, { type: 'opinion', text: 'It is at ann/contract.pdf [2].' }, { type: 'done' })
  await s.end()
  expect(w.find('.sources').exists()).toBe(false)
})

// Which assistant answers is only known once the server has said: a question
// sent before that would go to the wrong one.
it('does not send a question before it knows which assistant answers', async () => {
  let answer: (v: unknown) => void = () => {}
  vi.spyOn(api, 'get').mockReturnValue(new Promise((r) => (answer = r)) as never)
  const post = vi.spyOn(api, 'post')
  const spy = vi.spyOn(api, 'stream')
  const w = mount(Assistant, { global })
  await ask(w, 'send me a list of my files')
  expect(post).not.toHaveBeenCalled()
  expect(spy).not.toHaveBeenCalled()
  expect(w.get('textarea').element.value).toBe('send me a list of my files')
  answer({ ready: true, think: true })
})
