import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { api, ApiError } from '../../src/api/client'
import ContactCard from '../../src/components/ContactCard.vue'
import Assistant from '../../src/views/portal/Assistant.vue'

afterEach(() => {
  vi.restoreAllMocks()
  vi.useRealTimers()
})

const global = { stubs: { RouterLink: RouterLinkStub }, plugins: [createPinia()] }
const zone = Intl.DateTimeFormat().resolvedOptions().timeZone

interface Served { think?: boolean; chats?: object[]; jobs?: object[]; messages?: object[] }
function serve(served: Served = {}) {
  return vi.spyOn(api, 'get').mockImplementation(async (path: string) => {
    if (path.startsWith('/portal/ai/chats?')) return { chats: served.chats ?? [], more: false }
    if (path === '/portal/ai/jobs') return { jobs: served.jobs ?? [] }
    if (path.startsWith('/portal/ai/chats/')) return { chat: { id: 7, title: 'x', updated: '' }, messages: served.messages ?? [] }
    if (path.startsWith('/portal/contacts')) return { contacts: [] }
    return { ready: true, think: served.think ?? true }
  })
}
async function page(served: Served = {}) {
  serve(served)
  const w = mount(Assistant, { global })
  await flushPromises()
  return w
}
function offers(event: object) {
  return vi.spyOn(api, 'stream').mockImplementation(async (_p, body, onEvent) => {
    const emit = onEvent as (e: object) => void
    if (!(body as { now_ok?: boolean }).now_ok) emit(event)
    else emit({ type: 'opinion', text: 'Right now.' })
    emit({ type: 'done' })
  })
}
const job = { type: 'job', task: 'summarize my tasks', run_at: new Date(Date.now() + 3600_000).toISOString(), daily: false }
async function ask(w: ReturnType<typeof mount>, text: string) {
  await w.get('textarea').setValue(text)
  await w.get('form.ask').trigger('submit')
  await flushPromises()
}
const button = (w: ReturnType<typeof mount>, text: string) => w.findAll('button').find((b) => b.text() === text)!

it('offers a card, and schedules only on Confirm', async () => {
  const s = offers(job)
  const post = vi.spyOn(api, 'post').mockResolvedValue({ job: { id: 1 }, chat: 7, title: 'summarize my tasks' })
  const w = await page()
  await ask(w, 'at 5pm summarize my tasks')
  expect(s.mock.calls[0][1]).toMatchObject({ zone })
  expect(w.find('.job-card').exists()).toBe(true)
  expect((w.get('.job-card textarea').element as HTMLTextAreaElement).value).toBe('summarize my tasks')
  expect(post).not.toHaveBeenCalled()
  await w.get('.job-card form').trigger('submit')
  await flushPromises()
  const [path, body] = post.mock.calls[0] as [string, { task: string; run_at: string; zone: string; daily: boolean; chat: number }]
  expect(path).toBe('/portal/ai/jobs')
  expect(body).toMatchObject({ task: 'summarize my tasks', zone, daily: false })
  expect(Math.abs(Date.parse(body.run_at) - Date.parse(job.run_at))).toBeLessThan(60_000)
  expect(w.find('.job-card').exists()).toBe(false)
  expect(w.text()).toContain('Scheduled for')
})

it('answers now instead', async () => {
  const s = offers(job)
  const post = vi.spyOn(api, 'post')
  const w = await page()
  await ask(w, 'at 5pm summarize my tasks')
  await button(w, 'Answer now').trigger('click')
  await flushPromises()
  expect(s.mock.calls[1][1]).toMatchObject({ question: 'at 5pm summarize my tasks', now_ok: true })
  expect(w.text()).toContain('Right now.')
  expect(post).not.toHaveBeenCalled()
})

it('says why a job could not be scheduled, and keeps the card', async () => {
  offers(job)
  vi.spyOn(api, 'post').mockRejectedValue(new ApiError(409, '{"detail":"too_many"}'))
  const w = await page()
  await ask(w, 'at 5pm summarize my tasks')
  await w.get('.job-card form').trigger('submit')
  await flushPromises()
  expect(w.get('.job-card').text()).toContain('10 jobs')
})

it('has a Schedule button for a sentence it did not notice', async () => {
  const s = vi.spyOn(api, 'stream')
  const w = await page()
  await w.get('textarea').setValue('کارهای من را خلاصه کن')
  await w.get('button.schedule').trigger('click')
  expect((w.get('.job-card textarea').element as HTMLTextAreaElement).value).toBe('کارهای من را خلاصه کن')
  // No time yet: Confirm waits for one.
  expect((w.get('.job-card button[type="submit"]').element as HTMLButtonElement).disabled).toBe(true)
  expect(s).not.toHaveBeenCalled()
})

it('says the small model cannot, instead of offering Confirm', async () => {
  const w = await page({ think: false })
  await w.get('textarea').setValue('summarize my tasks')
  await w.get('button.schedule').trigger('click')
  expect(w.find('.job-card button[type="submit"]').exists()).toBe(false)
  expect(w.get('.job-card').text()).toContain('larger model')
})

it('marks a chat with a new answer until it is opened', async () => {
  const w = await page({ chats: [{ id: 7, title: 'x', updated: new Date().toISOString(), unseen: true }] })
  expect(w.find('.new-answer').exists()).toBe(true)
  await w.get('button.open').trigger('click')
  await flushPromises()
  expect(w.find('.new-answer').exists()).toBe(false)
})

it('looks for a result while a job is waiting', async () => {
  vi.useFakeTimers()
  const served: Served = { jobs: [{ id: 3, chat: 7, task: 't', next_run: job.run_at, daily: false, state: 'waiting' }], chats: [{ id: 7, title: 'x', updated: new Date().toISOString() }] }
  const w = await page(served)
  served.chats = [{ id: 7, title: 'x', updated: new Date().toISOString(), unseen: true }]
  await vi.advanceTimersByTimeAsync(31_000)
  expect(w.find('.new-answer').exists()).toBe(true)
  w.unmount()
})

it('lists jobs, and stops or deletes them', async () => {
  const jobs = [
    { id: 3, chat: 7, task: 'morning mail', next_run: job.run_at, daily: true, state: 'waiting' },
    { id: 4, chat: 7, task: 'old one', next_run: job.run_at, daily: false, state: 'error', error: 'no_access' },
  ]
  const post = vi.spyOn(api, 'post').mockResolvedValue({})
  const del = vi.spyOn(api, 'delete').mockResolvedValue({})
  const w = await page({ jobs })
  await w.get('button.my-jobs').trigger('click')
  await flushPromises()
  const rows = w.findAll('.job-row')
  expect(rows).toHaveLength(2)
  expect(rows[0].text()).toContain('morning mail')
  expect(rows[0].text()).toContain('every day')
  expect(rows[1].text()).toContain('no longer allowed')
  expect(rows[1].findAll('button').map((b) => b.text())).not.toContain('Stop')
  await rows[0].findAll('button').find((b) => b.text() === 'Stop')!.trigger('click')
  await flushPromises()
  expect(post.mock.calls[0][0]).toBe('/portal/ai/jobs/3/stop')
  await w.findAll('.job-row')[1].findAll('button').find((b) => b.text() === 'Delete')!.trigger('click')
  await flushPromises()
  expect(del.mock.calls[0][0]).toBe('/portal/ai/jobs/4')
})

const saved = (id: number, answer: string, detail = {}) => ({ id, question: 'q' + id, answer, detail, state: 'done', created: '' })
const ran = saved(2, 'The job answer.', { job: { run_at: job.run_at } })
const chat = (unseen: boolean) => ({ id: 7, title: 'x', updated: new Date().toISOString(), unseen })
const waiting = { id: 3, chat: 7, task: 't', next_run: job.run_at, daily: false, state: 'waiting' }

// A chat 7 on screen with a contact card in it, and a job waiting.
async function withCard() {
  vi.useFakeTimers()
  const served: Served = { jobs: [waiting], chats: [chat(false)], messages: [] }
  vi.spyOn(api, 'stream').mockImplementation(async (_p, _b, onEvent) => {
    const emit = onEvent as (e: object) => void
    emit({ type: 'chat', chat: 7, title: 'x' })
    emit({ type: 'offer', contact: { name: 'Bob' }, request: 'add Bob' })
    emit({ type: 'done' })
  })
  const w = await page(served)
  await ask(w, 'add Bob')
  served.messages = [saved(1, 'Earlier.'), ran]
  served.chats = [chat(true)]
  return { w, served }
}

it('shows the answer after a card in the chat was saved', async () => {
  const { w } = await withCard()
  w.findComponent(ContactCard).vm.$emit('saved')
  await vi.advanceTimersByTimeAsync(31_000)
  expect(w.text()).toContain('The job answer.')
  w.unmount()
})

it('keeps a card being filled in, and shows the answer when the chat is clicked', async () => {
  const { w } = await withCard()
  await vi.advanceTimersByTimeAsync(31_000)
  expect(w.text()).not.toContain('The job answer.')
  await w.get('button.open').trigger('click')
  await flushPromises()
  expect(w.text()).toContain('The job answer.')
  w.unmount()
})
