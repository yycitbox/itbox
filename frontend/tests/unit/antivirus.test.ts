import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { api, ApiError } from '../../src/api/client'
import Antivirus from '../../src/views/Antivirus.vue'

const item = { id: 7, threat: 'Test.Virus', source: 'upload', path: '/alice/bad.exe', user: 'alice', size: 2048, at: '2027-01-01T08:00:00Z' }
const event = { at: '2027-01-01T08:00:00Z', kind: 'skipped', path: '/company/big.iso', user: '', threat: '', detail: 'too large to scan (300 bytes, x)' }

let state = 'working'
let running = true

beforeEach(() => {
  setActivePinia(createPinia())
  state = 'working'
  running = true
  vi.spyOn(api, 'get').mockImplementation(async (path: string): Promise<any> => {
    if (path === '/antivirus/status') return { state, engine: '1.5.5', definitions: '2027-01-01T08:00:00Z' }
    if (path === '/antivirus/quarantine') return { items: [item] }
    if (path === '/antivirus/events') return { events: [event] }
    if (path === '/modules') return { catalog: [], links: {}, updates: {}, statuses: running ? [{ module_id: 'antivirus', status: 'running' }] : [] }
    return {}
  })
})
afterEach(() => vi.restoreAllMocks())

const show = async () => {
  const w = mount(Antivirus, { global: { stubs: { RouterLink: RouterLinkStub } } })
  await flushPromises()
  return w
}
const press = async (w: Awaited<ReturnType<typeof show>>, label: string) => {
  await w.findAll('button').find((b) => b.text() === label)!.trigger('click')
  await flushPromises()
}

it('shows the scanner, what is quarantined and what happened', async () => {
  const w = await show()
  expect(w.text()).toContain('Working')
  expect(w.text()).toContain('2027')
  expect(w.text()).toContain('/alice/bad.exe')
  expect(w.text()).toContain('Test.Virus')
  expect(w.text()).toContain('/company/big.iso')
  expect(w.text()).toContain('Not scanned')
})

it('says when the scanner is down', async () => {
  state = 'down'
  const w = await show()
  expect(w.text()).toContain('Files are being saved without a virus check')
})

it('says when the module is not running', async () => {
  running = false
  const w = await show()
  expect(w.text()).toContain("Antivirus module isn't running")
  expect(w.text()).not.toContain('/alice/bad.exe')
})

it('asks before restoring or deleting', async () => {
  const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
  const post = vi.spyOn(api, 'post').mockResolvedValue(undefined)
  const del = vi.spyOn(api, 'delete').mockResolvedValue(undefined)
  const w = await show()
  await press(w, 'Restore')
  await press(w, 'Delete')
  expect(confirm).toHaveBeenCalledTimes(2)
  expect(post).not.toHaveBeenCalled()
  expect(del).not.toHaveBeenCalled()
  confirm.mockReturnValue(true)
  await press(w, 'Restore')
  await press(w, 'Delete')
  expect(post).toHaveBeenCalledWith('/antivirus/quarantine/7/restore', {})
  expect(del).toHaveBeenCalledWith('/antivirus/quarantine/7')
})

it('shows why a restore failed', async () => {
  vi.spyOn(window, 'confirm').mockReturnValue(true)
  vi.spyOn(api, 'post').mockRejectedValue(new ApiError(409, JSON.stringify({ detail: 'A file with that name is already there.' })))
  const w = await show()
  await press(w, 'Restore')
  expect(w.text()).toContain('A file with that name is already there.')
})

it('says the new name when the old one was taken', async () => {
  vi.spyOn(window, 'confirm').mockReturnValue(true)
  vi.spyOn(api, 'post').mockResolvedValue({ path: '/alice/bad (2).exe' })
  const w = await show()
  await press(w, 'Restore')
  expect(w.text()).toContain('Restored as /alice/bad (2).exe')
})
