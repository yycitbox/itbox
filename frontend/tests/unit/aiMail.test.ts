import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createMemoryHistory, createRouter, RouterView } from 'vue-router'
import { defineComponent, h } from 'vue'
import { api } from '../../src/api/client'
import Assistant from '../../src/views/portal/Assistant.vue'
import Mail from '../../src/views/portal/Mail.vue'
import MailCard from '../../src/components/MailCard.vue'
import Compose from '../../src/components/mail/Compose.vue'
import MessageView from '../../src/components/mail/MessageView.vue'
import RichText from '../../src/components/mail/RichText.vue'
import PlanCard from '../../src/components/PlanCard.vue'
import { usePortalModulesStore } from '../../src/stores/portalModules'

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

const offer = { to: 'ali@acme.test', subject: 'Meeting moved', text: 'Hello Ali', account: 3, reply_to: 7 }

it('offers a mail that is sent only on Send', async () => {
  const post = vi.spyOn(api, 'post').mockResolvedValue({})
  const w = await assistant([{ type: 'offer', mail: offer, request: 'tell Ali' }], 'tell Ali the meeting moves')
  const card = w.get('.mail-card')
  expect(post).not.toHaveBeenCalled()
  await card.get('textarea').setValue('Hello Ali, it moves to Monday.')
  await card.get('form').trigger('submit')
  await flushPromises()
  expect(post).toHaveBeenCalledWith('/portal/email/send', {
    account: 3, reply_to: 7, to: 'ali@acme.test', subject: 'Meeting moved', text: 'Hello Ali, it moves to Monday.', draft: false,
  })
  expect(card.text()).toContain('Message sent')
})

it('keeps what was typed when sending fails', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({ accounts: [{ id: 3, address: 'ann@acme.test' }] })
  vi.spyOn(api, 'post').mockRejectedValue(new Error('down'))
  const w = mount(MailCard, { props: { offer: { to: '', subject: '', text: 'Hi', account: 3, choices: ['a@x.test', 'b@x.test'] } }, global: { stubs: { RouterLink: RouterLinkStub } } })
  await flushPromises()
  // Nobody to send to yet.
  expect(w.get('button[type=submit]').attributes('disabled')).toBeDefined()
  expect(w.findAll('datalist option')).toHaveLength(2)
  await w.get('input[type=text]').setValue('a@x.test')
  await w.get('form').trigger('submit')
  await flushPromises()
  expect(w.find('[role=alert]').exists()).toBe(true)
  expect((w.get('textarea').element as HTMLTextAreaElement).value).toBe('Hi')
  expect(w.emitted('saved')).toBeUndefined()
})

const opened = { id: 9, account_id: 3, folder_id: 12, subject: 'Our offer', from: { name: 'Sara Lee', email: 'sara@northwind.test' }, to_list: [], cc_list: [], text: 'See you Tuesday', html: '', files: [], date: '2026-12-29T09:00:00Z', seen: true, role: 'inbox' }

it('puts the meeting in a message on a card, saved only on Save', async () => {
  const post = vi.spyOn(api, 'post').mockResolvedValue({ plan: { kind: 'event', title: 'Sign with Sara', date: '2027-01-05', start: '15:00', end: '', book: 'personal' } })
  const pinia = createPinia()
  const modules = usePortalModulesStore(pinia)
  modules.calendarAvailable = true
  const w = mount(MessageView, { props: { message: opened as never, me: 'ann@acme.test', folders: [], ai: true }, global: { plugins: [pinia], stubs: { RouterLink: RouterLinkStub } } })
  const button = (name: string) => w.findAll('button').find((b) => b.text().replace(' ▾', '') === name)!
  // Folded away until asked for.
  expect(button('Add to calendar')).toBeUndefined()
  await button('AI').trigger('click')
  await button('Add to calendar').trigger('click')
  await flushPromises()
  expect(post).toHaveBeenCalledTimes(1)
  expect(post).toHaveBeenCalledWith('/portal/ai/email-plan', { id: 9, kind: 'event' })
  expect(w.getComponent(PlanCard).props('offer')).toMatchObject({ title: 'Sign with Sara', date: '2027-01-05' })
  // Another message: the card of the last one goes.
  await w.setProps({ message: { ...opened, id: 10 } as never })
  expect(w.findComponent(PlanCard).exists()).toBe(false)
})

const reply = { account: 3, to: 'sara@northwind.test', cc: '', bcc: '', subject: 'Re: Our offer', text: '\n\nOn Tuesday Sara wrote:\n> We can deliver', reply_to: 7, kept: [] }

it('helps with what is being written and leaves the quoted message alone', async () => {
  const post = vi.spyOn(api, 'post').mockResolvedValue({ text: 'I cannot come tomorrow.' })
  const w = mount(Compose, { props: { start: reply, accounts: [], ai: true }, global: { plugins: [createPinia()] } })
  const box = () => w.get('textarea').element as HTMLTextAreaElement
  const words = () => w.get('.ProseMirror').text()
  await flushPromises()
  const button = (name: string) => w.findAll('button').find((b) => b.text().replace(' ▾', '') === name)!
  const menu = () => button('AI').trigger('click')
  // Nothing typed: the menu says why, and offers to write the answer.
  await menu()
  expect(button('Fix mistakes')).toBeUndefined()
  expect(w.text()).toContain('Type your message first')
  expect(button('Suggest a reply')).toBeDefined()
  w.findComponent(RichText).vm.$emit('update:modelValue', '<p>i cant come tomorow</p>')
  await flushPromises()
  await menu()
  await menu()
  await button('Fix mistakes').trigger('click')
  await flushPromises()
  expect(post).toHaveBeenCalledWith('/portal/ai/write', { text: 'i cant come tomorow', do: 'fix' })
  // Shown first; what was typed stays until it is taken.
  expect(words()).toBe('i cant come tomorow')
  await button('Use this text').trigger('click')
  await flushPromises()
  expect(words()).toBe('I cannot come tomorrow.')
  expect(box().value).toBe('On Tuesday Sara wrote:\n> We can deliver')
  await menu()
  await button('فارسی').trigger('click')
  await flushPromises()
  expect(post).toHaveBeenLastCalledWith('/portal/ai/write', { text: 'I cannot come tomorrow.', do: 'translate', to: 'fa' })
})

it('writes a suggested reply into an empty answer', async () => {
  const post = vi.spyOn(api, 'post').mockResolvedValue({ text: 'Thank you, we accept.' })
  const w = mount(Compose, { props: { start: reply, accounts: [], ai: true }, global: { plugins: [createPinia()] } })
  const button = (name: string) => w.findAll('button').find((b) => b.text().replace(' ▾', '') === name)!
  await button('AI').trigger('click')
  await button('Suggest a reply').trigger('click')
  await flushPromises()
  expect(post).toHaveBeenCalledWith('/portal/ai/email', { id: 7, do: 'reply' })
  await button('Use this text').trigger('click')
  await flushPromises()
  expect(w.get('.ProseMirror').text()).toBe('Thank you, we accept.')
  expect((w.get('textarea').element as HTMLTextAreaElement).value).toBe('On Tuesday Sara wrote:\n> We can deliver')
})

it('keeps the less used actions of a message in one menu', async () => {
  const patch = vi.spyOn(api, 'post').mockResolvedValue({})
  const w = mount(MessageView, { props: { message: opened as never, me: 'ann@acme.test', folders: [{ id: 5, name: 'Old', role: '', unread: 0 }], ai: false }, global: { plugins: [createPinia()] } })
  const button = (name: string) => w.findAll('button').find((b) => b.text().replace(' ▾', '') === name)!
  expect(w.findAll('.toolbar button').length).toBeLessThanOrEqual(6)
  expect(button('AI')).toBeUndefined()
  expect(button('Mark unread')).toBeUndefined()
  await w.get('button[aria-label="More"]').trigger('click')
  expect(button('Mark unread')).toBeDefined()
  await button('Old').trigger('click')
  await flushPromises()
  expect(patch).toHaveBeenCalledWith('/portal/email/messages/9/move', { folder: 5 })
  expect(w.emitted('changed')).toEqual([[true]])
})

it('keeps the top row of the Email page short', async () => {
  vi.spyOn(api, 'get').mockImplementation(async (path: string) => {
    if (path === '/portal/ai/status') return { ready: true }
    if (path === '/portal/email/setup') return { configured: true, accounts: [{ id: 1, address: 'a@acme.test', synced_at: 'x' }] }
    if (path.endsWith('/folders')) return [{ id: 11, name: 'INBOX', role: 'inbox', unread: 0 }]
    return { messages: [], more: false }
  })
  const post = vi.spyOn(api, 'post').mockImplementation(async (path: string) => (path === '/portal/ai/email-search' ? { words: 'chairs' } : {}))
  const pinia = createPinia()
  usePortalModulesStore(pinia).modules['ai-assistant'] = true
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/portal/mail', name: 'portal-mail', component: Mail }] })
  router.push('/portal/mail')
  await router.isReady()
  const w = mount(defineComponent({ render: () => h(RouterView) }), { global: { plugins: [router, pinia] } })
  await flushPromises()
  const bar = w.get('.bar')
  const named = (name: string) => bar.get(`button[aria-label="${name}"]`)
  expect(bar.findAll('button')).toHaveLength(4)
  expect(bar.text()).not.toContain('Disconnect')
  await named('More').trigger('click')
  expect(bar.text()).toContain('Add mailbox')
  expect(bar.text()).toContain('Disconnect')
  await named('Check now').trigger('click')
  expect(post).toHaveBeenCalledWith('/portal/email/accounts/1/sync')
  // Asking in your own words is a switch.
  await named('Ask in your own words').trigger('click')
  expect(named('Ask in your own words').attributes('aria-pressed')).toBe('true')
  await bar.get('input[type=search]').setValue('what about the chairs')
  await bar.get('form').trigger('submit')
  await flushPromises()
  expect(post).toHaveBeenCalledWith('/portal/ai/email-search', { question: 'what about the chairs' })
  w.unmount()
})
