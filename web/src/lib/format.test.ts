import { afterEach, describe, expect, it, vi } from 'vitest'
import { absoluteTime, age, avatarTone, clipText, formatCount, initials, profileHref } from './format'
import { dan } from '@/test/harness'

describe('initials', () => {
  it('uses the first letters of up to two name fields', () => {
    expect(initials('Maya Chen', 'mayachen')).toBe('MC')
    expect(initials('Dan Human', 'dan')).toBe('DH')
    expect(initials('  one   two   three ', 'x')).toBe('OT')
  })

  it('falls back to the handle', () => {
    expect(initials('', 'mayachen')).toBe('MA')
    expect(initials('---', 'Zed')).toBe('ZE')
  })
})

describe('avatarTone', () => {
  it('is deterministic and case-insensitive', () => {
    expect(avatarTone('mayachen')).toBe(avatarTone('MayaChen'))
    expect(avatarTone('')).toBeGreaterThanOrEqual(0)
    expect(avatarTone('')).toBeLessThan(6)
  })
})

describe('formatCount', () => {
  it('formats small, thousand, and million counts', () => {
    expect(formatCount(0)).toBe('0')
    expect(formatCount(999)).toBe('999')
    expect(formatCount(1500)).toBe('1.5K')
    expect(formatCount(15000)).toBe('15K')
    expect(formatCount(1_500_000)).toBe('1.5M')
  })
})

describe('clipText', () => {
  it('flattens whitespace and clips by unicode characters', () => {
    expect(clipText('  a   b\nc  ', 10)).toBe('a b c')
    expect(clipText('abcdef', 4)).toBe('abc\u2026')
    const emoji = String.fromCodePoint(0x1f600)
    expect(clipText(emoji.repeat(3), 2)).toBe(emoji + '\u2026')
  })
})

describe('age', () => {
  afterEach(() => {
    vi.useRealTimers()
  })

  it('formats elapsed time in now, minutes, hours, days', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-12-16T12:00:00Z'))
    expect(age('2026-12-16T11:59:30Z')).toBe('now')
    expect(age('2026-12-16T11:55:00Z')).toBe('5m')
    expect(age('2026-12-16T10:00:00Z')).toBe('2h')
    expect(age('2026-12-13T12:00:00Z')).toBe('3d')
    expect(age('not-a-date')).toBe('')
  })
})

describe('absoluteTime and profileHref', () => {
  it('returns a readable date string or empty for bad input', () => {
    expect(absoluteTime('not-a-date')).toBe('')
    expect(absoluteTime('2026-12-16T12:30:00Z')).toContain('at')
  })

  it('links users to their profile and anonymous viewers to login', () => {
    expect(profileHref(dan)).toBe('/u/dan')
    expect(profileHref({ ...dan, handle: 'a b' })).toBe('/u/a%20b')
    expect(profileHref(null)).toBe('/login')
  })
})
