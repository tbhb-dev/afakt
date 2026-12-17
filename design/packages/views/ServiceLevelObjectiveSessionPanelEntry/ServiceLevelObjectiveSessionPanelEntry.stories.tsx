import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { ServiceLevelObjectiveSessionPanelEntry } from './ServiceLevelObjectiveSessionPanelEntry'
import { ServiceLevelObjectiveDetail } from '../ServiceLevelObjectiveDetail/ServiceLevelObjectiveDetail'

export default {
  title: 'Platforms/Web/Views/Service level objective/Session panel entry',
  component: ServiceLevelObjectiveSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="service-level-objective" variant={variant}
    View={ServiceLevelObjectiveSessionPanelEntry} Detail={ServiceLevelObjectiveDetail} panel />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
export const Breach = () => example('Breach')
