import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { api, ApiError } from '../../src/api/client'
import AiCheck from '../../src/components/AiCheck.vue'
import AiAssistant from '../../src/views/AiAssistant.vue'

afterEach(() => vi.restoreAllMocks())

const global = { stubs: { RouterLink: RouterLinkStub } }
const ask = async (w: ReturnType<typeof mount>, text: string) => {
  await w.get('textarea').setValue(text)
  await w.get('form').trigger('submit')
  await flushPromises()
}
const checked = {
  outcome: 'checked',
  checkup: 'cannot_use',
  answer: 'Sara’s group does not allow it.',
  findings: [
    { status: 'ok', code: 'module_state', params: { module: 'File Share', status: 'running' } },
    { status: 'problem', code: 'access_refused', params: { person: 'Sara', module: 'File Share', groups: 'sales' }, fix: 'allow_under_access' },
    { status: 'unknown', code: 'folder_rules_not_checked' },
  ],
}

it('shows the answer, what was checked and how to fix it', async () => {
  const post = vi.spyOn(api, 'post').mockResolvedValue(checked)
  const w = mount(AiCheck, { global })
  await ask(w, 'Why can’t Sara open files?')
  expect(post).toHaveBeenCalledWith('/ai/check', { question: 'Why can’t Sara open files?' })
  expect(w.text()).toContain('Sara’s group does not allow it.')
  expect(w.text()).toContain('File Share is running.')
  expect(w.text()).toContain('Sara may not use File Share')
  expect(w.text()).toContain('Allow it under Access')
  // Each line says what its mark means to a screen reader too.
  expect(w.findAll('li [aria-label]').map((x) => x.attributes('aria-label'))).toEqual(['OK', 'Problem', 'Not checked'])
})

it('keeps a follow-up in the same chat', async () => {
  const post = vi.spyOn(api, 'post').mockResolvedValue({ ...checked, chat: 4, title: 'first' })
  const w = mount(AiCheck, { global })
  await ask(w, 'first')
  await ask(w, 'and Ali?')
  expect(post).toHaveBeenLastCalledWith('/ai/check', { question: 'and Ali?', chat: 4 })
})

it('lists the findings when there is no worded answer', async () => {
  vi.spyOn(api, 'post').mockResolvedValue({ ...checked, answer: '' })
  const w = mount(AiCheck, { global })
  await ask(w, 'q')
  expect(w.text()).toContain('File Share is running.')
})

it.each([
  ['cannot', 'I can’t check that yet'],
  ['change', 'I can’t change anything yet'],
  ['no_person', 'couldn’t find that person'],
  ['no_feature', 'which part of the system'],
  ['which_person', 'Sara Karimi, Sara Moradi'],
])('says plainly when it did not check: %s', async (outcome, words) => {
  vi.spyOn(api, 'post').mockResolvedValue({ outcome, answer: '', findings: [], choices: ['Sara Karimi', 'Sara Moradi'] })
  const w = mount(AiCheck, { global })
  await ask(w, 'q')
  expect(w.text()).toContain(words)
  expect(w.find('li').exists()).toBe(false)
})

it('keeps the question when asking fails', async () => {
  vi.spyOn(api, 'post').mockRejectedValue(new ApiError(429, '{"detail":"busy"}'))
  const w = mount(AiCheck, { global })
  await ask(w, 'q')
  expect(w.get('[role="alert"]').text()).toContain('busy')
  expect((w.get('textarea').element as HTMLTextAreaElement).value).toBe('q')
})

it('is on the AI Assistant page only when a model is ready', async () => {
  const status = { hardware: { memory_gb: 8, threads: 8, free_disk_gb: 50, avx2: true }, models: [], chosen: 'light', recommended: 'light', progress: 0 }
  for (const state of ['downloading', 'ready']) {
    vi.spyOn(api, 'get').mockResolvedValue({ ...status, state })
    const w = mount(AiAssistant, { global })
    await flushPromises()
    expect(w.findComponent(AiCheck).exists(), state).toBe(state === 'ready')
    w.unmount()
  }
})

it('shows whom and what it checked, so a wrong guess is seen', async () => {
  vi.spyOn(api, 'post').mockResolvedValue({ ...checked, person: 'Ali Rezaei', feature: 'File Share' })
  const w = mount(AiCheck, { global })
  await ask(w, 'q')
  expect(w.text()).toContain('Checked for: Ali Rezaei, File Share')
})

it('marks an old log entry as a record, not a fault, and words the new findings', async () => {
  vi.spyOn(api, 'post').mockResolvedValue({
    ...checked,
    findings: [
      { status: 'info', code: 'log_line', params: { at: '2026-12-30T08:00:00Z', source: 'wiki', message: 'boom' } },
      { status: 'unknown', code: 'access_not_by_group', params: { module: 'VPN' } },
      { status: 'problem', code: 'server_unreachable', params: { module: 'Chat', server: 'hall' }, fix: 'check_server' },
      { status: 'unknown', code: 'main_server_only' },
    ],
  })
  const w = mount(AiCheck, { global })
  await ask(w, 'q')
  expect(w.get('li [aria-label]').attributes('aria-label')).toBe('Record')
  expect(w.text()).toContain('does not show who has it')
  expect(w.text()).toContain('the second server hall')
  expect(w.text()).toContain('Check that the second server')
  expect(w.text()).toContain('Only the main server')
})

it('lists past chats and reopens one with what was found', async () => {
  const today = new Date().toISOString()
  const chat = { id: 4, title: 'Wiki broken', updated: today }
  const get = vi.spyOn(api, 'get').mockImplementation(async (path: string) =>
    path.startsWith('/ai/chats?')
      ? { chats: [chat], more: false }
      : {
          chat,
          messages: [
            { id: 1, question: 'why is the wiki broken?', answer: 'It is stopped.', state: 'done', created: today, detail: { quick: [{ status: 'problem', code: 'module_state', params: { module: 'Wiki', status: 'stopped' } }] } },
            { id: 2, question: 'and Sara?', answer: checked.answer, state: 'done', created: today, detail: { check: checked } },
          ],
        },
  )
  const w = mount(AiCheck, { global })
  await flushPromises()
  await w.get('.chat-list button.open').trigger('click')
  await flushPromises()
  expect(get).toHaveBeenLastCalledWith('/ai/chats/4')
  for (const words of ['why is the wiki broken?', 'It is stopped.', 'Wiki is stopped.', 'and Sara?', 'Sara may not use File Share']) {
    expect(w.text()).toContain(words)
  }
})
