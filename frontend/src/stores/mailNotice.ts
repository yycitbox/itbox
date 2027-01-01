import { defineStore } from 'pinia'
import { api } from '../api/client'

// The dot on "Email" in the side menu: unread mail that arrived since the Mail
// page was last looked at. Any unread mail would not do — a real mailbox holds
// old unread messages for years, and the dot would never go out.
export const useMailNoticeStore = defineStore('mailNotice', {
  state: () => ({ dot: false }),
  actions: {
    async check(username: string, looking: boolean) {
      let newest: string | null
      try {
        newest = (await api.get<{ newest: string | null }>('/portal/email/unread')).newest
      } catch {
        return // asked again shortly
      }
      const key = `itp-mail-seen:${username}`
      const seen = localStorage.getItem(key)
      if (looking && newest) localStorage.setItem(key, newest)
      this.dot = !looking && !!newest && (!seen || Date.parse(newest) > Date.parse(seen))
    },
  },
})
