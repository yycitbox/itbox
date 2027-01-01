import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createMemoryHistory, createRouter, RouterView } from 'vue-router'
import { defineComponent, h } from 'vue'
import { api } from '../../src/api/client'
import Compose from '../../src/components/mail/Compose.vue'
import Mail from '../../src/views/portal/Mail.vue'
import MailCard from '../../src/components/MailCard.vue'
import { usePortalModulesStore } from '../../src/stores/portalModules'

afterEach(() => vi.restoreAllMocks())

const accounts = [
  { id: 3, address: 'ann@acme.test', name: 'Ann', problem: '', synced_at: null, signature: 'Ann Lee\nSales' },
  { id: 4, address: 'info@acme.test', name: 'Info', problem: '', synced_at: null, signature: 'Acme' },
]
const draft = (text: string, extra: object = {}) => ({ account: 3, to: '', cc: '', bcc: '', subject: '', text, kept: [], ...extra })

function compose(start: object, ai = false) {
  const pinia = createPinia()
  const w = mount(Compose, { props: { start: start as never, accounts, ai }, global: { plugins: [pinia] } })
  usePortalModulesStore(pinia)
  return w
}
const body = (w: ReturnType<typeof compose>) => (w.get('textarea').element as HTMLTextAreaElement).value

it('puts the signature under a new message, and above what is quoted', () => {
  expect(body(compose(draft('')))).toBe('\n\n-- \nAnn Lee\nSales')
  const quoted = '\n\nSara wrote:\n> hi'
  expect(body(compose(draft(quoted, { reply_to: 9 })))).toBe('\n\n-- \nAnn Lee\nSales\n\nSara wrote:\n> hi')
})

it('leaves a saved draft as it was', () => {
  expect(body(compose(draft('as saved', { draft_id: 5 })))).toBe('as saved')
})

it('changes the signature with the mailbox it is sent from', async () => {
  const w = compose(draft(''))
  await w.get('select').setValue(4)
  expect(body(w)).toBe('\n\n-- \nAcme')
})

it('does not count the signature as something the person wrote', () => {
  const w = compose(draft(''))
  expect((w.vm as unknown as { mayLeave: () => boolean }).mayLeave()).toBe(true)
})

it('keeps the signature out of the words the AI corrects, and puts it back', async () => {
  const post = vi.spyOn(api, 'post').mockResolvedValue({ text: 'Hello Sara.' })
  const w = compose(draft(''), true)
  await w.get('textarea').setValue('helo sara\n\n-- \nAnn Lee\nSales')
  await w.findAll('button').find((b) => b.text().replace(' ▾', '') === 'AI')!.trigger('click')
  await w.findAll('button').find((b) => b.text() === 'Fix mistakes')!.trigger('click')
  await flushPromises()
  expect(post).toHaveBeenCalledWith('/portal/ai/write', { text: 'helo sara', do: 'fix' })
  await w.findAll('button').find((b) => b.text() === 'Use this text')!.trigger('click')
  expect(body(w)).toBe('Hello Sara.\n\n-- \nAnn Lee\nSales')
})

it('shows the signature on a mail the assistant prepared', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({ accounts })
  const post = vi.spyOn(api, 'post').mockResolvedValue(undefined)
  const w = mount(MailCard, { props: { offer: { to: 'sara@x.test', subject: 'Hi', text: 'Hello.' } }, global: { plugins: [createPinia()] } })
  await flushPromises()
  await w.get('form').trigger('submit')
  await flushPromises()
  expect(post.mock.calls[0][1]).toMatchObject({ text: 'Hello.\n\n-- \nAnn Lee\nSales' })
})

it('is set from the menu of the Mail page', async () => {
  vi.spyOn(api, 'get').mockImplementation(async (path: string) => {
    if (path === '/portal/email/setup') return { configured: true, accounts: [{ ...accounts[0], synced_at: '2027-01-01T09:00:00Z' }] }
    if (path.endsWith('/folders')) return [{ id: 12, name: 'INBOX', role: 'inbox', unread: 0 }]
    return { messages: [], more: false }
  })
  const put = vi.spyOn(api, 'put').mockResolvedValue(undefined)
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: Mail }] })
  await router.push('/')
  const w = mount(defineComponent({ render: () => h(RouterView) }), { global: { plugins: [createPinia(), router] } })
  await flushPromises()
  await w.get('[aria-label="More"]').trigger('click')
  await w.findAll('button').find((b) => b.text() === 'Signature')!.trigger('click')
  const box = w.get('form.signature textarea')
  expect((box.element as HTMLTextAreaElement).value).toBe('Ann Lee\nSales')
  await box.setValue('Ann')
  await w.get('form.signature').trigger('submit')
  await flushPromises()
  expect(put).toHaveBeenCalledWith('/portal/email/accounts/3/signature', { signature: 'Ann' })
  w.unmount()
})
