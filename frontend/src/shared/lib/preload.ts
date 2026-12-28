// The code of a page is fetched ahead of the move to it. The app knows which file holds which page
// and registers how to fetch it; the parts of the site below it only name the path.
let preloader: (path: string) => void = () => {}

export function setPagePreloader(fn: (path: string) => void) {
  preloader = fn
}

export function preloadPage(path: string) {
  preloader(path)
}
