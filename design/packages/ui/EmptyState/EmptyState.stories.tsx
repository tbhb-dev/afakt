import React from 'react'
import { EmptyState } from './EmptyState'

export default { title: 'Components/Empty state', component: EmptyState }

export const Default = () => <EmptyState title="No matching runs">Clear the branch filter to see all runs.</EmptyState>
