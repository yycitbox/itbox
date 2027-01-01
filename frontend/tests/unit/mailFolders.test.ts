import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createMemoryHistory, createRouter, RouterView } from 'vue-router'
import { defineComponent, h } from 'vue'
import { api } from '../../src/api/client'
import Mail from '../../src/views/portal/Mail.vue'

afterEach(() => vi.restoreAllMocks())

async function page() {
  vi.spyOn(api, 'get').mockImplementation(async (path: string) => {
    if (path === '/portal/email/setup') return { configured: true, accounts: [{ id: 3, address: 'ann@acme.test', synced_at: '2027-01-01T09:00:00Z', problem: '' }] }
    if (path.endsWith('/folders')) return [{ id: 12, name: 'INBOX', role: 'inbox', unread: 0 }, { id: 14, name: 'Work/Clients', role: '', unread: 0 }]
    return { messages: [], more: false }
  })
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: Mail }] })
  await router.push('/')
  const w = mount(defineComponent({ render: () => h(RouterView) }), { global: { plugins: [createPinia(), router] } })
  await flushPromises()
  const menu = () => w.get('[aria-label="More"]').trigger('click')
  const button = (text: string) => w.findAll('button').find((b) => b.text() === text)
  return { w, menu, button }
}

it('makes a folder', async () => {
  const post = vi.spyOn(api, 'post').mockResolvedValue({ id: 15 })
  const p = await page()
  await p.menu()
  // The inbox keeps its name.
  expect(p.button('Rename folder')).toBeUndefined()
  await p.button('New folder')!.trigger('click')
  await p.w.get('form.folder-name input').setValue('Invoices')
  await p.w.get('form.folder-name').trigger('submit')
  await flushPromises()
  expect(post).toHaveBeenCalledWith('/portal/email/accounts/3/folders', { name: 'Invoices' })
  p.w.unmount()
})

it('renames a folder the person made', async () => {
  const put = vi.spyOn(api, 'put').mockResolvedValue(undefined)
  const p = await page()
  await p.w.findAll('.folders button')[1].trigger('click')
  await flushPromises()
  await p.menu()
  await p.button('Rename folder')!.trigger('click')
  const input = p.w.get('form.folder-name input')
  expect((input.element as HTMLInputElement).value).toBe('Clients')
  await input.setValue('Customers')
  await p.w.get('form.folder-name').trigger('submit')
  await flushPromises()
  expect(put).toHaveBeenCalledWith('/portal/email/accounts/3/folders/14', { name: 'Customers' })
  p.w.unmount()
})

it('deletes a folder the person made, after asking', async () => {
  const del = vi.spyOn(api, 'delete').mockResolvedValue(undefined)
  const ask = vi.fn().mockReturnValueOnce(false).mockReturnValue(true)
  vi.stubGlobal('confirm', ask)
  const p = await page()
  await p.menu()
  // The inbox stays.
  expect(p.button('Delete folder')).toBeUndefined()
  await p.menu() // close it again
  await p.w.findAll('.folders button')[1].trigger('click')
  await flushPromises()
  await p.menu()
  await p.button('Delete folder')!.trigger('click')
  expect(del).not.toHaveBeenCalled()
  await p.menu()
  await p.button('Delete folder')!.trigger('click')
  await flushPromises()
  expect(ask).toHaveBeenCalledWith('Delete the folder “Clients”?')
  expect(del).toHaveBeenCalledWith('/portal/email/accounts/3/folders/14')
  vi.unstubAllGlobals()
  p.w.unmount()
})
