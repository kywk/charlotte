import { onScopeDispose } from 'vue'

/** Has the browser ask before a reload or a closed tab discards what was typed. */
export function useUnsaved(dirty: () => boolean) {
  const ask = (event: BeforeUnloadEvent) => { if (dirty()) event.preventDefault() }
  window.addEventListener('beforeunload', ask)
  onScopeDispose(() => window.removeEventListener('beforeunload', ask))
}
