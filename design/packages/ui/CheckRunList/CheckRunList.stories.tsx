import React from 'react'
import { CheckRunList } from './CheckRunList'

export default { title: 'Components/Check run list', component: CheckRunList }

export const Default = () => (
  <CheckRunList checks={[
    { id: 'CI-21', name: 'Build', status: 'Passed', href: '/checks/21' },
    { id: 'CI-22', name: 'Tests', status: 'Running', href: '/checks/22' },
    { id: 'CI-23', name: 'Lint', status: 'Failed', href: '/checks/23' },
  ]} />
)

export const Empty = () => <CheckRunList checks={[]} />
