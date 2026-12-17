import React from 'react'
import { RecordExample } from '../record-example'
import { ServiceLevelObjectiveCitation } from './citation'
import { ServiceLevelObjectiveDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Service level objective/Citation',
  component: ServiceLevelObjectiveCitation,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="service-level-objective" variant={variant}
    View={ServiceLevelObjectiveCitation} Detail={ServiceLevelObjectiveDetail} cited />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingRevision = () => example('MissingRevision')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
export const Breach = () => example('Breach')
