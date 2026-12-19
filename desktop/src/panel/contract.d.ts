declare module 'virtual:specrune-panel' {
  export function createPanel(
    react: typeof import('react'),
    components: typeof import('./Primitives').default,
    fetch: (
      path: string,
      init?: RequestInit,
    ) => Promise<{ ok: boolean; json: () => Promise<unknown> }>,
    desktop: {
      activate: (dir: string) => Promise<void>
      open: (dir: string, id?: string) => Promise<void>
    },
  ): import('react').ComponentType
}
