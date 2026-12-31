import '@afakt/sdk'
import 'openapi-fetch' // refused: no-restricted-imports

void fetch('/api') // refused: no-restricted-globals
export const socket = new WebSocket('wss://localhost') // refused: no-restricted-globals
export const events = new EventSource('/api') // refused: no-restricted-globals
localStorage.clear() // refused: no-restricted-globals
document.cookie = 'a=b' // refused: no-restricted-properties
