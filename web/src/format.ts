// Turns a number of seconds into "just now", "12 min ago", "5 h ago" or "3 days ago".
export function ago(seconds: number): string {
  if (seconds < 90) return 'just now'
  const minutes = Math.round(seconds / 60)
  if (minutes < 90) return `${minutes} min ago`
  const hours = Math.round(minutes / 60)
  if (hours < 36) return `${hours} h ago`
  return `${Math.round(hours / 24)} days ago`
}
// Keeps a page header (title, back link, buttons) on screen while the page scrolls.
export const stickyHeader = {
  position: 'sticky',
  top: 0,
  zIndex: 10,
  background: 'var(--mantine-color-body)',
} as const