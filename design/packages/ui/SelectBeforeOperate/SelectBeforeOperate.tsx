import React from 'react'
import { Button } from '../Button/Button'

type Props = { action: string; onConfirm: () => void }

export function SelectBeforeOperate(props: Props) {
  return <ActionSwitch key={props.action} {...props} />
}

function ActionSwitch({ action, onConfirm }: Props) {
  const [armed, setArmed] = React.useState(false)
  const control = React.useRef<HTMLButtonElement>(null)
  return (
    <div className="row" role="group" aria-label={action} onKeyDown={event => {
      if (event.key === 'Escape' && armed) {
        event.stopPropagation()
        setArmed(false)
        control.current?.focus()
      }
    }}>
      <Button type="button" ref={control} role="switch" aria-checked={armed}
        aria-label={'Arm ' + action} onClick={() => setArmed(!armed)}>
        Arm {action} · {armed ? 'Armed' : 'Safe'}
      </Button>
      <Button type="button" disabled={!armed}
        className="armed-confirm"
        onClick={() => {
          setArmed(false)
          control.current?.focus()
          onConfirm()
        }}>
        Confirm {action}
      </Button>
    </div>
  )
}
