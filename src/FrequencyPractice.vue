<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import courseUrl from './frequency-course.json?url'
import { dictionaryEntry, loadWordDictionary, type Dictionary } from './word-dictionary'

defineProps<{ audioMessage: string }>()
const emit = defineEmits<{ play: [word: string]; changeWord: [] }>()

type Example = [before: string, surface: string, after: string, sourceId: number]
type Item = [word: string, example: Example | null, inflections?: string[]]
type Progress = { word: string; sentences: Record<string, string> }
const progressKey = 'yuchao-frequency-progress-v1'
const repeatCount = 6
const patterns = [
  { label: 'because ＋ 从句 · 说明原因', example: 'I read every day because I enjoy stories.', cue: /\bbecause\s+(?!of\b)[a-z]/i },
  { label: 'when ＋ 从句 · 说明时间', example: 'I take notes when I read a new book.', cue: /\bwhen\s+[a-z]/i },
  { label: 'if ＋ 从句 · 表达条件', example: 'If it rains, we will stay indoors.', cue: /\bif\s+[a-z]/i },
  { label: 'although ＋ 从句 · 表达让步', example: 'Although it was late, we kept working.', cue: /\balthough\s+[a-z]/i },
  { label: 'so that ＋ 从句 · 表达目的', example: 'She spoke slowly so that everyone could follow.', cue: /\bso\s+that\s+[a-z]/i },
  { label: 'I think that ＋ 从句 · 表达观点', example: 'I think that daily practice makes a difference.', cue: /\bi\s+think\s+that\s+[a-z]/i },
  { label: 'before ＋ 从句 · 表达先后', example: 'I read the instructions before I started.', cue: /\bbefore\s+[a-z]/i },
  { label: 'while ＋ 从句 · 表达同时发生', example: 'We talked while we waited for the bus.', cue: /\bwhile\s+[a-z]/i },
]

function parseProgress(raw: string | null): Progress {
  try {
    const value: unknown = JSON.parse(raw ?? 'null')
    if (value && typeof value === 'object' && 'word' in value && typeof value.word === 'string' &&
      'sentences' in value && value.sentences && typeof value.sentences === 'object') {
      return {
        word: value.word,
        sentences: Object.fromEntries(Object.entries(value.sentences).filter(([, sentence]) => typeof sentence === 'string')),
      }
    }
  } catch {
    return { word: '', sentences: {} }
  }
  return { word: '', sentences: {} }
}

const progress = ref(parseProgress(null))
const items = shallowRef<Item[]>([])
const dictionary = shallowRef<Dictionary>()
const loading = ref(false)
const error = ref('')
const storageMessage = ref('')
const fillMessage = ref('')
const composeMessage = ref('')
const index = ref(0)
const jumpRank = ref(1)
const guess = ref('')
const sentence = ref('')
const revealed = ref(false)
const current = computed(() => items.value[index.value])
const entry = computed(() => dictionaryEntry(dictionary.value, current.value?.[0] ?? ''))
const example = computed(() => current.value?.[1])
const pattern = computed(() => patterns[Math.floor(index.value / repeatCount) % patterns.length])
const groupPosition = computed(() => index.value % repeatCount + 1)
const completed = computed(() => items.value.filter(([word]) => Object.hasOwn(progress.value.sentences, word)).length)
const clue = computed(() => {
  if (!current.value || !entry.value) return ''
  const forms = [current.value[0], ...(current.value[2] ?? [])]
  const target = new RegExp('\\b(?:' + forms.join('|') + ')\\b', 'gi')
  return entry.value[1].slice(0, 2).map(meaning => meaning.replace(target, '____')).join('；')
})

function persist(word: string, text?: string) {
  try {
    const next = parseProgress(localStorage.getItem(progressKey))
    next.word = word
    if (text !== undefined) {
      next.sentences = { ...next.sentences, [word]: text }
    }
    localStorage.setItem(progressKey, JSON.stringify(next))
    progress.value = next
    storageMessage.value = ''
    return true
  } catch {
    storageMessage.value = '当前浏览器无法保存学习进度。'
    return false
  }
}

function goTo(next: number, savePosition = true) {
  if (!Number.isInteger(next) || !items.value[next]) return
  index.value = next
  jumpRank.value = next + 1
  const [word, source] = items.value[next]
  if (savePosition) {
    persist(word)
    emit('changeWord')
  }
  sentence.value = Object.hasOwn(progress.value.sentences, word) ? progress.value.sentences[word] : ''
  revealed.value = source === null || Boolean(sentence.value)
  guess.value = ''
  fillMessage.value = ''
  composeMessage.value = ''
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [response, words] = await Promise.all([fetch(courseUrl), loadWordDictionary()])
    if (!response.ok) throw new Error('Course unavailable')
    const course = (await response.json() as { items: Item[] }).items
    if (course.length !== 3500) throw new Error('Incomplete course')
    items.value = course
    dictionary.value = words
    goTo(Math.max(0, course.findIndex(([word]) => word === progress.value.word)), false)
  } catch {
    error.value = '高频词练习暂时无法加载。'
  } finally {
    loading.value = false
  }
}

function reveal() {
  revealed.value = true
  fillMessage.value = ''
}

function checkBlank() {
  if (!current.value || !example.value) return
  if (guess.value.trim().toLowerCase() === example.value[1].toLowerCase()) {
    reveal()
    fillMessage.value = '填对了。'
  } else {
    fillMessage.value = '这题要练的是提示中的词，可以再试一次。'
  }
}

function saveSentence() {
  if (!current.value) return
  const [word, , inflections = []] = current.value
  const text = sentence.value.trim()
  const tokens = new Set(text.toLowerCase().replace(/’/g, "'").match(/[a-z]+(?:['-][a-z]+)*/g) ?? [])
  if (![word, ...inflections].some(form => tokens.has(form))) {
    composeMessage.value = '请在句子中用上 ' + word + '。'
    return
  }
  if (!pattern.value.cue.test(text)) {
    composeMessage.value = '请按本组示例使用句型。'
    return
  }
  composeMessage.value = persist(word, text) ? '已记录造句。' : ''
}

onMounted(() => {
  try {
    progress.value = parseProgress(localStorage.getItem(progressKey))
  } catch {
    storageMessage.value = '当前浏览器无法读取学习进度。'
  }
  void load()
})
onUnmounted(() => emit('changeWord'))
</script>

<template>
  <section class="panel frequency-practice" aria-labelledby="frequency-title">
    <header class="frequency-head">
      <div>
        <h2 id="frequency-title">3500 高频词</h2>
        <p v-if="items.length" class="muted">第 {{ index + 1 }} / {{ items.length }} 词 · 已造句 {{ completed }} 词</p>
      </div>
      <form v-if="items.length" class="actions" @submit.prevent="goTo(jumpRank - 1)">
        <input v-model.number="jumpRank" class="rank-input" type="number" min="1" :max="items.length" required aria-label="词序号">
        <button class="soft-button" type="submit">跳转</button>
      </form>
    </header>

    <p v-if="loading" class="muted" role="status">正在加载高频词…</p>
    <p v-else-if="error" class="alert" role="alert">{{ error }} <button class="text-button" type="button" @click="load">重试</button></p>
    <template v-else-if="current && entry">
      <form v-if="!revealed && example" class="form frequency-step" @submit.prevent="checkBlank">
        <p class="question" lang="en" data-word-lookup>{{ example[0] }}<span class="frequency-blank">____</span>{{ example[2] }}</p>
        <p class="muted" data-word-lookup>{{ clue }} · {{ example[1].length }} 个字符<span v-if="example[1].toLowerCase() !== current[0]"> · 注意词形变化</span></p>
        <label>填缺失的词
          <input v-model="guess" lang="en" autocomplete="off" autocapitalize="none" spellcheck="false" maxlength="80">
        </label>
        <div class="actions">
          <button class="primary" type="submit" :disabled="!guess.trim()">核对</button>
          <button class="text-button" type="button" @click="reveal">查看答案</button>
        </div>
        <p v-if="fillMessage" class="muted" role="status">{{ fillMessage }}</p>
      </form>

      <div v-else class="form frequency-step">
        <div class="answer">
          <div class="actions">
            <strong lang="en" data-word-lookup>{{ current[0] === 'i' ? 'I' : current[0] }}</strong>
            <span v-if="entry[0]" class="muted">/{{ entry[0] }}/</span>
            <button class="text-button" type="button" @click="emit('play', current[0])">听发音</button>
          </div>
          <p data-word-lookup>{{ entry[1].slice(0, 2).join('；') }}</p>
          <p v-if="example" lang="en" data-word-lookup>{{ example[0] }}{{ example[1] }}{{ example[2] }}</p>
          <p v-if="fillMessage" class="muted" role="status">{{ fillMessage }}</p>
          <p v-if="audioMessage" class="muted" role="status">{{ audioMessage }}</p>
        </div>
        <form class="form" @submit.prevent="saveSentence">
          <p class="frequency-pattern"><strong>{{ pattern.label }}</strong><span class="muted">第 {{ groupPosition }} / {{ repeatCount }} 次练习</span></p>
          <p lang="en" class="muted" data-word-lookup>{{ pattern.example }}</p>
          <label>用目标词和本组句型造句
            <textarea v-model="sentence" lang="en" maxlength="500" rows="3" @input="composeMessage = ''"></textarea>
          </label>
          <div class="actions">
            <button class="primary" type="submit" :disabled="!sentence.trim()">保存造句</button>
            <span v-if="composeMessage" class="muted" role="status">{{ composeMessage }}</span>
          </div>
        </form>
      </div>

      <footer class="actions frequency-navigation">
        <button class="soft-button" type="button" :disabled="index === 0" @click="goTo(index - 1)">上一词</button>
        <button class="soft-button" type="button" :disabled="index + 1 === items.length" @click="goTo(index + 1)">下一词</button>
        <span v-if="storageMessage" class="muted" role="status">{{ storageMessage }}</span>
      </footer>
    </template>
  </section>
</template>

<style scoped>
.frequency-practice { max-width: 760px; }
.frequency-head { display: flex; justify-content: space-between; flex-wrap: wrap; gap: 12px; margin-bottom: 18px; }
.frequency-head h2 { font-size: 1.2rem; }
.rank-input { width: 5.5rem; }
.frequency-blank { white-space: nowrap; color: var(--blue); }
.frequency-step { max-width: 630px; }
.frequency-pattern { display: flex; gap: 8px; flex-wrap: wrap; align-items: baseline; }
.frequency-navigation { margin-top: 18px; }
</style>
