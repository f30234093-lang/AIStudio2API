<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import { useConsole } from '@/console'
import { useI18n } from '@/i18n'
import { maxSystemPromptBytes } from '@/systemPrompts'
import UiIcon from './UiIcon.vue'

const text = defineModel<string>({ required: true })
const props = defineProps<{
  label: string
  placeholder: string
  rows: number
  // encode 改写从文件读入的文字，省略时原样填入
  encode?: ((text: string) => string) | undefined
}>()

const { t } = useI18n()
const { showNotice } = useConsole()
const id = useId()
const fileInput = ref<HTMLInputElement>()
// imported 是最近一次从文件填入的文件名与文字，encoded 表示填入时经 encode 改写过
const imported = ref<{ name: string; text: string; encoded: boolean } | null>(null)
// importedNote 说明当前文字来自哪个文件，填入后改动过时为空
const importedNote = computed(() => {
  const file = imported.value
  if (file === null || file.text !== text.value) return ''
  return t(
    file.encoded ? 'models.systemPromptFileEscaped' : 'models.systemPromptFileFilled',
  ).replace('{name}', () => file.name)
})

// readFile 用 UTF-8 文本文件的内容覆盖文字，换行统一为 \n；文件过大或不是 UTF-8 文本时提示并保留原有文字
async function readFile(file: File): Promise<void> {
  if (file.size > maxSystemPromptBytes) {
    showNotice(
      t('models.systemPromptFileTooLarge').replace('{name}', () => file.name),
      'error',
    )
    return
  }
  let content: string
  try {
    content = new TextDecoder('utf-8', { fatal: true }).decode(await file.arrayBuffer())
  } catch {
    showNotice(
      t('models.systemPromptFileInvalid').replace('{name}', () => file.name),
      'error',
    )
    return
  }
  content = content.replace(/\r\n?/g, '\n')
  const filled = props.encode?.(content) ?? content
  text.value = filled
  imported.value = { name: file.name, text: filled, encoded: filled !== content }
}

// choose 读取选中的文件，并清空选择以便再次选择同一文件
function choose(event: Event): void {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (file) void readFile(file)
  input.value = ''
}

// drop 读取拖入的第一个文件，拖入文字时保留浏览器的默认行为；所在表单项不可编辑时不读取
function drop(event: DragEvent): void {
  const file = event.dataTransfer?.files[0]
  if (!file) return
  event.preventDefault()
  if (!(event.currentTarget as HTMLElement).closest('fieldset:disabled')) void readFile(file)
}

// allowDrop 在拖动文件经过时允许放下
function allowDrop(event: DragEvent): void {
  if (event.dataTransfer?.types.includes('Files')) event.preventDefault()
}
</script>

<!-- PromptTextArea 是带标签的多行提示词输入：可以手填，也可以选择或拖入 .md、.txt 文件填入；高度至少为 rows 行，支持 field-sizing 的浏览器中随内容增长到上限 -->
<template>
  <div @dragover="allowDrop" @drop="drop">
    <div class="mb-1 flex items-center justify-between gap-2">
      <label :for="id" class="shrink-0 text-xs text-gray-400">{{ label }}</label>
      <div class="flex min-w-0 items-center gap-2">
        <span
          v-if="importedNote"
          v-tooltip.overflow="importedNote"
          role="status"
          class="truncate text-xs text-gray-500"
          >{{ importedNote }}</span
        >
        <button
          type="button"
          class="inline-flex shrink-0 items-center gap-1 rounded px-1.5 py-0.5 text-xs text-blue-400 transition hover:bg-raised hover:text-blue-300"
          @click="fileInput!.click()"
        >
          <UiIcon name="chooseFiles" :size="12" />{{ t('models.systemPromptFile') }}
        </button>
      </div>
      <input
        ref="fileInput"
        class="hidden"
        type="file"
        accept=".md,.markdown,.txt,text/markdown,text/plain"
        @change="choose"
      />
    </div>
    <textarea
      :id="id"
      v-model="text"
      class="field-sizing-content block max-h-96 w-full resize-y rounded-md border border-line bg-canvas px-2.5 py-1.5 text-xs leading-5 text-white transition focus:border-blue-500 focus:outline-none"
      :placeholder="placeholder"
      :rows="rows"
      :style="{ minHeight: `calc(${rows} * 1.25rem + 0.875rem)` }"
      spellcheck="false"
    />
  </div>
</template>
