import React from 'react'
import { RecordExample } from '../record-example'
import { ServiceLevelObjectiveListRow } from './list-row'
import { ServiceLevelObjectiveDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Service level objective/List row',
  component: ServiceLevelObjectiveListRow,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="service-level-objective" variant={variant}
    View={ServiceLevelObjectiveListRow} Detail={ServiceLevelObjectiveDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Selected = () => example('Selected')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
export const Breach = () => example('Breach')
