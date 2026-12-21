interface Snapshot {
  current?: string
  visits: readonly { id: string; tied?: boolean }[]
}

/** A tied tail is an unordered set. Leave selection to the user in that case. */
export function currentStep(task?: Snapshot | null) {
  const last = task?.visits.at(-1)
  if (last?.tied) return undefined
  return task?.current || last?.id
}
