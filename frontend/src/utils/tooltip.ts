const SHOW_DELAY = 400
const HIDE_DELAY = 60
const GAP = 10
const EDGE = 8

let layer: HTMLDivElement | null = null
let active: HTMLElement | null = null
let showTimer = 0
let hideTimer = 0

function layerEl(): HTMLDivElement {
  if (layer) return layer
  layer = document.createElement('div')
  layer.className = 'app-tooltip'
  layer.setAttribute('role', 'tooltip')
  document.body.appendChild(layer)
  return layer
}

function takeText(el: HTMLElement): string {
  const native = el.getAttribute('title')
  if (native !== null) {
    if (native.trim()) el.setAttribute('data-tip', native)
    else el.removeAttribute('data-tip')
    el.removeAttribute('title')
  }
  return el.getAttribute('data-tip') ?? ''
}

function place(el: HTMLElement, text: string) {
  const tip = layerEl()
  tip.textContent = text
  tip.style.left = '0px'
  tip.style.top = '0px'
  tip.classList.add('is-visible')

  const anchor = el.getBoundingClientRect()
  const tw = tip.offsetWidth
  const th = tip.offsetHeight

  const anchorCenter = anchor.left + anchor.width / 2
  let left = anchorCenter - tw / 2
  left = Math.max(EDGE, Math.min(left, window.innerWidth - tw - EDGE))

  let top = anchor.top - th - GAP
  let placement: 'top' | 'bottom' = 'top'
  if (top < EDGE) {
    top = anchor.bottom + GAP
    placement = 'bottom'
  }

  tip.style.left = `${Math.round(left)}px`
  tip.style.top = `${Math.round(top)}px`
  tip.dataset.placement = placement

  const arrowX = Math.max(8, Math.min(anchorCenter - left, tw - 8))
  tip.style.setProperty('--arrow-x', `${Math.round(arrowX)}px`)
}

function show(el: HTMLElement) {
  const text = takeText(el)
  if (!text.trim()) return
  active = el
  place(el, text)
}

function hide() {
  window.clearTimeout(showTimer)
  window.clearTimeout(hideTimer)
  active = null
  layer?.classList.remove('is-visible')
}

function scheduleShow(el: HTMLElement) {
  window.clearTimeout(showTimer)
  window.clearTimeout(hideTimer)
  showTimer = window.setTimeout(() => show(el), SHOW_DELAY)
}

function scheduleHide(el: HTMLElement) {
  window.clearTimeout(showTimer)
  window.clearTimeout(hideTimer)
  hideTimer = window.setTimeout(() => {
    if (active === el || active === null) hide()
  }, HIDE_DELAY)
}

function findAnchor(target: EventTarget | null): HTMLElement | null {
  if (!(target instanceof Element)) return null
  const el = target.closest<HTMLElement>('[title], [data-tip]')
  if (!el) return null
  if (el instanceof HTMLButtonElement && el.disabled) return null
  return el
}

let installed = false

export function installTooltip() {
  if (installed || typeof document === 'undefined') return
  installed = true

  document.addEventListener(
    'mouseover',
    (e) => {
      const anchor = findAnchor(e.target)
      if (!anchor || anchor === active) return
      scheduleShow(anchor)
    },
    true
  )

  document.addEventListener(
    'mouseout',
    (e) => {
      const anchor = findAnchor(e.target)
      if (!anchor) return
      const to = e.relatedTarget
      if (to instanceof Node && anchor.contains(to)) return
      scheduleHide(anchor)
    },
    true
  )

  window.addEventListener('scroll', hide, true)
  document.addEventListener('pointerdown', hide, true)
  window.addEventListener('blur', hide)
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') hide()
  })
}
