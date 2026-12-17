import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { SessionSessionPanelEntry } from './SessionSessionPanelEntry'
import { SessionDetail } from '../SessionDetail/SessionDetail'

export default {
  title: 'Platforms/Web/Views/Session/Session panel entry',
  component: SessionSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="session" variant={variant}
    View={SessionSessionPanelEntry} Detail={SessionDetail} panel />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
