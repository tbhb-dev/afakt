import '@afakt/sdk' // refused: no-restricted-imports

void fetch('/api') // refused: no-restricted-globals
void window.fetch('/api') // refused: no-restricted-globals
export const request = new XMLHttpRequest() // refused: no-restricted-globals
export const socket = new WebSocket('wss://localhost') // refused: no-restricted-globals
export const events = new EventSource('/api') // refused: no-restricted-globals
localStorage.clear() // refused: no-restricted-globals
globalThis.sessionStorage.clear() // refused: no-restricted-globals
indexedDB.deleteDatabase('x') // refused: no-restricted-globals
document.cookie = 'a=b' // refused: no-restricted-properties
/* eslint-disable */ // refused: comment
localStorage.clear() // refused: no-restricted-globals
