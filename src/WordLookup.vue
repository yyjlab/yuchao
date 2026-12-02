<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import dictionaryUrl from './word-dictionary.json?url'

defineProps<{ audioMessage: string }>()
const emit = defineEmits<{ lookup: []; play: [word: string] }>()

type Entry = [phonetic: string, meanings: string[]]
type Dictionary = Record<string, Entry>

const selected = shallowRef<{ word: string; text: string; target: HTMLElement; bounds: DOMRect }>()
const dictionary = shallowRef<Dictionary>()
const dictionaryFailed = ref(false)
const popup = ref<HTMLElement>()
let loading = false
let selectionTimer: number | undefined

const entry = computed(() => {
  const word = selected.value?.word
  const entries = dictionary.value
  return word && entries && Object.hasOwn(entries, word) ? entries[word] : undefined
})

const placement = computed(() => {
  const bounds = selected.value?.bounds
  if (!bounds) return
  const width = Math.min(300, document.documentElement.clientWidth - 24)
  const availableBelow = window.innerHeight - bounds.bottom - 20
  const availableAbove = bounds.top - 20
  const above = availableBelow < 180 && availableAbove > availableBelow
  return {
    width: `${width}px`,
    left: `${Math.max(12, Math.min(bounds.left, document.documentElement.clientWidth - width - 12))}px`,
    top: `${above ? bounds.top - 8 : bounds.bottom + 8}px`,
    maxHeight: `${Math.max(60, above ? availableAbove : availableBelow)}px`,
    transform: above ? 'translateY(-100%)' : undefined,
  }
})

async function loadDictionary() {
  if (dictionary.value || loading) return
  loading = true
  dictionaryFailed.value = false
  try {
    const response = await fetch(dictionaryUrl)
    if (!response.ok) throw new Error('Dictionary unavailable')
    dictionary.value = (await response.json() as { entries: Dictionary }).entries
  } catch {
    dictionaryFailed.value = true
  } finally {
    loading = false
  }
}

function dismiss() {
  window.clearTimeout(selectionTimer)
  selected.value = undefined
}

function showSelection() {
  const selection = window.getSelection()
  if (!selection || selection.isCollapsed || !selection.rangeCount) return

  const range = selection.getRangeAt(0)
  const node = range.commonAncestorContainer
  if (popup.value?.contains(node)) return
  const element = node instanceof Element ? node : node.parentElement
  const source = element?.closest('[data-word-lookup]')
  const text = selection.toString().trim().replace(/^[\p{P}\s]+|[\p{P}\s]+$/gu, '')
  const word = text.toLowerCase().replace(/[‘’]/g, "'")
  if (!source || word.length > 64 || !/^[a-z]+(?:['-][a-z]+)*$/.test(word)) {
    dismiss()
    return
  }

  if (selected.value?.word !== word) emit('lookup')
  selected.value = { text, word, target: source.closest<HTMLDialogElement>('dialog[open]') ?? document.body, bounds: range.getBoundingClientRect() }
  void loadDictionary()
}

function selectionChanged() {
  window.clearTimeout(selectionTimer)
  selectionTimer = window.setTimeout(showSelection, 100)
}

function dismissOutside(event: Event) {
  if (event.target instanceof Node && popup.value?.contains(event.target)) return
  dismiss()
}

function dismissOnEscape(event: KeyboardEvent) {
  if (event.key === 'Escape' && selected.value) {
    event.preventDefault()
    dismiss()
  }
}

onMounted(() => {
  document.addEventListener('selectionchange', selectionChanged)
  document.addEventListener('pointerdown', dismissOutside, true)
  document.addEventListener('keydown', dismissOnEscape, true)
  window.addEventListener('scroll', dismissOutside, true)
  window.addEventListener('resize', dismiss)
})

onUnmounted(() => {
  document.removeEventListener('selectionchange', selectionChanged)
  document.removeEventListener('pointerdown', dismissOutside, true)
  document.removeEventListener('keydown', dismissOnEscape, true)
  window.removeEventListener('scroll', dismissOutside, true)
  window.removeEventListener('resize', dismiss)
  dismiss()
})
</script>

<template>
  <Teleport v-if="selected" :to="selected.target">
    <aside ref="popup" class="word-lookup" :style="placement" aria-label="划词结果">
      <div class="word-lookup-header">
        <div><strong lang="en">{{ selected.text }}</strong><span v-if="entry?.[0]" class="word-lookup-ipa">/{{ entry[0] }}/</span></div>
        <button class="icon-button" type="button" aria-label="关闭划词结果" @click="dismiss">×</button>
      </div>
      <div aria-live="polite">
        <p v-if="dictionaryFailed">词典暂时无法加载，请重新选词。</p>
        <p v-else-if="!dictionary">正在查词…</p>
        <ul v-else-if="entry"><li v-for="meaning in entry[1]" :key="meaning">{{ meaning }}</li></ul>
        <p v-else>词库暂未收录这个词。</p>
      </div>
      <button class="text-button" type="button" @click="emit('play', selected.word)">听发音</button>
      <p v-if="audioMessage" class="word-lookup-ipa" role="status">{{ audioMessage }}</p>
    </aside>
  </Teleport>
</template>

<style scoped>
.word-lookup {
  position: fixed;
  z-index: 20;
  overflow: auto;
  padding: 12px;
  background: #fff;
  border: 1px solid #d7e3fa;
  border-radius: 12px;
  color: var(--ink);
  box-shadow: 0 8px 28px #1d367933;
  font-size: .9rem;
  overflow-wrap: anywhere;
}
.word-lookup-header { display: flex; align-items: flex-start; justify-content: space-between; gap: 8px; }
.word-lookup-header strong { font-size: 1.05rem; }
.word-lookup-ipa { color: var(--muted); }
.word-lookup-header .word-lookup-ipa { display: block; }
.word-lookup p, .word-lookup ul { margin: 6px 0; }
.word-lookup ul { list-style: none; padding: 0; }
</style>
