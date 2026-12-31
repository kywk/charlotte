import { dateFormat, t } from './i18n'
import { onScopeDispose, shallowRef } from 'vue'

const near = dateFormat({ month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })
const far = dateFormat({ year: 'numeric', month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })

/** Date and time on a 24-hour clock. The year only appears when it is not this one. */
export function moment(value: string, now = Date.now()) {
  const at = new Date(value)
  return (at.getFullYear() === new Date(now).getFullYear() ? near : far)(at)
}

function span(ms: number) {
  const minutes = Math.floor(ms / 60000)
  if (minutes < 60) return t('time.minutes', { n: minutes })
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return t('time.hours', { n: hours, rest: (minutes % 60 ? t('time.andMinutes', { n: minutes % 60 }) : '') })
  return t('time.days', { n: Math.floor(hours / 24), rest: (hours % 24 ? t('time.andHours', { n: hours % 24 }) : '') })
}

/** How far a deadline is, in the words people use on the phone. */
export function countdown(value: string, now = Date.now()) {
  const left = Date.parse(value) - now
  return left < 0 ? t('time.overdue', { span: span(-left) }) : t('time.left', { span: span(left) })
}

/** Within the hour that the 即將逾期 filter covers. */
export const soon = (value: string, now = Date.now()) => {
  const left = Date.parse(value) - now
  return left >= 0 && left <= 3600000
}

/** The current time, renewed every minute so that a page left open keeps true deadlines. */
export function useNow() {
  const now = shallowRef(Date.now())
  const timer = window.setInterval(() => { now.value = Date.now() }, 60000)
  onScopeDispose(() => clearInterval(timer))
  return now
}

/** The local time with its offset, as the investigation expects it. */
export function stamp(at = new Date()) {
  const offset = -at.getTimezoneOffset()
  const two = (n: number) => String(Math.floor(Math.abs(n))).padStart(2, '0')
  return new Date(at.getTime() + offset * 60000).toISOString().slice(0, 19) + (offset < 0 ? '-' : '+') + two(offset / 60) + ':' + two(offset % 60)
}

/** Date and time to the second, for records. */
const seconds = dateFormat({
  year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric', second: 'numeric', hour12: false,
})
export function exact(value?: string) {
  if (!value) return t('common.unset')
  const at = Date.parse(value)
  return Number.isNaN(at) ? 'Invalid Date' : seconds(at)
}
