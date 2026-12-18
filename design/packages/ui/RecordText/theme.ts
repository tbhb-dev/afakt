import { useSyncExternalStore } from 'react'

function subscribe(update: () => void) {
  const observer = new MutationObserver(update)
  observer.observe(document.documentElement, { attributeFilter: ['data-theme'] })
  return () => observer.disconnect()
}

export function useTheme() {
  return useSyncExternalStore(subscribe, () => document.documentElement.dataset.theme)
}
