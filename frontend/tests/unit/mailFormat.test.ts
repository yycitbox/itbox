import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { api } from '../../src/api/client'
import Compose from '../../src/components/mail/Compose.vue'
import RichText from '../../src/components/mail/RichText.vue'
import { htmlToText, textToHtml } from '../../src/mail'

afterEach(() => vi.restoreAllMocks())

it('turns written lines into paragraphs and back', () => {
  const text = 'Hi Sara,\n\n2 < 3 & "yes"\nAnn'
  expect(textToHtml(text)).toBe('<p>Hi Sara,</p><p></p><p>2 &lt; 3 &amp; &quot;yes&quot;</p><p>Ann</p>')
  expect(htmlToText(textToHtml(text))).toBe(text)
  expect(textToHtml('')).toBe('')
})

it('writes lists, quotes and links readably as plain text', () => {
  expect(htmlToText('<p>Items:</p><ul><li><p>one</p></li><li><p><strong>two</strong></p></li></ul>')).toBe('Items:\n- one\n- two')
  expect(htmlToText('<ol><li><p>a</p></li><li><p>b</p></li></ol>')).toBe('1. a\n2. b')
  expect(htmlToText('<ul><li><p>a</p><ul><li><p>b</p></li></ul></li></ul>')).toBe('- a\n  - b')
  expect(htmlToText('<blockquote><p>said</p></blockquote>')).toBe('> said')
  expect(htmlToText('<p><a href="https://x.test/p">our page</a> and <a href="https://y.test">https://y.test</a><br>end</p>')).toBe('our page (https://x.test/p) and https://y.test\nend')
})

const draft = (extra: object = {}) => ({ account: 3, to: 'sara@x.test', cc: '', bcc: '', subject: 's', text: '', kept: [], ...extra })
const accounts = [{ id: 3, address: 'ann@acme.test', name: 'Ann', problem: '', synced_at: null }]

async function send(start: object, html?: string) {
  const post = vi.spyOn(api, 'post').mockResolvedValue(undefined)
  const w = mount(Compose, { props: { start: start as never, accounts }, global: { plugins: [createPinia()] } })
  await flushPromises()
  if (html !== undefined) w.findComponent(RichText).vm.$emit('update:modelValue', html)
  await flushPromises()
  await w.get('form').trigger('submit')
  await flushPromises()
  return { w, sent: post.mock.calls[0][1] as { text: string; html: string } }
}

it('sends a message without formatting as plain text only', async () => {
  const { sent } = await send(draft(), '<p>Hello</p><p>Ann</p>')
  expect(sent).toMatchObject({ text: 'Hello\nAnn', html: '' })
})

it('sends both forms of a formatted message, with what is quoted', async () => {
  const { sent } = await send(draft({ text: '\n\nSara wrote:\n> hi', reply_to: 9 }), '<p><strong>Yes</strong></p>')
  expect(sent.text).toBe('Yes\n\nSara wrote:\n> hi')
  expect(sent.html).toBe('<p><strong>Yes</strong></p><p></p><p>Sara wrote:</p><p>&gt; hi</p>')
})

it('opens a saved draft with its formatting', async () => {
  const { w, sent } = await send(draft({ text: 'Yes', html: '<p><strong>Yes</strong></p>', draft_id: 5 }))
  expect(w.get('.ProseMirror').html()).toContain('<strong>Yes</strong>')
  expect(sent.html).toBe('<p><strong>Yes</strong></p>')
})

it('has buttons for bold, lists and links', async () => {
  const w = mount(Compose, { props: { start: draft() as never, accounts }, global: { plugins: [createPinia()] } })
  await flushPromises()
  for (const name of ['Bold', 'Italic', 'Bulleted list', 'Numbered list', 'Link']) expect(w.find(`button[aria-label="${name}"]`).exists(), name).toBe(true)
  await w.get('button[aria-label="Bulleted list"]').trigger('click')
  expect(w.get('.ProseMirror').html()).toContain('<ul>')
})

// As the server writes a saved draft back, empty lines and all.
it('does not grow blank lines each time a draft is reopened', async () => {
  const html = '<p style="margin:0"><strong>Yes</strong></p><p style="margin:0"><br></p><p style="margin:0">-- </p><p style="margin:0">Ann</p>'
  const { sent } = await send(draft({ text: 'Yes\n\n-- \nAnn', html, draft_id: 5 }))
  expect(sent.text).toBe('Yes\n\n-- \nAnn')
  expect(sent.html).toBe(html.replace('<br>', ''))
})
