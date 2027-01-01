import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createMemoryHistory, createRouter, RouterView } from 'vue-router'
import { defineComponent, h } from 'vue'
import { api } from '../../src/api/client'
import Assistant from '../../src/views/portal/Assistant.vue'
import Mail from '../../src/views/portal/Mail.vue'

afterEach(() => vi.restoreAllMocks())

const fact = (n: number, id: string, subject: string) => ({
  n, tool: 'mail_search', status: 'info', code: 'mail_match',
  params: { id, from: 'Sara Lee', subject, at: '2026-12-29 09:00', text: '85 dollars' },
})

async function assistant(events: object[], question = 'what price did Sara offer in her email?') {
  vi.spyOn(api, 'get').mockImplementation(async (path: string) => {
    if (path === '/portal/ai/status') return { ready: true, think: true }
    if (path.startsWith('/portal/ai/chats?')) return { chats: [], more: false }
    if (path === '/portal/email/setup') return { configured: true, accounts: [{ id: 3, address: 'ann@acme.test' }] }
    if (path === '/portal/contacts') return { contacts: [] }
    return {}
  })
  vi.spyOn(api, 'stream').mockImplementation(async (_p, _b, onEvent) => {
    ;[...events, { type: 'done' }].forEach(onEvent as (e: object) => void)
  })
  const w = mount(Assistant, { global: { stubs: { RouterLink: RouterLinkStub }, plugins: [createPinia()] } })
  await flushPromises()
  await w.get('textarea').setValue(question)
  await w.get('form.ask').trigger('submit')
  await flushPromises()
  return w
}

it('links the message an answer came from', async () => {
  const w = await assistant([{ type: 'facts', facts: [fact(1, '7', 'Old offer'), fact(2, '9', 'Our offer')] }, { type: 'opinion', text: '85 dollars each [2].' }])
  const links = w.get('.mail-used').findAllComponents(RouterLinkStub)
  expect(links.map((l) => l.props('to'))).toEqual([{ name: 'portal-mail', query: { message: '9' } }])
  expect(links[0].text()).toContain('Our offer')
})

it('opens the message named in the address of the Mail page', async () => {
  const message = { id: 9, account_id: 3, folder_id: 12, subject: 'Our offer', from: { name: 'Sara Lee', email: 'sara@northwind.test' }, to_list: [], cc_list: [], text: '85 dollars each', html: '', files: [], date: '2026-12-29T09:00:00Z', seen: true, role: 'inbox' }
  vi.spyOn(api, 'get').mockImplementation(async (path: string) => {
    if (path === '/portal/email/setup') return { configured: true, accounts: [{ id: 1, address: 'a@acme.test', synced_at: 'x' }, { id: 3, address: 'ann@acme.test', synced_at: 'x' }] }
    if (path.endsWith('/folders')) return [{ id: path.includes('/3/') ? 12 : 11, name: 'INBOX', role: 'inbox', unread: 0 }]
    if (path === '/portal/email/messages/9') return message
    if (path.startsWith('/portal/email/messages?')) return { messages: [], more: false }
    return {}
  })
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/portal/mail', name: 'portal-mail', component: Mail }] })
  router.push('/portal/mail?message=9')
  await router.isReady()
  const w = mount(defineComponent({ render: () => h(RouterView) }), { global: { plugins: [router, createPinia()] } })
  await flushPromises()
  expect(w.get('article.message').text()).toContain('85 dollars each')
  expect(w.findAll('select').map((s) => (s.element as HTMLSelectElement).value)).toContain('3')
  w.unmount()
})
