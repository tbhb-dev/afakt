import React from 'react'
import { Detail, type ViewProps } from '../record-surfaces'
import './detail.css'

export function StandingGrantDetail(props: ViewProps) {
  return <Detail {...props}
    kind="Standing grant"
    className="rs-standing-grant-detail"
    labels={["Permitted act","Issuer","Bounds","Expiry"]}
    action="Revoke grant" role="authorized administrator"
  />
}
