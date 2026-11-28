// SystemPromptMode 是按模型系统提示词与客户端系统提示的合并方式：前置、后置或替换
export type SystemPromptMode = 'prepend' | 'append' | 'replace'

// systemPromptModes 是可选的合并方式，第一项为省略 mode 时的默认值
export const systemPromptModes: SystemPromptMode[] = ['prepend', 'append', 'replace']

// SystemPrompt 是一个模型 ID 或通配项配置的系统提示词
export interface SystemPrompt {
  mode: SystemPromptMode
  text: string
}

// normalizeModelKey 与服务端一致去掉键的首尾空白与 models/ 前缀
function normalizeModelKey(key: string): string {
  return key.trim().replace(/^models\//, '')
}

// parseSystemPrompts 解析 JSON 对象形式的 MODEL_SYSTEM_PROMPTS，键去掉 models/ 前缀，mode 省略时为 prepend；格式不符时返回 null
export function parseSystemPrompts(value: string): Map<string, SystemPrompt> | null {
  const prompts = new Map<string, SystemPrompt>()
  if (value.trim() === '') return prompts
  let parsed: unknown
  try {
    parsed = JSON.parse(value)
  } catch {
    return null
  }
  if (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed)) return null
  for (const [key, item] of Object.entries(parsed as Record<string, unknown>)) {
    if (item === null || typeof item !== 'object') return null
    const { mode, text } = item as { mode?: unknown; text?: unknown }
    const normalizedMode =
      typeof mode === 'string' && mode.trim() ? mode.trim().toLowerCase() : 'prepend'
    if (!systemPromptModes.includes(normalizedMode as SystemPromptMode)) return null
    if (text !== undefined && typeof text !== 'string') return null
    prompts.set(normalizeModelKey(key), {
      mode: normalizedMode as SystemPromptMode,
      text: (text ?? '').trim(),
    })
  }
  return prompts
}

// formatSystemPrompts 把系统提示词写回 MODEL_SYSTEM_PROMPTS 的 JSON 文本，键按字典序排列，前置方式省略 mode，没有配置时为空
export function formatSystemPrompts(prompts: Map<string, SystemPrompt>): string {
  if (prompts.size === 0) return ''
  const entries = [...prompts].sort(([left], [right]) => (left < right ? -1 : left > right ? 1 : 0))
  return JSON.stringify(
    Object.fromEntries(
      entries.map(([key, prompt]) => [
        key,
        prompt.mode === 'prepend'
          ? { text: prompt.text }
          : { mode: prompt.mode, text: prompt.text },
      ]),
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
