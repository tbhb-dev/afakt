import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { ServiceLevelObjectiveListRow } from './ServiceLevelObjectiveListRow'
import { ServiceLevelObjectiveDetail } from '../ServiceLevelObjectiveDetail/ServiceLevelObjectiveDetail'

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
