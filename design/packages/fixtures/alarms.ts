import type { Alarm } from '@afakt/ui'
import { at } from './sb-c08-patterns'
import { release } from './sb-c24-component-gaps'

export const readAt = at()
const day = 24 * 60

const leak: Alarm = {
  number: 'A-31',
  title: 'A model provider key may be exposed',
  level: 'now',
  state: 'shelved',
  shelved_until: at(day),
  consequence: 'Whoever has the key can use it until you revoke it.',
  responders: ['agent', 'operator'],
  tried: ['The gateway stopped using the key', 'An agent stopped the workload that had it'],
  raised_at: at(-9 * 60),
}
const mergeQueue: Alarm = {
  number: 'A-34',
  title: 'The merge queue stopped',
  level: 'now',
  state: 'open',
  consequence: 'The release misses its slot in 25 min.',
  responders: ['agent', 'operator'],
  agent_until: at(12),
  tried: ['An agent restarted the runner'],
  raised_at: at(-8),
}
const signingKey: Alarm = {
  number: 'A-29',
  title: 'The signing key expires tonight',
  level: 'today',
  state: 'open',
  consequence: 'From midnight on, no release can ship.',
  responders: ['operator'],
  tried: ['An agent prepared a new key', 'It asked for the approval that only you can give'],
  raised_at: at(-3 * 60),
}
const disk: Alarm = {
  number: 'A-33',
  title: 'The disk of worker-b is full',
  level: 'today',
  state: 'open',
  consequence: 'New builds wait for the other two workers.',
  responders: ['agent'],
  agent_until: at(110),
  tried: ['The worker deleted its unused images, which freed 3 GB'],
  raised_at: at(-10),
}
const closed: Alarm = {
  number: 'A-20',
  title: 'The backup is older than a day',
  level: 'today',
  state: 'closed',
  consequence: 'A failure would lose the changes since then.',
  responders: [],
  tried: ['An agent started the backup again'],
  raised_at: at(-20 * 60),
}

export const triage = [closed, disk, leak, signingKey]

/** Both levels in each state. The list leaves out the closed one. */
export const levelsAndStates: Alarm[] = [
  ...triage,
  mergeQueue,
  {
    number: 'A-32',
    title: 'Permissions changed without a review',
    level: 'now',
    state: 'acknowledged',
    consequence: 'An agent could approve its own changes.',
    responders: ['agent', 'operator'],
    tried: [],
    raised_at: at(-40),
  },
  {
    number: 'A-30',
    title: 'A workload reached a blocked host',
    level: 'now',
    state: 'ended',
    consequence: 'Data could leave the workload.',
    responders: ['operator'],
    tried: ['afakt stopped the workload'],
    raised_at: at(-50),
  },
  {
    number: 'A-28',
    title: 'The certificate for the registry expires tomorrow',
    level: 'today',
    state: 'acknowledged',
    consequence: 'Workers can’t download images from tomorrow at noon.',
    responders: ['operator'],
    tried: ['The renewal failed twice'],
    raised_at: at(-4 * 60),
  },
  {
    number: 'A-27',
    title: 'The log archive is almost full',
    level: 'today',
    state: 'shelved',
    shelved_until: at(3 * day),
    consequence: 'From tonight on, afakt deletes the oldest logs.',
    responders: ['operator'],
    tried: [],
    raised_at: at(-5 * 60),
  },
  {
    number: 'A-26',
    title: 'A worker was offline',
    level: 'today',
    state: 'ended',
    consequence: 'Its builds move to other workers.',
    responders: ['agent'],
    tried: ['An agent restarted the worker'],
    raised_at: at(-6 * 60),
  },
]

export const whoHasIt: Alarm[] = [
  signingKey,
  disk,
  mergeQueue,
  { ...mergeQueue, number: 'A-35', title: 'Uploads fail', agent_until: '2026-12-14T16:00:30Z' },
  { ...mergeQueue, number: 'A-36', title: 'Deployments fail', agent_until: at() },
  { ...disk, number: 'A-37', title: 'Backups fail', responders: [], tried: [] },
]

/** The same time of day on different days, and an agent whose time ends tomorrow. */
export const dates: Alarm[] = [
  leak,
  { ...leak, number: 'A-38', title: 'A signing key may be exposed', shelved_until: at(4 * day), raised_at: at(-5) },
  { ...disk, number: 'A-39', title: 'The image cache is full', agent_until: at(day + 90) },
]

export const longText: Alarm[] = [
  {
    ...disk,
    number: 'A-1234567890',
    title: release,
    state: 'acknowledged',
    responders: ['agent', 'operator'],
    agent_until: at(day + 110),
    consequence: 'Installations without a network fail with registry.standby.example.internal/manifests/sha256:8b50a1cf72feeb39051a018c5d62f804ba348b098b50a1cf72feeb39.',
    tried: [release, 'sg-184-restore-session-history-r11-restore-session-history-r12-restore-session-history-r13'],
  },
]
