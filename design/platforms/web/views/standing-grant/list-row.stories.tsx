import React from 'react'
import { RecordExample } from '../record-example'
import { StandingGrantListRow } from './list-row'
import { StandingGrantDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Standing grant/List row',
  component: StandingGrantListRow,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="standing-grant" variant={variant}
    View={StandingGrantListRow} Detail={StandingGrantDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Selected = () => example('Selected')
export const Ended = () => example('Ended')
