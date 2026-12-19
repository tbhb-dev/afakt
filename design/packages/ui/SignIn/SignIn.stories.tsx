import { RecordText } from '../RecordText/RecordText'
import React, { useState } from 'react'
import { Work } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { AppShell } from '../AppShell/AppShell'
import { Time } from '../Time/Time'
import { SbC10PatternsRecords as records } from '@afakt/fixtures'
import '../Disabled/Disabled.css'

export default {
  tags: ['draft'],
  title: 'Patterns/Sign-in',
  parameters: { layout: 'fullscreen' },
}
function NativeAccess({
  initialStage = 'Start',
  initialMac = true,
  initialBio = false,
  initialMsg = '',
  initialPaused = false,
}) {
  const [stage, set] = useState(initialStage),
    [mac, platform] = useState(initialMac),
    [bio, opt] = useState(initialBio),
    [msg, say] = useState(initialMsg),
    [deadline, until] = useState(() =>
      Date.now() + (initialStage === 'Pending' ? 600000 : 28800000),
    ),
    [now, tick] = useState(Date.now()),
    [paused, pause] = useState(initialPaused),
    [poll, check] = useState(0)
  const waiting = stage === 'Pending',
    active = ['Approved', 'Open', 'Locked', 'Verify'].includes(stage)
  function end(reason: string) {
    set('Start')
    say(reason)
    opt(false)
    pause(false)
  }
  function leave() {
    if (stage === 'Open' || stage === 'Verify') {
      if (bio) {
        set('Locked')
        say('Protected content hidden')
      } else end('Session ended on background')
    }
  }
  React.useEffect(() => {
    function refresh() {
      const t = Date.now()
      tick(t)
      if ((waiting || active) && t >= deadline) {
        end(waiting ? 'Code expired' : 'Session expired')
        return
      }
      if (document.hidden) {
        leave()
        return
      }
      if (waiting && !paused && t >= poll) check(t + 5000)
    }
    const timer = setInterval(refresh, 1000)
    document.addEventListener('visibilitychange', refresh)
    return () => {
      clearInterval(timer)
      document.removeEventListener('visibilitychange', refresh)
    }
  }, [stage, deadline, paused, poll, bio])
  return (
    <AppShell defaultCollapsed showHeading={false}>
      <div className="flow-demo">
        <span className="signal">
          Sky Route · Production · Native access simulation
        </span>
        <h1>Sign in</h1>
        <p role="status">{msg}</p>
        {stage === 'Start' && (
          <section className="cell">
            <label>
              Device{' '}
              <span className="reticle">
                <select
                  value={mac ? 'macOS' : 'iOS'}
                  onChange={() => platform(!mac)}
                >
                  <option>macOS</option>
                  <option>iOS</option>
                </select>
              </span>
            </label>
            <p>
              Web access stays separate. Use a trusted web session to revoke
              lost devices.
            </p>
            <Button
              primary
              onClick={() => {
                const t = Date.now()
                tick(t)
                until(t + 600000)
                check(t + 5000)
                set('Pending')
                say('')
              }}
            >
              Sign in with GitHub
            </Button>
          </section>
        )}
        {waiting && (
          <section className="cell">
            <h2>Approve on this or another device</h2>
            <p>
              Enter only the code you requested here. Check the app and account
              before approval. This example code cannot grant access.
            </p>
            <code>FJQK-WMTB</code>
            <p>
              <RecordText>{Math.ceil((deadline - now) / 1000)} seconds left ·{' '}
              {paused ? 'Polling paused' : 'Check every 5 seconds'}</RecordText>
            </p>
            <div className="row">
              <Button
                onClick={async () => {
                  try {
                    await navigator.clipboard.writeText('FJQK-WMTB')
                    say('Paste into the device page')
                  } catch {
                    say('Select the code to copy it')
                  }
                }}
              >
                Copy code
              </Button>
              <a
                href="https://github.com/login/device"
                target="_blank"
                rel="noreferrer"
              >
                Open GitHub · https://github.com/login/device
              </a>
              <Button onClick={() => end('Cancelled · Late replies ignored')}>
                Cancel
              </Button>
              <Button onClick={() => say('F J Q K dash W M T B')}>
                Read characters
              </Button>
            </div>
            <div className="row">
              <Button onClick={() => pause(!paused)}>
                {paused ? 'Return from browser' : 'Background'}
              </Button>
              <Button
                disabled={paused}
                onClick={() => {
                  if (Date.now() >= deadline) return end('Code expired')
                  until(Date.now() + 28800000)
                  say('')
                  set('Approved')
                }}
              >
                Simulate approval
              </Button>
              {[
                'Denied',
                'Code expired',
                'Service unavailable · Retry later',
              ].map((x) => (
                <Button key={x} onClick={() => end(x)}>
                  {x}
                </Button>
              ))}
            </div>
          </section>
        )}
        {active && (
          <p>
            Fixed expiry · <Time iso={new Date(deadline).toISOString()} date />
          </p>
        )}
        {stage === 'Approved' && (
          <section className="cell">
            <h2>Reopen with {mac ? 'Touch ID' : 'Face ID or Touch ID'}?</h2>
            <p>
              Without biometrics, access stays in memory and ends on lock or
              background.{' '}
              {mac &&
                'Hiding the app, closing the last visible window, sleep and switching users end access. Moving focus alone keeps a visible window active.'}
            </p>
            <div className="row">
              <Button
                onClick={() => {
                  opt(true)
                  set('Open')
                }}
              >
                Enable biometrics
              </Button>
              <Button onClick={() => set('Open')}>Use memory only</Button>
            </div>
          </section>
        )}
        {stage === 'Open' && (
          <>
            <Work record={records[0]} />
            <Button onClick={leave}>Lock or background</Button>
          </>
        )}
        {stage === 'Locked' && (
          <div className="row">
            <Button
              onClick={() => {
                set('Verify')
                say('Device verified · Checking service identity')
              }}
            >
              Authenticate with Keychain
            </Button>
            <Button onClick={() => say('Cancelled · Still locked')}>
              Cancel
            </Button>
            <Button
              onClick={() =>
                end(
                  'Locked out · Restore biometrics in system settings or sign in again',
                )
              }
            >
              Lockout
            </Button>
          </div>
        )}
        {stage === 'Verify' && (
          <div className="row">
            <Button
              onClick={() => {
                if (Date.now() >= deadline) return end('Session expired')
                say(
                  'Linked item access verified · Work approval remains separate',
                )
                set('Open')
              }}
            >
              Identity and access verified
            </Button>
            <Button
              onClick={() => {
                set('Locked')
                say('Service unavailable · Still locked')
              }}
            >
              Verification failed
            </Button>
          </div>
        )}
        {active && (
          <div className="row">
            {['Enrollment changed', 'Access revoked', 'Session expired'].map(
              (x) => (
                <Button key={x} onClick={() => end(x)}>
                  {x}
                </Button>
              ),
            )}
            <Button onClick={() => end('Signed out')}>Sign out</Button>
            <Button
              onClick={() =>
                end('Signed out here. Remote sign-out unconfirmed.')
              }
            >
              Sign out offline
            </Button>
          </div>
        )}
      </div>
    </AppShell>
  )
}

export const DeviceApproval = () => <NativeAccess />
export const PendingApproval = () => <NativeAccess initialStage="Pending" />
export const BrowserBackground = () => (
  <NativeAccess initialStage="Pending" initialPaused initialMac={false} />
)
export const MacTouchId = () => <NativeAccess initialStage="Approved" />
export const IosBiometrics = () => (
  <NativeAccess initialStage="Approved" initialMac={false} />
)
export const MemoryOnly = () => <NativeAccess initialStage="Open" />
export const BiometricSession = () => (
  <NativeAccess initialStage="Open" initialBio />
)
export const Locked = () => (
  <NativeAccess initialStage="Locked" initialBio initialMsg="Protected content hidden" />
)
export const CancelledUnlock = () => (
  <NativeAccess initialStage="Locked" initialBio initialMsg="Cancelled · Still locked" />
)
export const VerifyIdentity = () => (
  <NativeAccess initialStage="Verify" initialBio initialMsg="Device verified · Checking service identity" />
)
export const ServiceCheckFailed = () => (
  <NativeAccess initialStage="Locked" initialBio initialMsg="Service unavailable · Still locked" />
)
export const Denied = () => <NativeAccess initialMsg="Denied" />
export const ExpiredCode = () => <NativeAccess initialMsg="Code expired" />
export const ServiceFailure = () => (
  <NativeAccess initialMsg="Service unavailable · Retry later" />
)
export const Cancelled = () => (
  <NativeAccess initialMsg="Cancelled · Late replies ignored" />
)
export const Lockout = () => (
  <NativeAccess initialMsg="Locked out · Restore biometrics in system settings or sign in again" />
)
export const EnrollmentChanged = () => (
  <NativeAccess initialMsg="Enrollment changed" />
)
export const Revoked = () => <NativeAccess initialMsg="Access revoked" />
export const ExpiredSession = () => <NativeAccess initialMsg="Session expired" />
export const SignedOut = () => <NativeAccess initialMsg="Signed out" />
export const OfflineSignOut = () => (
  <NativeAccess initialMsg="Signed out here. Remote sign-out unconfirmed." />
)
export const BackgroundSignOut = () => (
  <NativeAccess initialMsg="Session ended on background" />
)
