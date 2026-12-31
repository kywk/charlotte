import { t, useMessage } from './i18n'
import { onScopeDispose, shallowRef } from 'vue'
import { explain, refusal } from './api'
import { useSession } from './session'

export function useResource<T>(load: (signal: AbortSignal) => Promise<T>) {
  const session = useSession()
  const controller = new AbortController()
  const data = shallowRef<T>()
  const error = useMessage()
  const busy = shallowRef(false)
  onScopeDispose(() => controller.abort())

  async function run(action: (signal: AbortSignal) => Promise<T> = load) {
    if (busy.value || controller.signal.aborted) return
    busy.value = true
    error.value = ''
    try {
      data.value = await action(controller.signal)
    } catch (cause) {
      if (controller.signal.aborted) return
      data.value = undefined
      error.value = () => explain(cause, {
        denied: t('feed.denied'),
        conflict: t('resource.changed'), stale: t('resource.changed'),
        other: t('resource.other'),
      })
      if (refusal(cause) === 'denied') await session.verify()
    } finally {
      busy.value = false
    }
  }
  void run()
  return { data, busy, error, run }
}
