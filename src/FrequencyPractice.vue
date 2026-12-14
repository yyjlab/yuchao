<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import courseUrl from './frequency-course.json?url'
import levelsUrl from './frequency-levels.json?url'
import { dictionaryEntry, loadWordDictionary, type Dictionary } from './word-dictionary'

defineProps<{ audioMessage: string }>()
const emit = defineEmits<{ play: [word: string]; changeWord: [] }>()

type SentenceParts = [before: string, surface: string, after: string]
type Example = [...SentenceParts, sourceId: number]
type Item = [word: string, example: Example | null, inflections?: string[]]
type Progress = { word: string; sentences: Record<string, string> }
type StarterExample = { parts: SentenceParts; meaning: string; translation: string }
const progressKey = 'yuchao-frequency-progress-v1'
const repeatCount = 6
const bands = [
  {
    id: 'starter', label: '入门', summary: '日常词和短句',
    patterns: [
      { label: '用 I 开头 · 说一件事', example: 'I drink water.', translation: '我喝水。', cue: /^\s*i\s+[a-z]/i },
      { label: 'can ＋ 动词 · 说能做什么', example: 'I can read this book.', translation: '我能读这本书。', cue: /\bcan\s+[a-z]/i },
      { label: 'like · 表达喜好', example: 'I like this room.', translation: '我喜欢这个房间。', cue: /\blikes?\s+[a-z]/i },
    ],
  },
  {
    id: 'basic', label: '基础', summary: '连接句子，说明原因',
    patterns: [
      { label: 'and · 连接两件事', example: 'I went home and made dinner.', translation: '我回到家，做了晚饭。', cue: /\band\s+[a-z]/i },
      { label: 'because ＋ 从句 · 说明原因', example: 'I stayed home because it rained.', translation: '因为下雨，我待在家里。', cue: /\bbecause\s+(?!of\b)[a-z]/i },
      { label: 'when ＋ 从句 · 说明时间', example: 'I make tea when I get home.', translation: '我到家时会泡茶。', cue: /\bwhen\s+[a-z]/i },
    ],
  },
  {
    id: 'intermediate', label: '进阶', summary: '表达条件和观点',
    patterns: [
      { label: 'if ＋ 从句 · 表达条件', example: 'If it rains, we will stay indoors.', translation: '如果下雨，我们就待在室内。', cue: /\bif\s+[a-z]/i },
      { label: 'before ＋ 从句 · 表达先后', example: 'I read the instructions before I started.', translation: '我开始前看了说明。', cue: /\bbefore\s+[a-z]/i },
      { label: 'I think that ＋ 从句 · 表达观点', example: 'I think that daily practice helps.', translation: '我觉得每天练习有帮助。', cue: /\bi\s+think\s+that\s+[a-z]/i },
    ],
  },
  {
    id: 'advanced', label: '提升', summary: '表达转折和目的',
    patterns: [
      { label: 'although ＋ 从句 · 表达让步', example: 'Although it was late, we kept working.', translation: '虽然很晚了，我们还在继续工作。', cue: /\balthough\s+[a-z]/i },
      { label: 'so that ＋ 从句 · 表达目的', example: 'She spoke slowly so that everyone could follow.', translation: '她说得很慢，好让所有人都能听懂。', cue: /\bso\s+that\s+[a-z]/i },
      { label: 'while ＋ 从句 · 对比两件事', example: 'Some people work best alone, while others prefer a team.', translation: '有些人独自工作效率最高，也有人更喜欢团队合作。', cue: /\bwhile\s+[a-z]/i },
    ],
  },
] as const
type Band = (typeof bands)[number] & { start: number; end: number }
type LevelData = { bands: Record<Band['id'], string[]>; examples: Partial<Record<string, StarterExample>> }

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
const courseBands = shallowRef<Band[]>([])
const starterExamples = shallowRef<LevelData['examples']>({})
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
const starterExample = computed(() => starterExamples.value[current.value?.[0] ?? ''])
const example = computed(() => starterExample.value?.parts ?? current.value?.[1])
const activeBand = computed(() => courseBands.value.find(band => index.value >= band.start && index.value < band.end))
const bandOffset = computed(() => index.value - (activeBand.value?.start ?? 0))
const groupIndex = computed(() => Math.floor(bandOffset.value / repeatCount))
const groupPosition = computed(() => bandOffset.value % repeatCount + 1)
const groupSize = computed(() => {
  const band = activeBand.value
  return band ? Math.min(repeatCount, band.end - band.start - groupIndex.value * repeatCount) : repeatCount
})
const pattern = computed(() => {
  const patterns = activeBand.value?.patterns ?? bands[0].patterns
  return patterns[groupIndex.value % patterns.length]
})
const completed = computed(() => items.value.filter(([word]) => Object.hasOwn(progress.value.sentences, word)).length)
const clue = computed(() => {
  if (starterExample.value) return starterExample.value.meaning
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
  revealed.value = (!starterExamples.value[word] && source === null) || Boolean(sentence.value)
  guess.value = ''
  fillMessage.value = ''
  composeMessage.value = ''
}

function goToBand(band: Band) {
  if (activeBand.value?.id === band.id) return
  const next = items.value.slice(band.start, band.end).findIndex(([word]) => !Object.hasOwn(progress.value.sentences, word))
  goTo(band.start + Math.max(next, 0))
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [response, levelResponse, words] = await Promise.all([fetch(courseUrl), fetch(levelsUrl), loadWordDictionary()])
    if (!response.ok || !levelResponse.ok) throw new Error('Course unavailable')
    const course = (await response.json() as { items: Item[] }).items
    if (course.length !== 3500) throw new Error('Incomplete course')
    const levelData = await levelResponse.json() as LevelData
    const remaining = new Map(course.map(item => [item[0], item]))
    const ordered: Item[] = []
    const grouped = bands.map(band => {
      const start = ordered.length
      for (const word of levelData.bands[band.id]) {
        const item = remaining.get(word)
        if (!item) throw new Error('Unexpected word in course level')
        ordered.push(item)
        remaining.delete(word)
      }
      if (start === ordered.length) throw new Error('Empty course level')
      return { ...band, start, end: ordered.length }
    })
    if (ordered.length !== course.length) throw new Error('Incomplete course levels')
    items.value = ordered
    starterExamples.value = levelData.examples
    courseBands.value = grouped
    dictionary.value = words
    goTo(Math.max(0, ordered.findIndex(([word]) => word === progress.value.word)), false)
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
    <template v-else-if="current && entry && activeBand">
      <div class="frequency-levels" role="group" aria-label="练习难度">
        <button v-for="band in courseBands" :key="band.id" type="button"
          :aria-pressed="band.id === activeBand.id" @click="goToBand(band)">
          <strong>{{ band.label }}</strong>
          <span>{{ band.summary }}</span>
        </button>
      </div>
      <p class="muted level-position">{{ activeBand.label }} · 第 {{ bandOffset + 1 }} / {{ activeBand.end - activeBand.start }} 词</p>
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
          <p data-word-lookup>{{ starterExample?.meaning ?? entry[1].slice(0, 2).join('；') }}</p>
          <p v-if="example" lang="en" data-word-lookup>{{ example[0] }}{{ example[1] }}{{ example[2] }}</p>
          <p v-if="starterExample" class="muted">{{ starterExample.translation }}</p>
          <p v-if="fillMessage" class="muted" role="status">{{ fillMessage }}</p>
          <p v-if="audioMessage" class="muted" role="status">{{ audioMessage }}</p>
        </div>
        <form class="form" @submit.prevent="saveSentence">
          <p class="frequency-pattern"><strong>{{ pattern.label }}</strong><span class="muted">第 {{ groupPosition }} / {{ groupSize }} 次练习</span></p>
          <div class="muted frequency-model">
            <p lang="en" data-word-lookup>{{ pattern.example }}</p>
            <p>{{ pattern.translation }}</p>
          </div>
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
        <a class="muted frequency-source" href="https://www.cefr-j.org/download.html" target="_blank" rel="noopener noreferrer">分级参考 CEFR-J</a>
        <span v-if="storageMessage" class="muted" role="status">{{ storageMessage }}</span>
      </footer>
    </template>
  </section>
</template>

<style scoped>
.frequency-practice { max-width: 56rem; margin-inline: auto; }
.frequency-head { display: flex; justify-content: space-between; flex-wrap: wrap; gap: 12px; margin-bottom: 18px; }
.frequency-head h2 { font-size: clamp(1.25rem, 3vw, 1.6rem); letter-spacing: -.025em; }
.rank-input { width: 5.5rem; }
.frequency-levels { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; }
.frequency-levels button { display: grid; gap: 4px; min-height: 58px; padding: 8px 12px; text-align: start; color: var(--ink); background: var(--surface); border: 1px solid var(--control-border); }
.frequency-levels button[aria-pressed="false"]:hover { background: var(--surface-soft); }
.frequency-levels button[aria-pressed="true"] { border-color: var(--accent); background: var(--accent-tint); color: var(--accent); }
.frequency-levels span, .frequency-source { font-size: .82rem; color: var(--muted); }
.level-position { margin: 12px 0 16px; }
.frequency-blank { white-space: nowrap; color: var(--accent); }
.frequency-step { max-width: 42rem; }
.frequency-pattern { display: flex; gap: 8px; flex-wrap: wrap; align-items: baseline; }
.frequency-model { display: grid; gap: 2px; }
.frequency-navigation { margin-top: 20px; }
@media (max-width: 540px) {
  .frequency-levels { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
</style>
