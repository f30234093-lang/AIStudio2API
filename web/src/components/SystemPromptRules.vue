<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from '@/i18n'
import {
  emptyRule,
  escapeReplacement,
  ruleIncomplete,
  switchRuleType,
  wholeSystemPromptPattern,
  type SystemPromptRule,
} from '@/systemPrompts'
import PromptTextArea from './PromptTextArea.vue'
import UiIcon from './UiIcon.vue'

const rules = defineModel<SystemPromptRule[]>({ required: true })
// help 说明规则的写法与作用范围
defineProps<{ help: string }>()

const { t } = useI18n()
const id = useId()

// incomplete 表示有规则写了替换内容却没写查找内容
const incomplete = computed(() => rules.value.some(ruleIncomplete))

// setRule 用 rule 换掉第 index 条规则
function setRule(index: number, rule: SystemPromptRule): void {
  rules.value = rules.value.map((item, other) => (other === index ? rule : item))
}

// switched 以切换后的规则为键记录切换查找方式之前的规则
const switched = new Map<string, SystemPromptRule>()

// switchType 切换第 index 条规则的查找方式，切换后没有改动就切回时还原原来的规则
function switchType(index: number, literal: boolean): void {
  const rule = rules.value[index]!
  if (rule.literal === literal) return
  const next = switched.get(JSON.stringify(rule)) ?? switchRuleType(rule, literal)
  switched.set(JSON.stringify(next), { ...rule })
  setRule(index, next)
}

// trimPattern 去掉粘贴正则时带入的末尾换行，正则中的换行写成 \n；纯文本按原样保留
function trimPattern(index: number): void {
  const rule = rules.value[index]!
  const pattern = rule.pattern.replace(/\n+$/, '')
  if (!rule.literal && pattern !== rule.pattern) setRule(index, { ...rule, pattern })
}

// moveRule 把第 index 条规则与相邻的规则对调，offset 为 -1 时上移、1 时下移
function moveRule(index: number, offset: -1 | 1): void {
  const next = [...rules.value]
  ;[next[index], next[index + offset]] = [next[index + offset]!, next[index]!]
  rules.value = next
}

const typeClass = (active: boolean) =>
  active ? 'bg-blue-600 text-white' : 'bg-raised text-gray-400 hover:text-gray-200'
</script>

<!-- SystemPromptRules 按顺序编辑查找替换规则：每条按正则或文本查找，替换内容可从文件填入 -->
<template>
  <div class="space-y-2.5">
    <ol v-if="rules.length > 0" class="space-y-2">
      <li
        v-for="(rule, index) in rules"
        :key="index"
        class="space-y-2 rounded-md border border-line p-2.5"
      >
        <div class="flex items-center gap-2">
          <span class="min-w-4 text-center text-xs text-gray-500 tabular-nums">{{
            index + 1
          }}</span>
          <div role="group" :aria-label="t('models.systemPromptRuleType')" class="flex gap-1">
            <button
              v-for="literal in [false, true]"
              :key="String(literal)"
              type="button"
              class="rounded px-2 py-0.5 text-xs transition"
              :class="typeClass(rule.literal === literal)"
              :aria-pressed="rule.literal === literal"
              @click="switchType(index, literal)"
            >
              {{ t(literal ? 'models.systemPromptRuleLiteral' : 'models.systemPromptRuleRegex') }}
            </button>
          </div>
          <div class="ml-auto flex items-center gap-0.5">
            <button
              v-tooltip="t('models.systemPromptRuleUp')"
              type="button"
              class="rounded p-1 text-gray-500 transition hover:text-gray-200 disabled:opacity-30"
              :aria-label="t('models.systemPromptRuleUp')"
              :disabled="index === 0"
              @click="moveRule(index, -1)"
            >
              <UiIcon name="chevronUp" :size="14" />
            </button>
            <button
              v-tooltip="t('models.systemPromptRuleDown')"
              type="button"
              class="rounded p-1 text-gray-500 transition hover:text-gray-200 disabled:opacity-30"
              :aria-label="t('models.systemPromptRuleDown')"
              :disabled="index === rules.length - 1"
              @click="moveRule(index, 1)"
            >
              <UiIcon name="chevronDown" :size="14" />
            </button>
            <button
              v-tooltip="t('models.systemPromptRuleRemove')"
              type="button"
              class="rounded p-1 text-gray-500 transition hover:text-red-400"
              :aria-label="t('models.systemPromptRuleRemove')"
              @click="rules = rules.filter((_, other) => other !== index)"
            >
              <UiIcon name="trash" :size="14" />
            </button>
          </div>
        </div>
        <div>
          <div class="mb-1 flex items-center justify-between gap-2">
            <label :for="`${id}-${index}`" class="text-xs text-gray-400">{{
              t('models.systemPromptRulePattern')
            }}</label>
            <button
              v-if="!rule.literal && rule.pattern === ''"
              v-tooltip="t('models.systemPromptRuleWholeHelp')"
              type="button"
              class="rounded px-1.5 py-0.5 text-xs text-blue-400 transition hover:bg-raised hover:text-blue-300"
              @click="setRule(index, { ...rule, pattern: wholeSystemPromptPattern })"
            >
              {{ t('models.systemPromptRuleWhole') }}
            </button>
          </div>
          <textarea
            :id="`${id}-${index}`"
            :value="rule.pattern"
            class="field-sizing-content block max-h-48 w-full resize-y rounded-md border border-line bg-canvas px-2.5 py-1.5 font-mono text-xs leading-5 text-white transition focus:border-blue-500 focus:outline-none"
            :placeholder="
              t(
                rule.literal
                  ? 'models.systemPromptRuleLiteralPlaceholder'
                  : 'models.systemPromptRulePatternPlaceholder',
              )
            "
            :aria-invalid="ruleIncomplete(rule)"
            rows="1"
            spellcheck="false"
            @input="
              setRule(index, { ...rule, pattern: ($event.target as HTMLTextAreaElement).value })
            "
            @change="trimPattern(index)"
          />
        </div>
        <PromptTextArea
          :model-value="rule.replacement"
          :label="t('models.systemPromptRuleReplacement')"
          :placeholder="t('models.systemPromptRuleReplacementPlaceholder')"
          :rows="2"
          :encode="rule.literal ? undefined : escapeReplacement"
          @update:model-value="setRule(index, { ...rule, replacement: $event })"
        />
      </li>
    </ol>
    <p v-if="incomplete" class="text-xs text-amber-400">
      {{ t('models.systemPromptRuleIncomplete') }}
    </p>
    <button
      type="button"
      class="inline-flex items-center gap-1 rounded bg-raised px-2.5 py-1 text-xs text-gray-400 transition hover:text-gray-200"
      @click="rules = [...rules, emptyRule()]"
    >
      <UiIcon name="add" :size="12" />{{ t('models.systemPromptRuleAdd') }}
    </button>
    <p class="text-xs leading-5 text-gray-500">{{ help }}</p>
  </div>
</template>
