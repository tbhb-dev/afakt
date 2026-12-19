import React from 'react'
import { StatusTile } from './StatusTile'

export default { tags: ['experimental'], title: 'Components/Status tile', component: StatusTile }

export const StatusWallTile = () => (
  <div>
    <StatusTile check="Telemetry" status="Go" value="82 ms" />
    <StatusTile check="Queue" status="Watch" value="940 ms" />
    <StatusTile check="Navigation" status="Unknown" value="Evidence expired" />
  </div>
)
