/**
 * Safe renderer for Minecraft § formatting codes (§0-§f colors, §l bold, §o italic, §n underline, §m strike, §r reset).
 * Escapes all HTML entities before wrapping styled runs in <span> tags.
 */

const MC_COLORS: Record<string, string> = {
  '0': '#8c8c8c', // black (lifted slightly for dark theme legibility)
  '1': '#5c7cfa', // dark_blue
  '2': '#2ecc71', // dark_green
  '3': '#00b8b8', // dark_aqua
  '4': '#e05252', // dark_red
  '5': '#c05ce6', // dark_purple
  '6': '#ffaa00', // gold
  '7': '#b8b8b8', // gray
  '8': '#7f8c8d', // dark_gray
  '9': '#6699ff', // blue
  a: '#55ff55', // green
  b: '#55ffff', // aqua
  c: '#ff6b6b', // red
  d: '#ff66ff', // light_purple
  e: '#ffff55', // yellow
  f: '#ffffff', // white
}

function escapeHtml(raw: string): string {
  return raw
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
}

/**
 * Strips all Minecraft § formatting codes for plain-text search / tooltips.
 */
export function stripMcCodes(text: string): string {
  return (text || '').replace(/§[0-9a-fk-or]/gi, '')
}

/**
 * Converts a string containing Minecraft § formatting codes into safe HTML with inline colors & styles.
 */
export function renderMcText(raw: string): string {
  if (!raw) return ''
  const parts = raw.split(/(§[0-9a-fk-or])/gi)
  let color = ''
  let bold = false
  let italic = false
  let underline = false
  let strike = false

  let out = ''
  for (const part of parts) {
    if (!part) continue
    if (part.length === 2 && part[0] === '§') {
      const code = part[1].toLowerCase()
      if (MC_COLORS[code]) {
        color = MC_COLORS[code]
        // In Minecraft, setting a color resets formatting styles
        bold = false
        italic = false
        underline = false
        strike = false
      } else if (code === 'l') {
        bold = true
      } else if (code === 'o') {
        italic = true
      } else if (code === 'n') {
        underline = true
      } else if (code === 'm') {
        strike = true
      } else if (code === 'r') {
        color = ''
        bold = false
        italic = false
        underline = false
        strike = false
      }
      continue
    }

    const escaped = escapeHtml(part).replace(/\r?\n/g, '<br>')
    const styles: string[] = []
    if (color) styles.push(`color:${color}`)
    if (bold) styles.push('font-weight:700')
    if (italic) styles.push('font-style:italic')
    const decs: string[] = []
    if (underline) decs.push('underline')
    if (strike) decs.push('line-through')
    if (decs.length > 0) styles.push(`text-decoration:${decs.join(' ')}`)

    if (styles.length > 0) {
      out += `<span style="${styles.join(';')}">${escaped}</span>`
    } else {
      out += escaped
    }
  }
  return out
}
