import indexUrl from './frequency-audio.json?url'

type Clip = [group: number, startMs: number, durationMs: number]
const urls = import.meta.glob<string>('./frequency-audio/*.mp3', { eager: true, query: '?url', import: 'default' })
let index: Promise<Record<string, Clip>> | undefined
let context: AudioContext | undefined
const buffers = new Map<number, Promise<AudioBuffer>>()

function loadIndex() {
  index ??= fetch(indexUrl).then(async response => {
    if (!response.ok) throw new Error('Pronunciation index unavailable')
    return (await response.json() as { clips: Record<string, Clip> }).clips
  }).catch(cause => {
    index = undefined
    throw cause
  })
  return index
}

function loadBuffer(audio: AudioContext, group: number) {
  const cached = buffers.get(group)
  if (cached) return cached
  const buffer = fetch(urls[`./frequency-audio/${group}.mp3`]).then(async response => {
    if (!response.ok) throw new Error('Pronunciation audio unavailable')
    return audio.decodeAudioData(await response.arrayBuffer())
  }).catch(cause => {
    if (buffers.get(group) === buffer) buffers.delete(group)
    throw cause
  })
  if (buffers.size >= 4) {
    const oldest = buffers.keys().next().value
    if (oldest !== undefined) buffers.delete(oldest)
  }
  buffers.set(group, buffer)
  return buffer
}

export async function playFrequencyAudio(text: string, signal: AbortSignal) {
  const words = text.trim().toLowerCase().split(/\s+/)
  if (words.length > 6 || words.some(word => !/^[a-z]+(?:['-][a-z]+)*$/.test(word))) return false
  const audio = context ??= new AudioContext()
  const [, clips] = await Promise.all([audio.resume(), loadIndex()])
  const selected = words.filter(word => Object.hasOwn(clips, word)).map(word => clips[word])
  if (signal.aborted) return true
  if (selected.length !== words.length) return false
  const decoded = await Promise.all(selected.map(([group]) => loadBuffer(audio, group)))
  if (signal.aborted) return true

  const sources: AudioBufferSourceNode[] = []
  signal.addEventListener('abort', () => sources.forEach(source => source.stop()), { once: true })
  let time = audio.currentTime + 0.01
  for (const [index, [, startMs, durationMs]] of selected.entries()) {
    const source = audio.createBufferSource()
    source.buffer = decoded[index]
    source.connect(audio.destination)
    source.addEventListener('ended', () => source.disconnect(), { once: true })
    source.start(time, startMs / 1000, durationMs / 1000)
    sources.push(source)
    time += durationMs / 1000
  }
  return true
}
