import React from 'react'
import { RecordExample } from '../record-example'
import { SessionDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Session/Detail',
  component: SessionDetail,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="session" variant={variant}
    View={SessionDetail} Detail={SessionDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
