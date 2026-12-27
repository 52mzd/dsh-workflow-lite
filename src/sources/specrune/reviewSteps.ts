import type { WorkflowStep } from './stepDefinitions.ts'

export type ReviewSteps = {
  work: string
  review: string
  fix: string
  exit: string
  rollback?: string
}

export const nativeReviewSteps: ReviewSteps = {
  work: '2.1',
  review: '2.2',
  fix: '2.3',
  exit: '3.2',
  rollback: '2.4',
}

const tddReviewSteps: ReviewSteps = { work: '2.2', review: '2.4', fix: '2.5', exit: '3.1' }
const reviewTitle = /^(?:review|check|审查|评审|审核)(?:$|[ \t]*[—–:：-])/iu

/** 只看完整指南中执行阶段的首个明确评审标题。可见步骤可能只剩一轮修复。 */
export function reviewSteps(defs: readonly WorkflowStep[]): ReviewSteps {
  const execution = defs.filter((step) => step.id.startsWith('2.'))
  const index = execution.findIndex(({ title }) =>
    reviewTitle.test(
      title
        .trim()
        .replace(/^[*_`]+|[*_`]+$/gu, '')
        .trim(),
    ),
  )
  const review = execution[index]?.id
  if (!review || review === nativeReviewSteps.review) return nativeReviewSteps
  if (review === tddReviewSteps.review) return tddReviewSteps
  // 自定义评审编号只关联定义中相邻的执行步骤，缺少的端点不连线。
  return {
    work: execution[index - 1]?.id ?? '',
    review,
    fix: execution[index + 1]?.id ?? '',
    exit: defs.find((step) => step.id.startsWith('3.'))?.id ?? '',
  }
}
