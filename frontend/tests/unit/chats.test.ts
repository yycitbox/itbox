import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { usePortalStore } from '../../src/stores/portal'
import { usePortalModulesStore } from '../../src/stores/portalModules'
import { createMemoryHistory, createRouter, RouterView } from 'vue-router'
import { api, ApiError } from '../../src/api/client'
import Assistant from '../../src/views/portal/Assistant.vue'
import AnswerText from '../../src/components/AnswerText.vue'

afterEach(() => vi.restoreAllMocks())

const today = new Date().toISOString()
const first = { id: 3, title: 'Leave rules', updated: today }
const second = { id: 2, title: 'Printers', updated: '2020-01-01T00:00:00Z' }
const saved = (messages: object[], chat: object = first) => ({ chat, messages })
const message = (more: object) => ({ id: 1, question: 'how do I ask for leave?', answer: 'Two weeks before [1].', state: 'done', created: today, detail: {}, ...more })
const fact = { n: 1, tool: 'wiki', status: 'info', code: 'wiki_page', params: { title: 'Leave', text: 'Two weeks before.', path: 'hr/leave' } }

async function page(chats: Record<number, object> = { 3: saved([message({ detail: { facts: [fact] } })]), 2: saved([], second) }) {
  vi.spyOn(api, 'get').mockImplementation(async (path: string) => {
    if (path === '/portal/ai/status') return { ready: true, think: true }
    if (path.startsWith('/portal/ai/chats?')) return { chats: [{ ...first }, { ...second }], more: false }
    const id = Number(path.split('/').pop())
    if (!chats[id]) throw new ApiError(404, '{"detail":"no_chat"}')
    return chats[id]
  })
  const w = mount(Assistant, { global: { stubs: { RouterLink: RouterLinkStub }, plugins: [createPinia()] } })
  await flushPromises()
  return w
}
type Page = Awaited<ReturnType<typeof page>>
const ask = async (w: Page, text: string) => {
  await w.get('textarea').setValue(text)
  await w.get('form.ask').trigger('submit')
  await flushPromises()
}
const click = async (w: Page, selector: string, text?: string) => {
  const found = w.findAll(selector).find((x) => !text || x.text().includes(text))
  if (!found) throw new Error(`no ${selector} ${text ?? ''}`)
  await found.trigger('click')
  await flushPromises()
}
const open = (w: Page, title = 'Leave rules') => click(w, '.chat-list button.open', title)
function stream() {
  let emit: (e: object) => void = () => {}
  let signal: AbortSignal | undefined
  const spy = vi.spyOn(api, 'stream').mockImplementation((_p, _b, onEvent, s) => {
    emit = onEvent as (e: object) => void
    signal = s
    return new Promise<void>(() => {})
  })
  return {
    spy,
    aborted: () => signal?.aborted,
    send: async (...events: object[]) => {
      events.forEach(emit)
      await flushPromises()
    },
  }
}

it('lists past chats and opens one, and a follow-up stays in it', async () => {
  const s = stream()
  const w = await page()
  expect(w.get('.chat-list').text()).toContain('Today')
  expect(w.get('.chat-list').text()).toContain('Earlier')
  await open(w)
  expect(w.get('.log').text()).toContain('how do I ask for leave?')
  expect(w.get('.log').text()).toContain('Two weeks before [1].')
  expect(w.get('.log details').text()).toContain('Wiki page Leave')
  expect(w.get('.log .sources').text()).toContain('Leave')
  await ask(w, 'and part-time?')
  expect(s.spy.mock.calls[0][1]).toMatchObject({ question: 'and part-time?', chat: 3 })
  expect(s.spy.mock.calls[0][1]).not.toHaveProperty('history')
})

it('puts a new chat first in the list', async () => {
  const s = stream()
  const w = await page()
  await ask(w, 'holidays?')
  expect(s.spy.mock.calls[0][1]).not.toHaveProperty('chat')
  await s.send({ type: 'chat', chat: 9, title: 'holidays?' })
  expect(w.findAll('.chat-list button.open')[0].text()).toBe('holidays?')
})

it('starts a new chat', async () => {
  const s = stream()
  const w = await page()
  await open(w)
  await click(w, '.chat-list button.new')
  expect(w.get('.log').text()).not.toContain('how do I ask for leave?')
  await ask(w, 'q')
  expect(s.spy.mock.calls[0][1]).not.toHaveProperty('chat')
})

it('renames a chat', async () => {
  const patch = vi.spyOn(api, 'patch').mockResolvedValue(undefined)
  const w = await page()
  await click(w, '.chat-list button.more')
  await click(w, '.chat-list button', 'Rename')
  await w.get('.chat-list input').setValue('Holidays')
  await w.get('.chat-list form').trigger('submit')
  await flushPromises()
  expect(patch).toHaveBeenCalledWith('/portal/ai/chats/3', { title: 'Holidays' })
  expect(w.get('.chat-list').text()).toContain('Holidays')
})

it('deletes a chat only after asking, and empties the screen', async () => {
  const del = vi.spyOn(api, 'delete').mockResolvedValue(undefined)
  const w = await page()
  await open(w)
  await click(w, '.chat-list button.more')
  await click(w, '.chat-list button', 'Delete')
  expect(del).not.toHaveBeenCalled()
  await click(w, '.chat-list button.confirm')
  expect(del).toHaveBeenCalledWith('/portal/ai/chats/3')
  expect(w.get('.chat-list').text()).not.toContain('Leave rules')
  expect(w.get('.log').text()).not.toContain('how do I ask for leave?')
})

it('does not show a late answer in another chat', async () => {
  const s = stream()
  const w = await page()
  await ask(w, 'slow one')
  await open(w)
  expect(s.aborted()).toBe(true)
  await s.send({ type: 'chat', chat: 9, title: 'slow one' }, { type: 'opinion', text: 'LATE' })
  expect(w.text()).not.toContain('LATE')
  expect(w.get('textarea').attributes('disabled')).toBeUndefined()
  expect(w.find('button.stop').exists()).toBe(false)
})

it('shows a saved card as a line, and opens a chat with facts it does not know', async () => {
  const w = await page({
    3: saved([
      message({ answer: '', detail: { card: 'contact' } }),
      message({ id: 2, question: 'old', answer: '', state: 'stopped', detail: { steps: ['gone_tool'], facts: [{ n: 1, tool: 'gone_tool', status: 'odd', code: 'gone_code' }] } }),
    ]),
  })
  await open(w)
  expect(w.get('.log').text()).toContain('A contact card was offered here')
  expect(w.find('.contact').exists()).toBe(false)
  expect(w.get('.log').text()).toContain('old')
  expect(w.get('.log').text()).toContain('Stopped.')
})

it('says when the chat it was asked in is gone', async () => {
  vi.spyOn(api, 'stream').mockRejectedValue(new ApiError(404, '{"detail":"no_chat"}'))
  const w = await page()
  await open(w)
  await ask(w, 'and?')
  expect(w.text()).toContain('This chat was deleted')
  expect(w.get('.chat-list').text()).not.toContain('Leave rules')
  expect((w.get('textarea').element as HTMLTextAreaElement).value).toBe('and?')
})

it('says when an answer was not saved', async () => {
  const s = stream()
  const w = await page()
  await ask(w, 'q')
  await s.send({ type: 'unsaved' }, { type: 'opinion', text: 'Yes.' }, { type: 'done' })
  expect(w.get('.log').text()).toContain('not saved')
})

it('copies an answer where the browser has no clipboard, as over plain http', async () => {
  vi.stubGlobal('navigator', { ...navigator, clipboard: undefined })
  const copied: string[] = []
  document.execCommand = vi.fn(() => {
    copied.push((document.querySelector('textarea.copying') as HTMLTextAreaElement)?.value)
    return true
  })
  const w = await page()
  await open(w)
  await click(w, 'button.copy')
  expect(copied).toEqual(['Two weeks before [1].'])
  expect(document.querySelector('textarea.copying')).toBeNull()
  expect(w.get('button.copy').text()).toBe('Copied')
  vi.unstubAllGlobals()
})

it('offers examples in an empty chat and asks the one clicked', async () => {
  const s = stream()
  const w = await page()
  await click(w, 'button.example', 'Write')
  expect(s.spy.mock.calls[0][1]).toMatchObject({ question: expect.stringContaining('Write') })
})

it('shows lists and bold, and markup only as text', () => {
  const w = mount(AnswerText, { props: { text: 'Files:\n- **a.txt** <img src=x>\n- b\n\n1. one\n2. two [1]' } })
  expect(w.findAll('ul li')).toHaveLength(2)
  expect(w.findAll('ol li')).toHaveLength(2)
  expect(w.get('strong').text()).toBe('a.txt')
  expect(w.find('img').exists()).toBe(false)
  expect(w.text()).toContain('<img src=x>')
  expect(w.get('.cite').text()).toBe('[1]')
})

it('goes back to the chat before with Back', async () => {
  vi.spyOn(api, 'get').mockImplementation(async (path: string) => {
    if (path === '/portal/ai/status') return { ready: true, think: true }
    if (path.startsWith('/portal/ai/chats?')) return { chats: [{ ...first }, { ...second }], more: false }
    return path.endsWith('/3') ? saved([message({})]) : saved([message({ question: 'which printer?' })], second)
  })
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/portal/assistant', component: Assistant }] })
  await router.push('/portal/assistant')
  const w = mount(Assistant, { global: { stubs: { RouterLink: RouterLinkStub }, plugins: [router, createPinia()] } })
  await flushPromises()
  await open(w)
  await open(w, 'Printers')
  expect(router.currentRoute.value.query.chat).toBe('2')
  router.back()
  await flushPromises()
  expect(router.currentRoute.value.query.chat).toBe('3')
  expect(w.get('.log').text()).toContain('how do I ask for leave?')
})

it('leaves the address alone when an answer arrives after the page was left', async () => {
  let arrive: (v: unknown) => void = () => {}
  vi.spyOn(api, 'get').mockImplementation(async (path: string) => (path === '/portal/ai/status' ? { ready: true } : { chats: [], more: false }))
  vi.spyOn(api, 'post').mockImplementation(() => new Promise((resolve) => (arrive = resolve)))
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/portal/assistant', component: Assistant }, { path: '/wiki', component: { render: () => null } }] })
  await router.push('/portal/assistant')
  // As in the app: the router puts the page on screen and takes it away.
  const w = mount({ components: { RouterView }, template: '<router-view />' }, { global: { stubs: { RouterLink: RouterLinkStub }, plugins: [router, createPinia()] } })
  await flushPromises()
  await ask(w as unknown as Page, 'slow')
  await router.push('/wiki?edit=1')
  arrive({ chat: 7, title: 'slow', answer: 'late', sources: [] })
  await flushPromises()
  expect(router.currentRoute.value.fullPath).toBe('/wiki?edit=1')
})

it('keeps the answer coming when the open chat is clicked again', async () => {
  const s = stream()
  const w = await page()
  await open(w)
  await ask(w, 'long one')
  await open(w)
  expect(s.aborted()).toBe(false)
  await s.send({ type: 'opinion', text: 'Here it is.' })
  expect(w.get('.log').text()).toContain('Here it is.')
})

it('says that a question is still being answered', async () => {
  const w = await page({ 3: saved([message({ answer: '', state: 'working' })]) })
  await open(w)
  expect(w.get('.log').text()).toContain('still being answered')
})

it.each([
  ['1. Open Settings\n\n2. Click Users\n\n3. Save', ['1', '2', '3']],
  ['1. Open Settings\n• the gear\n2. Click Users\n• the list\n3. Save', ['1', '2', '3']],
])('keeps the numbers of steps: %j', (text, numbers) => {
  const w = mount(AnswerText, { props: { text } })
  expect(w.findAll('ol li').map((li) => li.attributes('value'))).toEqual(numbers)
})

it('names the screen after the open chat', async () => {
  const w = await page()
  expect(w.get('h1').text()).toBe('Assistant')
  await open(w)
  expect(w.get('h1').text()).toBe('Leave rules')
})

it('puts the Copy button back after a moment', async () => {
  const w = await page()
  await open(w)
  vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText: async () => {} } })
  vi.useFakeTimers()
  await w.get('button.copy').trigger('click')
  await vi.advanceTimersByTimeAsync(0)
  expect(w.get('button.copy').text()).toBe('Copied')
  await vi.advanceTimersByTimeAsync(2500)
  expect(w.get('button.copy').text()).toBe('Copy')
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

it('greets the person by name in an empty chat', async () => {
  const pinia = createPinia()
  setActivePinia(pinia)
  usePortalStore().username = 'ann'
  vi.spyOn(api, 'get').mockImplementation(async (path: string) => (path === '/portal/ai/status' ? { ready: true, think: true } : { chats: [], more: false }))
  const w = mount(Assistant, { global: { stubs: { RouterLink: RouterLinkStub }, plugins: [pinia] } })
  await flushPromises()
  expect(w.get('.log').text()).toContain('How can I help, ann?')
})

it('offers a small model only what it can answer', async () => {
  const pinia = createPinia()
  setActivePinia(pinia)
  usePortalModulesStore().modules = { wiki: true, tasks: true }
  vi.spyOn(api, 'get').mockImplementation(async (path: string) => (path === '/portal/ai/status' ? { ready: true, think: false } : { chats: [], more: false }))
  const w = mount(Assistant, { global: { stubs: { RouterLink: RouterLinkStub }, plugins: [pinia] } })
  await flushPromises()
  expect(w.findAll('button.example').map((b) => b.text())).toEqual(['What does the wiki say about leave?'])
})
