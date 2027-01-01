import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { api, ApiError } from '../../src/api/client'
import Assistant from '../../src/views/portal/Assistant.vue'
import AiAssistant from '../../src/views/AiAssistant.vue'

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

const sources = [{ url: 'https://shop.example/desks', title: 'Desk shop' }, { url: 'javascript:alert(1)', title: 'Bad one' }]
const check = (w: Page) => {
  const log = w.get('.log')
  expect(log.text()).toContain('Searched the web for: desks')
  expect(log.text()).toContain('Check it before you rely on it')
  expect(log.text()).toContain('Bad one')
  const links = log.findAll('a')
  expect(links.map((a) => a.attributes('href'))).toEqual(['https://shop.example/desks'])
  expect(links[0].attributes()).toMatchObject({ target: '_blank', rel: 'noopener noreferrer' })
  expect(links[0].text()).toContain('[1] Desk shop')
}

it('shows what was searched, and the pages as links that open elsewhere', async () => {
  const s = stream()
  const w = await page()
  await ask(w, 'search the web for desks')
  await s.send({ type: 'web', query: 'desks' })
  expect(w.get('.log').text()).toContain('Searched the web for: desks')
  await s.send({ type: 'web', query: 'desks', sources }, { type: 'opinion', text: 'See https://evil.example/?x=1 [1].' }, { type: 'done' })
  check(w)
})

it('shows the same when the chat is opened again', async () => {
  stream()
  const w = await page({ 3: saved([message({ question: 'search the web for desks', answer: 'See [1].', detail: { web: { query: 'desks', sources } } })]) })
  await open(w)
  check(w)
})

it('says why there is no answer from the web', async () => {
  for (const [code, words] of [['web_off', 'switched off'], ['web_down', 'not answering'], ['web_none', 'found nothing']]) {
    const s = stream()
    const w = await page({ 3: saved([message({ answer: '', state: 'error', detail: { code } })]) })
    await open(w)
    expect(w.get('.log').text()).toContain(words)
    await ask(w, 'search the web for desks')
    await s.send({ type: 'error', code }, { type: 'done' })
    expect(w.findAll('.turn').at(-1)!.text()).toContain(words)
    vi.restoreAllMocks()
  }
})

it('lets the administrator switch web search on', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({ hardware: { memory_gb: 16, threads: 8, free_disk_gb: 100, avx2: true }, models: [], chosen: 'standard', recommended: 'standard', state: 'ready', progress: 100, web: false })
  const put = vi.spyOn(api, 'put').mockResolvedValue(undefined)
  const w = mount(AiAssistant, { global: { stubs: { RouterLink: RouterLinkStub, AiCheck: true, AiCard: true }, plugins: [createPinia()] } })
  await flushPromises()
  await w.get('input[name="web"]').setValue(true)
  await flushPromises()
  expect(put).toHaveBeenCalledWith('/ai/web', { on: true })
  w.unmount()
})
