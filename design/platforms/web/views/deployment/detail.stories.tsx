import React from 'react'
import { DeploymentDetail } from './detail'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Deployment/Detail',
  component: DeploymentDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="deployment" layout="detail" View={DeploymentDetail} />
)
