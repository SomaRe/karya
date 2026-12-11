import DOMPurify from 'dompurify'
import { Marked } from 'marked'

const escape = (s: string) => s.replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`)

// Set for the length of one (synchronous) render.
let imageSrc: (name: string) => string | null = () => null

// breaks: agents often write plain lines separated by single newlines; keep them as lines.
const marked = new Marked({
  gfm: true,
  breaks: true,
  renderer: {
    // An image is one of the ticket's own, ![alt](attachment:NAME). Any other
    // address becomes a link, so reading a ticket never loads from another site.
    image({ href, text }) {
      const name = /^attachment:(.+)$/.exec(href)?.[1]
      if (!name) return `<a href="${escape(href)}">${escape(text || href)}</a>`
      const src = imageSrc(name)
      if (!src) return `<span class="image-missing">Image not found: ${escape(name)}</span>`
      return `<button type="button" class="image" data-image="${escape(name)}" title="${escape(text || name)}"><img src="${escape(src)}" alt="${escape(text || name)}"></button>`
    },
  },
})

// Ticket text comes from agents on other devices, so it is sanitized before it reaches the DOM.
DOMPurify.addHook('afterSanitizeAttributes', (node) => {
  if (node.tagName === 'A') {
    node.setAttribute('target', '_blank')
    node.setAttribute('rel', 'noopener noreferrer')
  }
})
DOMPurify.addHook('uponSanitizeAttribute', (node, data) => {
  if (node.nodeName !== 'IMG' || data.attrName !== 'src') return
  // blob: is an image still uploading, which DOMPurify would drop.
  if (data.attrValue.startsWith('blob:')) data.forceKeepAttr = true
  else if (!data.attrValue.startsWith('/api/v1/files/')) data.keepAttr = false
})

/** Renders markdown to safe HTML; `src` gives the address of the ticket's image with a name. */
export function renderMarkdown(source: string, src: (name: string) => string | null = () => null): string {
  imageSrc = src
  // No styling from ticket text: it could restyle the page, or load an outside image as a background.
  return DOMPurify.sanitize(marked.parse(source, { async: false }), { FORBID_TAGS: ['style'], FORBID_ATTR: ['style'] })
}
