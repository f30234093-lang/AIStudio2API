import type { TranslationKey } from './i18n'

// SystemPromptMode 是按模型系统提示词与客户端系统提示的合并方式：前置、后置或按规则替换
export type SystemPromptMode = 'prepend' | 'append' | 'replace'

// systemPromptModes 是可选的合并方式，第一项为省略 mode 时的默认值
export const systemPromptModes: SystemPromptMode[] = ['prepend', 'append', 'replace']

// systemPromptModeKeys 是合并方式的界面名称
export const systemPromptModeKeys: Record<SystemPromptMode, TranslationKey> = {
  prepend: 'models.systemPromptPrepend',
  append: 'models.systemPromptAppend',
  replace: 'models.systemPromptReplace',
}

// SystemPromptRule 是替换方式与客户端规则中的一条查找替换规则：literal 为假时 pattern 是 Go RE2 正则，replacement 中的 $1、${name} 引用捕获组；为真时按纯文本查找
export interface SystemPromptRule {
  pattern: string
  replacement: string
  literal: boolean
}

// SystemPrompt 是一个模型 ID 或通配项配置的系统提示词：前置与后置使用 text，替换使用 rules
export interface SystemPrompt {
  mode: SystemPromptMode
  text: string
  rules: SystemPromptRule[]
}

// wholeSystemPromptPattern 与服务端一致匹配整段系统提示，旧版写 text 的替换方式按它改写为一条规则
export const wholeSystemPromptPattern = '(?s)^.*$'

// maxSystemPromptBytes 与服务端一致是 MODEL_SYSTEM_PROMPTS 与 CLIENT_PROMPT_RULES 各自的字节数上限
export const maxSystemPromptBytes = 1 << 20

// emptyRule 返回一条待填写的正则规则
export function emptyRule(): SystemPromptRule {
  return { pattern: '', replacement: '', literal: false }
}

// escapeReplacement 把文字写成正则规则中按原样写入的 replacement：$ 写成 $$，不被当作捕获组引用
export function escapeReplacement(text: string): string {
  return text.replaceAll('$', '$$$$')
}

// captureReference 匹配正则规则的 replacement 中对捕获组的引用
const captureReference = /\$(?:[\p{L}\p{Nd}_]+|\{[\p{L}\p{Nd}_]+\})/u

// switchRuleType 切换规则按正则还是按文本查找，replacement 随之改写使写入的文字不变：改为正则时 $ 写成 $$，改为文本时 $$ 还原为 $；引用了捕获组的 replacement 没有对应的文本写法，原样保留
export function switchRuleType(rule: SystemPromptRule, literal: boolean): SystemPromptRule {
  if (!literal) return { ...rule, literal, replacement: escapeReplacement(rule.replacement) }
  return captureReference.test(rule.replacement.replaceAll('$$', ''))
    ? { ...rule, literal }
    : { ...rule, literal, replacement: rule.replacement.replaceAll('$$', () => '$') }
}

// ruleIncomplete 判断规则写了替换内容却没写查找内容
export function ruleIncomplete(rule: SystemPromptRule): boolean {
  return rule.pattern === '' && rule.replacement !== ''
}

// filledRules 去掉查找与替换都为空的规则
export function filledRules(rules: SystemPromptRule[]): SystemPromptRule[] {
  return rules.filter((rule) => rule.pattern !== '' || rule.replacement !== '')
}

// filledSystemPrompt 返回编辑中的配置将要保存的内容：前置与后置去掉文字首尾空白、不带规则，替换去掉查找与替换都为空的规则
export function filledSystemPrompt(draft: SystemPrompt): SystemPrompt {
  if (draft.mode !== 'replace') return { mode: draft.mode, text: draft.text.trim(), rules: [] }
  return { mode: 'replace', text: '', rules: filledRules(draft.rules) }
}

// parseRule 解析一条替换规则，格式不符时返回 null
function parseRule(item: unknown): SystemPromptRule | null {
  if (item === null || typeof item !== 'object' || Array.isArray(item)) return null
  const { pattern, replacement, literal } = item as Record<string, unknown>
  if (typeof pattern !== 'string') return null
  if (replacement !== undefined && typeof replacement !== 'string') return null
  if (literal !== undefined && typeof literal !== 'boolean') return null
  return { pattern, replacement: replacement ?? '', literal: literal ?? false }
}

// parseRules 解析规则列表，省略时没有规则，格式不符时返回 null
function parseRules(value: unknown): SystemPromptRule[] | null {
  if (value === undefined) return []
  if (!Array.isArray(value)) return null
  const rules: SystemPromptRule[] = []
  for (const item of value) {
    const rule = parseRule(item)
    if (rule === null) return null
    rules.push(rule)
  }
  return rules
}

// formatRule 返回规则写入 JSON 的内容，纯文本规则才写 literal
function formatRule({ pattern, replacement, literal }: SystemPromptRule): object {
  return literal ? { pattern, replacement, literal } : { pattern, replacement }
}

// parseObject 解析 JSON 对象并返回各个键与值，空文本没有内容，不是 JSON 对象或有值不是对象时返回 null
function parseObject(value: string): [string, Record<string, unknown>][] | null {
  if (value.trim() === '') return []
  let parsed: unknown
  try {
    parsed = JSON.parse(value)
  } catch {
    return null
  }
  const isObject = (item: unknown) =>
    item !== null && typeof item === 'object' && !Array.isArray(item)
  if (!isObject(parsed)) return null
  const entries = Object.entries(parsed as Record<string, Record<string, unknown>>)
  return entries.every(([, item]) => isObject(item)) ? entries : null
}

// normalizeModelKey 与服务端一致去掉键的首尾空白与 models/ 前缀
export function normalizeModelKey(key: string): string {
  return key.trim().replace(/^models\//, '')
}

// parseSystemPrompts 与服务端一致解析 JSON 对象形式的 MODEL_SYSTEM_PROMPTS，格式不符或有规则没写查找内容时返回 null，正则能否编译由服务端保存时校验
export function parseSystemPrompts(value: string): Map<string, SystemPrompt> | null {
  const prompts = parseSystemPromptDraft(value)
  return prompts !== null &&
    [...prompts.values()].some((prompt) => prompt.rules.some((rule) => rule.pattern === ''))
    ? null
    : prompts
}

// parseSystemPromptDraft 解析编辑中的 MODEL_SYSTEM_PROMPTS，允许规则还没写查找内容：键去掉 models/ 前缀，mode 省略时为 prepend；前置与后置使用 text，替换使用 rules，旧版替换方式写 text 或不写 rules 时改写为一条整段替换规则；格式不符时返回 null
export function parseSystemPromptDraft(value: string): Map<string, SystemPrompt> | null {
  const entries = parseObject(value)
  if (entries === null) return null
  const prompts = new Map<string, SystemPrompt>()
  for (const [key, { mode, text, rules }] of entries) {
    const normalizedMode =
      typeof mode === 'string' && mode.trim() ? mode.trim().toLowerCase() : 'prepend'
    if (!systemPromptModes.includes(normalizedMode as SystemPromptMode)) return null
    if (text !== undefined && typeof text !== 'string') return null
    const parsedRules = parseRules(rules)
    if (parsedRules === null) return null
    const trimmed = (text ?? '').trim()
    if (normalizedMode !== 'replace') {
      if (parsedRules.length > 0) return null
      prompts.set(normalizeModelKey(key), {
        mode: normalizedMode as SystemPromptMode,
        text: trimmed,
        rules: [],
      })
      continue
    }
    if (text !== undefined && parsedRules.length > 0) return null
    prompts.set(normalizeModelKey(key), {
      mode: 'replace',
      text: '',
      rules:
        parsedRules.length > 0
          ? parsedRules
          : [
              {
                pattern: wholeSystemPromptPattern,
                replacement: escapeReplacement(trimmed),
                literal: false,
              },
            ],
    })
  }
  return prompts
}

// formatSystemPrompts 把系统提示词写回 MODEL_SYSTEM_PROMPTS 的 JSON 文本，键保持原有顺序，前置方式省略 mode，替换方式写 rules，纯文本规则才写 literal，没有配置时为空
export function formatSystemPrompts(prompts: Map<string, SystemPrompt>): string {
  if (prompts.size === 0) return ''
  return JSON.stringify(
    Object.fromEntries(
      [...prompts].map(([key, prompt]) => {
        if (prompt.mode === 'prepend') return [key, { text: prompt.text }]
        if (prompt.mode === 'append') return [key, { mode: prompt.mode, text: prompt.text }]
        return [key, { mode: prompt.mode, rules: prompt.rules.map(formatRule) }]
      }),
    ),
  )
}

// wildcardMatch 与服务端一致判断 value 是否匹配只含 * 通配的 pattern
function wildcardMatch(pattern: string, value: string): boolean {
  const pieces = pattern.split('*')
  if (pieces.length === 1) return pattern === value
  const first = pieces[0]!
  const last = pieces[pieces.length - 1]!
  if (
    value.length < first.length + last.length ||
    !value.startsWith(first) ||
    !value.endsWith(last)
  )
    return false
  let rest = value.slice(first.length, value.length - last.length)
  for (const piece of pieces.slice(1, -1)) {
    const index = rest.indexOf(piece)
    if (index < 0) return false
    rest = rest.slice(index + piece.length)
  }
  return true
}

// lookupSystemPrompt 与服务端一致查找模型套用的配置：先查模型 ID，-build 型号再查基础模型，都没有时取除 * 外字符最多的通配项，一样多时取键按字典序在前的项；返回所用的键与配置
export function lookupSystemPrompt(
  prompts: Map<string, SystemPrompt>,
  modelID: string,
): { key: string; prompt: SystemPrompt } | null {
  const models = [modelID]
  if (modelID.endsWith('-build') && modelID.length > '-build'.length)
    models.push(modelID.slice(0, -'-build'.length))
  for (const model of models) {
    const prompt = prompts.get(model)
    if (prompt !== undefined && !model.includes('*')) return { key: model, prompt }
  }
  const literal = (key: string) => key.length - key.split('*').length + 1
  const patterns = [...prompts.keys()]
    .filter((key) => key.includes('*'))
    .sort(
      (left, right) => literal(right) - literal(left) || (left < right ? -1 : left > right ? 1 : 0),
    )
  const key = patterns.find((pattern) => models.some((model) => wildcardMatch(pattern, model)))
  return key === undefined ? null : { key, prompt: prompts.get(key)! }
}

// ClientPrompt 是一个接入客户端的规则：系统提示含识别文字 match 的请求依次套用 rules，match 为空时对所有带系统提示的请求套用
export interface ClientPrompt {
  match: string
  rules: SystemPromptRule[]
}

// knownClients 是常见客户端的名称与其系统提示中的识别文字
export const knownClients: Record<string, string> = {
  Antigravity: 'You are Antigravity',
  'Claude Code': 'You are Claude Code',
  Codex: 'You are a coding agent running in the Codex CLI',
  OpenCode: 'You are OpenCode',
  OpenClaw: 'running inside OpenClaw',
  'Hermes Agent': 'You are Hermes Agent',
  pi: 'inside pi, a coding agent harness',
  omp: "You are omp's trusted coding assistant",
}

// parseClientPromptDraft 解析编辑中的 CLIENT_PROMPT_RULES，允许规则还没写查找内容，格式不符时返回 null
export function parseClientPromptDraft(value: string): Map<string, ClientPrompt> | null {
  const entries = parseObject(value)
  if (entries === null) return null
  const clients = new Map<string, ClientPrompt>()
  for (const [key, { match, rules }] of entries) {
    const parsedRules = parseRules(rules)
    if ((match !== undefined && typeof match !== 'string') || parsedRules === null) return null
    clients.set(key.trim(), { match: (match ?? '').trim(), rules: parsedRules })
  }
  return clients
}

// formatClientPrompts 把编辑中的客户端规则写回 CLIENT_PROMPT_RULES 的 JSON 文本，按原有顺序套用，识别文字为空时省略 match，去掉没有填写的规则，没有配置时为空
export function formatClientPrompts(clients: Map<string, ClientPrompt>): string {
  if (clients.size === 0) return ''
  return JSON.stringify(
    Object.fromEntries(
      [...clients].map(([name, client]) => {
        const match = client.match.trim()
        const rules = filledRules(client.rules).map(formatRule)
        return [name, match === '' ? { rules } : { match, rules }]
      }),
    ),
  )
}
