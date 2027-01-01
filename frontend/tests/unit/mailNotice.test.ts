import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { api } from '../../src/api/client'
import { useMailNoticeStore } from '../../src/stores/mailNotice'

beforeEach(() => {
  localStorage.clear()
  setActivePinia(createPinia())
})
afterEach(() => vi.restoreAllMocks())

const server = (newest: string | null) => vi.spyOn(api, 'get').mockResolvedValue({ newest })

it('shows a dot for unread mail that arrived since the Mail page was looked at', async () => {
  const notice = useMailNoticeStore()
  server('2027-01-01T09:00:00Z')
  await notice.check('ann', false)
  expect(notice.dot).toBe(true)

  await notice.check('ann', true)
  expect(notice.dot).toBe(false)
  // Still unread, but no longer news.
  await notice.check('ann', false)
  expect(notice.dot).toBe(false)

  server('2027-01-01T10:00:00Z')
  await notice.check('ann', false)
  expect(notice.dot).toBe(true)
})

it('keeps what each person has seen apart', async () => {
  const notice = useMailNoticeStore()
  server('2027-01-01T09:00:00Z')
  await notice.check('ann', true)
  await notice.check('ben', false)
  expect(notice.dot).toBe(true)
})

it('shows nothing when all is read, and keeps quiet when asking fails', async () => {
  const notice = useMailNoticeStore()
  server(null)
  await notice.check('ann', false)
  expect(notice.dot).toBe(false)
  vi.spyOn(api, 'get').mockRejectedValue(new Error('down'))
  await expect(notice.check('ann', false)).resolves.toBeUndefined()
})
