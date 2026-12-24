// The pages of the session's menu, as its rows name them.
export const MENU_TITLES = {
  controllers: 'Controllers & input',
  stream: 'Shortcuts & stream',
}
export type MenuPage = keyof typeof MENU_TITLES
export const MENU_PAGES = Object.keys(MENU_TITLES) as MenuPage[]
