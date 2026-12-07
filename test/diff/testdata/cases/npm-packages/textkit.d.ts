declare module "textkit" {
  export type Tag = { name: string, length: number }
  export type Entry = { word: string, meaning: string }
  export function slugify(text: string, options?: { separator?: string }): string
  export function isEmail(s: string): boolean
  export function parseTags(s: string): Tag[]
  export function lookup(word: string): Promise<Entry | null>
  export const ids: { take(prefix: string): string }
}
