import React from 'react'
import { RecordExample } from '../record-example'
import { StandingGrantCitation } from './citation'
import { StandingGrantDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Standing grant/Citation',
  component: StandingGrantCitation,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="standing-grant" variant={variant}
    View={StandingGrantCitation} Detail={StandingGrantDetail} cited />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingRevision = () => example('MissingRevision')
export const Ended = () => example('Ended')
