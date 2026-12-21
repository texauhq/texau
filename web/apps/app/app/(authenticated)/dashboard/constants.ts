export const USAGE_CARD_TITLES = {
    'seats': 'Seats',
    'credits': 'Credits',
    'apiCalls': 'API Calls'
}

export const TABLE_BADGE_VARIANTS: { [key: string]: { variant: string, label: string } } = {
    'running': { variant: 'warning', label: 'Running' },
    'completed': { variant: 'destructive', label: 'Completed' },
    'idle': { variant: 'secondary', label: 'Idle' },
    'paused': { variant: 'secondary', label: 'Paused' },
    'failed': { variant: 'error', label: 'Failed' }
}