import DOMPurify from 'dompurify'
import { marked } from 'marked'

// breaks: agents often write plain lines separated by single newlines; keep them as lines.
marked.setOptions({ gfm: true, breaks: true })

// Ticket text comes from agents on other devices, so it is sanitized before it reaches the DOM.
DOMPurify.addHook('afterSanitizeAttributes', (node) => {
  if (node.tagName === 'A') {
    node.setAttribute('target', '_blank')
    node.setAttribute('rel', 'noopener noreferrer')
  }
})

export function renderMarkdown(source: string): string {
  return DOMPurify.sanitize(marked.parse(source, { async: false }))
}
