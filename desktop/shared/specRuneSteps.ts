import { en } from '../../src/client/i18n/library.ts'
import { stepPreset } from '../../src/sources/specrune/projection.ts'
import type { ReviewSteps } from '../../src/sources/specrune/reviewSteps.ts'
import type { WorkflowStep } from '../../src/sources/specrune/stepDefinitions.ts'

// A project may reuse any of the standard IDs for a different purpose.
// Match complete guide headings, including short names from older guides.
const guideAliases: Readonly<Record<string, RegExp>> = {
  explore: /^Explore$/i,
  criteria: /^Completion criteria$/i,
  implement: /^Green\s*[-–—]\s*implement to pass$/i,
  review: /^Review\s*[-–—]\s*fresh check$/i,
  fix: /^Fix findings and re-review$/i,
  rollback: /^Rollback$/i,
  retrospective: /^Debug retrospective$/i,
  'spec-update': /^(?:Spec update|Update spec)$/i,
  commit: /^Commit changes$/i,
  report: /^(?:Wrap-up reminder|Finish|Record and archive on the branch)$/i,
}

function standardPreset({ id, title }: WorkflowStep, roles?: ReviewSteps) {
  const preset = stepPreset(id, roles)
  if (!preset) return
  const labels: Readonly<Record<string, string>> = en
  if (
    title === preset.label ||
    title.toLowerCase() === labels[`preset.${preset.preset}.label`]?.toLowerCase() ||
    guideAliases[preset.preset]?.test(title)
  )
    return preset
}

export function isStandardStep(step: WorkflowStep, roles?: ReviewSteps): boolean {
  return !!standardPreset(step, roles)
}

// Keep the original step for prompt construction and guide revision checks.
export function displayStepTitle(step: WorkflowStep, roles?: ReviewSteps): string {
  return standardPreset(step, roles)?.label ?? step.title
}
