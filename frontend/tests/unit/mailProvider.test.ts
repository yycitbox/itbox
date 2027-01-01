import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { api } from '../../src/api/client'
import EmailAdmin from '../../src/views/EmailAdmin.vue'

afterEach(() => vi.restoreAllMocks())

const server = { host: 'imap.gmail.com', port: 993, security: 'tls' }

async function admin(provider: string) {
  vi.spyOn(api, 'get').mockResolvedValue({
    settings: { provider, imap: server, smtp: server, api_url: '', api_user: '' }, has_key: false,
    providers: [{ id: 'gmail', name: 'Gmail', imap: server, smtp: server }], accounts: [], people: [],
  })
  const w = mount(EmailAdmin, { global: { plugins: [createPinia()] } })
  await flushPromises()
  const button = (text: string) => w.findAll('button').find((b) => b.text() === text)
  return { w, button }
}

it('shows a chosen provider in one line until asked to change it', async () => {
  const put = vi.spyOn(api, 'put').mockResolvedValue(undefined)
  const p = await admin('gmail')
  expect(p.w.get('.provider-line').text()).toContain('Gmail')
  expect(p.w.find('form.provider').exists()).toBe(false)
  await p.button('Change')!.trigger('click')
  await p.w.get('form.provider').trigger('submit')
  await flushPromises()
  expect(put).toHaveBeenCalledWith('/email/settings', expect.objectContaining({ provider: 'gmail' }))
  // Saved: one line again.
  expect(p.w.find('form.provider').exists()).toBe(false)
})

it('keeps the form open when saving fails, and can be closed', async () => {
  vi.spyOn(api, 'put').mockRejectedValue(new Error('no'))
  const p = await admin('gmail')
  await p.button('Change')!.trigger('click')
  await p.w.get('form.provider').trigger('submit')
  await flushPromises()
  expect(p.w.find('form.provider').exists()).toBe(true)
  await p.button('Cancel')!.trigger('click')
  expect(p.w.find('.provider-line').exists()).toBe(true)
})

it('opens with the form when nothing is chosen yet', async () => {
  const p = await admin('')
  expect(p.w.find('form.provider').exists()).toBe(true)
  expect(p.button('Cancel')).toBeUndefined()
})
