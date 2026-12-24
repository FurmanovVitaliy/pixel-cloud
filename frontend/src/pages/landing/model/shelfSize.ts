import type { StageLayout } from '@/shared/lib/stageLayout'

// How many covers the shelf shows at once.
export const shelfSize = (layout: StageLayout) => (layout === 'tall' ? 7 : layout === 'columns' ? 5 : 4)
