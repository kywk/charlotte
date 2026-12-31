import { t, useMessage } from './i18n'
import { defineStore } from 'pinia'
import { shallowRef } from 'vue'
import { api, outage, refusal, type Choice } from './api'
import { useSession } from './session'

// The systems and teams this identity may see. Every page shares one copy, shows it
// at once and reads it again when opened. The app resets it on any identity change.
export const useDirectory = defineStore('directory', () => {
  const session = useSession()
  const systems = shallowRef<Choice[]>()
  const teams = shallowRef<Choice[]>()
  const error = useMessage()
  let controller = new AbortController()
  let reading: Promise<void> | undefined

  async function read(signal: AbortSignal) {
    error.value = ''
    try {
      const [nextSystems, nextTeams] = await Promise.all([api.systems(signal), api.teams(signal)])
      if (signal.aborted) return
      systems.value = nextSystems
      teams.value = nextTeams
    } catch (cause) {
      if (signal.aborted) return
      if (refusal(cause) === 'denied') {
        systems.value = teams.value = undefined
        error.value = () => t('directory.denied')
        await session.verify()
      } else if (!systems.value) {
        error.value = () => t('directory.failed', { outage: outage(cause) })
      }
    }
  }

  /** Pages opened together share one read. */
  function refresh() {
    const { signal } = controller
    return reading ??= read(signal).finally(() => { if (!signal.aborted) reading = undefined })
  }

  function reset() {
    controller.abort()
    controller = new AbortController()
    reading = undefined
    systems.value = teams.value = undefined
    error.value = ''
  }

  /** The name people know, or the code when it is outside this identity's scope. */
  const system = (id?: string) => systems.value?.find(item => item.id === id)?.name ?? id
  const team = (id?: string) => teams.value?.find(item => item.id === id)?.name ?? id

  return { systems, teams, error, refresh, reset, system, team }
})
