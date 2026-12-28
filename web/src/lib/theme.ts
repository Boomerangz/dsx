import type { ISearchOptions } from '@xterm/addon-search'
import type { ITheme } from '@xterm/xterm'

// TokenReader returns the current value of a CSS custom property, or '' when
// it is not set (tests, a page without the stylesheet).
export type TokenReader = (name: string) => string

function pageTokens(): TokenReader {
  if (typeof document === 'undefined' || typeof getComputedStyle === 'undefined') return () => ''
  const style = getComputedStyle(document.documentElement)
  return (name) => style.getPropertyValue(name).trim()
}

// The tokens' values when the stylesheet is not there to read.
const fallback = {
  dark: { paper: '#141413', ink: '#e2ddd4', act: '#9aa8e6', bad: '#f07c6c', paper3: '#252421', rule: '#2a2926', ruleStrong: '#4a4741' },
  light: { paper: '#faf9f5', ink: '#252420', act: '#3550b8', bad: '#b82a22', paper3: '#e7e4dc', rule: '#e5e1d8', ruleStrong: '#c7c2b7' },
}

// searchDecorations marks scrollback matches in the sheet's quiet tones and
// the current one with the focus colour's border. On the dark sheet each
// mark is one tone stronger: its deep paper sits too close to the sheet.
export function searchDecorations(dark: boolean, token: TokenReader = pageTokens()): ISearchOptions['decorations'] {
  const base = dark ? fallback.dark : fallback.light
  const paper3 = token('--paper-3') || base.paper3
  const rule = token('--rule') || base.rule
  const ruleStrong = token('--rule-strong') || base.ruleStrong
  const act = token('--act') || base.act
  return {
    matchBackground: dark ? rule : paper3,
    matchOverviewRuler: ruleStrong,
    activeMatchBackground: dark ? ruleStrong : rule,
    activeMatchBorder: act,
    activeMatchColorOverviewRuler: act,
  }
}

// MAX_DARK_CONTRAST keeps dark-sheet terminal prose near native terminal
// contrast (~12.5:1 in iTerm2) so default output does not halate on near-black
// backgrounds while brightWhite (#ffffff) still stands apart.
const MAX_DARK_CONTRAST = 12.6

type RGB = [number, number, number]

function parseHex(hex: string): RGB | null {
  const m = /^#([0-9a-f]{3}|[0-9a-f]{6})$/i.exec(hex.trim())
  if (!m) return null
  const raw = m[1].length === 3 ? [...m[1]].map((c) => c + c).join('') : m[1]
  return [parseInt(raw.slice(0, 2), 16), parseInt(raw.slice(2, 4), 16), parseInt(raw.slice(4, 6), 16)]
}

function luminance([r, g, b]: RGB): number {
  const channel = (c: number) => {
    const v = c / 255
    return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4
  }
  return 0.2126 * channel(r) + 0.7152 * channel(g) + 0.0722 * channel(b)
}

function contrastRatio(a: RGB, b: RGB): number {
  const la = luminance(a)
  const lb = luminance(b)
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05)
}

function softenDarkForeground(paperHex: string, inkHex: string): string {
  const bg = parseHex(paperHex)
  const fg = parseHex(inkHex)
  if (!bg || !fg || contrastRatio(bg, fg) <= MAX_DARK_CONTRAST) return inkHex
  let lo = 0
  let hi = 1
  for (let i = 0; i < 20; i++) {
    const mid = (lo + hi) / 2
    const cand: RGB = [
      Math.round(bg[0] + (fg[0] - bg[0]) * mid),
      Math.round(bg[1] + (fg[1] - bg[1]) * mid),
      Math.round(bg[2] + (fg[2] - bg[2]) * mid),
    ]
    if (contrastRatio(bg, cand) > MAX_DARK_CONTRAST) hi = mid
    else lo = mid
  }
  const out: RGB = [
    Math.round(bg[0] + (fg[0] - bg[0]) * lo),
    Math.round(bg[1] + (fg[1] - bg[1]) * lo),
    Math.round(bg[2] + (fg[2] - bg[2]) * lo),
  ]
  return `#${out.map((c) => c.toString(16).padStart(2, '0')).join('')}`
}

// terminalTheme prints the terminal in the page's ink: the sheet, ink,
// accent and failure red come from the page tokens, so the terminal follows
// the design; the other ANSI colours are tuned for each sheet. Yellow leans
// green of the "needs you" amber so shell output never reads as a request.
export function terminalTheme(dark: boolean, token: TokenReader = pageTokens()): ITheme {
  const base = dark ? fallback.dark : fallback.light
  const paper = token('--paper') || base.paper
  const ink = token('--ink') || base.ink
  const act = token('--act') || base.act
  const bad = token('--bad') || base.bad
  if (dark) {
    const fg = softenDarkForeground(paper, ink)
    return {
      background: paper,
      foreground: fg,
      cursor: act,
      cursorAccent: paper,
      selectionBackground: 'rgba(140, 152, 255, 0.28)',
      black: '#34363b',
      red: bad,
      green: '#8fc27a',
      yellow: '#d6c45a',
      blue: '#8c98ff',
      magenta: '#c79bdc',
      cyan: '#6fc0c6',
      white: fg,
      brightBlack: '#6b6d73',
      brightRed: '#ff9a8b',
      brightGreen: '#a9d894',
      brightYellow: '#ecdc7e',
      brightBlue: '#aab3ff',
      brightMagenta: '#dcb6ec',
      brightCyan: '#8fd6db',
      brightWhite: '#ffffff',
    }
  }
  return {
    background: paper,
    foreground: ink,
    cursor: act,
    cursorAccent: paper,
    selectionBackground: 'rgba(36, 51, 214, 0.18)',
    black: ink,
    red: bad,
    green: '#2f6f2a',
    yellow: '#6f6300',
    blue: '#2433d6',
    magenta: '#7a2f8f',
    cyan: '#11636b',
    white: '#8d8f95',
    brightBlack: '#5e6066',
    brightRed: '#d0342b',
    brightGreen: '#3b8a35',
    brightYellow: '#857700',
    brightBlue: '#4050e8',
    brightMagenta: '#9340ab',
    brightCyan: '#167a84',
    brightWhite: '#44464c',
  }
}
