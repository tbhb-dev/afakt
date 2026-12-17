import React from 'react'
import { TimeZoneProvider } from '../../../_lib/time'
import { Preview } from '../../../platforms/ios/stories/preview'
import { Journey } from '../../shared/journeys/stories/session-journey'
import { SessionEdge } from './session-edges'
import '../../../_lib/disabled.css'
import './native-session.css'

export default {
  title: 'Experiences/Intent/Screens/Native session',
  parameters: { layout: 'fullscreen' },
}

function Session({ device, approval }: { device: 'mac' | 'phone' | 'tablet'; approval?: boolean }) {
  function tapCard(event: React.MouseEvent) {
    const target = event.target as Element
    if (target.closest('button')) return
    target.closest('article.cell')?.querySelector<HTMLButtonElement>('button[aria-label]')?.click()
  }
  const screen = <div className="native-session" onClick={device === 'mac' ? undefined : tapCard}>
    {approval ? <SessionEdge native={device} example="approval" />
      : <Journey native={device} flow="delivery" start="Production" />}
  </div>
  return <TimeZoneProvider>{device === 'mac' ? screen
    : <Preview page="session" tablet={device === 'tablet'}>{screen}</Preview>}</TimeZoneProvider>
}

export const MacProduction = { name: 'macOS · Production', render: () => <Session device="mac" /> }
export const MacApproval = { name: 'macOS · Approval in chat', render: () => <Session device="mac" approval /> }
export const PhoneProduction = { name: 'iPhone · Production', render: () => <Session device="phone" /> }
export const PhoneApproval = { name: 'iPhone · Approval in chat', render: () => <Session device="phone" approval /> }
export const TabletProduction = { name: 'iPad · Production', render: () => <Session device="tablet" /> }
export const TabletApproval = { name: 'iPad · Approval in chat', render: () => <Session device="tablet" approval /> }
