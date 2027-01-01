import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createMemoryHistory, createRouter, RouterView } from 'vue-router'
import { defineComponent, h } from 'vue'
import { api } from '../../src/api/client'
import Mail from '../../src/views/portal/Mail.vue'
import EmailAdmin from '../../src/views/EmailAdmin.vue'

afterEach(() => vi.restoreAllMocks())

const server = { host: 'x', port: 993, security: 'tls' }
const shared = { id: 5, username: '', address: 'info@acme.test', name: 'Acme', problem: '', synced_at: null, shared: true, members: ['ann'] }

async function admin() {
  vi.spyOn(api, 'get').mockResolvedValue({
    settings: { provider: 'other', imap: server, smtp: server, api_url: '', api_user: '' }, has_key: false,
    providers: [{ id: 'other', name: 'Other', imap: server, smtp: server }],
    accounts: [shared], people: ['ann', 'ben'],
  })
  const w = mount(EmailAdmin, { global: { plugins: [createPinia()] } })
  await flushPromises()
  return w
}

it('adds a shared mailbox for the people ticked', async () => {
  const post = vi.spyOn(api, 'post').mockResolvedValue({ id: 6 })
  const w = await admin()
  const form = w.get('form.shared')
  await form.get('input[type="email"]').setValue('sales@acme.test')
  await form.get('input[type="password"]').setValue('secret')
  await form.get('input[value="ben"]').setValue(true)
  await form.trigger('submit')
  await flushPromises()
  expect(post).toHaveBeenCalledWith('/email/shared', { address: 'sales@acme.test', name: '', password: 'secret', members: ['ben'] })
})

it('changes who is in one without asking for its password again', async () => {
  const put = vi.spyOn(api, 'put').mockResolvedValue(undefined)
  const w = await admin()
  expect(w.get('.shared-list').text()).toContain('info@acme.test')
  await w.findAll('.shared-list button').find((b) => b.text() === 'Change')!.trigger('click')
  const form = w.get('form.shared')
  await form.get('input[value="ben"]').setValue(true)
  await form.trigger('submit')
  await flushPromises()
  expect(put).toHaveBeenCalledWith('/email/shared/5', { address: 'info@acme.test', name: 'Acme', password: '', members: ['ann', 'ben'] })
})

it('tells a member it is shared, who answered, and offers no disconnect', async () => {
  vi.spyOn(api, 'get').mockImplementation(async (path: string) => {
    if (path === '/portal/email/setup') return { configured: true, accounts: [{ ...shared, members: undefined, synced_at: '2027-01-01T09:00:00Z' }] }
    if (path.endsWith('/folders')) return [{ id: 12, name: 'INBOX', role: 'inbox', unread: 0 }]
    return { messages: [{ id: 1, account_id: 5, folder_id: 12, subject: 'price', from_name: 'Zoe', from_addr: 'zoe@x.test', to: '', date: '2027-01-01T09:00:00Z', seen: true, answered: true, answered_by: 'ben', snippet: '' }], more: false }
  })
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: Mail }] })
  await router.push('/')
  const w = mount(defineComponent({ render: () => h(RouterView) }), { global: { plugins: [createPinia(), router] } })
  await flushPromises()
  expect(w.get('.bar select').text()).toContain('info@acme.test (shared)')
  expect(w.get('.list .row').text()).toContain('Answered by ben')
  await w.get('[aria-label="More"]').trigger('click')
  expect(w.findAll('button').some((b) => b.text() === 'Disconnect')).toBe(false)
  expect(w.findAll('button').some((b) => b.text() === 'Signature')).toBe(true)
  w.unmount()
})
