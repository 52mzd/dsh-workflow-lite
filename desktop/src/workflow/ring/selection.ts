import { isReceiptHost } from '../../clientHosts.ts'

interface Snapshot {
  current?: string
  visits: readonly { id: string; tied?: boolean; host?: string }[]
}

/** A tied tail is an unordered set. Leave selection to the user in that case. */
export function currentStep(task?: Snapshot | null) {
  const last = task?.visits.at(-1)
  if (last?.tied) return undefined
  // A receipt can document a finished step even after the live cursor cleared.
  return task?.current || (isReceiptHost(last?.host) ? undefined : last?.id)
}
