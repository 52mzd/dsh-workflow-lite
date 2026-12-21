import { en } from '../../src/client/i18n/library.ts'
import { SPECRUNE_STEP_PRESETS } from '../../src/sources/specrune/projection.ts'
import type { WorkflowStep } from '../../src/sources/specrune/stepDefinitions.ts'

// A project may reuse any of the standard IDs for a different purpose.
// Match complete guide headings, including short names from older guides.
const guideAliases: Readonly<Record<string, RegExp>> = {
  '1.1': /^Explore$/i,
  '1.5': /^Completion criteria$/i,
  '2.2': /^Review\s*[-–—]\s*fresh check$/i,
  '2.3': /^Fix findings and re-review$/i,
  '2.4': /^Rollback$/i,
  '3.1': /^Debug retrospective$/i,
  '3.2': /^(?:Spec update|Update spec)$/i,
  '3.3': /^Commit changes$/i,
  '3.4': /^(?:Wrap-up reminder|Finish|Record and archive on the branch)$/i,
}

export function isStandardStep({ id, title }: WorkflowStep): boolean {
  if (!Object.hasOwn(SPECRUNE_STEP_PRESETS, id)) return false
  const preset = SPECRUNE_STEP_PRESETS[id]
  const labels: Readonly<Record<string, string>> = en
  return (
    title === preset.label ||
    title.toLowerCase() === labels[`preset.${preset.preset}.label`]?.toLowerCase() ||
    guideAliases[id]?.test(title) === true
  )
}

// Keep the original step for prompt construction and guide revision checks.
export function displayStepTitle(step: WorkflowStep): string {
  return isStandardStep(step) ? SPECRUNE_STEP_PRESETS[step.id].label : step.title
}
