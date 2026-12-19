// The desktop UI consumes projections and editable workflow documents separately.
// A projected task never passes through the file writer.
export {
  buildWorkflow,
  parseWorkflow,
  serializeWorkflow,
  workflowPrompt,
  type Step,
  type Workflow,
} from './document'
export { parsePackage } from './package'
export { projectTask } from './task'
