<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from '@/i18n'
import {
  emptyRule,
  filledSystemPrompt,
  formatSystemPrompts,
  normalizeModelKey,
  parseSystemPromptDraft,
  ruleIncomplete,
  systemPromptModeKeys,
  type SystemPrompt,
} from '@/systemPrompts'
import PromptEntryCards from './PromptEntryCards.vue'
import SystemPromptEditor from './SystemPromptEditor.vue'

const props = defineProps<{ value: string; models: string[]; locked: boolean }>()
const emit = defineEmits<{ change: [value: string] }>()

const { t } = useI18n()

// suggestions 是可以配置的键：全部模型与模型目录中的各个模型
const suggestions = computed(() => [
  { value: '*', label: t('settings.systemPromptAllModels') },
  ...props.models.map((model) => ({ value: model, label: '' })),
])

// serialize 写回编辑中的各项；替换方式没有规则时写一条空规则，由服务端在保存时指出，不会按旧版写法当作整段删除
function serialize(prompts: Map<string, SystemPrompt>): string {
  return formatSystemPrompts(
    new Map(
      [...prompts].map(([key, draft]) => {
        const prompt = filledSystemPrompt(draft)
        return [
          key,
          prompt.mode === 'replace' && prompt.rules.length === 0
            ? { ...prompt, rules: [emptyRule()] }
            : prompt,
        ]
      }),
    ),
  )
}

// create 返回新添加的一项，默认为前置的一段文字
function create(): SystemPrompt {
  return { mode: 'prepend', text: '', rules: [] }
}

// summary 是收起时显示的合并方式与内容概要
function summary(prompt: SystemPrompt): string {
  const filled = filledSystemPrompt(prompt)
  const content =
    filled.mode === 'replace'
      ? t('settings.systemPromptRuleCount').replace('{count}', String(filled.rules.length))
      : filled.text.split('\n', 1)[0]!
  return [t(systemPromptModeKeys[filled.mode]), content].filter(Boolean).join(' · ')
}

// blank 判断一项没有内容：前置与后置的文字为空，或替换方式没有规则
function blank(prompt: SystemPrompt): boolean {
  const { text, rules } = filledSystemPrompt(prompt)
  return text === '' && rules.length === 0
}

// unfinished 判断一项还不能保存：替换方式没有规则，或有规则没写查找内容
function unfinished(prompt: SystemPrompt): boolean {
  return prompt.mode === 'replace' && (blank(prompt) || prompt.rules.some(ruleIncomplete))
}
</script>

<!-- SystemPromptEntries 按模型 ID 或通配项编辑 MODEL_SYSTEM_PROMPTS 的各项 -->
<template>
  <PromptEntryCards
    :value="value"
    :locked="locked"
    :label="t('settings.modelSystemPrompts')"
    :key-label="t('settings.systemPromptKey')"
    :key-placeholder="t('settings.systemPromptKeyPlaceholder')"
    :suggestions="suggestions"
    json-placeholder='{"gemini-4-*": {"mode": "prepend", "text": "…"}}'
    :invalid-text="t('settings.modelSystemPromptsInvalid')"
    :parse="parseSystemPromptDraft"
    :format="serialize"
    :normalize-key="normalizeModelKey"
    :create="create"
    :badge="(key) => (key === '*' ? t('settings.systemPromptAllModels') : '')"
    :summary="summary"
    :unfinished="unfinished"
    @change="emit('change', $event)"
  >
    <template #default="{ entry, set }">
      <SystemPromptEditor :model-value="entry" @update:model-value="set" />
      <p v-if="blank(entry)" class="text-xs text-amber-400">
        {{
          t(
            entry.mode === 'replace'
              ? 'settings.systemPromptNoRules'
              : 'settings.systemPromptEmptyText',
          )
        }}
      </p>
    </template>
    <template #note>{{ t('settings.systemPromptOneEntry') }}</template>
  </PromptEntryCards>
</template>
