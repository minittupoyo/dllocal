export const LIBRARY_STATE_KEY = "library.search"

/** Library URL with the last used search/sort/filter restored. */
export const libraryHref = () => "/?" + (sessionStorage.getItem(LIBRARY_STATE_KEY) ?? "")
