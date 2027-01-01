import { expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import MailCopy from '../../src/components/MailCopy.vue'

const show = (copy: object) => mount(MailCopy, { props: { copy: { done: 3400, total: 12000, left_seconds: 0, paused: false, ...copy } } })

it('shows how much is copied, without a guess before there is one', () => {
  const w = show({})
  expect(w.text()).toContain('3400 of 12000')
  expect(w.text()).toContain('28%')
  expect(w.get('progress').attributes()).toMatchObject({ value: '3400', max: '12000' })
  expect(w.text()).not.toContain('left')
})

it('says about how long is left, rounded', () => {
  expect(show({ left_seconds: 40 }).text()).toContain('about 1 min left')
  expect(show({ left_seconds: 1750 }).text()).toContain('about 30 min left')
  expect(show({ left_seconds: 7000 }).text()).toContain('about 2 h left')
})

it('says when it has stopped and will try again', () => {
  const w = show({ paused: true, left_seconds: 100 })
  expect(w.text()).toContain('Paused')
  expect(w.text()).not.toContain('left')
})
