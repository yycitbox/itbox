import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { api, ApiError } from '../../src/api/client'
import AiCheck from '../../src/components/AiCheck.vue'

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const global = { stubs: { RouterLink: RouterLinkStub } }
const page = (think = true) => mount(AiCheck, { props: { think }, global })
const ask = async (w: ReturnType<typeof page>, text: string) => {
  await w.get('textarea').setValue(text)
  await w.get('form').trigger('submit')
  await flushPromises()
}

// A stream the test feeds by hand.
function stream() {
  let emit: (e: object) => void = () => {}
  let end: () => void = () => {}
  let signal: AbortSignal | undefined
  const spy = vi.spyOn(api, 'stream').mockImplementation((_path, _body, onEvent, s) => {
    emit = onEvent as (e: object) => void
    signal = s
    return new Promise<void>((resolve, reject) => {
      end = resolve
      s.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))
    })
  })
  return {
    spy,
    send: async (...events: object[]) => {
      events.forEach(emit)
      await flushPromises()
    },
    end: async () => {
      end()
      await flushPromises()
    },
    aborted: () => !!signal?.aborted,
  }
}

const quick = { type: 'quick', checkup: 'not_working', findings: [{ status: 'problem', code: 'module_state', params: { module: 'Wiki', status: 'stopped' }, fix: 'start_module' }] }
const step = { type: 'step', tool: 'health' }
const facts = { type: 'facts', tool: 'health', facts: [{ n: 2, tool: 'health', status: 'problem', code: 'health_problem', params: { name: 'Disk space', detail: '94% used' } }] }
const opinion = { type: 'opinion', text: 'The disk is nearly full [2].' }

it('shows what it is doing while the answer is still coming', async () => {
  const s = stream()
  const w = page()
  await ask(w, 'Why is the wiki broken?')
  expect(s.spy).toHaveBeenCalledWith('/ai/think', { question: 'Why is the wiki broken?', history: [] }, expect.any(Function), expect.any(AbortSignal))
  await s.send(quick, step, facts)
  expect(w.text()).toContain('Looking')
  expect(w.text()).toContain('Health and disk space')
  expect(w.text()).toContain('Wiki is stopped.')
  expect(w.text()).toContain('Start it, or look at its log')
  expect(w.text()).toContain('Disk space has a problem: 94% used.')
  expect(w.findAll('ol li')).toHaveLength(2)
  expect(w.text()).not.toContain('What I think')
  await s.send(opinion, { type: 'done' })
  await s.end()
  expect(w.text()).toContain('What I think')
  expect(w.text()).toContain('The disk is nearly full [2].')
  expect(w.text()).not.toContain('did not check')
  expect(w.find('button.stop').exists()).toBe(false)
})

it('stops, and keeps what was found', async () => {
  const s = stream()
  const w = page()
  await ask(w, 'q')
  await s.send(quick, step)
  await w.get('button.stop').trigger('click')
  await flushPromises()
  expect(s.aborted()).toBe(true)
  expect(w.text()).toContain('Stopped.')
  expect(w.text()).toContain('Wiki is stopped.')
  expect(w.find('[role="alert"]').exists()).toBe(false)
})

it('says when the opinion has something unchecked', async () => {
  const s = stream()
  const w = page()
  await ask(w, 'q')
  await s.send(facts, { ...opinion, unchecked: true }, { type: 'done' })
  await s.end()
  expect(w.text()).toContain('something I did not check')
})

it.each([
  [{ type: 'no_facts' }, 'found nothing to check'],
  [{ type: 'error', code: 'timeout' }, 'took too long'],
  [{ type: 'error', code: 'model' }, 'model stopped'],
  [{ type: 'refused', code: 'change' }, 'I can’t change anything yet'],
])('says what happened instead of an opinion: %o', async (event, words) => {
  const s = stream()
  const w = page()
  await ask(w, 'q')
  await s.send(event, { type: 'done' })
  await s.end()
  expect(w.text()).toContain(words)
  expect(w.text()).not.toContain('What I think')
})

it('says when it is waiting for another question', async () => {
  const s = stream()
  const w = page()
  await ask(w, 'q')
  await s.send({ type: 'waiting' })
  expect(w.text()).toContain('Another question is being looked at')
  await s.send(step)
  expect(w.text()).not.toContain('Another question')
})

it('sends what was said before with the next question', async () => {
  const s = stream()
  const w = page()
  await ask(w, 'why is the wiki broken?')
  await s.send(facts, opinion, { type: 'done' })
  await s.end()
  await ask(w, 'what is filling it?')
  expect(s.spy.mock.calls[1][1]).toEqual({ question: 'what is filling it?', history: [{ question: 'why is the wiki broken?', answer: 'The disk is nearly full [2].' }] })
  await s.send({ type: 'ask', text: 'Which server do you mean?' }, { type: 'done' })
  await s.end()
  expect(w.text()).toContain('Which server do you mean?')
  await ask(w, 'this one')
  expect((s.spy.mock.calls[2][1] as { history: unknown[] }).history).toHaveLength(2)
})

it('says when it is busy, and keeps the question', async () => {
  vi.spyOn(api, 'stream').mockRejectedValue(new ApiError(429, '{"detail":"busy"}'))
  const w = page()
  await ask(w, 'q')
  expect(w.get('[role="alert"]').text()).toContain('busy')
  expect((w.get('textarea').element as HTMLTextAreaElement).value).toBe('q')
})

it('says when the answer was cut off', async () => {
  const s = stream()
  const w = page()
  await ask(w, 'q')
  await s.send(step, facts)
  await s.end() // no "done"
  expect(w.get('[role="alert"]').text()).toContain('Couldn’t check')
  expect(w.text()).toContain('Disk space has a problem')
})

it('keeps the single check with a small model, and says why', async () => {
  const post = vi.spyOn(api, 'post').mockResolvedValue({ outcome: 'checked', answer: 'Fine.', findings: [] })
  const w = page(false)
  expect(w.text()).toContain('needs the Standard model or better')
  await ask(w, 'q')
  expect(post).toHaveBeenCalledWith('/ai/check', { question: 'q', previous: '' })
})

it('translates the words inside a fact', async () => {
  const s = stream()
  const w = page()
  await ask(w, 'q')
  await s.send({ type: 'facts', tool: 'backups', facts: [
    { n: 1, tool: 'backups', status: 'info', code: 'destination', params: { destination: 'local' } },
    { n: 2, tool: 'backups', status: 'unknown', code: 'unreadable', params: { part: 'backup history' } },
    { n: 3, tool: 'servers', status: 'info', code: 'server_online', params: { server: 'hall', free: '9', names: 'nothing' } },
  ] })
  expect(w.text()).toContain('on this server')
  expect(w.text()).toContain('backup history')
  expect(w.text()).not.toContain('{')
  expect(w.text()).toContain('It runs: nothing.')
})

it('joins a line that arrives in two pieces', async () => {
  const pieces = ['{"type":"step","tool":"hea', 'lth"}\n{"type":"do', 'ne"}\n']
  const body = new ReadableStream({
    start(c) {
      for (const p of pieces) c.enqueue(new TextEncoder().encode(p))
      c.close()
    },
  })
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(body, { status: 200 })))
  const got: unknown[] = []
  await api.stream('/ai/think', {}, (e) => got.push(e), new AbortController().signal)
  expect(got).toEqual([{ type: 'step', tool: 'health' }, { type: 'done' }])
})

it('keeps every question on screen, and clears them for a new conversation', async () => {
  const s = stream()
  const w = page()
  await ask(w, 'why is the wiki broken?')
  await s.send(facts, opinion, { type: 'done' })
  await s.end()
  await ask(w, 'what is filling it?')
  expect(w.get('button.fresh').attributes('disabled')).toBeDefined()
  await s.send(step, { type: 'ask', text: 'Which server?' }, { type: 'done' })
  await s.end()
  for (const words of ['why is the wiki broken?', 'The disk is nearly full [2].', 'Disk space has a problem', 'what is filling it?', 'Which server?']) {
    expect(w.text()).toContain(words)
  }
  // Only the newest exchange has its facts open.
  expect(w.findAll('details').map((d) => d.attributes('open') !== undefined)).toEqual([false])
  await w.get('button.fresh').trigger('click')
  expect(w.text()).not.toContain('why is the wiki broken?')
  expect(w.find('button.fresh').exists()).toBe(false)
  await ask(w, 'q')
  expect((s.spy.mock.calls[2][1] as { history: unknown[] }).history).toEqual([])
})

it('keeps the subject of a stopped question for the next one', async () => {
  const s = stream()
  const w = page()
  await ask(w, 'why is the wiki broken?')
  await s.send(quick)
  await w.get('button.stop').trigger('click')
  await flushPromises()
  await ask(w, 'and what is filling it?')
  expect((s.spy.mock.calls[1][1] as { history: unknown[] }).history).toEqual([{ question: 'why is the wiki broken?', answer: 'Wiki is stopped.' }])
  expect(w.text()).toContain('Stopped.')
})

it('adds nothing when the question could not be sent', async () => {
  vi.spyOn(api, 'stream').mockRejectedValue(new ApiError(429, '{"detail":"busy"}'))
  const w = page()
  await ask(w, 'a question')
  expect(w.find('.turn').exists()).toBe(false)
  expect(w.find('button.fresh').exists()).toBe(false)
})

it('keeps the answers of a small model too', async () => {
  vi.spyOn(api, 'post')
    .mockResolvedValueOnce({ outcome: 'checked', answer: 'First answer.', findings: [] })
    .mockResolvedValueOnce({ outcome: 'checked', answer: 'Second answer.', findings: [] })
  const w = page(false)
  await ask(w, 'one')
  await ask(w, 'two')
  expect(w.text()).toContain('First answer.')
  expect(w.text()).toContain('Second answer.')
})

// A fact is worded by the page, so it reads in the page's direction even when
// it starts with a Latin name. The model's own words choose for themselves.
it('lets facts follow the page direction', async () => {
  const s = stream()
  const w = page()
  await ask(w, 'q')
  await s.send(quick, facts, opinion, { type: 'done' })
  await s.end()
  expect(w.findAll('li [dir]')).toHaveLength(0)
  expect(w.get('p.answer').attributes('dir')).toBe('auto')
})
