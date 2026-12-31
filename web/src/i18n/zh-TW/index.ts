import { shell } from './shell'
import { cases } from './cases'
import { investigation } from './investigation'
import { knowledge } from './knowledge'
import { operations } from './operations'
import { admin } from './admin'

/** The source of every key. A page's words sit in the file of its area. */
export const zhTW = { ...shell, ...cases, ...investigation, ...knowledge, ...operations, ...admin }

export type MessageKey = keyof typeof zhTW
export type Messages = Record<MessageKey, string>
