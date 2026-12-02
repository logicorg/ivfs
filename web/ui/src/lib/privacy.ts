// privacyStorageKey names privacy mode's state in localStorage, so it lasts
// across reloads in this browser, like the theme.
export const privacyStorageKey = "ivfs-privacy"

// parsePrivacy reads a stored state. Anything but "on", nothing stored
// included, shows amounts: a value an older or newer build left behind should
// not hide the reader's money from them for no reason they can see.
export function parsePrivacy(stored: string | null): boolean {
  return stored === "on"
}

// storedPrivacy is what parsePrivacy reads back.
export function storedPrivacy(hidden: boolean): string {
  return hidden ? "on" : "off"
}
