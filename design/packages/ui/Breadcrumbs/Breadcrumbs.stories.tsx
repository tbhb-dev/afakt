import React from 'react'
import { Breadcrumbs } from './Breadcrumbs'

export default { title: 'Components/Breadcrumbs', component: Breadcrumbs }

export const Default = () => (
  <Breadcrumbs path={[
    { label: 'Factory', href: '#factory' },
    { label: 'Review loop', href: '#review' },
    { label: 'Pull request 42', href: '#pr-42' },
    { label: 'Check log', href: '#log' },
  ]} />
)
