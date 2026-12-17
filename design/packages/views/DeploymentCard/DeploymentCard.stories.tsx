import React from 'react'
import { DeploymentCard } from './DeploymentCard'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Deployment/Card',
  component: DeploymentCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="deployment" layout="card" View={DeploymentCard} />
)
