import { records } from './sb-c61-linked-detail-per-kind'

export const linked = records.filter(item => item.kind === 'Issue' || item.kind === 'Run')
export const followUp = 'Can you repeat the test with two quick reconnects?'
export const introduction = 'Describe what you want to change in Sky Route.'
