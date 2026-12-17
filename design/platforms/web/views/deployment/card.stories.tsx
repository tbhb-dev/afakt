import React from 'react'
import { DeploymentCard } from './card'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Deployment/Card',
  component: DeploymentCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="deployment" layout="card" View={DeploymentCard} />
)
