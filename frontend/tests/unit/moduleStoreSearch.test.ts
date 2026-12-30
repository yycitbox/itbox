import { describe, it, expect, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import ModuleStore from '../../src/views/ModuleStore.vue'
import { useModulesStore } from '../../src/stores/modules'
import type { Manifest } from '../../src/api/types'

const module = (id: string, name: string, description: string, category: string) =>
  ({ id, name, description, category, version: '1.0.0', available: true, config_schema: [], routes: [] }) as unknown as Manifest

describe('searching the Module Store', () => {
  it('filters by name, description or category, and says when nothing matches', async () => {
    const pinia = createPinia()
    setActivePinia(pinia)
    const store = useModulesStore()
    store.catalog = [
      module('wiki', 'Wiki', 'Pages your team writes together', 'collaboration'),
      module('vpn-netbird', 'VPN (Netbird)', 'Reach the office from home', 'network'),
    ]
    vi.spyOn(store, 'refreshStatus').mockResolvedValue()
    vi.spyOn(store, 'checkForUpdates').mockResolvedValue()
    const w = mount(ModuleStore, { global: { plugins: [pinia], stubs: { RouterLink: true } } })
    await flushPromises()
    const names = () => w.findAll('.card h2').map((h) => h.text())
    const search = w.get('input[type=search]')

    await search.setValue('  netBIRD ')
    expect(names()).toEqual(['VPN (Netbird)'])
    await search.setValue('writes together')
    expect(names()).toEqual(['Wiki'])
    await search.setValue('network')
    expect(names()).toEqual(['VPN (Netbird)'])
    await search.setValue('zzz')
    expect(names()).toEqual([])
    expect(w.text()).toContain('No module matches your search.')
    await search.setValue('')
    expect(names()).toHaveLength(2)
    w.unmount()
  })
})
