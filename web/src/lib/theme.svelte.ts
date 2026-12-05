// Light, dark or follow-the-system. The inline script in index.html applies the
// same rule before first paint; keep the two in step.

export type ThemeMode = 'light' | 'dark' | 'system'

const KEY = 'karya:theme'
const darkQuery = window.matchMedia('(prefers-color-scheme: dark)')

const parseMode = (value: string | null): ThemeMode => (value === 'light' || value === 'dark' ? value : 'system')

function storedMode(): ThemeMode {
  try {
    return parseMode(localStorage.getItem(KEY))
  } catch {
    return 'system'
  }
}

class Theme {
  mode = $state<ThemeMode>(storedMode())
  #systemDark = $state(darkQuery.matches)

  constructor() {
    darkQuery.addEventListener('change', () => {
      this.#systemDark = darkQuery.matches
      this.#apply()
    })
    // Follow a change made in another tab.
    window.addEventListener('storage', (event) => {
      if (event.key !== KEY && event.key !== null) return
      this.mode = storedMode()
      this.#apply()
    })
    this.#apply()
  }

  get resolved(): 'light' | 'dark' {
    if (this.mode !== 'system') return this.mode
    return this.#systemDark ? 'dark' : 'light'
  }

  set(mode: ThemeMode) {
    this.mode = mode
    try {
      localStorage.setItem(KEY, mode)
    } catch {
      // Storage is unavailable: the choice lasts until reload.
    }
    this.#apply()
  }

  #apply() {
    document.documentElement.classList.toggle('dark', this.resolved === 'dark')
  }
}

export const theme = new Theme()

export const themeModes: { value: ThemeMode; label: string }[] = [
  { value: 'light', label: 'Light' },
  { value: 'dark', label: 'Dark' },
  { value: 'system', label: 'System' },
]
