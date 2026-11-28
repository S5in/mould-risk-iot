import { Badge } from '@mantine/core'
import type { RiskLevel } from '../api'

const colours: Record<RiskLevel, string> = { low: 'green', medium: 'yellow', high: 'red' }

// The level is written as a word, not shown by colour alone, so it also
// works for colour-blind users and in black-and-white printouts.
export default function RiskBadge({ level, stale }: { level: RiskLevel; stale: boolean }) {
  return (
    <Badge
      color={stale ? 'gray' : colours[level]}
      variant={stale ? 'outline' : 'filled'}
      size="lg"
      style={{ flexShrink: 0 }}
    >
      {level}{stale ? ' · old data' : ''}
    </Badge>
  )
}