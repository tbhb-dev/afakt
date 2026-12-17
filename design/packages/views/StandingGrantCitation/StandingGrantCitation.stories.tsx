import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { StandingGrantCitation } from './StandingGrantCitation'
import { StandingGrantDetail } from '../StandingGrantDetail/StandingGrantDetail'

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
