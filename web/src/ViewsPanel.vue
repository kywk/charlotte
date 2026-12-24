<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { ElButton } from 'element-plus'
import { useDesk } from './desk'
import { columns, fixedColumns, formFilters, usePreferences, viewFilters, type Column, type View } from './preferences'

const emit = defineEmits<{ apply: [] }>()
const prefs = usePreferences()
const desk = useDesk()
const picked = shallowRef('')
const name = shallowRef('')
const notice = shallowRef('')
const views = computed(() => prefs.data?.views ?? [])
const view = computed(() => views.value.find(item => item.name === picked.value))
const shown = (column: Column) => prefs.data?.columns.includes(column) ?? true
// Another device may have removed the chosen view.
watch(views, () => { if (!view.value) picked.value = '' })

async function change(next: (list: View[]) => View[], done: string) {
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
  const search = desk.filters.q ? '搜尋文字不會儲存。' : ''
  if (await change(list => [...list.filter(item => !same(item.name, title)),
    { name: title, filters, default: !!list.find(item => same(item.name, title))?.default }],
  `已儲存「${title}」。${search}`)) {
    picked.value = title
    name.value = ''
  }
}
async function rename() {
  const from = picked.value
  const to = name.value
  if (!from || !to) return
  if (await change(list => list.map(item => item.name === from ? { ...item, name: to } : item), `已改名為「${to}」。`)) {
    picked.value = to
    name.value = ''
  }
}
function remove() {
  const title = picked.value
  if (!title || !window.confirm(`確定刪除篩選「${title}」？`)) return
  void change(list => list.filter(item => item.name !== title), `已刪除「${title}」。`)
}
function setDefault() {
  const title = picked.value
  const on = !view.value?.default
  void change(list => list.map(item => ({ ...item, default: on && item.name === title })),
    on ? `「${title}」會在登入後自動套用。` : '已取消預設篩選。')
}
</script>

<template>
  <details class="views">
    <summary>儲存的篩選與顯示欄位</summary>
    <p v-if="!prefs.data" class="sub">尚未讀到個人偏好。</p>
    <fieldset v-else :disabled="prefs.busy">
      <div class="row" role="group" aria-label="顯示欄位">
        <label v-for="(label, key) in columns" :key="key">
          <input type="checkbox" :checked="shown(key)" :disabled="fixedColumns.includes(key)"
            @change="toggle(key, ($event.target as HTMLInputElement).checked)"> {{ label }}
        </label>
      </div>
      <label>儲存的篩選<select v-model="picked">
        <option value="">{{ views.length ? '選擇篩選' : '尚無儲存的篩選' }}</option>
        <option v-for="item in views" :key="item.name" :value="item.name">{{ item.name }}{{ item.default ? '（預設）' : '' }}</option>
      </select></label>
      <div class="row">
        <ElButton :disabled="!view" @click="apply">套用</ElButton>
        <ElButton :disabled="!view" @click="setDefault">{{ view?.default ? '取消預設' : '設為預設' }}</ElButton>
        <ElButton :disabled="!view" @click="remove">刪除</ElButton>
      </div>
      <label>篩選名稱<input v-model.trim="name" maxlength="50" @keydown.enter.prevent="save"></label>
      <div class="row">
        <ElButton :disabled="!name" @click="save">儲存目前條件</ElButton>
        <ElButton :disabled="!view || !name" @click="rename">改名</ElButton>
      </div>
      <p class="sub">同名會取代原篩選。搜尋文字可能含案號或追蹤碼，不會儲存。受理起迄存固定日期。</p>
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
