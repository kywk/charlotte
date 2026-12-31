import { readonly, shallowRef } from 'vue'

export type Theme = 'system' | 'light' | 'dark'
declare global {
  interface Window { dogstackTheme: { readonly choice: Theme; readonly dark: boolean; set(value: Theme): void } }
}

// public/theme.js owns the choice and its storage. This only lets components follow it.
const choice = shallowRef(window.dogstackTheme.choice)
window.addEventListener('dogstack:theme', () => { choice.value = window.dogstackTheme.choice })

export const useTheme = () => ({ choice: readonly(choice), setTheme: (value: Theme) => window.dogstackTheme.set(value) })
