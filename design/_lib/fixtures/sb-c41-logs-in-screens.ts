import { at, runs, steps } from './sb-c08-patterns'
import type { LogLine } from '../../components/log-viewer'

export function checkLines([name, start, duration, output]: string[], sha: string, failed: boolean): LogLine[] {
  const end = new Date(Date.parse(start) + parseInt(duration, 10) * 1000).toISOString()
  return [
    { iso: start, message: 'Checkout ' + sha },
    { iso: start, message: 'Install dependencies' },
    { iso: start, message: 'Run ' + name },
    { iso: end, message: output, error: failed },
    { iso: end, message: 'Process exited with code ' + (failed ? 1 : 0) },
  ]
}

export function backgroundLines(index: number, state: string, retried: boolean): LogLine[] {
  if (state === 'Queued' || state === 'Unknown') return []
  const lines: LogLine[] = [{ iso: at(-8 - index), message: runs[index][1] + ' · flightlab/flight' }]
  if (index === 0) {
    lines.push(
      { iso: at(-5), message: 'Loaded winter-7 from flight/replay.ts' },
      { iso: at(-4), message: steps[1][3], error: true },
      { iso: at(-3), message: 'Waiting for replay traces' },
    )
    if (retried) lines.push({ iso: at(), message: 'Attempt 2 · Checkpoint 42 matches' })
  }
  if (state.includes('failed')) lines.push({ iso: at(-1), message: 'Read denied for wind samples', error: true })
  if (state.includes('complete')) lines.push({ iso: at(-1), message: 'Verified · baseline.json written' })
  if (state.includes('stopped')) lines.push({ iso: at(), message: 'Stopped by operator' })
  if (state === 'Stopping') lines.push({ iso: at(), message: 'Stop requested' })
  if (state === 'Waiting') lines.push({ iso: at(), message: 'Waiting for trace archive' })
  return lines
}
