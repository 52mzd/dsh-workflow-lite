/** Only the stock node and its matching placeholder opt in to task binding. */
export const artifactSlots: ReadonlySet<string> = new Set(['prd', 'design', 'implement', 'review'])

export function artifact(node: string, value: string): string | undefined {
  const stem = node.startsWith('task-') ? node.slice(5) : ''
  const file = stem + '.md'
  return artifactSlots.has(stem) && value === 'tasks/<task>/' + file ? file : undefined
}
