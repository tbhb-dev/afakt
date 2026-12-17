import { issues } from './fixtures'

export const release = 'Restore signed release manifests for offline installations after the primary registry fails over to its standby replica'
export const backlog = [{ ...issues[1], title: release }, ...issues.slice(2, 4)]
export const observations = {
  Pass: 'HTTP 200 in 840 ms',
  Mismatch: 'HTTP 503 after the standby registry refused the signature verification request for the production release manifest.',
  Pending: 'Waiting for the registry response',
  Missing: 'No response recorded',
  Superseded: 'Replaced by the successful check on r44',
}
export const definition = 'A release manifest lists the files in a release and their checksums. The installer verifies the signature before it downloads any files from a standby registry.'
