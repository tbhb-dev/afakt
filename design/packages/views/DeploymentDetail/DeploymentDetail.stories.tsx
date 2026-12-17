import React from 'react'
import { DeploymentDetail } from './DeploymentDetail'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Deployment/Detail',
  component: DeploymentDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="deployment" layout="detail" View={DeploymentDetail} />
)
