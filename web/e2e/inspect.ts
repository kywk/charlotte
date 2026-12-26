import type { Page } from '@playwright/test'

/** Static checks of the current screen, one line per defect. */
export function inspect(narrow: boolean) {
  const found: string[] = []
  const context = Object.assign(document.createElement('canvas'), { width: 1, height: 1 })
    .getContext('2d', { willReadFrequently: true })!
  const rgba = (color: string) => {
    context.clearRect(0, 0, 1, 1)
    context.fillStyle = color
    context.fillRect(0, 0, 1, 1)
    const [r, g, b, a] = context.getImageData(0, 0, 1, 1).data
    return [r!, g!, b!, a! / 255]
  }
  const over = (top: number[], under: number[]) => [0, 1, 2].map(i => top[i]! * top[3]! + under[i]! * (1 - top[3]!))
  const background = (node: Element | null): number[] => node
    ? over(rgba(getComputedStyle(node).backgroundColor), background(node.parentElement))
    : [...rgba(getComputedStyle(document.documentElement).backgroundColor).slice(0, 3)]
  const luminance = (color: number[]) => [0.2126, 0.7152, 0.0722].reduce((sum, weight, i) => {
    const c = color[i]! / 255
    return sum + weight * (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4)
  }, 0)
  const ratio = (a: number[], b: number[]) => {
    const [high, low] = [luminance(a), luminance(b)].sort((x, y) => y - x)
    return (high! + 0.05) / (low! + 0.05)
  }
  const label = (node: Element) => `<${node.tagName.toLowerCase()} ${node.className}> ${(node.getAttribute('aria-label') || node.textContent || '').trim().slice(0, 30)}`
  const shown = (node: Element) => {
    const box = node.getBoundingClientRect()
    return box.width > 1 && box.height > 1 && node.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true })
      && !node.closest('thead') || !!node.closest('thead') && box.height > 1 && getComputedStyle(node.closest('thead')!).clipPath === 'none'
  }

  if (document.documentElement.scrollWidth > innerWidth) found.push('橫向捲動 ' + (document.documentElement.scrollWidth - innerWidth))
  for (const node of document.querySelectorAll('body *')) {
    if (!shown(node) || node.closest(':disabled, .is-disabled, option, svg')) continue
    if (![...node.childNodes].some(child => child.nodeType === 3 && child.textContent!.trim())) continue
    const style = getComputedStyle(node)
    const size = parseFloat(style.fontSize)
    const need = size >= 24 || size >= 18.66 && Number(style.fontWeight) >= 700 ? 3 : 4.5
    const under = background(node)
    const got = ratio(over(rgba(style.color), under), under)
    if (got < need) found.push(`文字對比 ${got.toFixed(2)} ${label(node)}`)
  }
  // Chart labels need text contrast, and series marks the contrast of graphics.
  for (const node of document.querySelectorAll('svg text, svg path[stroke], svg circle[fill]')) {
    const text = node.tagName === 'text'
    const under = background(node.closest('svg')!.parentElement)
    const style = getComputedStyle(node)
    const got = ratio(over(rgba(text ? style.fill : style.stroke === 'none' || node.tagName === 'circle' ? style.fill : style.stroke), under), under)
    if (got < (text ? 4.5 : 3)) found.push(`圖表對比 ${got.toFixed(2)} ${node.tagName} ${node.textContent}`)
  }
  for (const node of document.querySelectorAll('input, select, textarea')) {
    if (!shown(node) || node.matches(':disabled, [type=checkbox], [type=radio]')) continue
    // Element Plus draws the border of its input as a shadow on the wrapper.
    const wrapper = node.closest('.el-input__wrapper')
    const color = wrapper ? getComputedStyle(wrapper).boxShadow.match(/rgba?\([^)]*\)|#\w+/)?.[0] : getComputedStyle(node).borderTopColor
    const under = background((wrapper ?? node).parentElement)
    const got = color ? ratio(over(rgba(color), under), under) : 1
    if (got < 3) found.push(`邊框對比 ${got.toFixed(2)} ${label(node.closest('label') ?? node)}`)
  }
  for (const node of document.querySelectorAll<HTMLElement>('a[href], button, input, select, textarea, summary, [tabindex="0"]')) {
    if (!shown(node)) continue
    const labelled = node.getAttribute('aria-labelledby')?.split(' ').map(id => document.getElementById(id)?.textContent).join('')
    const name = node.getAttribute('aria-label') || labelled
      || [...(node as HTMLInputElement).labels ?? []].map(item => item.textContent).join('')
      || (node.matches('a, button, summary') ? node.textContent : '')
    if (!name?.trim()) found.push('缺少名稱 ' + node.outerHTML.slice(0, 80))
    if (!narrow) continue
    const toggle = node.matches('[type=checkbox], [type=radio]')
    const target = toggle ? node.closest('label') ?? node : node.closest('.el-input__wrapper') ?? node
    const inline = node.matches('a') && getComputedStyle(node).display === 'inline'
    const need = toggle ? 24 : inline ? 0 : node.matches('a, [tabindex]') ? 24 : 40
    if (target.getBoundingClientRect().height < need - 0.5) found.push(`觸控目標 ${Math.round(target.getBoundingClientRect().height)} ${label(node)}`)
  }
  return found
}

/** Walks the screen with Tab. Every stop must show a ring that nothing covers. */
export async function focusWalk(page: Page) {
  const found = new Set<string>()
  await page.evaluate(() => { (document.activeElement as HTMLElement | null)?.blur(); window.scrollTo(0, 0) })
  for (let i = 0; i < 150; i++) {
    await page.keyboard.press('Tab')
    const stop = await page.evaluate(() => {
      const node = document.activeElement as HTMLElement
      if (!node || node === document.body || node.dataset.walked) return { done: true }
      node.dataset.walked = '1'
      const name = `${node.tagName} ${(node.getAttribute('aria-label') || node.textContent || (node as HTMLInputElement).type || '').trim().slice(0, 30)}`
      const style = getComputedStyle(node)
      const wrapper = node.closest('.el-input__wrapper')
      const ring = style.outlineStyle !== 'none' && parseFloat(style.outlineWidth) >= 2
        || !!wrapper && getComputedStyle(wrapper).boxShadow !== 'none'
      // A wrapped link has one box per line; the middle of their union may be plain text.
      const box = node.getClientRects()[0]!
      const x = Math.min(Math.max(box.left + box.width / 2, 0), innerWidth - 1)
      // The top edge is what a sticky header hides first. A tall field may extend past the window.
      const edges = [box.top + 3, box.bottom - 3].filter(y => y >= 0 && y < innerHeight)
      // A box taller than the window that spans it has neither edge in view, and is visible.
      const hidden = !edges.length ? box.bottom <= 0 || box.top >= innerHeight : edges.some(y => {
        const hit = document.elementFromPoint(x, y)
        return !!hit && !node.contains(hit) && !hit.contains(node) && !(wrapper?.contains(hit))
      })
      return { done: false, problem: !ring ? '焦點不可見 ' + name : hidden ? '焦點被遮住 ' + name : '' }
    })
    if (stop.done) break
    if (stop.problem) found.add(stop.problem)
  }
  await page.evaluate(() => document.querySelectorAll<HTMLElement>('[data-walked]').forEach(node => delete node.dataset.walked))
  return [...found]
}
