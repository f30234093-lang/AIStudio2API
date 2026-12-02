<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useConsole } from '@/console'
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
import DisclosureChevron from './DisclosureChevron.vue'
import SystemPromptEditor from './SystemPromptEditor.vue'
import UiCollapse from './UiCollapse.vue'
import UiIcon from './UiIcon.vue'

const props = defineProps<{
  value: string
  models: string[]
  // locked 表示取值由环境变量决定，各项全部展开供查看
  locked: boolean
}>()
const emit = defineEmits<{ change: [value: string] }>()

const { t } = useI18n()
const { showNotice } = useConsole()
const modelList = useId()
const fieldClass =
  'w-full min-w-0 rounded-md border border-line bg-canvas px-2.5 py-1.5 text-xs text-white transition focus:border-blue-500 focus:outline-none'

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

const parsed = computed(() => parseSystemPromptDraft(props.value))
// entries 是编辑中的各项，JSON 无效时保留最近一次有效的内容
const entries = ref(parsed.value ?? new Map<string, SystemPrompt>())
// asJSON 表示直接编辑 JSON 文本
const asJSON = ref(parsed.value === null)
watch(
  () => props.value,
  (value) => {
    if (parsed.value !== null && value !== serialize(entries.value)) entries.value = parsed.value
  },
)

// json 是直接编辑的 JSON 文本
const json = computed({ get: () => props.value, set: (value) => emit('change', value) })

// opened 是已展开的各项的键
const opened = ref(new Set<string>())

// toggle 展开或收起一项
function toggle(key: string): void {
  if (!opened.value.delete(key)) opened.value.add(key)
}

// commit 换上新的各项并写回
function commit(next: Map<string, SystemPrompt>): void {
  entries.value = next
  emit('change', serialize(next))
}

// set 写回一项的内容
function set(key: string, prompt: SystemPrompt): void {
  commit(new Map(entries.value).set(key, prompt))
}

// remove 删除一项
function remove(key: string): void {
  opened.value.delete(key)
  commit(new Map([...entries.value].filter(([other]) => other !== key)))
}

// rename 改写一项的键并保持位置，键为空或已有配置时还原输入框
function rename(key: string, input: HTMLInputElement): void {
  if (!entries.value.has(key)) return
  const next = normalizeModelKey(input.value)
  if (next === '' || (next !== key && taken(next))) {
    input.value = key
    return
  }
  input.value = next
  if (next === key) return
  if (opened.value.delete(key)) opened.value.add(next)
  commit(
    new Map([...entries.value].map(([other, prompt]) => [other === key ? next : other, prompt])),
  )
}

// taken 判断键是否已有配置，已有时提示
function taken(key: string): boolean {
  if (!entries.value.has(key)) return false
  showNotice(
    t('settings.systemPromptKeyTaken').replace('{key}', () => key),
    'error',
  )
  return true
}

// newKey 是待添加的模型 ID 或通配项
const newKey = ref('')

// add 为填写的键添加一项并展开，键已有配置时展开原有的一项
function add(): void {
  const key = normalizeModelKey(newKey.value)
  if (key === '') return
  opened.value.add(key)
  if (taken(key)) return
  newKey.value = ''
  commit(new Map(entries.value).set(key, { mode: 'replace', text: '', rules: [emptyRule()] }))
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

<!-- SystemPromptEntries 编辑 MODEL_SYSTEM_PROMPTS 的各项：按模型 ID 或通配项逐项展开编辑，也可以切换为直接编辑 JSON -->
<template>
  <div class="space-y-2">
    <template v-if="asJSON">
      <textarea
        v-model.trim="json"
        :class="[
          fieldClass,
          'field-sizing-content max-h-[32rem] min-h-36 resize-y font-mono leading-5',
        ]"
        :aria-label="t('settings.modelSystemPrompts')"
        :aria-invalid="parsed === null"
        placeholder='{"gemini-4-*": {"mode": "prepend", "text": "…"}}'
        rows="6"
        spellcheck="false"
      />
      <p v-if="parsed === null" class="text-xs text-red-300">
        {{ t('settings.modelSystemPromptsInvalid') }}
      </p>
    </template>
    <template v-else>
      <div
        v-for="[key, prompt] in entries"
        :key="key"
        class="rounded-md border border-line bg-panel"
      >
        <div class="flex items-center gap-1 pr-1.5">
          <button
            type="button"
            class="flex min-w-0 flex-1 items-center gap-2 px-2.5 py-2 text-left text-xs"
            :aria-expanded="locked || opened.has(key)"
            @click="toggle(key)"
          >
            <DisclosureChevron :open="locked || opened.has(key)" class="text-gray-500">
              <UiIcon name="chevronRight" :size="12" />
            </DisclosureChevron>
            <span class="max-w-[60%] shrink-0 truncate font-mono text-white">{{ key }}</span>
            <span v-if="key === '*'" class="shrink-0 text-gray-400">{{
              t('settings.systemPromptAllModels')
            }}</span>
            <span class="min-w-0 flex-1 truncate text-gray-500">{{ summary(prompt) }}</span>
            <UiIcon
              v-if="unfinished(prompt)"
              name="warning"
              :size="13"
              class="shrink-0 text-amber-400"
              :aria-label="t('settings.systemPromptUnfinished')"
            />
          </button>
          <button
            v-tooltip="t('common.delete')"
            type="button"
            class="rounded-md p-1.5 text-gray-500 transition hover:bg-raised hover:text-gray-200"
            :aria-label="t('common.delete')"
            @click="remove(key)"
          >
            <UiIcon name="trash" :size="14" />
          </button>
        </div>
        <UiCollapse :open="locked || opened.has(key)">
          <div class="space-y-2.5 border-t border-line p-2.5">
            <label class="block">
              <span class="mb-1 block text-xs text-gray-400">{{
                t('settings.systemPromptKey')
              }}</span>
              <input
                :value="key"
                :class="[fieldClass, 'font-mono']"
                :list="modelList"
                autocomplete="off"
                spellcheck="false"
                @change="rename(key, $event.target as HTMLInputElement)"
                @keydown.enter.prevent="rename(key, $event.target as HTMLInputElement)"
              />
            </label>
            <SystemPromptEditor :model-value="prompt" @update:model-value="set(key, $event)" />
            <p v-if="blank(prompt)" class="text-xs text-amber-400">
              {{
                t(
                  prompt.mode === 'replace'
                    ? 'settings.systemPromptNoRules'
                    : 'settings.systemPromptEmptyText',
                )
              }}
            </p>
          </div>
        </UiCollapse>
      </div>
      <div class="flex gap-1.5">
        <input
          v-model="newKey"
          :class="[fieldClass, 'font-mono']"
          :list="modelList"
          :aria-label="t('settings.systemPromptKey')"
          :placeholder="t('settings.systemPromptKeyPlaceholder')"
          autocomplete="off"
          spellcheck="false"
          @keydown.enter.prevent="add"
        />
        <button
          type="button"
          class="flex shrink-0 items-center gap-1.5 rounded-md border border-dashed border-line px-2.5 py-1.5 text-xs text-gray-400 transition hover:border-gray-600 hover:text-gray-200 disabled:opacity-50"
          :disabled="newKey.trim() === ''"
          @click="add"
        >
          <UiIcon name="add" :size="13" />
          {{ t('settings.systemPromptAdd') }}
        </button>
      </div>
      <p v-if="entries.size > 1" class="text-xs text-gray-500">
        {{ t('settings.systemPromptOneEntry') }}
      </p>
      <datalist :id="modelList">
        <option v-if="!entries.has('*')" value="*">
          {{ t('settings.systemPromptAllModels') }}
        </option>
        <option v-for="model in models" :key="model" :value="model" />
      </datalist>
    </template>
    <button
      type="button"
      class="text-xs text-gray-500 transition hover:text-gray-200 disabled:opacity-50"
      :disabled="asJSON && parsed === null"
      @click="asJSON = !asJSON"
    >
      {{ t(asJSON ? 'settings.systemPromptEditEntries' : 'settings.systemPromptEditJSON') }}
    </button>
  </div>
</template>
