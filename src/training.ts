export const drills = [
  { id: 'spelling', label: '背单词', task: '拼写新词', unit: '词', goal: 3 },
  { id: 'dictation', label: '句子默写', task: '默写新句', unit: '句', goal: 1 },
  { id: 'composition', label: '短文写作', task: '写一篇短文', unit: '篇', goal: 1 },
] as const
export type Drill = typeof drills[number]['id']

export function countWords(text: string): number {
  return (text.match(/[A-Za-z]+(?:['’-][A-Za-z]+)*/g) ?? []).length
}

function answerUnits(text: string, spelling: boolean): string[] {
  const clean = text.normalize('NFKC').toLowerCase().replace(/[’‘]/g, "'").trim()
  if (spelling) return Array.from(clean)
  return clean.match(/[\p{L}\p{N}]+(?:'[\p{L}\p{N}]+)*/gu) ?? []
}

export function checkAnswer(expected: string, written: string, spelling: boolean) {
  const target = answerUnits(expected, spelling)
  const actual = answerUnits(written, spelling)
  const unit = spelling ? '个字符' : '个词'
  let at = 0
  while (at < target.length && target[at] === actual[at]) at++
  const correct = target.length > 0 && at === target.length && at === actual.length
  let message = spelling ? '拼写正确。' : '句子里的词和顺序都对了。'
  if (!correct) {
    if (!actual.length) message = '这次没想起来。看一遍答案，再盖住它回忆一次。'
    else if (at === target.length) message = '从第 ' + (at + 1) + ' ' + unit + '起多写了内容。'
    else if (at === actual.length) message = '从第 ' + (at + 1) + ' ' + unit + '起漏写了，接下来是「' + target[at] + '」。'
    else message = '第 ' + (at + 1) + ' ' + unit + '不同。你写了「' + actual[at] + '」，原文是「' + target[at] + '」。'
  }
  return { correct, message }
}
