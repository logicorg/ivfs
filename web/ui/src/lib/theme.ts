export const themes = ["light", "dark", "mild-dark", "system"] as const

// Theme is the reader's choice; "system" follows the operating system.
// "mild-dark" trades dark's near-black for graded greys, so layers stay apart.
export type Theme = (typeof themes)[number]

// Palette is what a choice shows once "system" is settled.
export type Palette = Exclude<Theme, "system">

// themeStorageKey names the choice in localStorage. index.html reads it too,
// to paint the first frame in the right theme, so change both together.
export const themeStorageKey = "ivfs-theme"

// parseTheme reads a stored choice, falling back to "system" for nothing
// stored or a value an older or newer build left behind.
export function parseTheme(stored: string | null): Theme {
  return themes.find((theme) => theme === stored) ?? "system"
}

// resolveTheme is the palette a choice shows, given whether the operating
// system prefers dark. The system only says dark or light, so "system" never
// picks mild dark.
export function resolveTheme(theme: Theme, prefersDark: boolean): Palette {
  if (theme === "system") {
    return prefersDark ? "dark" : "light"
  }
  return theme
}

// themeClasses are the classes <html> carries for a palette. Mild dark keeps
// .dark, so every dark: variant applies, and adds .mild-dark to lift the greys.
export function themeClasses(palette: Palette): { dark: boolean; "mild-dark": boolean } {
  return { dark: palette !== "light", "mild-dark": palette === "mild-dark" }
}
