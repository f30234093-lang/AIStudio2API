<script setup lang="ts">
import { useI18n } from '@/i18n'
import {
  emptyRule,
  systemPromptModeKeys,
  systemPromptModes,
  type SystemPrompt,
  type SystemPromptMode,
} from '@/systemPrompts'
import PromptTextArea from './PromptTextArea.vue'
import SystemPromptRules from './SystemPromptRules.vue'

const prompt = defineModel<SystemPrompt>({ required: true })

const { t } = useI18n()

// setMode 切换合并方式，切到替换且没有规则时先放一条待填写的规则
function setMode(mode: SystemPromptMode): void {
  const rules =
    mode === 'replace' && prompt.value.rules.length === 0 ? [emptyRule()] : prompt.value.rules
  prompt.value = { ...prompt.value, mode, rules }
}

const typeClass = (active: boolean) =>
  active ? 'bg-blue-600 text-white' : 'bg-raised text-gray-400 hover:text-gray-200'
</script>

<!-- SystemPromptEditor 编辑一项系统提示词：选择合并方式，前置与后置填写文字，替换按顺序填写查找替换规则；文字与替换内容可从文件填入 -->
<template>
  <div class="space-y-2.5">
    <div role="group" :aria-label="t('models.systemPromptMode')" class="flex flex-wrap gap-2">
      <button
        v-for="mode in systemPromptModes"
        :key="mode"
        type="button"
        class="rounded px-2.5 py-1 text-xs transition"
        :class="typeClass(prompt.mode === mode)"
        :aria-pressed="prompt.mode === mode"
        @click="setMode(mode)"
      >
        {{ t(systemPromptModeKeys[mode]) }}
      </button>
    </div>
    <PromptTextArea
      v-if="prompt.mode !== 'replace'"
      :model-value="prompt.text"
      :label="t('models.systemPromptText')"
      :placeholder="t('models.systemPromptPlaceholder')"
      :rows="6"
      @update:model-value="prompt = { ...prompt, text: $event }"
    />
    <SystemPromptRules
      v-else
      :model-value="prompt.rules"
      :help="t('models.systemPromptReplaceHelp')"
      @update:model-value="prompt = { ...prompt, rules: $event }"
    />
  </div>
</template>
