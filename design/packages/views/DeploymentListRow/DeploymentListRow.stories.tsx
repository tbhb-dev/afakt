import React from 'react'
import { DeploymentListRow } from './DeploymentListRow'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Deployment/List row',
  component: DeploymentListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="deployment" layout="list-row" View={DeploymentListRow} />
)
