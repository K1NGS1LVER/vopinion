import type { Account } from './types'

export function initials(name: string, handle: string): string {
  const out: string[] = []
  for (const field of name.trim().split(/\s+/)) {
    const first = Array.from(field).find((ch) => /[\p{L}\p{N}]/u.test(ch))
    if (first) out.push(first.toUpperCase())
    if (out.length === 2) break
  }
  if (out.length === 0) {
    const chars = Array.from(handle.toUpperCase())
    return chars.slice(0, 2).join('') || '?'
  }
  return out.join('')
}

export function avatarTone(handle: string): number {
  let hash = 2166136261
  for (const byte of new TextEncoder().encode(handle.toLowerCase())) {
    hash ^= byte
    hash = Math.imul(hash, 16777619)
  }
  return (hash >>> 0) % 6
}

export function formatCount(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`
  if (n >= 10_000) return `${Math.round(n / 1_000)}K`
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}K`
  return String(n)
}

export function clipText(text: string, max: number): string {
  const flat = text.trim().replace(/\s+/g, ' ')
  const chars = Array.from(flat)
  if (chars.length <= max) return flat
  return `${chars.slice(0, max - 1).join('')}…`
}

export function age(iso: string): string {
  const then = new Date(iso).getTime()
  if (Number.isNaN(then)) return ''
  const diff = Math.max(0, Date.now() - then)
  const minutes = Math.floor(diff / 60_000)
  if (minutes < 1) return 'now'
  if (minutes < 60) return `${minutes}m`
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return `${hours}h`
  return `${Math.floor(hours / 24)}d`
}

export function absoluteTime(iso: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return ''
  const time = date.toLocaleTimeString('en-US', {
    hour: 'numeric',
    minute: '2-digit',
  })
  const day = date.toLocaleDateString('en-US', {
    month: 'short',
    day: 'numeric',
    year: 'numeric',
  })
  return `${day} at ${time}`
}

export function profileHref(user: Account | null): string {
  return user ? `/u/${encodeURIComponent(user.handle)}` : '/login'
}
