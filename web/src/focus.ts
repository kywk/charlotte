import { nextTick, onScopeDispose, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n, type MessageKey } from './i18n'

function focusHeading(root: ParentNode) {
  const heading = root.querySelector<HTMLElement>('h1')
  if (!heading) return false
  heading.tabIndex = -1
  heading.focus()
  return true
}

/** Moves focus to the new page's heading and names the tab after the route. */
export function useRouteFocus() {
  const route = useRoute()
  const { locale, t } = useI18n()
  let observer: MutationObserver | undefined
  // Titles stay in browser history, so they come from the route and never from case data.
  watch([() => route.meta.titleKey, () => route.meta.title, locale], ([key, fallback]) => {
    const title = key ? t(key as MessageKey) : (fallback as string | undefined)
    document.title = title ? `${title} · Charlotte` : 'Charlotte'
  }, { immediate: true })
  watch(() => route.path, () => {
    observer?.disconnect()
    const main = document.querySelector('main')
    if (!main || focusHeading(main)) return
    // The heading appears once the record has loaded, unless the person has moved on by then.
    main.focus()
    observer = new MutationObserver(() => {
      if (document.activeElement !== main || focusHeading(main)) observer?.disconnect()
    })
    observer.observe(main, { childList: true, subtree: true })
  }, { flush: 'post' })
  onScopeDispose(() => observer?.disconnect())
}

/** A control that is disabled or redrawn during a request drops focus. Call first, then await the result. */
export function keepFocus() {
  const origin = document.activeElement as HTMLElement | null
  const region = origin?.closest('section')
  return async () => {
    await nextTick()
    if (!origin || origin === document.body || document.activeElement !== document.body) return
    if (origin.isConnected) origin.focus()
    if (document.activeElement !== document.body) return
    // The nearest heading that is left keeps the reading position.
    const near = region?.isConnected && region.querySelector<HTMLElement>('h2')
    if (near) {
      near.tabIndex = -1
      near.focus({ preventScroll: true })
      return
    }
    const main = document.querySelector('main')
    if (main) focusHeading(main)
  }
}
