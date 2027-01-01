import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createMemoryHistory, createRouter, RouterView } from 'vue-router'
import { defineComponent, h } from 'vue'
import { api } from '../../src/api/client'
import Mail from '../../src/views/portal/Mail.vue'

afterEach(() => vi.restoreAllMocks())

const folders = [{ id: 12, name: 'INBOX', role: 'inbox', unread: 0 }, { id: 13, name: 'Trash', role: 'trash', unread: 0 }]
const message = (id: number, folder_id: number) => ({ id, account_id: 3, folder_id, subject: `m${id}`, from_name: 'Sara', from_addr: 'sara@x.test', to: 'ann@acme.test', date: '2027-01-01T09:00:00Z', seen: true, flagged: false, answered: false, has_files: false, snippet: '' })

async function page() {
  vi.spyOn(api, 'get').mockImplementation(async (path: string) => {
    if (path === '/portal/email/setup') return { configured: true, accounts: [{ id: 3, address: 'ann@acme.test', synced_at: '2027-01-01T09:00:00Z', problem: '' }] }
    if (path.endsWith('/folders')) return folders
    const folder = Number(new URLSearchParams(path.split('?')[1]).get('folder'))
    return { messages: [message(folder * 10 + 1, folder), message(folder * 10 + 2, folder)], more: false }
  })
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: Mail }] })
  await router.push('/')
  const w = mount(defineComponent({ render: () => h(RouterView) }), { global: { plugins: [createPinia(), router] } })
  await flushPromises()
  const button = (text: string) => w.findAll('button').find((b) => b.text().replace(' ▾', '') === text)
  const click = async (text: string) => {
    await button(text)!.trigger('click')
    await flushPromises()
  }
  const ticks = () => w.findAll<HTMLInputElement>('.item input[type="checkbox"]')
  return { w, button, click, ticks }
}

it('deletes the ticked messages in one request', async () => {
  const post = vi.spyOn(api, 'post').mockResolvedValue(undefined)
  const p = await page()
  expect(p.button('Delete')).toBeUndefined()
  await p.ticks()[1].setValue(true)
  expect(p.w.text()).toContain('1 selected')
  await p.click('Delete')
  expect(post).toHaveBeenCalledWith('/portal/email/messages/bulk', { do: 'delete', ids: [122] })
  expect(p.w.text()).not.toContain('selected')
  p.w.unmount()
})

it('selects all, marks them and moves them', async () => {
  const post = vi.spyOn(api, 'post').mockResolvedValue(undefined)
  const p = await page()
  await p.ticks()[0].setValue(true)
  await p.w.get('input[aria-label="Select all"]').setValue(true)
  expect(p.w.text()).toContain('2 selected')
  await p.click('Mark unread')
  expect(post).toHaveBeenLastCalledWith('/portal/email/messages/bulk', { do: 'unread', ids: [121, 122] })
  await p.ticks()[0].setValue(true)
  await p.click('Move to…')
  await p.w.findAll('.selection button').find((b) => b.text() === 'Trash')!.trigger('click')
  await flushPromises()
  expect(post).toHaveBeenLastCalledWith('/portal/email/messages/bulk', { do: 'move', ids: [121], folder: 13 })
  p.w.unmount()
})

it('asks before deleting from Trash or emptying it', async () => {
  const post = vi.spyOn(api, 'post').mockResolvedValue(undefined)
  const ask = vi.spyOn(window, 'confirm').mockReturnValue(false)
  const p = await page()
  expect(p.button('Empty Trash')).toBeUndefined()
  await p.w.findAll('.folders button')[1].trigger('click')
  await flushPromises()
  await p.ticks()[0].setValue(true)
  await p.click('Delete')
  await p.ticks()[0].setValue(false)
  await p.click('Empty Trash')
  expect(ask).toHaveBeenCalledTimes(2)
  expect(post).not.toHaveBeenCalled()
  ask.mockReturnValue(true)
  await p.click('Empty Trash')
  expect(post).toHaveBeenCalledWith('/portal/email/accounts/3/folders/13/empty')
  p.w.unmount()
})
