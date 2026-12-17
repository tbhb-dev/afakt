import React from 'react'
import { AppShell } from '@afakt/ui'
import { examples, type ObjectKey } from './sb-c02-views'
import type { ObjectViewLayout as Layout, ObjectViewViewProps as ViewProps } from '@afakt/ui'

export function Examples({ object, layout, View }: {
  object: ObjectKey
  layout: Layout
  View: React.ComponentType<ViewProps>
}) {
  const records = examples(object)
  const counts = object === 'alarm' ? {
    'Active alarms': 2, Shelved: 0, 'Suppressed by design': 0, 'Out of service': 0, Disabled: 0,
  } : undefined
  const current = object === 'alarm' ? 'Active alarms' : object === 'chore' ? 'Issues'
    : ['account', 'agent', 'approval', 'audit-event'].includes(object) ? 'Hosts' : 'Pull requests'
  return <AppShell counts={counts} defaultCurrent={current} showHeading={false}>
    <div className="ov-examples" data-layout={layout}>
      <h1>{records[0].kind} <span> / {layout.replaceAll('-', ' ')}</span></h1>
      <div className="ov-gallery">
        {records.map((record, index) =>
          <View key={record.id} record={record} authorized={index !== 2}
            selected={layout === 'list-row' && index === 0}/>
        )}
      </div>
    </div>
  </AppShell>
}
