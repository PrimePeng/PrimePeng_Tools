<template>
  <div class="sp">
    <!-- 顶部栏 -->
    <div class="sp-top">
      <button class="back" type="button" @click="goBack">
        <AppIcon name="chevron" class="back-arrow" :size="16" /> 返回
      </button>
      <div class="sp-title">
        插件设置<span class="sp-name">· {{ name }}</span>
      </div>
      <div class="sp-mode" :class="mode">
        {{ mode === 'iframe' ? '插件自渲染' : '主程序统一渲染' }}
      </div>
    </div>

    <div v-if="loading" class="sp-loading">
      <span class="spin"></span> 加载中…
    </div>
    <div v-else-if="error" class="sp-error">
      <AppIcon name="close" :size="16" /> {{ error }}
    </div>

    <!-- iframe 模式：插件自带设置页 -->
    <iframe v-else-if="mode === 'iframe'" :src="url" class="sp-frame" title="插件设置页"></iframe>

    <!-- schema 模式：主程序渲染的标准化表单 -->
    <div v-else class="sp-form">
      <!-- 插件信息卡 -->
      <div class="hero">
        <div class="hero-avatar">{{ initialChar }}</div>
        <div class="hero-meta">
          <div class="hero-name">
            {{ plugin?.name }}
            <span class="hero-ver">v{{ plugin?.version }}</span>
          </div>
          <div class="hero-desc">{{ plugin?.description || '暂无描述' }}</div>
        </div>
        <div class="hero-status" :class="statusKey">
          <span class="dot"></span>{{ statusText }}
        </div>
      </div>

      <!-- 空状态 -->
      <div v-if="groups.length === 0" class="empty">
        该插件暂无可配置项。
      </div>

      <!-- 分组表单 -->
      <div v-for="g in groups" :key="g.name" class="section">
        <div class="section-head">
          <AppIcon name="folder" :size="15" /> {{ g.name }}
        </div>
        <div class="section-body">
          <div
            v-for="f in g.fields"
            :key="f.key"
            class="field"
            :class="{ changed: isDirty(f.key) }"
          >
            <label class="f-label">
              {{ f.label }}<span v-if="f.required" class="req">*</span>
            </label>

            <div class="control">
              <!-- 多行文本 -->
              <textarea
                v-if="f.type === 'textarea'"
                v-model="form[f.key]"
                class="inp"
                rows="3"
                :placeholder="f.placeholder || f.default || ''"
              ></textarea>

              <!-- 开关 -->
              <label v-else-if="f.type === 'boolean'" class="switch">
                <input
                  type="checkbox"
                  :checked="form[f.key] === 'true'"
                  @change="(e: any) => (form[f.key] = e.target.checked ? 'true' : 'false')"
                />
                <span class="track"><span class="thumb"></span></span>
                <span class="switch-text">{{ form[f.key] === 'true' ? '开启' : '关闭' }}</span>
              </label>

              <!-- 下拉选择 -->
              <select
                v-else-if="f.type === 'select'"
                v-model="form[f.key]"
                class="inp select"
              >
                <option v-for="o in f.options || []" :key="o" :value="o">{{ o }}</option>
              </select>

              <!-- 文本 / 密码 / 数字 -->
              <div v-else class="inp-wrap">
                <input
                  v-model="form[f.key]"
                  class="inp"
                  :type="isMasked(f) && !show[f.key] ? 'password' : (f.type === 'number' ? 'number' : 'text')"
                  :placeholder="f.placeholder || f.default || ''"
                />
                <button
                  v-if="isMasked(f)"
                  type="button"
                  class="eye"
                  :title="show[f.key] ? '隐藏' : '显示'"
                  @click="show[f.key] = !show[f.key]"
                >
                  <AppIcon :name="show[f.key] ? 'eye' : 'eye'" :size="15" />
                </button>
              </div>
            </div>

            <div v-if="f.help" class="f-help">{{ f.help }}</div>
          </div>
        </div>
      </div>

      <!-- 粘性保存栏 -->
      <div class="sp-foot">
        <div class="foot-tip" :class="{ dirty: dirty }">
          <span class="tip-dot"></span>
          {{ dirty ? '有未保存的修改' : '所有修改已保存' }}
        </div>
        <div class="foot-actions">
          <button class="btn-ghost" :disabled="!dirty || saving" @click="reset">重置</button>
          <button class="btn-primary" :disabled="!dirty || saving" @click="save">
            {{ saving ? '保存中…' : '保存设置' }}
          </button>
        </div>
      </div>
    </div>

    <!-- 轻提示 -->
    <transition name="toast">
      <div v-if="toast" class="toast" :class="toast.type">{{ toast.msg }}</div>
    </transition>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AppIcon from '@/components/AppIcon.vue'
import {
  listPlugins,
  getPluginSettings,
  savePluginSettings,
  type SettingField,
  type PluginInfo,
} from '@/api/plugins'

const route = useRoute()
const router = useRouter()
const name = (route.params.name as string) || ''

const loading = ref(true)
const error = ref('')
const mode = ref<'iframe' | 'schema'>('schema')
const url = ref('')

const plugin = ref<PluginInfo | null>(null)
const schema = ref<SettingField[]>([])
const form = reactive<Record<string, string>>({})
const initial = reactive<Record<string, string>>({})
const show = reactive<Record<string, boolean>>({})
const saving = ref(false)

const toast = ref<{ msg: string; type: 'ok' | 'err' } | null>(null)
let toastTimer: any = null

// 把字段按 group 聚类（保持声明顺序）。
const groups = computed(() => {
  const map = new Map<string, SettingField[]>()
  for (const f of schema.value) {
    const g = f.group || '基础配置'
    if (!map.has(g)) map.set(g, [])
    map.get(g)!.push(f)
  }
  return Array.from(map.entries()).map(([gname, fields]) => ({ name: gname, fields }))
})

const dirty = computed(() =>
  schema.value.some((f) => (form[f.key] ?? '') !== (initial[f.key] ?? '')),
)
function isDirty(key: string) {
  return (form[key] ?? '') !== (initial[key] ?? '')
}
function isMasked(f: SettingField) {
  return f.type === 'password' || f.secret === true
}

const initialChar = computed(() => (name ? name[0].toUpperCase() : 'P'))
function goBack() {
  router.push({ name: 'plugins' })
}

// token 桥：供插件自渲染页（iframe 模式）调用宿主设置 API。
function bridgeToken() {
  const token = localStorage.getItem('token')
  if (!token) return
  document.cookie = `gongju_token=${encodeURIComponent(token)}; path=/; max-age=86400`
}

function showToast(msg: string, type: 'ok' | 'err' = 'ok') {
  toast.value = { msg, type }
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => (toast.value = null), 2600)
}

// 插件状态展示。
const statusKey = computed(() => {
  const s = plugin.value?.status
  if (s === 'running') return 'on'
  if (s === 'error') return 'err'
  if (s === 'missing') return 'miss'
  return 'off'
})
const statusText = computed(() => {
  switch (plugin.value?.status) {
    case 'running': return '运行中'
    case 'disabled': return '已停用'
    case 'missing': return '缺失'
    case 'error': return '异常'
    default: return plugin.value?.status || '未知'
  }
})

function applyValues(values: Record<string, string>) {
  for (const f of schema.value) {
    const v = values[f.key] ?? f.default ?? ''
    form[f.key] = v
    initial[f.key] = v
    show[f.key] = false
  }
}

async function loadSchema() {
  const res = await getPluginSettings(name)
  schema.value = (res.schema as SettingField[]) || []
  applyValues(res.values || {})
}

onMounted(async () => {
  bridgeToken()
  try {
    const list = await listPlugins()
    const p = list.find((x) => x.name === name)
    if (!p) {
      error.value = `未找到插件「${name}」`
      return
    }
    plugin.value = p
    if (p.settings_page && p.settings_url) {
      mode.value = 'iframe'
      url.value = p.settings_url
    } else {
      mode.value = 'schema'
      await loadSchema()
    }
  } catch (e: any) {
    error.value = '加载失败：' + (e?.message || e)
  } finally {
    loading.value = false
  }
})

function reset() {
  for (const f of schema.value) form[f.key] = initial[f.key] ?? ''
}

async function save() {
  saving.value = true
  try {
    const payload: Record<string, string> = {}
    for (const f of schema.value) {
      const v = (form[f.key] ?? '').trim()
      if (f.required && v === '') {
        showToast(`「${f.label}」为必填项`, 'err')
        saving.value = false
        return
      }
      payload[f.key] = v
    }
    await savePluginSettings(name, payload)
    for (const f of schema.value) initial[f.key] = form[f.key]
    showToast('设置已保存', 'ok')
  } catch (e: any) {
    showToast('保存失败：' + (e?.message || e), 'err')
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.sp {
  display: flex;
  flex-direction: column;
  min-height: calc(100vh - 48px);
  background: var(--bg);
}
.sp-top {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 14px 22px;
  background: var(--card);
  border-bottom: 1px solid var(--border);
  position: sticky;
  top: 0;
  z-index: 5;
}
.back {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  height: 32px;
  padding: 0 12px;
  border-radius: 6px;
  border: 1px solid var(--border);
  background: var(--card);
  color: var(--text-2);
  font-size: 13px;
  cursor: pointer;
}
.back:hover {
  color: var(--primary);
  border-color: var(--primary);
}
.back-arrow {
  transform: rotate(180deg);
}
.sp-title {
  font-size: 15px;
  font-weight: 600;
  color: var(--text);
}
.sp-name {
  color: var(--primary);
}
.sp-mode {
  margin-left: auto;
  font-size: 12px;
  padding: 3px 10px;
  border-radius: 999px;
  background: #f1f3f7;
  color: var(--text-3);
}
.sp-mode.iframe {
  background: #f3e8fb;
  color: #af52de;
}
.sp-loading,
.sp-error {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  color: var(--text-3);
  font-size: 14px;
  padding: 40px;
}
.sp-error {
  color: var(--red);
}
.spin {
  width: 16px;
  height: 16px;
  border: 2px solid var(--border-2);
  border-top-color: var(--primary);
  border-radius: 50%;
  animation: spin 0.7s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
.sp-frame {
  flex: 1;
  width: 100%;
  border: none;
  background: var(--card);
}

/* schema 表单 */
.sp-form {
  width: 100%;
  max-width: 760px;
  margin: 0 auto;
  padding: 22px;
  box-sizing: border-box;
  flex: 1;
}
.hero {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 20px;
  border-radius: var(--radius-card);
  background: linear-gradient(135deg, #eef2fe 0%, #f6f8ff 60%, var(--card) 100%);
  border: 1px solid var(--border);
  margin-bottom: 18px;
}
.hero-avatar {
  flex-shrink: 0;
  width: 52px;
  height: 52px;
  border-radius: 14px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 22px;
  font-weight: 700;
  color: #fff;
  background: linear-gradient(135deg, #2b5cfe, #5b82ff);
  box-shadow: 0 6px 16px rgba(43, 92, 254, 0.28);
}
.hero-meta {
  flex: 1;
  min-width: 0;
}
.hero-name {
  font-size: 17px;
  font-weight: 700;
  color: var(--text);
  display: flex;
  align-items: baseline;
  gap: 8px;
}
.hero-ver {
  font-size: 12px;
  font-weight: 500;
  color: var(--text-3);
}
.hero-desc {
  margin-top: 5px;
  font-size: 13px;
  line-height: 1.6;
  color: var(--text-2);
}
.hero-status {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  padding: 5px 12px;
  border-radius: 999px;
  background: var(--card);
  border: 1px solid var(--border);
  color: var(--text-2);
}
.hero-status .dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #c4c9d4;
}
.hero-status.on {
  color: #1f9d57;
}
.hero-status.on .dot {
  background: #34c77b;
}
.hero-status.err {
  color: var(--red);
}
.hero-status.err .dot {
  background: var(--red);
}
.hero-status.miss {
  color: #ff9933;
}
.hero-status.miss .dot {
  background: #ff9933;
}

.section {
  background: var(--card);
  border: 1px solid var(--border);
  border-radius: var(--radius-card);
  margin-bottom: 16px;
  overflow: hidden;
}
.section-head {
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 13px 18px;
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
  background: #fafbfe;
  border-bottom: 1px solid var(--border);
}
.section-head :deep(svg) {
  color: var(--primary);
}
.section-body {
  padding: 8px 18px 18px;
}
.field {
  padding: 14px 0;
  border-bottom: 1px dashed var(--border);
}
.field:last-child {
  border-bottom: none;
}
.field.changed .f-label::after {
  content: '已修改';
  margin-left: 8px;
  font-size: 11px;
  font-weight: 500;
  color: #ff9933;
  background: #fff4e8;
  padding: 1px 7px;
  border-radius: 999px;
}
.f-label {
  display: block;
  font-size: 13px;
  font-weight: 500;
  color: var(--text);
  margin-bottom: 8px;
}
.req {
  color: var(--red);
  margin-left: 2px;
}
.control {
  width: 100%;
}
.inp {
  width: 100%;
  padding: 9px 12px;
  font-size: 13px;
  color: var(--text);
  background: var(--card);
  border: 1px solid var(--border-2);
  border-radius: var(--radius-btn);
  outline: none;
  font-family: inherit;
  box-sizing: border-box;
  transition: border-color 0.15s, box-shadow 0.15s;
  resize: vertical;
}
.inp:focus {
  border-color: var(--primary);
  box-shadow: 0 0 0 3px rgba(43, 92, 254, 0.12);
}
.inp-wrap {
  position: relative;
}
.inp-wrap .inp {
  padding-right: 42px;
}
.eye {
  position: absolute;
  right: 6px;
  top: 50%;
  transform: translateY(-50%);
  width: 30px;
  height: 30px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--text-3);
  background: transparent;
  border: none;
  border-radius: 6px;
  cursor: pointer;
}
.eye:hover {
  color: var(--primary);
  background: #eef2fe;
}
.select {
  appearance: none;
  background-image: url("data:image/svg+xml;utf8,<svg xmlns='http://www.w3.org/2000/svg' width='12' height='12' viewBox='0 0 24 24' fill='none' stroke='%237A8294' stroke-width='2'><path d='M6 9l6 6 6-6'/></svg>");
  background-repeat: no-repeat;
  background-position: right 12px center;
  padding-right: 32px;
}
.switch {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  cursor: pointer;
}
.switch input {
  display: none;
}
.track {
  width: 42px;
  height: 24px;
  border-radius: 999px;
  background: #d7dce6;
  position: relative;
  transition: background 0.18s;
}
.thumb {
  position: absolute;
  top: 3px;
  left: 3px;
  width: 18px;
  height: 18px;
  border-radius: 50%;
  background: #fff;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.2);
  transition: left 0.18s;
}
.switch input:checked + .track {
  background: var(--primary);
}
.switch input:checked + .track .thumb {
  left: 21px;
}
.switch-text {
  font-size: 13px;
  color: var(--text-2);
}
.f-help {
  margin-top: 7px;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-3);
}
.empty {
  padding: 40px;
  text-align: center;
  color: var(--text-3);
  font-size: 14px;
  background: var(--card);
  border: 1px dashed var(--border);
  border-radius: var(--radius-card);
}

/* 粘性保存栏 */
.sp-foot {
  position: sticky;
  bottom: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 18px;
  margin-top: 6px;
  background: var(--card);
  border: 1px solid var(--border);
  border-radius: var(--radius-card);
  box-shadow: 0 -4px 18px rgba(20, 30, 60, 0.06);
}
.foot-tip {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  font-size: 13px;
  color: #1f9d57;
}
.foot-tip .tip-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #34c77b;
}
.foot-tip.dirty {
  color: #ff9933;
}
.foot-tip.dirty .tip-dot {
  background: #ff9933;
}
.foot-actions {
  display: flex;
  gap: 10px;
}
.btn-primary,
.btn-ghost {
  height: 36px;
  padding: 0 18px;
  font-size: 13px;
  border-radius: var(--radius-btn);
  cursor: pointer;
  border: 1px solid transparent;
}
.btn-primary {
  background: var(--primary);
  color: #fff;
}
.btn-primary:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}
.btn-ghost {
  background: var(--card);
  color: var(--text-2);
  border-color: var(--border-2);
}
.btn-ghost:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

/* 轻提示 */
.toast {
  position: fixed;
  left: 50%;
  bottom: 32px;
  transform: translateX(-50%);
  z-index: 50;
  padding: 11px 18px;
  border-radius: 8px;
  font-size: 13px;
  color: #fff;
  box-shadow: 0 8px 24px rgba(20, 30, 60, 0.18);
}
.toast.ok {
  background: #1f9d57;
}
.toast.err {
  background: var(--red);
}
.toast-enter-active,
.toast-leave-active {
  transition: opacity 0.25s, transform 0.25s;
}
.toast-enter-from,
.toast-leave-to {
  opacity: 0;
  transform: translate(-50%, 10px);
}
</style>
