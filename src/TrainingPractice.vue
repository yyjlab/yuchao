<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { checkAnswer, countWords, type Drill } from './training'

const props = defineProps<{
  drill: Drill; prompt: string; answer: string; reason: string; audio?: string; goal?: number
  busy: boolean; free: boolean; audioMessage: string
}>()
const emit = defineEmits<{
  play: [text: string]; save: [result: 'pass' | 'retry']; finish: []
}>()
const attempt = defineModel<string>('attempt', { required: true })
const revision = defineModel<string>('revision', { required: true })
const revealed = defineModel<boolean>('revealed', { required: true })
const reading = ref(false)
const memorising = ref(false)
const textInput = ref<HTMLTextAreaElement>()
const words = computed(() => countWords(attempt.value))
const check = computed(() => checkAnswer(props.answer, attempt.value, props.drill === 'spelling'))
function reveal() {
  if (!reading.value) revealed.value = true
}
async function hideSentence() {
  reading.value = false
  await nextTick()
  textInput.value?.focus()
}
function readSentence() {
  memorising.value = true
  reading.value = true
}
</script>

<template>
  <div class="form training-form">
    <p v-if="free" class="muted">自由练习 · 本次练习不计入复习排期</p>
    <p class="question" data-word-lookup>{{ prompt }}</p>
    <template v-if="drill === 'dictation' && !revealed">
      <div v-if="!reading" class="actions">
        <button v-if="audio" class="soft-button" @click="emit('play', audio)">播放句子</button>
        <button class="text-button" @click="readSentence">看原句再默写</button>
      </div>
      <p v-if="audioMessage" class="muted" role="status">{{ audioMessage }}</p>
      <div v-if="reading" class="answer">
        <p lang="en" data-word-lookup>{{ answer }}</p>
        <button class="soft-button" @click="hideSentence">盖住原句，开始默写</button>
      </div>
    </template>
    <template v-if="!reading">
      <label v-if="drill === 'spelling'">拼出这个词
        <input v-model="attempt" lang="en" autocomplete="off" spellcheck="false" autocapitalize="none"
          maxlength="160" :readonly="revealed" placeholder="输入英文单词" @keydown.enter.prevent="reveal">
      </label>
      <label v-else-if="drill === 'dictation'">{{ memorising ? '凭记忆写下原句' : '写下你听到的整句' }}
        <textarea ref="textInput" v-model="attempt" lang="en" spellcheck="false" autocapitalize="none" maxlength="2000" rows="3"
          :readonly="revealed" placeholder="写出单词并注意先后顺序"></textarea>
      </label>
      <template v-else>
        <label>我的初稿
          <textarea v-model="attempt" lang="en" maxlength="2000" rows="6" :readonly="revealed"
            placeholder="先写第一句，再用原因或例子展开。"></textarea>
        </label>
        <span class="muted">已写 {{ words }} 词 · 建议 {{ goal }} 词以上</span>
      </template>
      <div v-if="!revealed" class="actions">
        <button class="primary" :disabled="drill === 'composition' ? !words : !attempt.trim()" @click="reveal">
          {{ drill === 'composition' ? '对照范文改一稿' : '核对答案' }}
        </button>
        <button v-if="drill !== 'composition' && !attempt.trim()" class="text-button" @click="reveal">想不起来，看答案</button>
      </div>
    </template>
    <template v-if="revealed">
      <div class="answer" role="status">
        <strong>{{ drill === 'composition' ? '参考范文' : check.message }}</strong>
        <p lang="en" data-word-lookup>{{ answer }}</p>
        <small data-word-lookup>{{ reason }}</small>
        <button v-if="drill === 'spelling'" class="text-button pronounce" @click="emit('play', answer)">听单词发音</button>
      </div>
      <p v-if="drill === 'spelling' && audioMessage" class="muted" role="status">{{ audioMessage }}</p>
      <label v-if="drill === 'composition'">我的修改稿（可选）
        <textarea v-model="revision" lang="en" maxlength="1000" rows="4" placeholder="保留自己的观点，试着把一处表达写得更清楚。"></textarea>
      </label>
      <div class="actions">
        <button v-if="free" class="primary" @click="emit('finish')">完成自由练习</button>
        <template v-else-if="drill === 'composition'">
          <button class="primary" :disabled="busy" @click="emit('save', 'pass')">保存习作并安排复习</button>
          <button class="secondary" :disabled="busy" @click="emit('save', 'retry')">保存，明天再写</button>
        </template>
        <button v-else class="primary" :disabled="busy" @click="emit('save', check.correct ? 'pass' : 'retry')">
          {{ check.correct ? '记下结果并安排复习' : '记下错题，明天再练' }}
        </button>
      </div>
    </template>
  </div>
</template>
