// Past chats with the assistant: the list beside the screen, and what can be
// done to it. Staff and the administrator have their own.
import { reactive } from 'vue'
import { api } from './api/client'
import type { Fact, Finding } from './aiFacts'

export interface Chat { id: number; title: string; file?: string; updated: string; unseen?: boolean }
export interface SavedDetail {
  facts?: Fact[]
  quick?: Finding[]
  check?: unknown
  sources?: { path: string; title: string }[]
  passages?: { page?: number; text: string }[]
  partial?: boolean
  unchecked?: boolean
  general?: boolean
  code?: string
  card?: string
  job?: { run_at: string; daily?: boolean }
  web?: WebNote; files?: { path: string; name?: string; size?: number; modified?: string }[]
}
// What was searched for on the web, and the pages found.
export interface WebNote { query: string; sources?: { url: string; title: string }[] }
export interface SavedMessage { id: number; question: string; answer: string; detail: SavedDetail; state: 'working' | 'done' | 'stopped' | 'error'; created: string }

export function useChats(base: '/portal/ai/chats' | '/ai/chats') {
  // For each list on its way, the chats read since it was asked for: its answer
  // is older than that and must not bring their dot back.
  const asked = new Set<Set<number>>()
  async function list(offset: number) {
    const read = new Set<number>()
    asked.add(read)
    try {
      const res = await api.get<{ chats: Chat[]; more: boolean }>(`${base}?offset=${offset}`)
      const found = (res.chats ?? []).map((c) => (read.has(c.id) ? { ...c, unseen: false } : c))
      return { found, more: !!res.more }
    } finally {
      asked.delete(read)
    }
  }

  const chats = reactive({
    list: [] as Chat[],
    more: false,
    // The open chat; 0 is a new one.
    current: 0,
    async load() {
      await chats.page(0)
    },
    async older() {
      await chats.page(chats.list.length)
    },
    async page(offset: number) {
      try {
        const { found, more } = await list(offset)
        chats.list = offset ? [...chats.list, ...found.filter((c) => !chats.list.some((x) => x.id === c.id))] : found
        chats.more = more
      } catch {
        // Without the list the assistant still answers.
      }
    },
    // The newest page again, keeping what older pages brought.
    async refresh() {
      try {
        const { found } = await list(0)
        chats.list = [...found, ...chats.list.filter((c) => !found.some((x) => x.id === c.id))]
      } catch {
        // The next look tries again.
      }
    },
    seen(id: number) {
      for (const read of asked) read.add(id)
      const chat = chats.list.find((c) => c.id === id)
      if (chat) chat.unseen = false
    },
    async open(id: number) {
      return api.get<{ chat: Chat; messages: SavedMessage[] }>(`${base}/${id}`)
    },
    // A question was saved: its chat is the open one, and the last used.
    started(id: number, title: string) {
      chats.current = id
      const unseen = chats.list.find((c) => c.id === id)?.unseen
      chats.list = [{ id, title, updated: new Date().toISOString(), unseen }, ...chats.list.filter((c) => c.id !== id)]
    },
    fresh() {
      chats.current = 0
    },
    forget(id: number) {
      chats.list = chats.list.filter((c) => c.id !== id)
      if (chats.current === id) chats.current = 0
    },
    async rename(id: number, title: string) {
      await api.patch(`${base}/${id}`, { title })
      const chat = chats.list.find((c) => c.id === id)
      if (chat) chat.title = title
    },
    async remove(id: number) {
      await api.delete(`${base}/${id}`)
      chats.forget(id)
    },
  })
  return chats
}

// copyText also works where the page is served over plain http, where the
// browser gives no clipboard.
export async function copyText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch {
    // Refused: the older way below.
  }
  const box = document.createElement('textarea')
  box.className = 'copying'
  box.value = text
  box.style.position = 'fixed'
  box.style.opacity = '0'
  document.body.appendChild(box)
  box.select()
  const done = document.execCommand?.('copy') ?? false
  box.remove()
  return done
}
