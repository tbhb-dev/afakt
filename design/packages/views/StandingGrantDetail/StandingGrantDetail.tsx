import React from 'react'
import { Detail, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './StandingGrantDetail.css'

export function StandingGrantDetail(props: ViewProps) {
  return <Detail {...props}
    kind="Standing grant"
    className="rs-standing-grant-detail"
    labels={["Permitted act","Issuer","Bounds","Expiry"]}
    action="Revoke grant" role="authorized administrator"
  />
}
