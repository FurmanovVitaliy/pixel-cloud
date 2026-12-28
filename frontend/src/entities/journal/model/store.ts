import { withShot, type Entry } from './journal'

// The journal lives in this browser. Pictures are kept as data: addresses, the only kind besides
// https that the site's content policy lets a page show.
const DB = 'pixelcloud-journal'
const STORE = 'entries'

function openDb(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB, 1)
    req.onupgradeneeded = () => req.result.createObjectStore(STORE, { keyPath: 'id' }).createIndex('shelf', 'shelf')
    req.onsuccess = () => resolve(req.result)
    req.onerror = () => reject(req.error)
  })
}

// Reads a shelf and applies the changes to it in one transaction, so two tabs do not lose each
// other's entries.
async function onShelf(shelf: string, change?: (entries: Entry[], store: IDBObjectStore) => void): Promise<Entry[]> {
  const db = await openDb()
  try {
    return await new Promise((resolve, reject) => {
      const tx = db.transaction(STORE, change ? 'readwrite' : 'readonly')
      const store = tx.objectStore(STORE)
      const req: IDBRequest<Entry[]> = store.index('shelf').getAll(shelf)
      req.onsuccess = () => change?.(req.result, store)
      tx.oncomplete = () => resolve(req.result)
      tx.onerror = () => reject(tx.error)
      tx.onabort = () => reject(tx.error)
    })
  } finally {
    db.close()
  }
}

export const readJournal = (shelf: string) => onShelf(shelf)

export const writeEntries = (shelf: string, entries: Entry[]) =>
  onShelf(shelf, (_, store) => entries.forEach((e) => store.put(e)))

export const removeEntry = (shelf: string, id: string) => onShelf(shelf, (_, store) => store.delete(id))

export const addShot = (shelf: string, shot: string) =>
  onShelf(shelf, (entries, store) => {
    const { put, remove } = withShot(entries, shelf, shot, Date.now())
    put.forEach((e) => store.put(e))
    remove.forEach((id) => store.delete(id))
  })
