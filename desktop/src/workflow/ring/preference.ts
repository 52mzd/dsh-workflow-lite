// Independent of the home/editor landing page and of the floating monitor's theme.
const key = 'workflow-lite.go.homeView'
export function ringPreferred() {
  try {
    return localStorage.getItem(key) === 'ring'
  } catch {
    return false
  }
}
export function rememberRing(enabled: boolean) {
  try {
    localStorage.setItem(key, enabled ? 'ring' : 'classic')
  } catch {
    // An ephemeral window can still switch views.
  }
}
