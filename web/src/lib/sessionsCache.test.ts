import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Session } from './api'
import {
  clearCachedSessions,
  readCachedSessions,
  resetSessionsCacheForTest,
  writeCachedSessions,
} from './sessionsCache'

const session = (id: string, parentId?: string): Session => ({
  id,
  parentId,
  agent: 'claude',
  cwd: '/repo',
  status: 'idle',
})

function installFakeIndexedDB(initial?: unknown) {
  const data = new Map<string, unknown>()
  if (initial !== undefined) data.set('topLevel', initial)
  const stores = new Set<string>()
  const makeRequest = <T,>(run: () => T) => {
    const req: Record<string, unknown> = {}
    queueMicrotask(() => {
      try {
        req.result = run()
        if (typeof req.onsuccess === 'function') (req.onsuccess as () => void)()
      } catch {
        if (typeof req.onerror === 'function') (req.onerror as () => void)()
      }
    })
    return req
  }
  const db = {
    objectStoreNames: { contains: (name: string) => stores.has(name) },
    createObjectStore: (name: string) => { stores.add(name) },
    transaction: () => {
      const tx: Record<string, unknown> = {
        objectStore: () => ({
          get: (key: string) => makeRequest(() => data.get(key)),
          put: (value: unknown, key: string) => makeRequest(() => { data.set(key, value) }),
          delete: (key: string) => makeRequest(() => { data.delete(key) }),
        }),
      }
      queueMicrotask(() => {
        if (typeof tx.oncomplete === 'function') (tx.oncomplete as () => void)()
      })
      return tx
    },
  }
  const open = vi.fn(() => {
    const req: Record<string, unknown> = { result: db }
    queueMicrotask(() => {
      if (typeof req.onupgradeneeded === 'function') (req.onupgradeneeded as () => void)()
      if (typeof req.onsuccess === 'function') (req.onsuccess as () => void)()
    })
    return req
  })
  vi.stubGlobal('indexedDB', { open })
  return { data, open }
}

beforeEach(() => {
  resetSessionsCacheForTest()
})

afterEach(() => {
  vi.unstubAllGlobals()
  resetSessionsCacheForTest()
})

describe('sessionsCache', () => {
  it('returns null and no-ops when indexedDB is unavailable', async () => {
    vi.stubGlobal('indexedDB', undefined)
    expect(await readCachedSessions()).toBeNull()
    await expect(writeCachedSessions([session('a')])).resolves.toBeUndefined()
    await expect(clearCachedSessions()).resolves.toBeUndefined()
  })

  it('stores only top-level sessions, reads them back, and clears them', async () => {
    installFakeIndexedDB()
    await writeCachedSessions([session('p1'), session('c1', 'p1'), session('p2')])
    expect(await readCachedSessions()).toEqual([session('p1'), session('p2')])
    await clearCachedSessions()
    expect(await readCachedSessions()).toBeNull()
  })

  it('ignores non-array values in the object store', async () => {
    installFakeIndexedDB('corrupted')
    expect(await readCachedSessions()).toBeNull()
  })

  it('degrades gracefully when indexedDB.open fails or throws', async () => {
    vi.stubGlobal('indexedDB', {
      open: () => {
        const req: Record<string, unknown> = {}
        queueMicrotask(() => {
          if (typeof req.onerror === 'function') (req.onerror as () => void)()
        })
        return req
      },
    })
    expect(await readCachedSessions()).toBeNull()

    resetSessionsCacheForTest()
    vi.stubGlobal('indexedDB', { open: () => { throw new Error('blocked') } })
    expect(await readCachedSessions()).toBeNull()
  })
})
