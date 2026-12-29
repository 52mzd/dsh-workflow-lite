import { standardPreset } from '../../src/sources/specrune/projection.ts'
import type { ReviewSteps } from '../../src/sources/specrune/reviewSteps.ts'
import type { WorkflowStep } from '../../src/sources/specrune/stepDefinitions.ts'

export function isStandardStep(step: WorkflowStep, roles?: ReviewSteps): boolean {
  return !!standardPreset(step, roles)
}

// Keep the original step for prompt construction and guide revision checks.
export function displayStepTitle(step: WorkflowStep, roles?: ReviewSteps): string {
  return standardPreset(step, roles)?.label ?? step.title
}

// Only attach hints to recognized guide entries in the read-only view. A
// bare number is a valid heading and a project may give any ID a new role.
export function stepCardHeader(step: WorkflowStep, roles?: ReviewSteps) {
  const preset = standardPreset(step, roles)
  const title = preset?.label ?? step.title
  return {
    label: title ? step.id + ' ' + title : step.id,
    ...(preset && { taskPreset: preset.preset }),
  }
}
