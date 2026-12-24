import { onScopeDispose, shallowRef } from 'vue'
import { HttpError, outage } from './api'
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
      const status = cause instanceof HttpError ? cause.status : 0
      if (status === 401 || status === 403) {
        error.value = '無權讀取資料，請確認目前權限。'
        await session.verify()
      } else {
        error.value = [409, 412].includes(status)
          ? '資料已更新，請重新載入後確認。'
          : outage(cause) + '操作未完成，請重新載入以確認最新狀態。'
      }
    } finally {
      busy.value = false
    }
  }
  void run()
  return { data, busy, error, run }
}
