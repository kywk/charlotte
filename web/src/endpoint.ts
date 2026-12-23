export const identifier = '[A-Za-z0-9._\\-]{1,128}'

export function validEndpoint(value: string) {
  try {
    const url = new URL(value)
    const local = /^(localhost|127\.\d+\.\d+\.\d+|\[::1\])$/.test(url.hostname)
    return !url.username && !url.password && !/[?#]/.test(value) &&
      (url.protocol === 'https:' || (url.protocol === 'http:' && local))
  } catch {
    return false
  }
}
