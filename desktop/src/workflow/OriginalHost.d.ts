// Only the contracts consumed by WorkflowView. The desktop supplies its own RPC transport.
declare module '@deepseek-ai/dsh-client-ui-slots' {
  interface LocaleNamespaceMap {}
  export interface PropsLocale<N extends keyof LocaleNamespaceMap> {
    t(key: LocaleNamespaceMap[N]): string
  }
}

declare module '@deepseek-ai/dsh-client-connection' {
  export type ConnectionRpcResult<T> =
    | { readonly ok: true; readonly value: T }
    | {
        readonly ok: false
        readonly error: {
          readonly code: string
          readonly message: string
          readonly details: object
        }
      }
}
