// Images on tickets: adding, naming, shrinking and showing them.

import { toast } from 'svelte-sonner'
import { api, type Attachment } from './api'
import { changes } from './mutations.svelte'

/** Where images dropped, pasted or picked in an editor go. */
export interface ImageTarget {
  /**
   * Takes images and returns the names they get, at once, so that text can refer
   * to them while they upload. `failed` is called for one that couldn't be added.
   */
  add(files: File[], failed?: (name: string) => void): string[]
  /** The address of the image with this name, or null when there is none. */
  src(name: string): string | null
}

/** Longest side of a stored photo, in pixels. */
const MAX_SIDE = 2560
/** A PNG up to this size is kept as it is: screenshots must stay sharp. */
const KEEP_PNG = 4 * 1024 * 1024

export const imageMarkdown = (name: string) => `![${name.replace(/\.[^.]*$/, '')}](attachment:${name})`

const isImage = (file: File) => file.type.startsWith('image/') && file.type !== 'image/svg+xml'
const keeps = (file: File) => file.type === 'image/gif' || (file.type === 'image/png' && file.size <= KEEP_PNG)

/** The images among dropped or picked files; says so when some are something else. */
function onlyImages(files: File[]): File[] {
  const images = files.filter(isImage)
  if (images.length < files.length) toast.error('Only PNG, JPEG, WebP and GIF images can be added')
  return images
}

/** The images on the clipboard, unless it also holds text, which is then what is meant. */
export function pastedImages(event: ClipboardEvent): File[] {
  const data = event.clipboardData
  if (!data || data.types.includes('text/plain')) return []
  return [...data.files].filter(isImage)
}

export const hasFiles = (event: DragEvent) => !!event.dataTransfer?.types.includes('Files')

/** A name for a new image, the same form the server gives names, and not one already taken. */
function nameFor(file: File, taken: (name: string) => boolean): string {
  const ext = file.type === 'image/gif' ? '.gif' : file.type === 'image/webp' ? '.webp' : file.type === 'image/png' && keeps(file) ? '.png' : '.jpg'
  let base = file.name
    .replace(/\.[^.]*$/, '')
    .replace(/[^A-Za-z0-9._-]+/g, '-')
    .replace(/^[-.]+|[-.]+$/g, '')
    .slice(0, 60)
  // Every pasted image is called "image"; the time tells them apart.
  if (!base || /^(image|blob|untitled)$/i.test(base)) {
    const now = new Date()
    const two = (n: number) => String(n).padStart(2, '0')
    base = `image-${now.getFullYear()}${two(now.getMonth() + 1)}${two(now.getDate())}-${two(now.getHours())}${two(now.getMinutes())}${two(now.getSeconds())}`
  }
  let name = base + ext
  for (let i = 2; taken(name); i++) name = `${base}-${i}${ext}`
  return name
}

/** Photos are scaled down and re-encoded, which also drops where they were taken. */
async function prepare(file: File): Promise<Blob> {
  if (keeps(file)) return file
  let bitmap: ImageBitmap
  try {
    bitmap = await createImageBitmap(file)
  } catch {
    throw new Error('This browser can’t read that image.')
  }
  const scale = Math.min(1, MAX_SIDE / Math.max(bitmap.width, bitmap.height))
  const canvas = document.createElement('canvas')
  canvas.width = Math.max(1, Math.round(bitmap.width * scale))
  canvas.height = Math.max(1, Math.round(bitmap.height * scale))
  const context = canvas.getContext('2d')!
  const type = file.type === 'image/webp' ? 'image/webp' : 'image/jpeg'
  if (type === 'image/jpeg') {
    context.fillStyle = '#fff' // JPEG has no transparency
    context.fillRect(0, 0, canvas.width, canvas.height)
  }
  context.drawImage(bitmap, 0, 0, canvas.width, canvas.height)
  bitmap.close()
  const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, type, 0.9))
  if (!blob) throw new Error('This browser can’t convert that image.')
  return blob
}

export interface Pending {
  name: string
  /** A local address, to show the image before it is stored. */
  url: string
  file: File
}

/** The images of an existing ticket. They upload as soon as they are added. */
export class TicketImages implements ImageTarget {
  readonly project: string
  readonly key: string
  list = $state<Attachment[]>([])
  uploading = $state<Pending[]>([])

  constructor(project: string, key: string) {
    this.project = project
    this.key = key
  }

  src(name: string): string | null {
    const stored = this.list.find((a) => a.name === name)
    return stored ? api.fileUrl(stored) : (this.uploading.find((p) => p.name === name)?.url ?? null)
  }

  add(files: File[], failed?: (name: string) => void): string[] {
    return onlyImages(files).map((file) => {
      const name = nameFor(file, (n) => this.src(n) !== null)
      const pending = { name, file, url: URL.createObjectURL(file) }
      this.uploading.push(pending)
      void this.#upload(pending, failed)
      return name
    })
  }

  async #upload({ name, file, url }: Pending, failed?: (name: string) => void) {
    try {
      const created = await api.addAttachment(this.project, this.key, name, await prepare(file))
      // A reload may have listed it already.
      this.list = [...this.list.filter((a) => a.id !== created.id), created]
      changes.version++
    } catch (error) {
      toast.error(`Couldn't add ${name}`, { description: error instanceof Error ? error.message : String(error) })
      failed?.(name)
    } finally {
      this.uploading = this.uploading.filter((p) => p.url !== url)
      URL.revokeObjectURL(url)
    }
  }
}

/** Images for a ticket that doesn't exist yet. They are kept until it does. */
export class NewTicketImages implements ImageTarget {
  list = $state<Pending[]>([])

  src(name: string): string | null {
    return this.list.find((p) => p.name === name)?.url ?? null
  }

  add(files: File[]): string[] {
    return onlyImages(files).map((file) => {
      const name = nameFor(file, (n) => this.src(n) !== null)
      this.list.push({ name, file, url: URL.createObjectURL(file) })
      return name
    })
  }

  remove(name: string) {
    for (const p of this.list) if (p.name === name) URL.revokeObjectURL(p.url)
    this.list = this.list.filter((p) => p.name !== name)
  }

  clear() {
    for (const p of this.list) URL.revokeObjectURL(p.url)
    this.list = []
  }

  /** Uploads everything to the ticket just created. A failure is reported; the ticket stands. */
  async upload(project: string, key: string) {
    for (const { name, file } of this.list) {
      try {
        await api.addAttachment(project, key, name, await prepare(file))
      } catch (error) {
        toast.error(`Couldn't add ${name} to ${key}`, { description: error instanceof Error ? error.message : String(error) })
      }
    }
    if (this.list.length) changes.version++
  }
}
