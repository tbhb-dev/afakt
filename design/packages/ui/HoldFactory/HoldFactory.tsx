import React from 'react'
import { SelectBeforeOperate } from '../SelectBeforeOperate/SelectBeforeOperate'

export function HoldFactory({ factory, onConfirm }: { factory: string; onConfirm: () => void }) {
  return (
    <div>
      <p>This hold applies to all work in {factory}.</p>
      <SelectBeforeOperate action={'Hold factory ' + factory} onConfirm={onConfirm} />
    </div>
  )
}
