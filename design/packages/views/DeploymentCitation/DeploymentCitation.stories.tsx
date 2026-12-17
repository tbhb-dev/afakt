import React from 'react'
import { DeploymentCitation } from './DeploymentCitation'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Deployment/Citation',
  component: DeploymentCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="deployment" layout="citation" View={DeploymentCitation} />
)
