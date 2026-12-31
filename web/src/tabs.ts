export type Tab = { key: string; label: string; count?: number }
export const panelId = (id: string, key: string) => `${id}-${key}-panel`
export const tabId = (id: string, key: string) => `${id}-${key}-tab`
