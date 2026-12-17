import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { ServiceLevelObjectiveCard } from './ServiceLevelObjectiveCard'
import { ServiceLevelObjectiveDetail } from '../ServiceLevelObjectiveDetail/ServiceLevelObjectiveDetail'

export default {
  title: 'Platforms/Web/Views/Service level objective/Card',
  component: ServiceLevelObjectiveCard,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="service-level-objective" variant={variant}
    View={ServiceLevelObjectiveCard} Detail={ServiceLevelObjectiveDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
export const Breach = () => example('Breach')
