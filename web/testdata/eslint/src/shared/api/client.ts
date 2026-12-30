// The client may talk to the server, so these three lines have no mark.
void fetch('/api')
export const socket = new WebSocket('wss://localhost')
export const events = new EventSource('/api')
localStorage.clear() // refused: no-restricted-globals
document.cookie = 'a=b' // refused: no-restricted-properties
