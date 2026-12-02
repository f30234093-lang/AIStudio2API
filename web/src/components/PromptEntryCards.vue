<script setup lang="ts" generic="T">
import { computed, ref, shallowRef, useId, watch } from 'vue'
import { useConsole } from '@/console'
import { useI18n } from '@/i18n'
import DisclosureChevron from './DisclosureChevron.vue'
import UiCollapse from './UiCollapse.vue'
import UiIcon from './UiIcon.vue'

const props = defineProps<{
  value: string
  // locked 表示取值由环境变量决定，各项全部展开供查看
  locked: boolean
  // label 是整个设置的名称，用于 JSON 文本框
  label: string
  keyLabel: string
  keyPlaceholder: string
  // suggestions 是添加与改名时建议的键，label 为空时只显示键
  suggestions: { value: string; label: string }[]
  jsonPlaceholder: string
  invalidText: string
  // parse 解析 JSON 文本，格式不符时返回 null；format 写回 JSON 文本
  parse: (value: string) => Map<string, T> | null
  format: (entries: Map<string, T>) => string
  normalizeKey: (key: string) => string
  // create 返回为键新添加的一项
  create: (key: string) => T
  // badge 是键旁的说明，没有时为空；summary 是收起时显示的内容概要
  badge: (key: string, entry: T) => string
  summary: (entry: T) => string
  // unfinished 判断一项还不能保存
  unfinished: (entry: T) => boolean
}>()
const emit = defineEmits<{ change: [value: string] }>()
defineSlots<{
  default(slot: { entry: T; set: (entry: T) => void }): unknown
  // note 是有多项时列表下方的说明
  note?(): unknown
}>()

const { t } = useI18n()
const { showNotice } = useConsole()
const keyList = useId()
const fieldClass =
  'w-full min-w-0 rounded-md border border-line bg-canvas px-2.5 py-1.5 text-xs text-white transition focus:border-blue-500 focus:outline-none'

const parsed = computed(() => props.parse(props.value))
// entries 是编辑中的各项，JSON 无效时保留最近一次有效的内容
const entries = shallowRef(parsed.value ?? new Map<string, T>())
// asJSON 表示直接编辑 JSON 文本
const asJSON = ref(parsed.value === null)
watch(
  () => props.value,
  (value) => {
    if (parsed.value !== null && value !== props.format(entries.value)) entries.value = parsed.value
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
function commit(next: Map<string, T>): void {
  entries.value = next
  emit('change', props.format(next))
}

// set 写回一项的内容
function set(key: string, entry: T): void {
  commit(new Map(entries.value).set(key, entry))
}

// remove 删除一项
function remove(key: string): void {
  opened.value.delete(key)
  commit(new Map([...entries.value].filter(([other]) => other !== key)))
}

// rename 改写一项的键并保持位置，键为空或已有配置时还原输入框
function rename(key: string, input: HTMLInputElement): void {
  if (!entries.value.has(key)) return
  const next = props.normalizeKey(input.value)
  if (next === '' || (next !== key && taken(next))) {
    input.value = key
    return
  }
  input.value = next
  if (next === key) return
  if (opened.value.delete(key)) opened.value.add(next)
  commit(new Map([...entries.value].map(([other, entry]) => [other === key ? next : other, entry])))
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

// newKey 是待添加的键
const newKey = ref('')

// add 为填写的键添加一项并展开，键已有配置时展开原有的一项
function add(): void {
  const key = props.normalizeKey(newKey.value)
  if (key === '') return
  opened.value.add(key)
  if (taken(key)) return
  newKey.value = ''
  commit(new Map(entries.value).set(key, props.create(key)))
}
</script>

<!-- PromptEntryCards 编辑以名称为键的 JSON 对象设置：逐项展开编辑、改名、添加与删除，也可以切换为直接编辑 JSON；各项的内容由默认插槽编辑 -->
<template>
  <div class="space-y-2">
    <template v-if="asJSON">
      <textarea
        v-model.trim="json"
        :class="[
          fieldClass,
          'field-sizing-content max-h-[32rem] min-h-36 resize-y font-mono leading-5',
        ]"
        :aria-label="label"
        :aria-invalid="parsed === null"
        :placeholder="jsonPlaceholder"
        rows="6"
        spellcheck="false"
      />
      <p v-if="parsed === null" class="text-xs text-red-300">
        {{ invalidText }}
      </p>
    </template>
    <template v-else>
      <div
        v-for="[key, entry] in entries"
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
            <span v-if="badge(key, entry)" class="shrink-0 text-gray-400">{{
              badge(key, entry)
            }}</span>
            <span class="min-w-0 flex-1 truncate text-gray-500">{{ summary(entry) }}</span>
            <UiIcon
              v-if="unfinished(entry)"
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
              <span class="mb-1 block text-xs text-gray-400">{{ keyLabel }}</span>
              <input
                :value="key"
                :class="[fieldClass, 'font-mono']"
                :list="keyList"
                autocomplete="off"
                spellcheck="false"
                @change="rename(key, $event.target as HTMLInputElement)"
                @keydown.enter.prevent="rename(key, $event.target as HTMLInputElement)"
              />
            </label>
            <slot :entry="entry" :set="(next: T) => set(key, next)" />
          </div>
        </UiCollapse>
      </div>
      <div class="flex gap-1.5">
        <input
          v-model="newKey"
          :class="[fieldClass, 'font-mono']"
          :list="keyList"
          :aria-label="keyLabel"
          :placeholder="keyPlaceholder"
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
      <p v-if="entries.size > 1 && $slots.note" class="text-xs text-gray-500">
        <slot name="note" />
      </p>
      <datalist :id="keyList">
        <option
          v-for="option in suggestions.filter(({ value: key }) => !entries.has(key))"
          :key="option.value"
          :value="option.value"
        >
          {{ option.label }}
        </option>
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
