/**
 * Lightweight, safe syntax highlighter for JSON / YAML / TOML / Properties / CFG / INI.
 * Always escapes HTML first, then highlights tokens per line cleanly without heavy dependencies.
 */

function escapeHtml(raw: string): string {
  return raw
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

function applySearchMark(html: string, keyword: string): string {
  if (!keyword) return html
  const escapedKw = keyword.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  const re = new RegExp(`(${escapedKw})`, 'gi')
  // Only replace outside HTML tags
  return html.replace(/(<[^>]+>)|([^<]+)/g, (_, tag, text) => {
    if (tag) return tag
    return text.replace(re, '<mark class="hl-match">$1</mark>')
  })
}

function highlightJsonLine(escaped: string): string {
  // Highlight keys, strings, booleans/null, numbers, and JSON5/JSONC comments
  const commentIdx = findLineCommentOutsideQuotes(escaped)
  let code = escaped
  let comment = ''
  if (commentIdx >= 0) {
    code = escaped.slice(0, commentIdx)
    comment = `<span class="hl-comment">${escaped.slice(commentIdx)}</span>`
  }

  const colored = code.replace(
    /(&quot;(?:\\.|[^&]|&(?!quot;))*?&quot;)(\s*:)?|\b(true|false|null)\b|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)/g,
    (match, str, colon, boolNull, num) => {
      if (str) {
        if (colon) {
          return `<span class="hl-key">${str}</span>${colon}`
        }
        return `<span class="hl-string">${str}</span>`
      }
      if (boolNull) return `<span class="hl-bool">${boolNull}</span>`
      if (num) return `<span class="hl-number">${num}</span>`
      return match
    }
  )

  return colored + comment
}

function findLineCommentOutsideQuotes(escaped: string): number {
  let inQuotes = false
  for (let i = 0; i < escaped.length; i++) {
    if (escaped.startsWith('&quot;', i)) {
      if (i === 0 || escaped[i - 1] !== '\\') {
        inQuotes = !inQuotes
      }
      i += 5
      continue
    }
    if (!inQuotes && escaped[i] === '/' && escaped[i + 1] === '/') {
      return i
    }
  }
  return -1
}

function highlightYamlOrTomlLine(escaped: string, isYaml: boolean): string {
  const trimmed = escaped.trimStart()
  if (trimmed.startsWith('#') || trimmed.startsWith(';')) {
    return `<span class="hl-comment">${escaped}</span>`
  }
  // TOML / INI [section] header
  if (!isYaml && /^\[.*\]\s*$/.test(trimmed)) {
    return `<span class="hl-section">${escaped}</span>`
  }

  // Split trailing comment (# ...)
  let code = escaped
  let comment = ''
  const hashIdx = escaped.indexOf(' #')
  if (hashIdx >= 0) {
    code = escaped.slice(0, hashIdx)
    comment = `<span class="hl-comment">${escaped.slice(hashIdx)}</span>`
  }

  // Key : Value (YAML) or Key = Value (TOML / properties / cfg)
  const sepRe = isYaml ? /^(\s*(?:-\s+)?)([^:]+)(:)(.*)$/ : /^(\s*)([^=]+)(=)(.*)$/
  const m = code.match(sepRe)
  if (m) {
    const [, indent, key, sep, rest] = m
    const valTrim = rest.trim()
    let styledVal = rest
    if (/^(&quot;.*&quot;|'.*')$/.test(valTrim)) {
      styledVal = `<span class="hl-string">${rest}</span>`
    } else if (/^(true|false|yes|no|null|~)$/i.test(valTrim)) {
      styledVal = `<span class="hl-bool">${rest}</span>`
    } else if (/^-?\d+(\.\d+)?$/.test(valTrim)) {
      styledVal = `<span class="hl-number">${rest}</span>`
    } else if (valTrim !== '') {
      styledVal = `<span class="hl-value">${rest}</span>`
    }
    return `${indent}<span class="hl-key">${key}</span>${sep}${styledVal}${comment}`
  }

  // YAML list item `- value`
  if (isYaml && /^\s*-\s+/.test(code)) {
    return code.replace(/^(\s*-\s+)(.*)$/, '$1<span class="hl-string">$2</span>') + comment
  }

  return code + comment
}

export function highlightLine(rawLine: string, ext: string, searchKeyword = ''): string {
  const escaped = escapeHtml(rawLine)
  const e = ext.toLowerCase()
  let html = escaped

  if (e === '.json' || e === '.json5' || e === '.jsonc' || e === '.mcmeta') {
    html = highlightJsonLine(escaped)
  } else if (e === '.yaml' || e === '.yml') {
    html = highlightYamlOrTomlLine(escaped, true)
  } else if (e === '.toml' || e === '.ini' || e === '.cfg' || e === '.conf' || e === '.properties') {
    html = highlightYamlOrTomlLine(escaped, false)
  }

  return applySearchMark(html, searchKeyword.trim())
}

export function formatFormatBadge(ext: string): string {
  const clean = ext.replace(/^\./, '').toUpperCase()
  return clean || 'TEXT'
}
