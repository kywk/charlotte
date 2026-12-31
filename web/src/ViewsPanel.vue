<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { ElButton } from 'element-plus'
import { useDesk } from './desk'
import { t, useMessage } from './i18n'
import { columns, fixedColumns, formFilters, usePreferences, viewFilters, type Column, type View } from './preferences'

const emit = defineEmits<{ apply: [] }>()
const prefs = usePreferences()
const desk = useDesk()
const picked = shallowRef('')
const name = shallowRef('')
const notice = useMessage()
const views = computed(() => prefs.data?.views ?? [])
const view = computed(() => views.value.find(item => item.name === picked.value))
const shown = (column: Column) => prefs.data?.columns.includes(column) ?? true
// Another device may have removed the chosen view.
watch(views, () => { if (!view.value) picked.value = '' })

async function change(next: (list: View[]) => View[], done: () => string) {
  notice.value = ''
  const saved = await prefs.update(current => ({ ...current, views: next(current.views) }))
  if (saved) notice.value = done
  return saved
}
const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase()

function toggle(column: Column, on: boolean) {
  void prefs.update(current => ({
    ...current, columns: on ? [...new Set([...current.columns, column])] : current.columns.filter(item => item !== column),
  }))
}
function apply() {
  if (!view.value) return
  desk.filters = formFilters(view.value)
  emit('apply')
}
async function save() {
  const title = name.value
  if (!title) return
  const filters = viewFilters(desk.filters)
  const searched = !!desk.filters.q
  if (await change(list => [...list.filter(item => !same(item.name, title)),
    { name: title, filters, default: !!list.find(item => same(item.name, title))?.default }],
  () => t('views.saved', { title, note: searched ? t('views.noWords') : '' }))) {
    picked.value = title
    name.value = ''
  }
}
async function rename() {
  const from = picked.value
  const to = name.value
  if (!from || !to) return
  if (await change(list => list.map(item => item.name === from ? { ...item, name: to } : item), () => t('views.renamed', { name: to }))) {
    picked.value = to
    name.value = ''
  }
}
function remove() {
  const title = picked.value
  if (!title || !window.confirm(t('views.deleteConfirm', { title }))) return
  void change(list => list.filter(item => item.name !== title), () => t('views.deleted', { title }))
}
function setDefault() {
  const title = picked.value
  const on = !view.value?.default
  void change(list => list.map(item => ({ ...item, default: on && item.name === title })),
    () => on ? t('views.isDefault', { title }) : t('views.noDefault'))
}
</script>

<template>
  <details class="views">
    <summary>{{ t('views.title') }}</summary>
    <p v-if="!prefs.data" class="sub">{{ t('views.unread') }}</p>
    <fieldset v-else :disabled="prefs.busy">
      <div class="row" role="group" :aria-label="t('views.columns')">
        <label v-for="(label, key) in columns" :key="key">
          <input type="checkbox" :checked="shown(key)" :disabled="fixedColumns.includes(key)"
            @change="toggle(key, ($event.target as HTMLInputElement).checked)"> {{ label }}
        </label>
      </div>
      <label>{{ t('views.label') }}<select v-model="picked">
        <option value="">{{ views.length ? t('views.choose') : t('views.none') }}</option>
        <option v-for="item in views" :key="item.name" :value="item.name">{{ item.name }}{{ item.default ? t('views.default') : '' }}</option>
      </select></label>
      <div class="row">
        <ElButton :disabled="!view" @click="apply">{{ t('views.apply') }}</ElButton>
        <ElButton :disabled="!view" @click="setDefault">{{ view?.default ? t('views.unsetDefault') : t('views.setDefault') }}</ElButton>
        <ElButton :disabled="!view" @click="remove">{{ t('common.delete') }}</ElButton>
      </div>
      <label>{{ t('views.name') }}<input v-model.trim="name" maxlength="50" @keydown.enter.prevent="save"></label>
      <div class="row">
        <ElButton :disabled="!name" @click="save">{{ t('views.save') }}</ElButton>
        <ElButton :disabled="!view || !name" @click="rename">{{ t('views.rename') }}</ElButton>
      </div>
      <p class="sub">{{ t('views.hint') }}</p>
    </fieldset>
    <p role="status">{{ notice }}</p>
  </details>
</template>

<style scoped>
.views { margin-top: 16px; }
summary { cursor: pointer; color: var(--accent); min-height: 32px; }
.row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 16px; margin: 10px 0; }
.row label { margin: 0; font-weight: 400; }
.row .el-button { margin: 0; }
</style>
