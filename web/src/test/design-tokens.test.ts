import { describe, expect, it } from 'vitest'
import css from '../index.css?raw'




function rawBlock(selector: string): string {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  const match = css.match(new RegExp(escaped + '\\s*\\{([^}]*)\\}'))
  return match ? match[1] : ''
}

function tokens(selector: string): Record<string, string> {
  const out: Record<string, string> = {}
  for (const part of rawBlock(selector).split(';')) {
    const at = part.indexOf(':')
    if (at < 0) continue
    const key = part.slice(0, at).trim()
    if (key.startsWith('--')) out[key.slice(2)] = part.slice(at + 1).trim()
  }
  return out
}

function resolveToken(name: string, theme: Record<string, string>): string {
  const value = theme[name]
  const ref = value && value.match(/^var\(--([a-z0-9-]+)\)$/)
  return ref ? resolveToken(ref[1], theme) : value
}

function oklchToRgb(value: string): [number, number, number] {
  const m = value.match(/^oklch\(([\d.]+)%\s+([\d.]+)\s+([\d.]+)\)$/)
  if (!m) throw new Error('unexpected color: ' + value)
  const l0 = Number(m[1]) / 100
  const chroma = Number(m[2])
  const hue = Number(m[3])
  const a = chroma * Math.cos((hue * Math.PI) / 180)
  const b = chroma * Math.sin((hue * Math.PI) / 180)
  const l_ = l0 + 0.3963377774 * a + 0.2158037573 * b
  const m_ = l0 - 0.1055613458 * a - 0.0638541728 * b
  const s_ = l0 - 0.0894841775 * a - 1.291485548 * b
  const l = l_ ** 3
  const mm = m_ ** 3
  const s = s_ ** 3
  const lin = [
    4.0767416621 * l - 3.3077115913 * mm + 0.2309699292 * s,
    -1.2684380046 * l + 2.6097574011 * mm - 0.3413193965 * s,
    -0.0041960863 * l - 0.7034186147 * mm + 1.707614701 * s,
  ]
  const encode = (x: number) => {
    const c = Math.min(1, Math.max(0, x))
    return c <= 0.0031308 ? 12.92 * c : 1.055 * c ** (1 / 2.4) - 0.055
  }
  return lin.map((x) => Math.round(encode(x) * 255)) as [number, number, number]
}

function luminance([r, g, b]: [number, number, number]): number {
  const lin = [r, g, b].map((v) => {
    const c = v / 255
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * lin[0] + 0.7152 * lin[1] + 0.0722 * lin[2]
}

function contrast(a: [number, number, number], b: [number, number, number]): number {
  const x = luminance(a)
  const y = luminance(b)
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05)
}

const root = tokens(':root')
const themes: Record<string, Record<string, string>> = {
  light: root,
  dim: { ...root, ...tokens('html[data-theme="dim"]') },
  dark: { ...root, ...tokens('html[data-theme="dark"]') },
}

const required = [
  'background', 'foreground', 'card', 'card-foreground', 'primary', 'primary-foreground',
  'secondary', 'secondary-foreground', 'muted', 'muted-foreground', 'accent', 'accent-foreground',
  'destructive', 'destructive-foreground', 'border', 'input', 'ring', 'like', 'repost',
  'rule', 'surface', 'ink-soft', 'avatar-ink',
  'avatar-1', 'avatar-2', 'avatar-3', 'avatar-4', 'avatar-5', 'avatar-6',
]

const pairs: [string, string][] = [
  ['foreground', 'background'],
  ['foreground', 'surface'],
  ['muted-foreground', 'background'],
  ['muted-foreground', 'surface'],
  ['muted-foreground', 'muted'],
  ['ink-soft', 'background'],
  ['primary', 'background'],
  ['primary-foreground', 'primary'],
  ['accent-foreground', 'accent'],
  ['secondary-foreground', 'secondary'],
  ['card-foreground', 'card'],
  ['destructive', 'background'],
  ['destructive-foreground', 'destructive'],
  ['like', 'background'],
  ['repost', 'background'],
  ['avatar-ink', 'avatar-1'],
  ['avatar-ink', 'avatar-2'],
  ['avatar-ink', 'avatar-3'],
  ['avatar-ink', 'avatar-4'],
  ['avatar-ink', 'avatar-5'],
  ['avatar-ink', 'avatar-6'],
]

describe('design tokens', () => {
  it('defines required semantic tokens in every theme', () => {
    for (const theme of Object.values(themes)) {
      for (const token of required) {
        expect(theme[token]).toBeTruthy()
      }
    }
  })

  it('sets the color-scheme for every theme', () => {
    expect(rawBlock(':root')).toContain('color-scheme: light')
    expect(rawBlock('html[data-theme="dim"]')).toContain('color-scheme: dark')
    expect(rawBlock('html[data-theme="dark"]')).toContain('color-scheme: dark')
  })

  it('meets WCAG AA contrast for every pair in every theme', () => {
    for (const theme of Object.values(themes)) {
      for (const [fg, bg] of pairs) {
        const ratio = contrast(
          oklchToRgb(resolveToken(fg, theme)),
          oklchToRgb(resolveToken(bg, theme)),
        )
        expect(ratio).toBeGreaterThanOrEqual(4.5)
      }
    }
  })

  it('ships accessibility and avatar primitives', () => {
    for (let i = 0; i < 6; i++) expect(css).toContain('.avatar-tone-' + i)
    expect(css).toContain(':focus-visible')
    expect(css).toContain('prefers-reduced-motion: reduce')
    expect(css).toContain('.skip-link')
  })
})
