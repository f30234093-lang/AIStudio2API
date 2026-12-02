<script setup lang="ts">
import { useI18n } from '@/i18n'
import {
  emptyRule,
  filledRules,
  formatClientPrompts,
  knownClients,
  parseClientPromptDraft,
  ruleIncomplete,
  type ClientPrompt,
} from '@/systemPrompts'
import PromptEntryCards from './PromptEntryCards.vue'
import SystemPromptRules from './SystemPromptRules.vue'

defineProps<{ value: string; locked: boolean }>()
const emit = defineEmits<{ change: [value: string] }>()

const { t } = useI18n()

const suggestions = Object.entries(knownClients).map(([value, label]) => ({ value, label }))

// create 返回新添加的客户端，常见客户端填好识别文字
function create(name: string): ClientPrompt {
  const known = Object.keys(knownClients).find(
    (client) => client.toLowerCase() === name.toLowerCase(),
  )
  return { match: known === undefined ? '' : knownClients[known]!, rules: [emptyRule()] }
}

// summary 是收起时显示的规则数与识别文字
function summary(client: ClientPrompt): string {
  const count = t('settings.systemPromptRuleCount').replace(
    '{count}',
    String(filledRules(client.rules).length),
  )
  return [count, client.match.trim()].filter(Boolean).join(' · ')
}
</script>

<!-- ClientPromptEntries 按接入客户端编辑 CLIENT_PROMPT_RULES 的各项：识别文字与查找替换规则 -->
<template>
  <PromptEntryCards
    :value="value"
    :locked="locked"
    :label="t('settings.clientPromptRules')"
    :key-label="t('settings.clientPromptName')"
    :key-placeholder="t('settings.clientPromptNamePlaceholder')"
    :suggestions="suggestions"
    json-placeholder='{"Antigravity": {"match": "You are Antigravity", "rules": [{"pattern": "…", "replacement": ""}]}}'
    :invalid-text="t('settings.clientPromptRulesInvalid')"
    :parse="parseClientPromptDraft"
    :format="formatClientPrompts"
    :normalize-key="(key) => key.trim()"
    :create="create"
    :badge="(_, client) => (client.match.trim() === '' ? t('settings.clientPromptAll') : '')"
    :summary="summary"
    :unfinished="(client) => client.rules.some(ruleIncomplete)"
    @change="emit('change', $event)"
  >
    <template #default="{ entry, set }">
      <label class="block">
        <span class="mb-1 block text-xs text-gray-400">{{ t('settings.clientPromptMatch') }}</span>
        <input
          :value="entry.match"
          class="w-full min-w-0 rounded-md border border-line bg-canvas px-2.5 py-1.5 font-mono text-xs text-white transition focus:border-blue-500 focus:outline-none"
          :placeholder="t('settings.clientPromptMatchPlaceholder')"
          autocomplete="off"
          spellcheck="false"
          @input="set({ ...entry, match: ($event.target as HTMLInputElement).value })"
          @keydown.enter.prevent
        />
        <span
          class="mt-1 block text-xs leading-5"
          :class="entry.match.trim() === '' ? 'text-amber-400' : 'text-gray-500'"
          >{{
            t(
              entry.match.trim() === ''
                ? 'settings.clientPromptMatchEmpty'
                : 'settings.clientPromptMatchHelp',
            )
          }}</span
        >
      </label>
      <SystemPromptRules
        :model-value="entry.rules"
        :help="t('settings.clientPromptSyntaxHelp')"
        @update:model-value="set({ ...entry, rules: $event })"
      />
      <p v-if="filledRules(entry.rules).length === 0" class="text-xs text-amber-400">
        {{ t('settings.clientPromptNoRules') }}
      </p>
    </template>
  </PromptEntryCards>
</template>
