import { onScopeDispose, shallowRef } from 'vue'
import { explain, refusal } from './api'
import { useSession } from './session'

export function useResource<T>(load: (signal: AbortSignal) => Promise<T>) {
  const session = useSession()
  const controller = new AbortController()
  const data = shallowRef<T>()
  const error = shallowRef('')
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
      const changed = '資料已更新，請重新載入後確認。'
      error.value = explain(cause, {
        denied: '無權讀取資料，請確認目前權限。',
        conflict: changed, stale: changed,
        other: '操作未完成，請重新載入以確認最新狀態。',
      })
      if (refusal(cause) === 'denied') await session.verify()
    } finally {
      busy.value = false
    }
  }
  void run()
  return { data, busy, error, run }
}
