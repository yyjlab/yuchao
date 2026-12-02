import dictionaryUrl from './word-dictionary.json?url'

export type DictionaryEntry = [phonetic: string, meanings: string[]]
export type Dictionary = Record<string, DictionaryEntry>

let requested: Promise<Dictionary> | undefined

export function loadWordDictionary() {
  requested ??= fetch(dictionaryUrl).then(async response => {
    if (!response.ok) throw new Error('Dictionary unavailable')
    return (await response.json() as { entries: Dictionary }).entries
  }).catch(error => {
    requested = undefined
    throw error
  })
  return requested
}

export function dictionaryEntry(dictionary: Dictionary | undefined, word: string) {
  return dictionary && Object.hasOwn(dictionary, word) ? dictionary[word] : undefined
}
