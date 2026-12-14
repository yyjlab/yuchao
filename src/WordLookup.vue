<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import { dictionaryEntry, loadWordDictionary, type Dictionary } from './word-dictionary'

defineProps<{ audioMessage: string }>()
const emit = defineEmits<{ lookup: []; play: [word: string] }>()

const selected = shallowRef<{ words: string[]; text: string; target: HTMLElement; bounds: DOMRect }>()
const dictionary = shallowRef<Dictionary>()
const dictionaryFailed = ref(false)
const popup = ref<HTMLElement>()
let loading = false
let selectionTimer: number | undefined

const results = computed(() => [...new Set(selected.value?.words)].map(word => ({
  word,
  entry: dictionaryEntry(dictionary.value, word),
})))
const singleEntry = computed(() => selected.value?.words.length === 1 ? results.value[0]?.entry : undefined)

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
    dictionary.value = await loadWordDictionary()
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
  const words = text.toLowerCase().replace(/[‘’]/g, "'").split(/\s+/)
  if (!source || text.length > 100 || words.length > 6 || words.some(word => !/^[a-z]+(?:['-][a-z]+)*$/.test(word))) {
    dismiss()
    return
  }

  if (selected.value?.text !== text) emit('lookup')
  selected.value = { text, words, target: source.closest<HTMLDialogElement>('dialog[open]') ?? document.body, bounds: range.getBoundingClientRect() }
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
        <div><strong lang="en">{{ selected.text }}</strong><span v-if="singleEntry?.[0]" class="word-lookup-ipa">/{{ singleEntry[0] }}/</span></div>
        <button class="icon-button" type="button" aria-label="关闭划词结果" @click="dismiss">×</button>
      </div>
      <div aria-live="polite">
        <p v-if="dictionaryFailed">词典暂时无法加载，请重新选词。</p>
        <p v-else-if="!dictionary">正在查词…</p>
        <ul v-else-if="singleEntry"><li v-for="meaning in singleEntry[1]" :key="meaning">{{ meaning }}</li></ul>
        <ul v-else-if="selected.words.length > 1" class="word-lookup-breakdown">
          <li v-for="result in results" :key="result.word">
            <strong lang="en">{{ result.word }}</strong>
            <span v-if="result.entry?.[0]" class="word-lookup-ipa"> /{{ result.entry[0] }}/</span>
            <span class="word-lookup-meaning">{{ result.entry?.[1][0] ?? '暂未收录' }}</span>
          </li>
        </ul>
        <p v-else>词库暂未收录这个词。</p>
      </div>
      <button class="text-button" type="button" @click="emit('play', selected.words.join(' '))">听发音</button>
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
  background: var(--surface);
  border: 1px solid var(--control-border);
  border-radius: 16px;
  color: var(--ink);
  box-shadow: var(--shadow);
  font-size: .9rem;
  overflow-wrap: anywhere;
}
.word-lookup-header { display: flex; align-items: flex-start; justify-content: space-between; gap: 8px; }
.word-lookup-header strong { font-size: 1.05rem; }
.word-lookup-ipa { color: var(--muted); }
.word-lookup-header .word-lookup-ipa { display: block; }
.word-lookup p, .word-lookup ul { margin: 6px 0; }
.word-lookup ul { list-style: none; padding: 0; }
.word-lookup-breakdown li + li { margin-top: 6px; }
.word-lookup-meaning { display: block; }
</style>
