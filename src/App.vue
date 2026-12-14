<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, onMounted, onUnmounted, ref } from 'vue'

import TrainingPractice from './TrainingPractice.vue'
import FrequencyPractice from './FrequencyPractice.vue'
import WordLookup from './WordLookup.vue'
import { playFrequencyAudio } from './frequency-audio'
import { drills, type Drill } from './training'
import studyDesk from './study-desk.jpg'

const EnglishQuests = defineAsyncComponent(() => import('./EnglishQuests.vue'))
const wordAudio = import.meta.glob<string>('./pronunciation/*.wav', { eager: true, query: '?url', import: 'default' })

const categories = {
  listening: '听力', reading: '阅读', writing: '写作', speaking: '口语',
  vocabulary: '词汇', devops: '运维英语',
} as const
type Category = keyof typeof categories
type View = 'today' | 'library' | 'review' | 'notes' | 'settings'
type Result = 'pass' | 'retry'
type CardInput = { prompt: string; answer: string; category: Category; reason: string; source: string; audioText?: string }
type Card = CardInput & { id: number; stage: number; dueAt: string; createdAt: string; archived?: boolean; exerciseKey?: string }
type Sample = CardInput & { key: string; title: string; drill?: Drill; goalWords?: number }
type Activity = { day: string; reviews: number; recalled: number }
type Dashboard = { cards: Card[]; reviewedToday: number; now: string; activity?: Activity[] }
type Review = { id: number; result: Result; attempt: string; explanation: string; reviewedAt: string }
type BackupPreview = { version: number; exportedAt: string; cards: number; reviews: number }

const nav: { id: View; label: string; icon: string }[] = [
  { id: 'today', label: '今日练习', icon: '⌂' },
  { id: 'library', label: '练习库', icon: '◇' },
  { id: 'review', label: '待复习', icon: '↻' },
  { id: 'notes', label: '错题记录', icon: '▤' },
  { id: 'settings', label: '学习与数据', icon: '◉' },
]
const hints = ['单词不认识','认识但没听出来','拼写错误','语法或表达','理解偏差']
const blank = (): CardInput => ({ prompt: '', answer: '', category: 'listening', reason: '', source: '' })
const view = ref<View>('today')
const data = ref<Dashboard>({ cards: [], reviewedToday: 0, now: new Date().toISOString() })
const samples = ref<Sample[]>([])
const samplesError = ref('')
const samplesLoading = ref(false)
const samplesReady = ref(false)
const ready = ref(false)
const loading = ref(false)
const error = ref('')
const feedback = ref('')
const busy = ref(false)
const dialog = ref<HTMLDialogElement | null>(null)
const mainContent = ref<HTMLElement | null>(null)
const importFile = ref<HTMLInputElement | null>(null)
const pendingRestore = ref<{ file: File; preview: BackupPreview } | null>(null)
const mode = ref<'add' | 'practice' | 'history' | null>(null)
const chosen = ref<Card | Sample | null>(null)
const editId = ref<number | null>(null)
const form = ref<CardInput>(blank())
const hint = ref('')
const attempt = ref('')
const explanation = ref('')
const revealed = ref(false)
const audioMessage = ref('')
const lookupAudioMessage = ref('')
const courseAudioMessage = ref('')
let wordPlayer: HTMLAudioElement | undefined
let frequencyPlayback: AbortController | undefined
const history = ref<Review[]>([])
const historyLoading = ref(false)
const dialogError = ref('')
const categoryFilter = ref<Category | 'all'>('all')
const notebookFilter = ref('')
const showArchived = ref(false)
const libraryTab = ref<Drill | 'general' | 'frequency' | 'quests'>('spelling')
const freePractice = ref(false)
const visibleSamples = computed(() => samples.value.filter(item => (item.drill ?? 'general') === libraryTab.value))
const chosenSample = computed(() => {
  const selected = chosen.value
  if (!selected) return
  if ('key' in selected) return selected
  return samples.value.find(item => item.key === selected.exerciseKey)
})

const active = computed(() => data.value.cards.filter(c => !c.archived))
const due = computed(() => active.value.filter(c => c.dueAt <= data.value.now))
const queued = computed(() => active.value.filter(c => c.dueAt > data.value.now))
const filtered = computed(() => {
  const term = notebookFilter.value.trim().toLowerCase()
  return data.value.cards.filter(card =>
    Boolean(card.archived) === showArchived.value &&
    (categoryFilter.value === 'all' || card.category === categoryFilter.value) &&
    (!term || [card.prompt, card.reason].some(value => value.toLowerCase().includes(term))))
})
const sampleCards = computed(() => new Map(data.value.cards.filter(card => card.exerciseKey).map(card => [card.exerciseKey, card])))
const localDay = (value: string | number) => new Date(new Date(value).getTime() + 8 * 3600000).toISOString().slice(0, 10)
const todayPlan = computed(() => drills.map(drill => {
  const pool = samples.value.filter(item => item.drill === drill.id)
  const unseen = pool.filter(item => !sampleCards.value.has(item.key))
  const done = pool.filter(item => {
    const card = sampleCards.value.get(item.key)
    return card && localDay(card.createdAt) === localDay(data.value.now)
  }).length
  const target = Math.min(drill.goal, done + unseen.length)
  return { ...drill, done: Math.min(done, target), target, next: done < target ? unseen[0] : undefined }
}))
const suggested = computed(() => due.value[0] ?? todayPlan.value.find(task => task.next)?.next)
const activity = computed(() => data.value.activity ?? [])
const activityTotal = computed(() => activity.value.reduce((total, day) => total + day.reviews, 0))
const maxReviews = computed(() => Math.max(1, ...activity.value.map(day => day.reviews)))
const activityRate = computed(() => activityTotal.value
  ? Math.round(100 * activity.value.reduce((total, day) => total + day.recalled, 0) / activityTotal.value)
  : null)
const formatter = new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Shanghai', month: 'long', day: 'numeric' })
const today = computed(() => new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Shanghai', month: 'long', day: 'numeric', weekday: 'long' }).format(new Date(data.value.now)))
const prettyDate = (value: string) => formatter.format(new Date(value))
const backupDate = new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Shanghai', dateStyle: 'medium', timeStyle: 'short' })

async function request<T>(path: string, options?: RequestInit): Promise<T> {
  let response: Response
  try { response = await fetch(path, options) }
  catch { throw new Error('暂时无法连接服务，请确认 yuchao 后端正在运行。') }
  if (!response.ok) {
    const json = await response.json().catch(() => null)
    throw new Error(json?.error || '请求失败（' + response.status + '）')
  }
  return response.json() as Promise<T>
}
const post = (payload: unknown, method = 'POST'): RequestInit => ({
  method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload),
})
const message = (cause: unknown) => cause instanceof Error ? cause.message : '操作失败，请再试一次。'
let dashboardRequest = 0
async function load() {
  const id = ++dashboardRequest
  loading.value = true
  error.value = ''
  try {
    const dashboard = await request<Dashboard>('/api/cards')
    if (id === dashboardRequest) {
      data.value = dashboard
      ready.value = true
    }
  } catch (cause) {
    if (id === dashboardRequest) error.value = message(cause)
  } finally {
    if (id === dashboardRequest) loading.value = false
  }
}
async function loadSamples() {
  if (samplesLoading.value) return
  samplesLoading.value = true
  samplesError.value = ''
  try {
    samples.value = await request<Sample[]>('/api/samples')
    samplesReady.value = true
  }
  catch (cause) { samplesError.value = message(cause) }
  finally { samplesLoading.value = false }
}
let dayTimer: number | undefined
function refreshIfNewDay() {
  if (!loading.value && localDay(Date.now()) !== localDay(data.value.now)) void load()
}
onMounted(() => {
  void load()
  void loadSamples()
  window.speechSynthesis?.getVoices()
  window.addEventListener('focus', refreshIfNewDay)
  dayTimer = window.setInterval(refreshIfNewDay, 60000)
})
onUnmounted(() => {
  window.removeEventListener('focus', refreshIfNewDay)
  window.clearInterval(dayTimer)
  stopSound()
})

function pickView(next: View) {
  const changed = view.value !== next
  view.value = next
  feedback.value = ''
  if (next !== 'settings' && !loading.value) void load()
  if (next === 'library' && !samplesReady.value) void loadSamples()
  if (changed) {
    void nextTick(() => {
      mainContent.value?.focus({ preventScroll: true })
      window.scrollTo(0, 0)
    })
  }
}
function openPracticeTrack(tab: 'frequency' | 'quests') {
  libraryTab.value = tab
  pickView('library')
}
async function openDialog(next: 'add' | 'practice' | 'history') {
  dialogError.value = ''
  mode.value = next
  await nextTick()
  dialog.value?.showModal()
}
function openAdd(card?: Card) {
  editId.value = card?.id ?? null
  form.value = card ? {
    prompt: card.prompt, answer: card.answer, category: card.category,
    reason: card.reason, source: card.source, audioText: card.audioText,
  } : blank()
  hint.value = ''
  void openDialog('add')
}
function start(card?: Card | Sample, free = false) {
  if (!ready.value) return
  if (!card) { pickView('library'); return }
  chosen.value = card
  freePractice.value = free
  attempt.value = ''
  explanation.value = ''
  revealed.value = false
  audioMessage.value = ''
  if ('id' in card && card.exerciseKey && !samplesReady.value) void loadSamples()
  void openDialog('practice')
}
function openSample(sample: Sample) {
  const card = sampleCards.value.get(sample.key)
  if (card?.archived) return
  const early = Boolean(card && card.dueAt > data.value.now)
  if (early && !sample.drill) return
  start(card ?? sample, early)
}
function stopSound() {
  const audio = wordPlayer
  wordPlayer = undefined
  audio?.pause()
  frequencyPlayback?.abort()
  frequencyPlayback = undefined
  window.speechSynthesis?.cancel()
}
function playAudioFile(source: string, status: typeof audioMessage, failure: string) {
  const audio = new Audio(source)
  wordPlayer = audio
  const onError = () => {
    if (wordPlayer === audio) status.value = failure
  }
  audio.addEventListener('error', onError, { once: true })
  void audio.play().catch(onError)
}
function makeSound(value: string, status = audioMessage, useFrequencyAudio = false) {
  stopSound()
  status.value = ''
  const source = wordAudio['./pronunciation/' + value.trim().toLowerCase() + '.wav']
  if (source) {
    playAudioFile(source, status, '单词音频暂时无法播放，请重试。')
    return
  }
  if (useFrequencyAudio) {
    const playback = new AbortController()
    frequencyPlayback = playback
    status.value = '正在加载发音…'
    void playFrequencyAudio(value, playback.signal).catch(() => false).then(played => {
      if (playback.signal.aborted) return
      status.value = ''
      if (!played) speakWithDevice(value, status)
    })
    return
  }
  speakWithDevice(value, status)
}
function speakWithDevice(value: string, status: typeof audioMessage) {
  const synth = window.speechSynthesis
  const voices = synth?.getVoices().filter(voice => voice.localService && /^en(?:-|$)/i.test(voice.lang))
  const voice = voices?.find(item => item.lang.toLowerCase() === 'en-gb') ?? voices?.[0]
  if (!synth || !voice) {
    status.value = '当前浏览器未找到本机英语语音。可以稍后再试，或安装系统英文语音包。'
    return
  }
  const phrase = new SpeechSynthesisUtterance(value)
  phrase.voice = voice
  phrase.lang = voice.lang
  phrase.rate = 0.9
  phrase.onerror = event => {
    if (!['canceled', 'interrupted'].includes(event.error)) status.value = '音频播放失败，请重试。'
  }
  synth.speak(phrase)
}
function playLookupWord(word: string) {
  makeSound(word, lookupAudioMessage, true)
}
function playCourseWord(word: string) {
  makeSound(word, courseAudioMessage, true)
}
function clearCourseAudio() {
  stopSound()
  courseAudioMessage.value = ''
}
function playQuestLine(source: string) {
  clearCourseAudio()
  playAudioFile(source, courseAudioMessage, '线索音频暂时无法播放，可以查看字幕。')
}
function closeDialog() {
  if (busy.value) return
  stopSound()
  dialog.value?.close()
  mode.value = null
}
async function addCard() {
  busy.value = true
  dialogError.value = ''
  try {
    const reason = [hint.value, form.value.reason.trim()].filter(Boolean).join(' · ')
    const input = { ...form.value, reason }
    const id = editId.value
    await request(id ? '/api/cards/' + id : '/api/cards', post(input, id ? 'PUT' : 'POST'))
    busy.value = false
    closeDialog()
    await load()
    feedback.value = id ? '修改已保存。' : '已保存。可以在「待复习」里重做。'
  } catch (cause) { dialogError.value = message(cause) }
  finally { busy.value = false }
}
async function saveReview(result: Result) {
  if (!chosen.value || !revealed.value || freePractice.value || busy.value) return
  busy.value = true
  dialogError.value = ''
  try {
    const target = chosen.value
    const url = 'key' in target ? '/api/samples/' + target.key + '/review' : '/api/cards/' + target.id + '/review'
    const saved = await request<{ dueAt: string }>(url, post({
      result, attempt: attempt.value, explanation: explanation.value,
    }))
    busy.value = false
    closeDialog()
    await load()
    feedback.value = '已记录。下次复习：' + prettyDate(saved.dueAt) + '。'
  } catch (cause) { dialogError.value = message(cause) }
  finally { busy.value = false }
}
async function setArchived(card: Card) {
  busy.value = true
  try {
    await request('/api/cards/' + card.id + '/archive', post({ archived: !card.archived }, 'PUT'))
    await load()
    feedback.value = card.archived ? '已恢复到错题记录。' : '已归档，可以在「已归档」中恢复。'
  } catch (cause) { feedback.value = message(cause) }
  finally { busy.value = false }
}
async function showHistory(card: Card) {
  chosen.value = card
  history.value = []
  historyLoading.value = true
  await openDialog('history')
  try {
    const result = await request<Review[]>('/api/cards/' + card.id + '/history')
    if (mode.value === 'history' && chosen.value === card) history.value = result
  } catch (cause) {
    if (mode.value === 'history' && chosen.value === card) dialogError.value = message(cause)
  } finally {
    if (mode.value === 'history' && chosen.value === card) historyLoading.value = false
  }
}
async function exportBackup() {
  feedback.value = ''
  busy.value = true
  try {
    const response = await fetch('/api/backup')
    if (!response.ok) {
      const json = await response.json().catch(() => null)
      throw new Error(json?.error || '备份导出失败')
    }
    const raw = await response.blob()
    const link = document.createElement('a')
    link.href = URL.createObjectURL(raw)
    const disposition = response.headers.get('Content-Disposition')
    link.download = disposition?.match(/filename=(yuchao-\d{4}-\d{2}-\d{2}\.json)$/)?.[1] ?? 'yuchao.json'
    document.body.append(link); link.click(); link.remove()
    window.setTimeout(() => URL.revokeObjectURL(link.href), 1000)
    feedback.value = '已生成备份，请把下载的文件保存到集群之外。'
  } catch (cause) { feedback.value = message(cause) }
  finally { busy.value = false }
}
const backupPayload = (file: File): RequestInit => ({
  method: 'POST', headers: { 'Content-Type': 'application/json' }, body: file,
})

async function previewBackup(event: Event) {
  const field = event.currentTarget as HTMLInputElement
  const file = field.files?.[0]
  field.value = ''
  if (!file) return
  pendingRestore.value = null
  if (file.size > 16 * 1024 * 1024) { feedback.value = '备份不能超过 16 MiB。'; return }
  busy.value = true
  feedback.value = '正在核对备份…'
  try {
    const preview = await request<BackupPreview>('/api/restore/preview', backupPayload(file))
    pendingRestore.value = { file, preview }
    feedback.value = ''
  } catch (cause) { feedback.value = message(cause) }
  finally { busy.value = false }
}

async function restoreBackup() {
  const selected = pendingRestore.value
  if (!selected || busy.value || data.value.cards.length) return
  busy.value = true
  feedback.value = '正在恢复备份…'
  try {
    const result = await request<{ cards: number; reviews: number }>('/api/restore', backupPayload(selected.file))
    pendingRestore.value = null
    await load()
    feedback.value = '恢复完成：' + result.cards + ' 条错题，' + result.reviews + ' 条复习记录。'
  } catch (cause) { feedback.value = message(cause) }
  finally { busy.value = false }
}
</script>

<template>
  <a class="skip-link" href="#main-content">跳到主要内容</a>
  <div class="shell">
    <aside class="sidebar">
      <button class="brand" type="button" @click="pickView('today')" aria-label="yuchao 首页">
        <span class="brand-mark" aria-hidden="true">y</span>
        <span><strong>yuchao</strong><small>英语练习台</small></span>
      </button>
      <nav class="nav" aria-label="主导航">
        <button v-for="item in nav" :key="item.id" type="button" :class="{ selected: view === item.id }"
          :aria-current="view === item.id ? 'page' : undefined" @click="pickView(item.id)">
          <span class="nav-icon" aria-hidden="true">{{ item.icon }}</span>
          <span class="nav-label">{{ item.label }}</span><span v-if="item.id === 'review' && due.length" class="nav-count">{{ due.length }}</span>
        </button>
      </nav>
      <a class="resource" href="https://www.chinaielts.org/prepare" target="_blank" rel="noopener noreferrer">
        雅思官方备考 <span aria-hidden="true">↗</span>
      </a>
    </aside>

    <div class="workspace">
      <header v-if="view === 'today'" class="topbar">
        <span class="view-label">今日练习</span>
        <time class="date" :datetime="localDay(data.now)">{{ today }}</time>
      </header>
      <main id="main-content" ref="mainContent" tabindex="-1">
        <div v-if="error" class="alert" role="alert">
          {{ error }} <button class="text-button" :disabled="loading" @click="load">重新连接</button>
        </div>
        <p v-if="feedback" class="toast" role="status">{{ feedback }}</p>

        <template v-if="view === 'today'">
          <section class="hero" aria-labelledby="today-title">
            <img class="hero-visual" :src="studyDesk" width="1280" height="720" alt="" decoding="async" fetchpriority="high">
            <div class="hero-content">
              <h1 id="today-title">今天，练一点英语。</h1>
              <p v-if="due.length">还有 {{ due.length }} 道到期的错题可以重做。</p>
              <p v-else-if="suggested && 'title' in suggested">今日推荐 · {{ suggested.title }}</p>
              <div class="actions">
                <button class="primary" :disabled="!ready" @click="start(suggested)">{{ due.length ? '开始复习' : suggested ? '开始今日任务' : '打开练习库' }}</button>
                <button class="secondary" :disabled="!ready" @click="openAdd()">记一条错题</button>
              </div>
            </div>
          </section>

          <section class="stats" aria-label="学习概况">
            <article><span>今日待复习</span><strong>{{ due.length }}</strong></article>
            <article><span>今日已复习</span><strong>{{ data.reviewedToday }}</strong></article>
            <article><span>复习中的题</span><strong>{{ active.length }}</strong></article>
          </section>

          <div class="today-grid">
            <section class="panel">
              <header class="panel-head"><h2>今日任务</h2><button class="text-button" @click="pickView('review')">查看待复习</button></header>
              <div class="daily-task">
                <span class="task-icon" aria-hidden="true">{{ ready && !due.length ? '✓' : '↻' }}</span>
                <div><strong>复习到期题目</strong><p>{{ !ready ? '等待学习记录加载' : due.length ? '还剩 ' + due.length + ' 题，从最早到期的开始。' : '今天没有待复习的题了。' }}</p></div>
                <button v-if="due.length" class="soft-button" @click="start(due[0])">开始复习</button>
              </div>
              <p v-if="samplesError" class="alert" role="alert">{{ samplesError }} <button class="text-button" @click="loadSamples">重试</button></p>
              <div v-for="task in todayPlan" :key="task.id" class="daily-task">
                <span class="task-icon" aria-hidden="true">{{ task.target && task.done === task.target ? '✓' : '◇' }}</span>
                <div><strong>{{ task.task }}<small v-if="ready && task.target" class="task-progress">{{ task.done }} / {{ task.target }} {{ task.unit }}</small></strong>
                  <p>{{ !ready || !samples.length ? '等待读取题目' : task.next ? task.next.title : task.target ? '今天已完成' : '这一组新题已学完，可以去练习库重练。' }}</p></div>
                <button v-if="task.next" class="soft-button" :disabled="!ready" @click="openSample(task.next)">开始</button>
              </div>
            </section>
            <section class="panel practice-tracks">
              <header class="panel-head"><h2>专项练习</h2></header>
              <button class="practice-track" type="button" @click="openPracticeTrack('frequency')">
                <span class="track-icon" aria-hidden="true">Aa</span>
                <span><strong>3500 高频词</strong><small>从入门到提升，练词和造句</small></span>
                <span class="track-arrow" aria-hidden="true">›</span>
              </button>
              <button class="practice-track" type="button" @click="openPracticeTrack('quests')">
                <span class="track-icon" aria-hidden="true">◇</span>
                <span><strong>英语闯关</strong><small>机场、餐厅和酒店对话</small></span>
                <span class="track-arrow" aria-hidden="true">›</span>
              </button>
              <button class="text-button" @click="pickView('settings')">了解学习方法</button>
            </section>
          </div>
          <section class="panel spaced">
            <header class="panel-head"><h2>近 7 天练习</h2><span class="date">{{ activityTotal }} 次复习</span></header>
            <ul v-if="activity.length" class="activity-chart" aria-label="最近七天每日复习次数">
              <li v-for="day in activity" :key="day.day">
                <strong>{{ day.reviews }}<span class="visually-hidden"> 次</span></strong>
                <div class="bar-track" aria-hidden="true"><div class="activity-bar" :style="{ height: Math.max(3, day.reviews * 100 / maxReviews) + '%' }"></div></div>
                <time :datetime="day.day">{{ day.day.slice(5).replace('-', '/') }}</time>
              </li>
            </ul>
            <p class="muted">{{ activityRate === null ? '做完第一道题后，这里会显示进度。' : '这段时间自评想起率 ' + activityRate + '%。' }}</p>
          </section>
        </template>

        <template v-else-if="view === 'library'">
          <section class="page-head"><h1>练习库</h1></section>
          <p v-if="samplesError" class="alert" role="alert">{{ samplesError }} <button class="text-button" @click="loadSamples">重新加载</button></p>
          <div class="drill-tabs" role="group" aria-label="选择训练方式">
            <button v-for="tab in drills" :key="tab.id" type="button" :aria-pressed="libraryTab === tab.id" @click="libraryTab = tab.id">{{ tab.label }}</button>
            <button type="button" :aria-pressed="libraryTab === 'general'" @click="libraryTab = 'general'">综合练习</button>
            <button type="button" :aria-pressed="libraryTab === 'frequency'" @click="libraryTab = 'frequency'">3500 高频词</button>
            <button type="button" :aria-pressed="libraryTab === 'quests'" @click="libraryTab = 'quests'">英语闯关</button>
          </div>
          <FrequencyPractice v-if="libraryTab === 'frequency'" :audio-message="courseAudioMessage"
            @play="playCourseWord" @change-word="clearCourseAudio" />
          <EnglishQuests v-else-if="libraryTab === 'quests'" :audio-message="courseAudioMessage"
            @listen="playQuestLine" @pronounce="playCourseWord" @change-task="clearCourseAudio" />
          <div v-else class="library-grid">
            <article v-for="sample in visibleSamples" :key="sample.key" class="panel library-card">
              <span class="tag">{{ categories[sampleCards.get(sample.key)?.category ?? sample.category] }}</span>
              <h2>{{ sample.title }}</h2>
              <p data-word-lookup>{{ sampleCards.get(sample.key)?.prompt ?? sample.prompt }}</p>
              <div class="actions">
                <template v-if="sampleCards.get(sample.key)?.archived">
                  <span class="date">已归档</span><button class="text-button" @click="showArchived = true; pickView('notes')">去错题记录恢复</button>
                </template>
                <template v-else-if="(sampleCards.get(sample.key)?.dueAt ?? '') > data.now">
                  <span class="date">{{ prettyDate(sampleCards.get(sample.key)!.dueAt) }}复习</span>
                  <button v-if="sample.drill" class="text-button" @click="openSample(sample)">自由练习</button>
                </template>
                <button v-else class="soft-button" :disabled="!ready" @click="openSample(sample)">开始练习</button>
              </div>
            </article>
          </div>
        </template>

        <template v-else-if="view === 'review'">
          <section class="page-head"><h1>待复习</h1></section>
          <section class="panel">
            <header class="panel-head"><h2>已到期 · {{ due.length }}</h2></header>
            <div v-for="card in due" :key="card.id" class="list-row">
              <div><span class="tag">{{ categories[card.category] }}</span><strong>{{ card.prompt }}</strong></div>
              <button class="soft-button" @click="start(card)">开始复习</button>
            </div>
            <p v-if="!due.length" class="empty-text">今日暂无到期的错题。</p>
          </section>
          <section v-if="queued.length" class="panel spaced">
            <header class="panel-head"><h2>之后复习 · {{ queued.length }}</h2></header>
            <div v-for="card in queued" :key="card.id" class="list-row">
              <div><span class="tag">{{ categories[card.category] }}</span><strong>{{ card.prompt }}</strong></div>
              <span class="date">{{ prettyDate(card.dueAt) }}</span>
            </div>
          </section>
        </template>

        <template v-else-if="view === 'notes'">
          <section class="page-head page-actions">
            <h1>错题记录</h1>
            <button class="primary" :disabled="!ready" @click="openAdd()">记一条错题</button>
          </section>
          <section class="panel">
            <header class="panel-head"><h2>{{ showArchived ? '已归档' : '我的记录' }}</h2>
              <button class="text-button" @click="showArchived = !showArchived">{{ showArchived ? '返回在用' : '查看已归档' }}</button>
            </header>
            <div class="filter-row">
              <input v-model="notebookFilter" type="search" aria-label="搜索题目或错因" placeholder="搜索题目或错因">
              <select v-model="categoryFilter" aria-label="筛选练习分类">
                <option value="all">全部分类</option>
                <option v-for="(label, key) in categories" :key="key" :value="key">{{ label }}</option>
              </select>
            </div>
            <div v-for="card in filtered" :key="card.id" class="list-row note">
              <div><span class="tag">{{ categories[card.category] }}</span><strong>{{ card.prompt }}</strong>
                <p v-if="card.reason">{{ card.reason }}</p>
                <a v-if="card.source" :href="card.source" target="_blank" rel="noopener noreferrer">打开原题</a>
              </div>
              <div class="note-actions">
                <button v-if="!card.archived && card.dueAt <= data.now" class="soft-button" @click="start(card)">重做</button>
                <span v-else-if="!card.archived" class="date">{{ prettyDate(card.dueAt) }}复习</span>
                <button class="text-button" @click="showHistory(card)">历史</button>
                <button class="text-button" @click="openAdd(card)">编辑</button>
                <button class="text-button" :disabled="busy" @click="setArchived(card)">{{ card.archived ? '恢复' : '归档' }}</button>
              </div>
            </div>
            <p v-if="!filtered.length" class="empty-text">没有符合条件的记录。</p>
          </section>
        </template>

        <template v-else>
          <section class="page-head"><h1>学习与数据</h1></section>
          <div class="today-grid settings">
            <section class="panel method">
              <header class="panel-head"><h2>学习方法</h2></header>
              <ol>
                <li><strong>主动回忆。</strong>答案先隐藏，自己尝试后再看。<a href="https://pubmed.ncbi.nlm.nih.gov/16507066/" target="_blank" rel="noopener noreferrer">研究</a></li>
                <li><strong>自我解释。</strong>核对时写一句为什么错，或者用相同表达造个句子。<a href="https://doi.org/10.1207/s15516709cog1803_3" target="_blank" rel="noopener noreferrer">研究</a></li>
                <li><strong>间隔练习。</strong>答对按 1、3、7、14、30 天逐步拉开，答错第二天再练。具体间隔是应用默认值。<a href="https://digitalcommons.usf.edu/psy_facpub/1766/" target="_blank" rel="noopener noreferrer">研究</a></li>
              </ol>
              <a class="mobile-resource" href="https://www.chinaielts.org/prepare" target="_blank" rel="noopener noreferrer">雅思官方备考 ↗</a>
            </section>
            <section class="panel method">
              <header class="panel-head"><h2>数据备份与恢复</h2></header>
              <p>导出包含错题、复习结果和下次日期的 JSON。换节点或集群时，在新的空实例里恢复。</p>
              <p class="muted">高频词和闯关进度保存在当前浏览器的访问地址下。</p>
              <div class="actions">
                <button class="primary" :disabled="busy || !ready" @click="exportBackup">下载备份</button>
                <button class="secondary" :disabled="busy || !ready || Boolean(data.cards.length)" @click="importFile?.click()">选择备份</button>
                <input ref="importFile" type="file" accept=".json,application/json" hidden @change="previewBackup">
              </div>
              <section v-if="pendingRestore" class="answer" aria-label="备份恢复预览">
                <strong>{{ pendingRestore.file.name }}</strong>
                <p>版本 {{ pendingRestore.preview.version }} · <time :datetime="pendingRestore.preview.exportedAt">{{ backupDate.format(new Date(pendingRestore.preview.exportedAt)) }}</time></p>
                <p>{{ pendingRestore.preview.cards }} 条错题 · {{ pendingRestore.preview.reviews }} 条复习记录</p>
                <div class="actions">
                  <button class="primary" type="button" :disabled="busy || Boolean(data.cards.length)" @click="restoreBackup">确认恢复</button>
                  <button class="text-button" type="button" :disabled="busy" @click="pendingRestore = null">取消</button>
                </div>
              </section>
              <p v-if="data.cards.length" class="muted">当前已有记录，可在空实例中恢复备份。</p>
            </section>
          </div>
        </template>
      </main>
    </div>
  </div>

  <dialog ref="dialog" class="dialog" @cancel.prevent="closeDialog" aria-labelledby="dialog-title">
    <template v-if="mode">
      <header class="dialog-head">
        <h2 id="dialog-title">{{ mode === 'history' ? '复习历史' : mode === 'practice' ? (drills.find(d => d.id === chosenSample?.drill)?.label ?? '先试着作答') : editId ? '编辑错题' : '记一条错题' }}</h2>
        <button class="icon-button" type="button" aria-label="关闭" :disabled="busy" @click="closeDialog">×</button>
      </header>
      <p v-if="dialogError" class="alert" role="alert">{{ dialogError }}</p>
      <form v-if="mode === 'add'" class="form" @submit.prevent="addCard">
        <div class="field-pair">
          <label>分类<select v-model="form.category">
            <option v-for="(label, key) in categories" :key="key" :value="key">{{ label }}</option>
          </select></label>
          <label v-if="!editId">错因<select v-model="hint"><option value="">暂不分类</option><option v-for="item in hints" :key="item">{{ item }}</option></select></label>
        </div>
        <label>题目<textarea v-model="form.prompt" required maxlength="500" rows="2" placeholder="写下下次要回忆的问题"></textarea></label>
        <label>参考答案<textarea v-model="form.answer" required maxlength="2000" rows="2" placeholder="写下正确答案或示范表达"></textarea></label>
        <label>错因或你的理解<textarea v-model="form.reason" :maxlength="editId ? 1000 : 970" rows="2" placeholder="为什么会错？下次怎么判断？"></textarea></label>
        <label v-if="form.category === 'listening' || form.audioText">听力朗读文本（可选）<textarea v-model="form.audioText" maxlength="1000" rows="2" placeholder="使用浏览器读取英文内容"></textarea></label>
        <label>原题链接（可选）<input v-model.trim="form.source" type="url" maxlength="1000" placeholder="https://"></label>
        <div class="actions"><button class="primary" :disabled="busy" type="submit">{{ editId ? '保存修改' : '保存到待复习' }}</button></div>
      </form>
      <div v-else-if="mode === 'history' && chosen" class="form">
        <p class="question" data-word-lookup>{{ chosen.prompt }}</p>
        <p v-if="historyLoading" class="muted">正在读取复习历史…</p>
        <p v-else-if="!history.length && !dialogError" class="muted">这道题还没有完成的复习。</p>
        <article v-for="record in history" :key="record.id" class="history-entry">
          <div><time :datetime="record.reviewedAt">{{ prettyDate(record.reviewedAt) }}</time><strong>{{ record.result === 'pass' ? '想起来了' : '还会错' }}</strong></div>
          <p v-if="record.attempt">{{ chosenSample?.drill === 'composition' ? '我的初稿' : '我的作答' }} · {{ record.attempt }}</p>
          <p v-if="record.explanation">{{ chosenSample?.drill === 'composition' ? '我的修改稿' : '我的理解' }} · {{ record.explanation }}</p>
        </article>
      </div>
      <div v-else-if="mode === 'practice' && chosen && 'id' in chosen && chosen.exerciseKey && !samplesReady" class="form">
        <p v-if="samplesLoading" class="muted" role="status">正在读取练习题型…</p>
        <p v-else class="alert" role="alert">{{ samplesError }} <button class="text-button" @click="loadSamples">重试</button></p>
      </div>
      <TrainingPractice v-else-if="mode === 'practice' && chosen && chosenSample?.drill"
        :drill="chosenSample.drill" :goal="chosenSample.goalWords" :prompt="chosen.prompt" :answer="chosen.answer"
        :reason="chosen.reason" :audio="chosen.audioText" :free="freePractice" :busy="busy" :audio-message="audioMessage"
        v-model:attempt="attempt" v-model:revision="explanation" v-model:revealed="revealed"
        @play="makeSound" @save="saveReview" @finish="closeDialog" />
      <div v-else-if="mode === 'practice' && chosen" class="form">
        <span class="tag">{{ categories[chosen.category] }}</span>
        <p class="question" data-word-lookup>{{ chosen.prompt }}</p>
        <div v-if="chosen.audioText" class="actions"><button class="soft-button" @click="makeSound(chosen.audioText)">播放听力</button></div>
        <p v-if="audioMessage" class="muted" role="status">{{ audioMessage }}</p>
        <a v-if="chosen.source" :href="chosen.source" target="_blank" rel="noopener noreferrer">打开原题</a>
        <label>先自己作答<textarea v-model="attempt" maxlength="2000" rows="2" placeholder="写下你记得的答案，也可以先口述。"></textarea></label>
        <div v-if="!revealed" class="actions"><button class="primary" @click="revealed = true">查看参考答案</button></div>
        <template v-else>
          <div class="answer"><strong>参考答案</strong><p data-word-lookup>{{ chosen.answer }}</p><small v-if="chosen.reason" data-word-lookup>{{ chosen.reason }}</small><p v-if="chosen.audioText" class="audio-script" data-word-lookup>录音原文 · {{ chosen.audioText }}</p></div>
          <label>用自己的话解释<textarea v-model="explanation" maxlength="1000" rows="2" placeholder="原来错在哪里？试着换个例子。"></textarea></label>
          <div class="actions">
            <button class="primary" :disabled="busy" @click="saveReview('pass')">想起来了</button>
            <button class="secondary" :disabled="busy" @click="saveReview('retry')">还会错</button>
          </div>
        </template>
      </div>
    </template>
  </dialog>
  <WordLookup :audio-message="lookupAudioMessage" @lookup="lookupAudioMessage = ''" @play="playLookupWord" />
</template>
