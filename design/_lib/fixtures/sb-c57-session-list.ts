export const sessions = [
  {
    title: 'Recover the flight board', state: 'Waiting on you', minute: 42,
    request: 'Restore the flight board without losing saved routes.',
    reply: 'I can replay the saved routes. Should I include archived flights too?',
    records: [
      ['Issue · SG-179', 'The flight board lost its route index after the import.'],
      ['Run · Route audit', 'All 84 saved routes passed the integrity check.'],
    ],
  },
  {
    title: 'Restore sign-in', state: 'Alarm', minute: 47,
    request: 'Find out why pilots cannot sign in.',
    reply: 'The identity service is timing out. I linked the incident to the active alarm.',
    records: [
      ['Incident · Sign-in failures', 'Pilots with active sessions still have access.'],
      ['Alarm · Identity timeout', 'Sign-in failures exceeded the production threshold.'],
    ],
  },
  {
    title: 'Test offline maps', state: 'Running', minute: 45,
    request: 'Check the map cache in airplane mode.',
    reply: 'I’m testing the cached map on a phone with no network access.',
    records: [['Run · Offline navigation', 'The simulator loaded the map. Route checks are running.']],
  },
  {
    title: 'Ship wind alerts', state: 'Done', minute: 21,
    request: 'Release wind alerts and verify them in production.',
    reply: 'I verified the live version. Pilots now see a warning before takeoff.',
    records: [
      ['Build · Wind alerts', 'All notification tests passed.'],
      ['Deployment · Production', 'All instances report the new version.'],
      ['Live version · 2.8.1', 'The production check confirmed the warning.'],
    ],
  },
  {
    title: 'Explore night mode', state: 'Idle', minute: 5,
    request: 'What would make night flights easier to read?',
    reply: 'We could dim the map while keeping runway markers bright.',
    records: [],
  },
] as const
