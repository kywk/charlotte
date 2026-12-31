import type { Messages } from '../zh-TW'
import { shell } from './shell'
import { cases } from './cases'
import { investigation } from './investigation'
import { knowledge } from './knowledge'
import { operations } from './operations'
import { admin } from './admin'

export const en: Messages = { ...shell, ...cases, ...investigation, ...knowledge, ...operations, ...admin }
