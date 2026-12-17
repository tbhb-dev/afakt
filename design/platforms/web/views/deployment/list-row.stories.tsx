import React from 'react'
import { DeploymentListRow } from './list-row'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Deployment/List row',
  component: DeploymentListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="deployment" layout="list-row" View={DeploymentListRow} />
)
