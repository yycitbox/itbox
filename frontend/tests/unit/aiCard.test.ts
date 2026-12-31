import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { api, ApiError } from '../../src/api/client'
import AiCard from '../../src/components/AiCard.vue'
import AiAssistant from '../../src/views/AiAssistant.vue'

afterEach(() => vi.restoreAllMocks())

const ready = { supported: true, on: false, state: 'ready', name: 'NVIDIA RTX 3090', memory_gb: 24, active: false, changing: false }
const show = async (card: object) => {
  vi.spyOn(api, 'get').mockResolvedValue(card)
  const w = mount(AiCard)
  await flushPromises()
  return w
}

it('shows nothing on a platform without the switch', async () => {
  vi.spyOn(api, 'get').mockRejectedValue(new ApiError(404, 'not found'))
  const w = mount(AiCard)
  await flushPromises()
  expect(w.text()).toBe('')
  expect((await show({ ...ready, supported: false })).text()).toBe('')
})

it('says when there is no card', async () => {
  const w = await show({ supported: true, on: false, state: 'none' })
  expect(w.text()).toContain('No NVIDIA graphics card was found. The assistant runs on the processor.')
  expect(w.find('button').exists()).toBe(false)
})

it('says what is missing when Docker cannot use the card', async () => {
  const w = await show({ supported: true, on: false, state: 'no_toolkit' })
  expect(w.text()).toContain('Install the NVIDIA Container Toolkit on the server.')
  expect(w.find('button').exists()).toBe(false)
})

it('offers a ready card, and switches it on', async () => {
  const w = await show(ready)
  expect(w.text()).toContain('NVIDIA RTX 3090, 24 GB of memory.')
  expect(w.text()).toContain('several GB')
  expect(w.get('button').text()).toBe('Use the graphics card')
  const put = vi.spyOn(api, 'put').mockResolvedValue(undefined)
  vi.spyOn(api, 'get').mockResolvedValue({ ...ready, on: true, active: true })
  await w.get('button').trigger('click')
  await flushPromises()
  expect(put).toHaveBeenCalledWith('/modules/ai-assistant/gpu', { on: true })
  expect(w.get('button').text()).toBe('Stop using it')
  expect(w.emitted('changed')).toHaveLength(1)
})

it('switches a card off', async () => {
  const w = await show({ ...ready, on: true, active: true })
  expect(w.text()).not.toContain('on the processor')
  expect(w.findAll('button')).toHaveLength(1)
  const put = vi.spyOn(api, 'put').mockResolvedValue(undefined)
  await w.get('button').trigger('click')
  await flushPromises()
  expect(put).toHaveBeenCalledWith('/modules/ai-assistant/gpu', { on: false })
})

it('says why a switched-on card is not used, and lets it be switched off', async () => {
  const w = await show({ supported: true, on: true, state: 'no_toolkit' })
  expect(w.text()).toContain('Install the NVIDIA Container Toolkit')
  expect(w.text()).toContain('It is running on the processor for now.')
  expect(w.get('button').text()).toBe('Stop using it')
})

it('says when the card was switched on but is not in use, and can try again', async () => {
  const w = await show({ ...ready, on: true })
  expect(w.text()).toContain('It is running on the processor for now.')
  expect(w.text()).toContain('system log')
  expect(w.findAll('button').map((b) => b.text())).toEqual(['Stop using it', 'Try again'])
  const put = vi.spyOn(api, 'put').mockResolvedValue(undefined)
  await w.findAll('button')[1].trigger('click')
  await flushPromises()
  expect(put).toHaveBeenCalledWith('/modules/ai-assistant/gpu', { on: true })
})

it('waits while the assistant is being set up, then reloads the models', async () => {
  vi.useFakeTimers()
  const w = await show({ ...ready, on: true, changing: true })
  expect(w.text()).toContain('several minutes')
  expect(w.find('button').exists()).toBe(false)
  expect(w.text()).not.toContain('on the processor')
  // The platform may not answer for a moment while things restart.
  vi.spyOn(api, 'get').mockRejectedValueOnce(new ApiError(502, 'bad gateway')).mockResolvedValue({ ...ready, on: true, active: true })
  await vi.advanceTimersByTimeAsync(3000)
  expect(w.text()).toContain('several minutes')
  await vi.advanceTimersByTimeAsync(3000)
  expect(w.text()).toContain('Stop using it')
  expect(w.emitted('changed')).toHaveLength(1)
  w.unmount()
  vi.useRealTimers()
})

it('shows why a change was refused', async () => {
  const w = await show(ready)
  vi.spyOn(api, 'put').mockRejectedValue(new ApiError(409, '{"detail":"AI Assistant is already being changed."}'))
  await w.get('button').trigger('click')
  await flushPromises()
  expect(w.get('[role="alert"]').text()).toBe('AI Assistant is already being changed.')
  expect(w.emitted('changed')).toBeUndefined()
})

it('is on the AI page, which warns when the chosen model no longer fits', async () => {
  const status = {
    hardware: { memory_gb: 16, threads: 8, free_disk_gb: 50, avx2: true },
    models: [{ id: 'large', tag: 'qwen3.5:27b', download_gb: 17, needs_gb: 20, downloaded: true, unfit: 'card' }],
    chosen: 'large', recommended: 'standard', state: 'ready', progress: 0,
  }
  const get = vi.spyOn(api, 'get').mockImplementation(async (path) => (path === '/ai/status' ? status : ready) as never)
  const w = mount(AiAssistant, { global: { stubs: { RouterLink: RouterLinkStub } } })
  await flushPromises()
  expect(w.findComponent(AiCard).exists()).toBe(true)
  expect(w.get('.model .error-message').text()).toContain('graphics card')
  expect(w.text()).toContain('Large')
  get.mockClear()
  w.findComponent(AiCard).vm.$emit('changed')
  await flushPromises()
  expect(get).toHaveBeenCalledWith('/ai/status')
  w.unmount()
})
