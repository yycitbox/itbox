import { afterEach, expect, it, vi } from 'vitest'
import { api } from '../../src/api/client'
import { useChats } from '../../src/chats'

afterEach(() => vi.restoreAllMocks())

// The page opens the chat in its address while the list is still coming.
it('a list asked for before the chat was opened does not bring its dot back', async () => {
  let answer!: (v: unknown) => void
  vi.spyOn(api, 'get').mockReturnValue(new Promise((r) => (answer = r)))
  const chats = useChats('/portal/ai/chats')
  const loading = chats.load()
  chats.seen(3)
  answer({ chats: [{ id: 3, title: 'a', updated: '', unseen: true }, { id: 4, title: 'b', updated: '', unseen: true }], more: false })
  await loading
  expect(chats.list.map((c) => c.unseen)).toEqual([false, true])
})

it('a result that arrives after the chat was read shows its dot again', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({ chats: [{ id: 3, title: 'a', updated: '', unseen: true }], more: false })
  const chats = useChats('/portal/ai/chats')
  chats.seen(3)
  await chats.refresh()
  expect(chats.list[0].unseen).toBe(true)
})
