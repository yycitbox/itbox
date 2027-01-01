import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { api, ApiError } from '../../src/api/client'
import Assistant from '../../src/views/portal/Assistant.vue'
import WikiCard from '../../src/components/WikiCard.vue'

afterEach(() => vi.restoreAllMocks())

const file = { path: 'ann/HR/Majid-contract.pdf', name: 'Majid-contract.pdf', size: 240000, modified: '2026-11-12T10:00:00Z' }

async function page(events: object[]) {
  vi.spyOn(api, 'get').mockImplementation(async (path: string) => {
    if (path === '/portal/ai/status') return { ready: true, think: true }
    if (path.startsWith('/portal/ai/chats?')) return { chats: [], more: false }
    if (path === '/portal/wiki/pages') return { pages: [{ path: 'it', title: 'IT' }] }
    return {}
  })
  vi.spyOn(api, 'stream').mockImplementation(async (_p, _b, onEvent) => {
    ;[...events, { type: 'done' }].forEach(onEvent as (e: object) => void)
  })
  const w = mount(Assistant, { global: { stubs: { RouterLink: RouterLinkStub }, plugins: [createPinia()] } })
  await flushPromises()
  await w.get('textarea').setValue('send me the Majid contract file')
  await w.get('form.ask').trigger('submit')
  await flushPromises()
  return w
}

it('shows a file with a download link and Ask', async () => {
  const w = await page([{ type: 'files', files: [file] }])
  const card = w.get('.file-card')
  expect(card.text()).toContain('Majid-contract.pdf')
  expect(card.get('a[download]').attributes('href')).toBe('/api/portal/files/download?path=ann%2FHR%2FMajid-contract.pdf')
  expect(card.getComponent(RouterLinkStub).props('to')).toEqual({ name: 'portal-assistant', query: { file: file.path } })
})

it('says when there is no such file', async () => {
  const w = await page([{ type: 'files', files: [] }])
  expect(w.find('.file-card').exists()).toBe(false)
  expect(w.text()).toContain('found no file')
})

it('shows the files an answer cites', async () => {
  const fact = (n: number, path: string) => ({ n, tool: 'file_search', status: 'info', code: 'file_match', params: { path, name: path.split('/').pop(), text: 'ends in May' } })
  const w = await page([{ type: 'facts', facts: [fact(1, 'ann/a.pdf'), fact(2, 'ann/b.pdf')] }, { type: 'opinion', text: 'It ends in May [2].' }])
  expect(w.findAll('.file-card').map((c) => c.text()).join()).toContain('b.pdf')
  expect(w.findAll('.file-card')).toHaveLength(1)
})

const offer = { title: 'Solutions', under: 'IT', text: 'Hello\n\n<b>not bold</b>' }

async function card() {
  vi.spyOn(api, 'get').mockResolvedValue({ pages: [{ path: 'it', title: 'IT' }] })
  const w = mount(WikiCard, { props: { offer }, global: { stubs: { RouterLink: RouterLinkStub } } })
  await flushPromises()
  return w
}

it('creates the page only on Create, and never over another', async () => {
  const post = vi.spyOn(api, 'post').mockResolvedValue({})
  const w = await card()
  expect(post).not.toHaveBeenCalled()
  await w.get('form').trigger('submit')
  await flushPromises()
  expect(post).toHaveBeenCalledWith('/portal/wiki/page', {
    path: 'it/Solutions',
    title: 'Solutions',
    content: '<p>Hello</p><p>&lt;b&gt;not bold&lt;/b&gt;</p>',
    base_revision: 0,
  })
  expect(w.emitted('saved')).toHaveLength(1)
  expect(w.getComponent(RouterLinkStub).props('to')).toEqual({ name: 'portal-wiki', params: { pathMatch: ['it', 'Solutions'] } })
})

it('says when the page already exists', async () => {
  vi.spyOn(api, 'post').mockRejectedValue(new ApiError(409, '{"detail":"a page already exists at it/Solutions"}'))
  const w = await card()
  await w.get('form').trigger('submit')
  await flushPromises()
  expect(w.text()).toContain('already exists')
  expect(w.emitted('saved')).toBeUndefined()
})

it('files under a folder that is there, whatever its capitals', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({ pages: [{ path: 'it/remote', title: 'Remote work' }] })
  const post = vi.spyOn(api, 'post').mockResolvedValue({})
  const w = mount(WikiCard, { props: { offer: { title: 'Solutions', under: 'IT' } }, global: { stubs: { RouterLink: RouterLinkStub } } })
  await flushPromises()
  await w.get('form').trigger('submit')
  await flushPromises()
  expect(post).toHaveBeenCalledWith('/portal/wiki/page', expect.objectContaining({ path: 'it/Solutions' }))
})
