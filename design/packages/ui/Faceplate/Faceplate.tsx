import React from 'react'
import { SidePanel } from '../SidePanel/SidePanel'
import { Tabs } from '../Tabs/Tabs'
import './Faceplate.css'

type Props = {
  kind: 'Run' | 'PR' | 'Issue' | 'Session'
  id: string
  state: string
  overview: React.ReactNode
  evidence: React.ReactNode
  trends: React.ReactNode
  configuration: React.ReactNode
  alarms: React.ReactNode
  priority?: 'P1' | 'P2' | 'P3'
}

export function Faceplate(props: Props) {
  const name = props.kind + ' ' + props.id
  return (
    <SidePanel>
      <div className="faceplate">
        <h3>{name} · {props.state}</h3>
        <Tabs key={name} label={name}
          labels={{ Alarms: props.priority ? 'Alarms · ' + props.priority : 'Alarms' }}
          items={{
            Overview: props.overview,
            Evidence: props.evidence,
            Trends: props.trends,
            Configuration: props.configuration,
            Alarms: props.alarms,
          }} />
      </div>
    </SidePanel>
  )
}
