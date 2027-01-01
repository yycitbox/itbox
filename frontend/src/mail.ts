import type { CopyState } from './components/MailCopy.vue'

// Types and helpers for the Email pages.
export interface Address { name?: string; email: string }
export interface MailAccount { id: number; username?: string; address: string; name: string; problem: string; synced_at: string | null; copy?: CopyState; signature?: string; shared?: boolean; members?: string[] }
export interface MailFolder { id: number; name: string; role: string; unread: number }
export interface MailSummary {
  id: number; account_id: number; folder_id: number; subject: string; from_name: string; from_addr: string
  to: string; date: string; seen: boolean; flagged: boolean; answered: boolean; has_files: boolean; snippet: string
  // Who answered it from a shared mailbox.
  answered_by?: string
}
export interface MailFile { n: number; name: string; type: string; size: number }
export interface MailMessage extends MailSummary {
  role: string; from: Address; to_list: Address[] | null; cc_list: Address[] | null; bcc_list: Address[] | null
  text: string; html: string; files: MailFile[]
  // The rest of the conversation, oldest first.
  thread?: MailSummary[] | null
}
// What the writing window starts with.
export interface Draft {
  account: number; to: string; cc: string; bcc: string; subject: string; text: string
  // The formatted form, of a saved draft that has one.
  html?: string
  reply_to?: number; forward_of?: number; draft_id?: number
  // Attachments already on the server, from the draft or the forwarded message.
  kept: MailFile[]
}

export const addressText = (a: Address) => (a.name ? `"${a.name.replace(/["\\]/g, '')}" <${a.email}>` : a.email)
export const addressList = (list: Address[] | null | undefined) => (list ?? []).map(addressText).join(', ')

const prefixed = (prefix: string, subject: string) => (subject.toLowerCase().startsWith(prefix.toLowerCase()) ? subject : `${prefix} ${subject}`)

const escaped = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')

// textToHtml makes each line a paragraph, as the writing box keeps them.
export const textToHtml = (text: string) => (text ? text.split('\n').map((l) => `<p>${escaped(l)}</p>`).join('') : '')

function inline(node: Node): string {
  if (node.nodeType === Node.TEXT_NODE) return node.textContent ?? ''
  const el = node as Element
  if (el.tagName === 'BR') return '\n'
  const words = [...el.childNodes].map(inline).join('')
  const href = el.tagName === 'A' ? el.getAttribute('href') : null
  return href && href !== words && href !== `mailto:${words}` ? `${words} (${href})` : words
}

function blocks(parent: Element): string[] {
  return [...parent.children].flatMap((el) => {
    if (el.tagName === 'UL' || el.tagName === 'OL') {
      return [...el.children].flatMap((item, i) => {
        const mark = el.tagName === 'UL' ? '- ' : `${i + 1}. `
        return blocks(item).map((line, n) => (n ? '  ' : mark) + line)
      })
    }
    if (el.tagName === 'BLOCKQUOTE') return blocks(el).map((l) => `> ${l}`)
    return [inline(el)]
  })
}

// htmlToText is the plain form of what was written, sent along with the
// formatted one and used by the AI.
export const htmlToText = (html: string) => blocks(new DOMParser().parseFromString(html, 'text/html').body).join('\n')

export const quoted = (heading: string, text: string) => `\n\n${heading}\n${text.split('\n').map((l) => `> ${l}`).join('\n')}`

// Where what is quoted or passed on starts, or -1.
function quoteAt(lines: string[], forwarded: string) {
  let at = lines.findIndex((l) => l.startsWith('>') || l === forwarded)
  if (at > 0 && lines[at].startsWith('>') && lines[at - 1].trim()) at-- // "… wrote:"
  return at
}

// splitMail parts what the person wrote from what follows it: their signature
// and the quoted message.
export function splitMail(text: string, forwarded: string) {
  const lines = text.split('\n')
  const sig = lines.indexOf('-- ')
  const quote = quoteAt(lines, forwarded)
  const at = sig >= 0 && (quote < 0 || sig < quote) ? sig : quote
  if (at < 0) return { own: text.trim(), rest: '' }
  return { own: lines.slice(0, at).join('\n').trim(), rest: lines.slice(at).join('\n') }
}

const signatureBlock = (signature: string) => (signature ? `\n\n-- \n${signature}` : '')

// resign swaps one signature for another, above anything quoted. A signature
// the person has changed by hand stays as it is.
export function resign(text: string, old: string, next: string, forwarded: string) {
  if (old) return text.replace(signatureBlock(old), signatureBlock(next))
  if (!next) return text
  const lines = text.split('\n')
  const at = quoteAt(lines, forwarded)
  const own = at < 0 ? text : lines.slice(0, at).join('\n')
  const quoted = at < 0 ? '' : `\n\n${lines.slice(at).join('\n')}`
  return `${own.trimEnd()}${signatureBlock(next)}${quoted}`
}

export function reply(m: MailMessage, me: string, all: boolean, heading: string): Draft {
  // Answering my own sent message goes to the same people, not to me.
  const mine = m.from.email.toLowerCase() === me.toLowerCase()
  const others = (list: Address[] | null) => (list ?? []).filter((a) => a.email.toLowerCase() !== me.toLowerCase())
  const to = mine ? (m.to_list ?? []) : [m.from]
  const cc = all ? (mine ? (m.cc_list ?? []) : [...others(m.to_list), ...others(m.cc_list)]) : []
  return {
    account: m.account_id, to: addressList(to), cc: addressList(cc), bcc: '',
    subject: prefixed('Re:', m.subject), text: quoted(heading, m.text), reply_to: m.id, kept: [],
  }
}

export function forward(m: MailMessage, heading: string): Draft {
  return {
    account: m.account_id, to: '', cc: '', bcc: '', subject: prefixed('Fwd:', m.subject),
    text: `\n\n${heading}\n\n${m.text}`, forward_of: m.id, kept: [...m.files],
  }
}

export function editDraft(m: MailMessage): Draft {
  return {
    account: m.account_id, to: addressList(m.to_list), cc: addressList(m.cc_list), bcc: addressList(m.bcc_list),
    subject: m.subject, text: m.text, html: m.html, draft_id: m.id, kept: [...m.files],
  }
}

// frameDocument wraps a stranger's HTML for a sandboxed frame: the policy comes
// first, so nothing in the message can loosen it. Without scripts, forms or
// remote requests; pictures from the internet only when asked for, because
// loading one tells the sender the message was opened.
export function frameDocument(html: string, pictures: boolean): string {
  const images = pictures ? 'data: https:' : 'data:'
  return (
    '<!doctype html><meta charset="utf-8">' +
    `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src ${images}">` +
    '<meta name="referrer" content="no-referrer"><base target="_blank">' +
    '<style>body{margin:8px;background:#fff;color:#111;font:14px system-ui,sans-serif;overflow-wrap:anywhere}img{max-width:100%;height:auto}</style>' +
    html
  )
}

export const hasRemotePictures = (html: string) => /(src|background)\s*=\s*["']?\s*https?:|url\(\s*["']?https?:/i.test(html)

export function toBase64(file: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const r = new FileReader()
    r.onload = () => resolve(String(r.result).split(',', 2)[1] ?? '')
    r.onerror = () => reject(r.error)
    r.readAsDataURL(file)
  })
}

export async function fetchBlob(url: string): Promise<Blob> {
  const res = await fetch(url, { credentials: 'include' })
  if (!res.ok) throw new Error(String(res.status))
  return res.blob()
}
