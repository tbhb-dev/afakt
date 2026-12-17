import React from 'react'
import { Pair } from './pair'
import { AlarmBadge } from '../../components/alarm-badge'
import { Button } from '../../components/button'
import { Time } from '../../_lib/time'
import { deploymentStop } from '../../_lib/fixtures/sb-c30-content-examples'

export const Alarm = () => (
  <Pair rule="Lead with the harm and give the time left"
    good={<><AlarmBadge priority={1} count="1 alarm" cause="Production deployments stop" />
      <span><Time date iso={deploymentStop} /> (10 min left). Automatic renewal failed. Renew the signing certificate.</span>
      <Button>View certificate details</Button></>}
    bad={<AlarmBadge priority={1} count="1 alarm" cause="Oops! Automatic renewal failed." />} />
)

export const Success = () => (
  <Pair rule="Keep routine updates brief" good={<output>Build 2 started</output>}
    bad={<output>Please be advised that build 2 started.</output>} />
)

export const Empty = () => (
  <Pair rule="Explain why the filtered list is empty"
    good={<>No approval requests match this filter<Button>Clear filter</Button></>}
    bad="No requests" />
)

export const ErrorMessage = () => (
  <Pair rule="State what remains unknown and how to check"
    good={<>Approval for build 2 is unconfirmed. The connection closed. Check the receipt before trying again.<Button>View receipt</Button></>}
    bad="Oops! The connection closed." />
)

export default {
  title: 'Content/Voice and tone',
  parameters: { layout: 'fullscreen' },
}
