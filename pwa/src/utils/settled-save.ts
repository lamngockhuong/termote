import { RequestError } from '../hooks/use-mux-api'

// A save whose answer may be lost: over a slow link to a machine, or when
// the network drops, the server can keep a change the browser never hears
// of. What was saved is then read again before anything is said, and a new
// entry carries an id made here, so the same save sent twice makes one.

// Whether err leaves open that the write went through
export const unanswered = (err: unknown) =>
  !(err instanceof RequestError) || err.code === 'machine_maybe_sent'

// A save without an answer that what was read again does not show. listRead:
// it could be read, and the save is not there (yet); else nothing is known.
export class UnansweredSave extends Error {
  readonly listRead: boolean

  constructor(listRead: boolean) {
    super('the save got no answer')
    this.name = 'UnansweredSave'
    this.listRead = listRead
  }
}

// The id a form gives the entry it makes, kept for every try: 16 hex
// digits, as the server's own. Not crypto.randomUUID, which plain HTTP lacks.
export function newEntryId(): string {
  return Array.from(crypto.getRandomValues(new Uint8Array(8)), (b) =>
    b.toString(16).padStart(2, '0'),
  ).join('')
}

// A new entry: its id, and whether an earlier try with it got no answer
export interface NewEntry {
  id: string
  again: boolean
}

// A title as the server keeps it: one line, single spaces
export const oneLine = (title: string) => title.trim().split(/\s+/).join(' ')

// Whether an entry is on the repository of the workspace picked: any one
// open on it. None picked: the entry keeps its repository.
export const onWorkspace = (
  entry: { workspace?: string; workspaces?: string[] },
  picked: string,
) =>
  !picked || picked === entry.workspace || !!entry.workspaces?.includes(picked)

// An entry's revision as a string that sorts in time order: the server
// stamps it in UTC, later on each change, with up to 9 fraction digits.
export function revision(updated: string): string {
  const m = /^([^.Z]+)(?:\.(\d{1,9}))?Z$/.exec(updated)
  return m ? m[1] + (m[2] ?? '').padEnd(9, '0') : ''
}

interface Save<T> {
  send: () => Promise<T>
  // Reads the list again: none when it could not be read
  reread: () => Promise<readonly T[] | undefined>
  id: string
  // The entry's revision as it was read; none for a new entry
  was?: string
  // The entry may be there from an earlier try with this id
  again?: boolean
  // The refusal that says the entry is not as it was read
  changedCode: string
  // Whether an entry holds what this save asked for
  holds: (entry: T) => boolean
}

// Sends a save and settles what became of it. Throws the server's refusal;
// changedCode when the entry is there with something else in it; or
// UnansweredSave.
export async function settleSave<T extends { id: string; updated: string }>(
  save: Save<T>,
): Promise<T> {
  try {
    return await save.send()
  } catch (err) {
    const lost = unanswered(err)
    const changed = err instanceof RequestError && err.code === save.changedCode
    if (!lost && !changed && !save.again) throw err
    const list = await save.reread()
    const now = list?.find((e) => e.id === save.id)
    if (now && now.updated !== save.was) {
      // A new entry's first try is the only one that can have made it
      const first = save.was === undefined && lost && !save.again
      if (first || save.holds(now)) return now
      throw new RequestError(409, save.changedCode, 'changed')
    }
    throw lost ? new UnansweredSave(list !== undefined) : err
  }
}
