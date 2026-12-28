import { describe, expect, it } from 'vitest'
import { searchDecorations, terminalTheme } from './theme'

describe('terminalTheme', () => {
  it('softens harsh ink on the dark sheet while keeping brightWhite crisp', () => {
    const t = terminalTheme(true)
    expect(t.background).toBe('#141413')
    expect(t.foreground).toBe('#d9d5cc')
    expect(t.white).toBe('#d9d5cc')
    expect(t.brightWhite).toBe('#ffffff')
    expect(t.cursor).toBe('#9aa8e6')
  })

  it('caps high-contrast dark palettes like Graphite near iTerm contrast and leaves calm ones untouched', () => {
    const graphite = terminalTheme(true, (name) => ({ '--paper': '#111215', '--ink': '#ececf0' })[name] ?? '')
    expect(graphite.foreground).toBe('#d3d3d7')
    expect(graphite.brightWhite).toBe('#ffffff')

    const solarized = terminalTheme(true, (name) => ({ '--paper': '#002b36', '--ink': '#b2c4c4' })[name] ?? '')
    expect(solarized.foreground).toBe('#b2c4c4')

    const shortHex = terminalTheme(true, (name) => ({ '--paper': '#111', '--ink': '#fff' })[name] ?? '')
    expect(shortHex.foreground).toBe('#d2d2d2')

    const nonHex = terminalTheme(true, (name) => ({ '--paper': 'rgb(16, 16, 16)', '--ink': 'rgb(250, 250, 250)' })[name] ?? '')
    expect(nonHex.foreground).toBe('rgb(250, 250, 250)')
  })

  it('prints ink on the light sheet', () => {
    const t = terminalTheme(false)
    expect(t.background).toBe('#faf9f5')
    expect(t.foreground).toBe('#252420')
    expect(t.cursor).toBe('#3550b8')
    expect(t.cursorAccent).toBe('#faf9f5')
  })

  it('selects with a translucent accent in both schemes', () => {
    expect(terminalTheme(true).selectionBackground).toMatch(/^rgba\(/)
    expect(terminalTheme(false).selectionBackground).toMatch(/^rgba\(/)
    expect(terminalTheme(true).selectionBackground).not.toBe(terminalTheme(false).selectionBackground)
  })

  it('keeps ANSI colours readable on each sheet', () => {
    expect(terminalTheme(true).black).not.toBe(terminalTheme(true).background)
    expect(terminalTheme(false).white).not.toBe(terminalTheme(false).background)
  })

  it('keeps shell yellow apart from the "needs you" amber', () => {
    for (const dark of [true, false]) {
      const t = terminalTheme(dark)
      expect([t.yellow, t.brightYellow]).not.toContain('#e3a33a')
      expect([t.yellow, t.brightYellow]).not.toContain('#b86a00')
      expect([t.yellow, t.brightYellow]).not.toContain('#8f5200')
    }
  })

  it('takes the sheet, ink and accent from the page tokens', () => {
    const tokens: Record<string, string> = { '--paper': '#101010', '--ink': '#fafafa', '--act': '#123456', '--bad': '#ff0000' }
    const t = terminalTheme(true, (name) => tokens[name] ?? '')
    expect(t).toMatchObject({ background: '#101010', foreground: '#d2d2d2', cursor: '#123456', cursorAccent: '#101010', red: '#ff0000' })
  })
})

describe('searchDecorations', () => {
  const tokens: Record<string, string> = { '--paper-3': '#ddd', '--rule': '#ccc', '--rule-strong': '#888', '--act': '#23d' }
  const read = (name: string) => tokens[name] ?? ''

  it('marks matches in the sheet’s tokens, the current one in the focus colour', () => {
    expect(searchDecorations(false, read)).toEqual({
      matchBackground: '#ddd',
      matchOverviewRuler: '#888',
      activeMatchBackground: '#ccc',
      activeMatchBorder: '#23d',
      activeMatchColorOverviewRuler: '#23d',
    })
  })

  it('takes one tone stronger on the dark sheet, so a match still shows', () => {
    expect(searchDecorations(true, read)).toMatchObject({ matchBackground: '#ccc', activeMatchBackground: '#888' })
  })

  it('falls back to the design values without a stylesheet', () => {
    expect(searchDecorations(false, () => '')).toMatchObject({ matchBackground: '#e7e4dc', activeMatchBorder: '#3550b8' })
    expect(searchDecorations(true, () => '')).toMatchObject({ matchBackground: '#2a2926', activeMatchBorder: '#9aa8e6' })
  })
})
