export type RingRequest =
  'roots' | 'live' | 'list' | 'task' | 'task-refresh' | 'workflow' | 'task-docs' | 'chat'
export type RingAction = 'classic' | 'projects' | 'studio' | 'console'
export function mount(
  host: HTMLElement,
  shadow: ShadowRoot,
  read: (
    route: RingRequest,
    params?: { root?: string; id?: string; visit?: string },
  ) => Promise<unknown>,
  navigate: (action: RingAction) => void,
): { show(visible: boolean): void; dispose(): void }
