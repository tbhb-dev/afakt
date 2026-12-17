export const runs = [
  { id: 'R-841', title: 'Build · Replay controls', step: 'Testing pause and resume', elapsed: '4m 12s', start: 12,
    reply: 'I’ll test the controls with a saved flight.', evidence: 'The desktop replay passed. The phone test uses the same flight.' },
  { id: 'R-842', title: 'Review · Keyboard shortcuts', step: 'Checking focus after pause', elapsed: '3m 12s', start: 13,
    reply: 'I’ll review the keyboard changes separately.', evidence: 'Space pauses the flight. Tab should move to Resume.' },
  { id: 'R-843', title: 'CI fix · Replay timeout', step: 'Rerunning the browser check', elapsed: '1m 12s', start: 15,
    reply: 'I found the timeout in the replay test.', evidence: 'The test now waits for the first frame before pressing Pause.' },
]
export const request = 'Build the replay controls for the flight viewer.'
export const parallel = 'Build the replay controls, review the shortcuts and fix the timeout in CI.'
export const question = 'When someone switches tabs, should the flight pause or keep playing?'
export const result = 'The preview is ready. Try pausing a flight on your phone before we release it.'
export const earlier = [
  'Can we make it easier to study a turn in a saved flight?',
  'We can add Pause and Resume below the map. Do you also want a speed control?',
  'Keep the speed fixed for now. I need to see the route when I pause.',
  'I’ll keep the route visible and put the controls outside the map.',
  'Will that work on a phone in portrait mode?',
  'Yes. The controls can share a row below the map even on a narrow screen.',
  'Make sure I can use the keyboard too.',
  'Space will toggle playback while the viewer has focus.',
]
