import { describe, it, expect, vi, beforeEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import SettingsUpdate from '../../src/components/SettingsUpdate.vue'
import { api } from '../../src/api/client'

const status = { current: '1.3.1', latest: '1.4.0', available: true, state: '', message: '' }

describe('updating from Settings', () => {
  beforeEach(() => vi.restoreAllMocks())

  it('asks before updating, then shows it is running', async () => {
    vi.spyOn(api, 'get').mockResolvedValue(status)
    const post = vi.spyOn(api, 'post').mockResolvedValue({ ...status, state: 'running' })
    const w = mount(SettingsUpdate)
    await flushPromises()
    expect(w.text()).toContain('1.4.0')
    await w.get('[data-testid=update-start]').trigger('click')
    expect(post).not.toHaveBeenCalled()
    await w.get('[data-testid=update-confirm]').trigger('click')
    await flushPromises()
    expect(post).toHaveBeenCalledWith('/platform/update')
    expect(w.text()).toContain('Updating')
    w.unmount()
  })

  it('offers no button on the newest version, and shows why an update failed', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({ ...status, available: false, state: 'failed', message: 'No connection' })
    const w = mount(SettingsUpdate)
    await flushPromises()
    expect(w.find('[data-testid=update-start]').exists()).toBe(false)
    expect(w.text()).toContain('No connection')
    w.unmount()
  })

  const notes = [{ version: '1.4.0', sections: [{ title: 'Phone System', items: ['Set up a phone by QR code.'] }] }]

  it('says what the new release changes before the button is pressed', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({ ...status, notes })
    const w = mount(SettingsUpdate)
    await flushPromises()
    expect(w.text()).toContain("What's new in 1.4.0")
    expect(w.text()).toContain('Phone System')
    expect(w.text()).toContain('Set up a phone by QR code.')
    expect(w.find('details').exists()).toBe(false)
    await w.get('[data-testid=update-start]').trigger('click')
    expect(w.text()).toContain('Set up a phone by QR code.')
    w.unmount()
  })

  it('keeps the installed release’s notes folded away', async () => {
    const own = [{ ...notes[0], version: '1.3.1' }]
    vi.spyOn(api, 'get').mockResolvedValue({ ...status, latest: '1.3.1', available: false, notes: own })
    const w = mount(SettingsUpdate)
    await flushPromises()
    const details = w.get('details')
    expect(details.attributes('open')).toBeUndefined()
    expect(details.get('summary').text()).toBe("What's new in 1.3.1")
    expect(details.text()).toContain('Set up a phone by QR code.')
    w.unmount()
  })

  it('shows nothing extra without notes', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({ ...status, notes: [] })
    const w = mount(SettingsUpdate)
    await flushPromises()
    expect(w.text()).not.toContain("What's new")
    expect(w.find('[data-testid=update-start]').exists()).toBe(true)
    w.unmount()
  })
})
