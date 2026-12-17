import React from 'react'
import { DeploymentCitation } from './citation'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Deployment/Citation',
  component: DeploymentCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="deployment" layout="citation" View={DeploymentCitation} />
)
