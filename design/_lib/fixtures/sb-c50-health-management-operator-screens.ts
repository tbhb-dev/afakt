const day = '2026-12-14T'
export const disk = {
  subject: 'worker-b / Builds',
  trigger: 'Disk outside range',
  fault: 'Disk · Journal reserve at risk',
  samples: [
    { iso: day + '15:18:00Z', life: 34 },
    { iso: day + '15:19:00Z', life: 29 },
    { iso: day + '15:20:00Z', life: 24 },
  ],
  observed: day + '15:20:03Z',
  expiry: day + '15:30:00Z',
  deadline: day + '15:44:00Z',
  due: '2026-12-15T17:00:00Z',
  occurrence: 'DISK-218',
  generation: 7,
  attempt: 2,
  heads: ['acd1592', 'b372fa1', 'c46e839'],
  candidate: 'eb76f18',
  pr: 'Retain journal reserve during cache export',
}

export const history = [
  {
    mode: 'Safe', epoch: 81, at: day + '14:50:00Z', owner: 'Receiver',
    cause: 'Startup without verified stop state', level: 'Act then tell Alex',
    effect: 'Admission closed. Read authority and outstanding receipts.',
    exit: 'Coord must confirm scope, the stop path, independent reporting and all outstanding effects. Require two good probes 60 s apart and Alex release for reserved causes or operator holds.',
  },
  {
    mode: 'Degraded', epoch: 82, at: day + '14:52:00Z', owner: 'Coord',
    cause: 'Stop path restored and receipts reconciled', level: 'Act then tell Alex',
    effect: 'Scope and reporting verified. Two good probes 60 s apart permit one bounded probe under current policy.',
    exit: 'The supervisor needs a successful probe, two clean 60 s intervals, fresh evidence, renewed grants and no hold.',
  },
  {
    mode: 'Nominal', epoch: 83, at: day + '14:55:00Z', owner: 'Supervisor',
    cause: 'Probe passed and both intervals clean', level: 'Act alone',
    effect: 'Grants renewed and holds cleared. Read the source again and reissue eligible work under the new epoch.',
    exit: 'A bounded fault permits Degraded. Suspect authority, a lost stop path, an uncontrolled effect or unknown scope requires Safe.',
  },
  {
    mode: 'Degraded', epoch: 84, at: disk.observed, owner: 'Supervisor',
    cause: disk.trigger, level: 'Act alone',
    effect: 'Drain new work on worker-b. Preserve journal evidence. Independent builds can continue.',
    exit: 'The supervisor needs fresh disk life above 30 min for two clean 60 s intervals, a successful probe, renewed grants and no hold.',
  },
  {
    mode: 'Safe', epoch: 85, at: day + '15:23:00Z', owner: 'Local gate',
    cause: 'Lost stop path · Dependency scope unknown', level: 'Act then tell Alex',
    effect: 'Close factory admission and fence queued effects. Block merges, deploys and new runs. Keep detection, reporting and read-only reconciliation.',
    exit: 'Coord must verify scope, restore the stop path, confirm independent reporting, reconcile effects and record two good probes 60 s apart. Operator holds and reserved causes need Alex release. Resume in Degraded with one bounded probe.',
  },
  {
    mode: 'Stop', epoch: 86, at: day + '15:24:00Z', owner: 'Alex',
    cause: 'Operator stop · Entire factory', level: 'Act immediately',
    effect: 'Stop outranks Safe. Halt every descendant. No probes, retries, reports by stopped agents or automatic restarts. Only independent machinery outside the stop may observe.',
    exit: 'Reserved to Alex. Only Alex can release this stop and authorize fresh work. Earlier restrictions still apply.',
  },
] as const
