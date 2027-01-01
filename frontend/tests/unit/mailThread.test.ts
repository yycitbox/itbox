import { expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import MessageView from '../../src/components/mail/MessageView.vue'

const message = (thread: object[]) => ({ id: 9, account_id: 3, folder_id: 12, subject: 'Re: offer', from: { email: 'sara@x.test' }, to_list: [], cc_list: [], text: 'yes', html: '', files: [], date: '2027-01-01T10:00:00Z', seen: true, flagged: false, role: 'inbox', thread })
const view = (thread: object[]) => mount(MessageView, { props: { message: message(thread) as never, me: 'ann@acme.test', folders: [], ai: false }, global: { plugins: [createPinia()] } })

it('lists the rest of the conversation and opens one', async () => {
  const other = { id: 7, from_name: 'Ann Lee', from_addr: 'ann@acme.test', date: '2027-01-01T09:00:00Z', snippet: 'Here is our offer', seen: true }
  const w = view([other])
  const rows = w.findAll('.thread button')
  expect(rows).toHaveLength(1)
  expect(rows[0].text()).toContain('Ann Lee')
  expect(rows[0].text()).toContain('Here is our offer')
  await rows[0].trigger('click')
  expect(w.emitted('open')).toEqual([[other]])
})

it('says nothing about a message on its own', () => {
  expect(view([]).find('.thread').exists()).toBe(false)
})
