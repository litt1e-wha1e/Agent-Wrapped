// The macOS WebView reports MacIntel on both Intel and Apple Silicon.
export const isMac = typeof navigator !== 'undefined' && /^Mac/.test(navigator.platform)
export const isLinux = typeof navigator !== 'undefined' && /^Linux/.test(navigator.platform)
export const refreshShortcut = isMac ? '⌘R' : 'F5'
export const trayLabel = isMac ? '关闭到菜单栏' : '关闭到托盘'

type Modifiers = Pick<KeyboardEvent, 'ctrlKey' | 'altKey' | 'metaKey' | 'shiftKey' | 'defaultPrevented'>

export function plainKey(e: Modifiers) {
  return !e.defaultPrevented && !e.ctrlKey && !e.altKey && !e.metaKey && !e.shiftKey
}

// Leave system shortcuts (including Control + digit for Spaces) and IMEs alone.
export function shortcut(
  e: Modifiers & Pick<KeyboardEvent, 'key' | 'isComposing'>,
  mac = isMac,
): 'refresh' | 'settings' | number | null {
  if (e.defaultPrevented || e.isComposing || e.altKey || e.shiftKey) return null
  if (!mac && e.key === 'F5' && plainKey(e)) return 'refresh'
  if (mac ? !e.metaKey || e.ctrlKey : !e.ctrlKey || e.metaKey) return null
  if (mac && e.key.toLowerCase() === 'r') return 'refresh'
  if (mac && e.key === ',') return 'settings'
  return /^[1-7]$/.test(e.key) ? Number(e.key) - 1 : null
}
