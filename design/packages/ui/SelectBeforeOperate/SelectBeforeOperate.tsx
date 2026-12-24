import React from 'react'
import { Button } from '../Button/Button'

type Props = {
  /** The action's name, which the Arm and Confirm buttons show. A new name disarms the control. */
  action: string
  /** The seconds that the control stays armed. */
  timeoutSeconds?: number
  /** Runs when a reader confirms while the control is armed. */
  onConfirm: () => void
}

export function SelectBeforeOperate({ timeoutSeconds = 30, ...props }: Props) {
  return <ActionSwitch key={props.action} timeoutSeconds={timeoutSeconds} {...props} />
}

function ActionSwitch({ action, onConfirm, timeoutSeconds }: Props) {
  const [deadline, setDeadline] = React.useState<number | null>(null)
  const [remaining, setRemaining] = React.useState(0)
  const armed = deadline !== null
  const control = React.useRef<HTMLButtonElement>(null)
  const confirm = React.useRef<HTMLButtonElement>(null)
  React.useEffect(() => {
    if (deadline === null) return
    const timer = setInterval(() => {
      const seconds = Math.ceil((deadline - Date.now()) / 1000)
      if (seconds > 0) {
        setRemaining(seconds)
      } else {
        if (document.activeElement === confirm.current) control.current?.focus()
        setDeadline(null)
      }
    }, 1000)
    return () => clearInterval(timer)
  }, [deadline])

  return (
    <div className="row" role="group" aria-label={action} onKeyDown={event => {
      if (event.key === 'Escape' && armed) {
        event.stopPropagation()
        setDeadline(null)
        control.current?.focus()
      }
    }}>
      <Button type="button" ref={control} role="switch" aria-checked={armed}
        aria-label={'Arm ' + action} onClick={() => {
          setRemaining(timeoutSeconds)
          setDeadline(armed ? null : Date.now() + timeoutSeconds * 1000)
        }}>
        Arm {action} · {armed ? 'Armed' : 'Safe'}
      </Button>
      {armed && <span role="timer">{remaining} s remaining</span>}
      <Button type="button" ref={confirm} disabled={!armed}
        className="armed-confirm"
        onClick={() => {
          setDeadline(null)
          control.current?.focus()
          if (deadline !== null && Date.now() < deadline) onConfirm()
        }}>
        {armed && <span aria-hidden>⚠ </span>}Confirm {action}
      </Button>
    </div>
  )
}
