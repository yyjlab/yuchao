<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref } from 'vue'
import questData from './english-quests.json'
import { dictionaryEntry, loadWordDictionary, type Dictionary } from './word-dictionary'

defineProps<{ audioMessage: string }>()
const emit = defineEmits<{ listen: [source: string]; pronounce: [word: string]; changeTask: [] }>()

type Blank = { sentence: string; word: string; hint: string }
type Quest = {
  id: string
  title: string
  subtitle: string
  pattern: string
  completion: string
  tasks: {
    title: string
    speaker: string
    line: string
    question: string
    choices: { label: string; reply: string }[]
    answer: number
    blanks: Blank[]
    replyPrompt: string
    replyWord: string
    example: string
  }[]
}
type Step = 'route' | 'fill' | 'reply' | 'review' | 'done'
type Run = { task: number; blank: number; step: Step; missed: string[] }
type Save = { active: string; runs: Record<string, Run> }

const quests: Quest[] = questData
const audioFiles = import.meta.glob<string>('./quest-audio/*.mp3', { eager: true, query: '?url', import: 'default' })
const storageKey = 'yuchao-english-quests-v1'
const initialRun = (): Run => ({ task: 0, blank: 0, step: 'route', missed: [] })
const steps: Step[] = ['route', 'fill', 'reply', 'review', 'done']
const replyForms: Record<string, string[]> = {
  gate: ['gates'], line: ['lines'], leave: ['leaving', 'leaves', 'left'], window: ['windows'],
  salad: ['salads'], desk: ['desks'], room: ['rooms'],
}

function parseSave(raw: string | null): Save {
  const progress: Save = { active: quests[0].id, runs: Object.fromEntries(quests.map(quest => [quest.id, initialRun()])) }
  try {
    const saved: Partial<Save> | null = JSON.parse(raw ?? 'null')
    if (quests.some(quest => quest.id === saved?.active) && saved?.active) progress.active = saved.active
    for (const quest of quests) {
      const run = saved?.runs?.[quest.id]
      if (!run || !Number.isInteger(run.task) || !quest.tasks[run.task] || !steps.includes(run.step) || !Array.isArray(run.missed)) continue
      const words = new Set(quest.tasks.flatMap(task => task.blanks.map(blank => blank.word)))
      const missed = [...new Set(run.missed.filter(word => words.has(word)))]
      const limit = run.step === 'review' ? missed.length : quest.tasks[run.task].blanks.length
      if (Number.isInteger(run.blank) && run.blank >= 0 && run.blank < limit) {
        progress.runs[quest.id] = { task: run.task, blank: run.blank, step: run.step, missed }
      }
    }
  } catch {
    return progress
  }
  return progress
}

const storageMessage = ref('')
const save = ref(parseSave(null))
try {
  save.value = parseSave(localStorage.getItem(storageKey))
} catch {
  storageMessage.value = '此浏览器暂时无法读取闯关进度。'
}
const quest = computed(() => quests.find(item => item.id === save.value.active) ?? quests[0])
const run = computed(() => save.value.runs[quest.value.id])
let lastSavedRun = JSON.stringify(run.value)
const task = computed(() => quest.value.tasks[run.value.task])
const chapterWords = computed(() => quest.value.tasks.flatMap(item => item.blanks))
const review = computed(() => chapterWords.value.filter(blank => run.value.missed.includes(blank.word)))
const exerciseList = computed(() => run.value.step === 'review' ? review.value : task.value.blanks)
const blank = computed(() => exerciseList.value[run.value.blank])
const sentenceParts = computed(() => blank.value?.sentence.split('____'))
const completed = computed(() => Object.values(save.value.runs).filter(item => item.step === 'done').length)
const stageTitle = ref<HTMLHeadingElement>()
const guessInput = ref<HTMLInputElement>()
const selectedRoute = ref<number>()
const triedRoutes = ref<number[]>([])
const caption = ref(false)
const showHint = ref(false)
const showExample = ref(false)
const guess = ref('')
const reply = ref('')
const feedback = ref('')
const dictionary = ref<Dictionary>()
const clue = computed(() => dictionaryEntry(dictionary.value, blank.value?.word ?? ''))

function persist(updateRun = true) {
  try {
    const next = parseSave(localStorage.getItem(storageKey))
    next.active = quest.value.id
    const storedRun = JSON.stringify(next.runs[next.active])
    if (updateRun && storedRun !== lastSavedRun) {
      save.value = next
      lastSavedRun = storedRun
      resetControls()
      storageMessage.value = '已载入其他标签页更新的闯关进度。'
      focusStage()
      return false
    }
    if (updateRun) next.runs[next.active] = run.value
    localStorage.setItem(storageKey, JSON.stringify(next))
    save.value = next
    lastSavedRun = JSON.stringify(run.value)
    storageMessage.value = ''
  } catch {
    storageMessage.value = '此浏览器暂时无法保存闯关进度。'
  }
  return true
}

function resetControls() {
  selectedRoute.value = undefined
  triedRoutes.value = []
  caption.value = false
  showHint.value = false
  showExample.value = false
  guess.value = ''
  reply.value = ''
  feedback.value = ''
  emit('changeTask')
}

function focusStage() {
  void nextTick(() => stageTitle.value?.focus())
}

function openQuest(id: string) {
  if (quest.value.id !== id) {
    save.value.active = id
    lastSavedRun = JSON.stringify(run.value)
  }
  resetControls()
  persist(false)
  focusStage()
}

function replay() {
  save.value.runs[quest.value.id] = initialRun()
  resetControls()
  persist()
  focusStage()
}

function selectRoute(index: number) {
  selectedRoute.value = index
  if (index === task.value.answer) {
    feedback.value = ''
    run.value.step = 'fill'
    persist()
    focusStage()
  } else {
    triedRoutes.value.push(index)
    feedback.value = '走错了，听完提示再选一次。'
  }
}

function rememberWord() {
  if (run.value.step === 'fill' && !run.value.missed.includes(blank.value.word)) {
    run.value.missed.push(blank.value.word)
    return persist()
  }
  return true
}

async function revealWord() {
  showHint.value = true
  if (!rememberWord()) return
  try {
    dictionary.value ??= await loadWordDictionary()
  } catch {
    // The native Chinese clue and audio remain usable when the dictionary cannot load.
  }
}

function submitBlank() {
  if (guess.value.trim().toLowerCase() !== blank.value.word) {
    if (!rememberWord()) return
    feedback.value = '拼写还不对，可以看提示再试一次。'
    guessInput.value?.focus()
    return
  }
  guess.value = ''
  showHint.value = false
  feedback.value = ''
  emit('changeTask')
  if (run.value.blank + 1 < exerciseList.value.length) {
    run.value.blank++
    guessInput.value?.focus()
  } else {
    run.value.blank = 0
    run.value.step = run.value.step === 'review' ? 'done' : 'reply'
    focusStage()
  }
  persist()
}

function submitReply() {
  const word = task.value.replyWord
  const words = reply.value.toLowerCase().match(/[a-z]+/g) ?? []
  if (![word, ...(replyForms[word] ?? [])].some(form => words.some(token => token === form))) {
    feedback.value = '请在回复中用上 ' + word + '。'
    return
  }
  const pattern = quest.value.pattern
  const clauseStart = pattern === 'because' ? '(?!of\\b)' : ''
  const clause = new RegExp('\\b' + pattern + '\\s+' + clauseStart + '[a-z][a-z’\\x27-]*\\s+[a-z][a-z’\\x27-]*', 'i')
  if (!clause.test(reply.value)) {
    feedback.value = '请在 ' + pattern + ' 后面写出主语和动词。'
    return
  }
  resetControls()
  if (run.value.task + 1 < quest.value.tasks.length) {
    run.value.task++
    run.value.step = 'route'
  } else {
    run.value.step = review.value.length ? 'review' : 'done'
  }
  persist()
  focusStage()
}

function playClue() {
  emit('listen', audioFiles['./quest-audio/' + quest.value.id + '-' + (run.value.task + 1) + '.mp3'])
}

onUnmounted(() => emit('changeTask'))
</script>

<template>
  <section class="quests" aria-labelledby="quests-title">
    <header class="quest-heading">
      <h2 id="quests-title">英语闯关</h2>
      <p class="muted">通关 {{ completed }} / {{ quests.length }}</p>
    </header>

    <div class="quest-picker" role="group" aria-label="选择关卡">
      <button v-for="item in quests" :key="item.id" type="button" :aria-pressed="item.id === quest.id"
        :data-scene="item.id" @click="openQuest(item.id)">
        <strong>{{ item.title }}</strong>
        <span>{{ save.runs[item.id].step === 'done' ? '已通关' : item.subtitle }}</span>
      </button>
    </div>

    <article class="mission panel" :data-scene="quest.id">
      <ol class="mission-trail" aria-label="关内路线">
        <li v-for="(item, index) in quest.tasks" :key="item.title"
          :aria-current="run.step !== 'done' && index === run.task ? 'step' : undefined"
          :class="{ reached: index < run.task || run.step === 'done' || run.step === 'review' }">
          {{ item.title }}
        </li>
      </ol>

      <template v-if="run.step !== 'done' && run.step !== 'review'">
        <div class="mission-clue">
          <span class="clue-speaker">{{ task.speaker }}</span>
          <div class="actions">
            <button class="soft-button" type="button" @click="playClue">听线索</button>
            <button class="text-button" type="button" :aria-expanded="caption" aria-controls="mission-caption" @click="caption = !caption">
              {{ caption ? '隐藏字幕' : '看字幕' }}
            </button>
          </div>
          <p v-show="caption" id="mission-caption" lang="en" data-word-lookup>{{ task.line }}</p>
        </div>
      </template>

      <template v-if="run.step === 'route'">
        <h3 ref="stageTitle" tabindex="-1">{{ task.question }}</h3>
        <div class="route-map" role="group" aria-label="路线选项">
          <button v-for="(choice, index) in task.choices" :key="choice.label" type="button" lang="en"
            :disabled="triedRoutes.includes(index)" @click="selectRoute(index)">
            <span>{{ choice.label }}</span><span aria-hidden="true">→</span>
          </button>
        </div>
        <div v-if="selectedRoute !== undefined" class="answer route-result" role="status">
          <p>{{ feedback }}</p>
          <p lang="en" data-word-lookup>{{ task.choices[selectedRoute].reply }}</p>
        </div>
      </template>

      <template v-else-if="run.step === 'fill' || run.step === 'review'">
        <p v-if="run.step === 'fill'" class="arrival" lang="en" data-word-lookup>{{ task.choices[task.answer].reply }}</p>
        <h3 ref="stageTitle" tabindex="-1">{{ run.step === 'review' ? '重练刚才卡住的词' : '补全对话' }}</h3>
        <p class="muted">第 {{ run.blank + 1 }} / {{ exerciseList.length }} 格</p>
        <form class="form mission-form" @submit.prevent="submitBlank">
          <p class="question" lang="en" data-word-lookup>{{ sentenceParts?.[0] }}<mark>____</mark>{{ sentenceParts?.[1] }}</p>
          <label>填入英文 · {{ blank.hint }}
            <input ref="guessInput" v-model="guess" lang="en" autocomplete="off" autocapitalize="none" spellcheck="false" maxlength="60">
          </label>
          <div class="actions">
            <button class="primary" type="submit" :disabled="!guess.trim()">核对</button>
            <button v-if="!showHint" class="text-button" type="button" @click="revealWord">单词提示</button>
          </div>
          <div v-if="showHint" class="answer">
            <div class="actions">
              <strong lang="en" data-word-lookup>{{ blank.word }}</strong>
              <span v-if="clue?.[0]" class="muted">/{{ clue[0] }}/</span>
              <button class="text-button" type="button" @click="emit('pronounce', blank.word)">听发音</button>
            </div>
            <p>{{ blank.hint }}</p>
          </div>
        </form>
        <p v-if="feedback" class="muted" role="status">{{ feedback }}</p>
      </template>

      <template v-else-if="run.step === 'reply'">
        <h3 ref="stageTitle" tabindex="-1">给同伴回一句</h3>
        <p>{{ task.replyPrompt }}</p>
        <form class="form mission-form" @submit.prevent="submitReply">
          <label>用 {{ task.replyWord }} 和 {{ quest.pattern }} 造句
            <textarea v-model="reply" lang="en" rows="3" maxlength="500" />
          </label>
          <p v-if="showExample" class="answer" lang="en" data-word-lookup>{{ task.example }}</p>
          <div class="actions">
            <button class="primary" type="submit" :disabled="!reply.trim()">发送回复</button>
            <button v-if="!showExample" class="text-button" type="button" @click="showExample = true">句型示例</button>
          </div>
        </form>
        <p v-if="feedback" class="muted" role="status">{{ feedback }}</p>
      </template>

      <template v-else>
        <h3 ref="stageTitle" tabindex="-1">通关完成</h3>
        <p>{{ quest.completion }}</p>
        <div class="actions">
          <button class="soft-button" type="button" @click="replay">再玩一遍</button>
        </div>
      </template>
      <p v-if="audioMessage" class="muted" role="status">{{ audioMessage }}</p>
      <p v-if="storageMessage" class="muted" role="status">{{ storageMessage }}</p>
    </article>
  </section>
</template>

<style scoped>
.quests { max-width: 860px; }
.quest-heading { display: flex; justify-content: space-between; align-items: center; gap: 12px; margin-bottom: 12px; }
.quest-heading h2 { font-size: 1.2rem; }
.quest-picker { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; margin-bottom: 14px; }
[data-scene] { --quest-color: #234caf; --quest-tint: #eef4ff; }
[data-scene="restaurant"] { --quest-color: #835219; --quest-tint: #fff5e7; }
[data-scene="hotel"] { --quest-color: #1a6757; --quest-tint: #e8f6f0; }
.quest-picker button { display: grid; gap: 4px; text-align: left; padding: 13px; color: var(--quest-color); background: #fff; border: 1px solid var(--border); }
.quest-picker button[aria-pressed="true"] { background: var(--quest-tint); border-color: var(--quest-color); }
.quest-picker span { font-size: .82rem; color: var(--muted); }
.mission { display: grid; gap: 12px; border-top: 4px solid var(--quest-color); }
.mission h3:focus { outline: none; }
.mission-trail { display: flex; align-items: center; flex-wrap: wrap; gap: 6px 14px; list-style: none; padding: 0; margin: 0; }
.mission-trail li { color: var(--muted); font-size: .84rem; }
.mission-trail li[aria-current] { color: var(--quest-color); font-weight: 800; text-decoration: underline; text-underline-offset: 4px; }
.mission-trail .reached { color: var(--quest-color); }
.mission-trail .reached::before { content: '✓ '; }
.mission-clue { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 12px; padding: 10px 12px; background: var(--quest-tint); border-radius: 10px; }
.mission-clue p { flex: 1 0 100%; }
.clue-speaker { font-weight: 750; color: var(--quest-color); }
.route-map { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; }
.route-map button { display: flex; justify-content: space-between; align-items: center; gap: 8px; text-align: left; min-height: 52px; padding: 9px 12px; border: 1px solid var(--border); background: white; color: var(--quest-color); }
.route-map button:hover:not(:disabled) { border-color: var(--quest-color); background: var(--quest-tint); }
.route-result { padding: 7px 12px; }
.arrival { color: var(--quest-color); }
.mission-form { max-width: 620px; }
.mission-form mark { background: var(--quest-tint); color: var(--quest-color); border-radius: 3px; }
@media (max-width: 620px) {
  .quest-picker, .route-map { grid-template-columns: 1fr; }
  .quest-picker button { display: flex; align-items: baseline; flex-wrap: wrap; gap: 4px 12px; }
}
</style>
