export const longReason =
  'Keep the coastal replay queue open through the second beacon sweep. Compare the recovered checkpoints with the signed route archive before releasing the remaining runners.'

export const replayQueue = ['north', 'south', 'east'].flatMap((host) =>
  [
    'Beacon alignment',
    'Crosswind drift',
    'Night approach',
    'Ice boundary',
    'Checkpoint recovery',
    'Winter migration',
    'Landing clearance',
  ].map((check, index) => [
    check + ' · ' + host,
    host,
    index < 2 ? 'Running' : 'Queued',
  ]),
)

export const traceOutput = [
  'Fetched the coastal replay bundle from the north runner.',
  'Matched all twelve route identifiers against the signed manifest.',
  'Read checkpoint 41 from the recovery journal.',
  'Reconnected to the beacon stream after the runner restarted.',
  'Recovered checkpoint 42 with no missing position samples.',
  'Could not verify the trace signature. Attach the signed trace before promoting this route.',
]
