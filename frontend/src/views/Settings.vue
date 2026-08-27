<template>
<div class="page-wrap">
  <PageView
    :title="'小程序管理'"
    :subtitle="'管理多个微信小程序的接入凭证与图片审核策略；小程序登录时由客户端携带 appid 选择对应配置'"
  >
    <!-- 小程序选择条（哪个小程序） -->
    <div class="app-bar">
      <div class="app-pills">
        <button
          v-for="mp in list"
          :key="mp.id"
          class="pill"
          :class="{ active: activeId === mp.id }"
          @click="select(mp)"
        >
          <span class="pill-name">{{ mp.name || '未命名' }}</span>
          <span v-if="mp.isDefault" class="pill-tag">默认</span>
          <span class="pill-dot" :class="mp.status === 1 ? 'on' : 'off'" />
        </button>
        <button class="pill add" :class="{ active: isNew }" @click="startNew">
          <AppIcon name="plus" :size="13" /> 新增
        </button>
      </div>
    </div>

    <div class="settings-layout">
      <!-- 设置分组区 -->
      <aside class="group-nav">
        <div class="gn-title">设置分组</div>
        <button
          v-for="g in groups"
          :key="g.key"
          class="gn-item"
          :class="{ active: activeGroup === g.key }"
          @click="activeGroup = g.key"
        >
          <span class="gn-icon"><AppIcon :name="g.icon" :size="18" /></span>
          <span class="gn-label">{{ g.label }}</span>
        </button>
      </aside>

      <!-- 配置区 -->
      <section class="config-panel">
        <div class="config-bar">
          <div class="cb-titles">
            <span class="cb-app">{{ currentName }}</span>
            <span class="cb-group">{{ activeGroupLabel }}</span>
          </div>
          <div class="cb-actions">
            <button
              v-if="!isNew"
              class="btn-ghost danger"
              :disabled="saving"
              @click="askRemove"
            >
              <AppIcon name="trash" :size="14" /> 删除
            </button>
            <button class="btn-primary" :disabled="saving" @click="save">
              {{ saving ? '保存中…' : '保存' }}
            </button>
          </div>
        </div>

        <transition name="fade" mode="out-in">
          <div class="cfg-group" :key="activeGroup">
            <!-- 基础信息 -->
            <div v-if="activeGroup === 'basic'" class="cfg-card">
              <div class="cfg-head">
                <span class="cci"><AppIcon name="app" :size="18" /></span>
                <div>
                  <div class="cct">基础信息</div>
                  <div class="ccs">小程序的名称与基础状态</div>
                </div>
              </div>
              <div class="cfg-body">
                <div class="field">
                  <label class="f-label">名称</label>
                  <input v-model="form.name" class="inp" placeholder="如：万能工具箱-正式版" />
                </div>
                <div class="field">
                  <label class="f-label">AppID</label>
                  <input
                    v-model="form.appid"
                    class="inp mono"
                    placeholder="微信公众平台 → 开发设置 中的 AppID"
                  />
                </div>
                <div class="switch-row">
                  <div class="si-text">
                    <div class="si-title">设为默认</div>
                    <div class="si-desc">客户端未传 appid 时使用该小程序</div>
                  </div>
                  <span class="toggle" :class="{ on: form.isDefault }" @click="form.isDefault = !form.isDefault">
                    <span class="knob" />
                  </span>
                </div>
                <div class="switch-row">
                  <div class="si-text">
                    <div class="si-title">启用</div>
                    <div class="si-desc">停用后该小程序的登录将不可用</div>
                  </div>
                  <span class="toggle" :class="{ on: form.enabled }" @click="form.enabled = !form.enabled">
                    <span class="knob" />
                  </span>
                </div>
                <div v-if="!isNew" class="danger-zone">
                  <span class="dz-text">删除该小程序后，其登录与审核配置将一并移除且不可恢复。</span>
                  <button class="btn-ghost danger" :disabled="saving" @click="askRemove">
                    <AppIcon name="trash" :size="14" /> 删除小程序
                  </button>
                </div>
              </div>
            </div>

            <!-- 微信凭证 -->
            <div v-else-if="activeGroup === 'credential'" class="cfg-card">
              <div class="cfg-head">
                <span class="cci lock"><AppIcon name="lock" :size="18" /></span>
                <div>
                  <div class="cct">微信凭证</div>
                  <div class="ccs">仅用于服务端调用微信接口，已加密存储</div>
                </div>
              </div>
              <div class="cfg-body">
                <div class="field">
                  <label class="f-label">AppSecret</label>
                  <div class="inp-wrap">
                    <input
                      v-model="form.app_secret"
                      class="inp"
                      :type="showSecret ? 'text' : 'password'"
                      :placeholder="editing && secretSet ? '已配置（加密存储），留空则不修改' : '与 AppID 配对的 AppSecret'"
                    />
                    <button
                      type="button"
                      class="eye"
                      :title="showSecret ? '隐藏' : '显示'"
                      @click="showSecret = !showSecret"
                    >
                      <AppIcon name="eye" :size="15" />
                    </button>
                  </div>
                  <div class="f-help">
                    {{
                      editing && secretSet
                        ? '已加密存储，页面不展示明文。如需更换请直接输入新的 AppSecret。'
                        : '请妥善保管，仅用于服务端调用微信接口。'
                    }}
                  </div>
                </div>
              </div>
            </div>

            <!-- 图片审核 -->
            <div v-else-if="activeGroup === 'moderation'" class="cfg-card">
              <div class="cfg-head">
                <span class="cci shield"><AppIcon name="shield" :size="18" /></span>
                <div>
                  <div class="cct">图片审核</div>
                  <div class="ccs">微信对图片处理类小程序审核严格，开启后由服务端对图片做内容审核</div>
                </div>
              </div>
              <div class="cfg-body">
                <div class="switch-row">
                  <div class="si-text">
                    <div class="si-title">开启图片审核</div>
                    <div class="si-desc">图片处理前/后自动调用审核接口</div>
                  </div>
                  <span
                    class="toggle"
                    :class="{ on: form.moderationEnabled }"
                    @click="form.moderationEnabled = !form.moderationEnabled"
                  >
                    <span class="knob" />
                  </span>
                </div>

                <template v-if="form.moderationEnabled">
                  <div class="field">
                    <label class="f-label">审核服务商</label>
                    <select v-model="form.moderationProvider" class="inp">
                      <option value="baidu">百度内容审核</option>
                    </select>
                    <div class="f-help">当前仅支持百度内容审核，后续将扩展更多服务商。</div>
                  </div>
                  <div class="field">
                    <label class="f-label">API Key</label>
                    <input
                      v-model="form.modApiKey"
                      class="inp mono"
                      placeholder="百度智能云 → 内容审核 → 应用 API Key"
                    />
                    <div class="f-help" v-if="editing && form.modConfigSet">已配置，留空则保留原值。</div>
                  </div>
                  <div class="field">
                    <label class="f-label">Secret Key</label>
                    <div class="inp-wrap">
                      <input
                        v-model="form.modSecretKey"
                        class="inp"
                        :type="showModSecret ? 'text' : 'password'"
                        :placeholder="editing && form.modConfigSet ? '已配置（加密存储），留空则不修改' : '与 API Key 配对的 Secret Key'"
                      />
                      <button
                        type="button"
                        class="eye"
                        :title="showModSecret ? '隐藏' : '显示'"
                        @click="showModSecret = !showModSecret"
                      >
                        <AppIcon name="eye" :size="15" />
                      </button>
                    </div>
                  </div>
                  <div class="field">
                    <label class="f-label">策略 ID（可选）</label>
                    <input
                      v-model="form.modStrategyId"
                      class="inp"
                      type="number"
                      placeholder="内容审核平台-策略中心获取，留空用默认策略"
                    />
                  </div>
                  <div class="field" style="border-bottom: none">
                    <button class="btn-ghost" :disabled="testing" @click="testModeration">
                      <AppIcon name="refresh" :size="14" /> {{ testing ? '测试中…' : '测试审核' }}
                    </button>
                    <div class="f-help">使用示例图片验证百度审核配置是否正确（需先保存）。</div>
                  </div>
                </template>
              </div>
            </div>
          </div>
        </transition>
      </section>
    </div>

    <transition name="toast">
      <div v-if="toast" class="toast" :class="toast.type">{{ toast.msg }}</div>
    </transition>
  </PageView>

  <ConfirmDialog
    :open="confirmOpen"
    :danger="true"
    :message="confirmMessage"
    title="删除小程序"
    confirm-text="删除"
    @confirm="doRemove"
    @close="confirmOpen = false"
  />

</div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import AppIcon from '@/components/AppIcon.vue'
import PageView from '@/components/PageView.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import {
  listMiniPrograms,
  createMiniProgram,
  updateMiniProgram,
  deleteMiniProgram,
  moderateImage,
  type MiniProgram,
  type MpPayload,
} from '@/api/miniprogram'

const list = ref<MiniProgram[]>([])
const loading = ref(false)
const activeId = ref<number | 'new' | null>(null) // 当前选中的小程序（'new' 表示新增）
const editing = ref<MiniProgram | null>(null) // 当前编辑的已有小程序（新增时为 null）
const saving = ref(false)
const testing = ref(false)
const secretSet = ref(false)
const showSecret = ref(false)
const showModSecret = ref(false)
const toast = ref<{ msg: string; type: 'ok' | 'err' } | null>(null)
let toastTimer: any = null

const MOD_MASK = '********'
// 百度官方示例图片，用于「测试审核」按钮验证配置连通性。
const DEMO_IMG = 'https://ai-solution-admin.cdn.bcebos.com/audit%2Fdemo%2Fcensoring-demo.jpg'

const groups = [
  { key: 'basic', label: '基础信息', icon: 'app' },
  { key: 'credential', label: '微信凭证', icon: 'lock' },
  { key: 'moderation', label: '图片审核', icon: 'shield' },
] as const
type GroupKey = (typeof groups)[number]['key']
const activeGroup = ref<GroupKey>('basic')

const isNew = computed(() => activeId.value === 'new')
const currentName = computed(() =>
  isNew.value ? '新增小程序' : editing.value?.name || form.name || '未命名',
)
const activeGroupLabel = computed(
  () => groups.find((g) => g.key === activeGroup.value)?.label || '',
)

const form = reactive({
  name: '',
  appid: '',
  app_secret: '',
  isDefault: false,
  enabled: true,
  // 图片审核
  moderationEnabled: false,
  moderationProvider: 'baidu',
  modApiKey: '',
  modSecretKey: '',
  modStrategyId: '' as string | number,
  modConfigSet: false,
})

function showToast(msg: string, type: 'ok' | 'err' = 'ok') {
  toast.value = { msg, type }
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => (toast.value = null), 2600)
}

async function loadList() {
  loading.value = true
  try {
    list.value = await listMiniPrograms()
    // 保持当前选择；若无选择且存在小程序则默认选中第一个，否则进入新增态。
    if (activeId.value === null) {
      if (list.value.length) select(list.value[0])
      else startNew()
    } else if (typeof activeId.value === 'number') {
      const still = list.value.find((m) => m.id === activeId.value)
      if (!still) {
        if (list.value.length) select(list.value[0])
        else startNew()
      }
    }
  } catch (e: any) {
    showToast('加载失败：' + (e?.message || e), 'err')
  } finally {
    loading.value = false
  }
}

function resetForm() {
  form.name = ''
  form.appid = ''
  form.app_secret = ''
  form.isDefault = false
  form.enabled = true
  form.moderationEnabled = false
  form.moderationProvider = 'baidu'
  form.modApiKey = ''
  form.modSecretKey = ''
  form.modStrategyId = ''
  form.modConfigSet = false
  secretSet.value = false
  showSecret.value = false
  showModSecret.value = false
}

function loadForm(mp: MiniProgram) {
  form.name = mp.name
  form.appid = mp.appid
  form.app_secret = ''
  form.isDefault = mp.isDefault
  form.enabled = mp.status === 1
  secretSet.value = mp.secretSet
  showSecret.value = false
  // 图片审核
  form.moderationEnabled = mp.moderationEnabled
  form.moderationProvider = mp.moderationProvider || 'baidu'
  form.modApiKey = ''
  form.modSecretKey = ''
  form.modStrategyId = ''
  form.modConfigSet = mp.moderationConfigSet
  showModSecret.value = false
}

function select(mp: MiniProgram) {
  activeId.value = mp.id
  editing.value = mp
  loadForm(mp)
  activeGroup.value = 'basic'
}

function startNew() {
  activeId.value = 'new'
  editing.value = null
  resetForm()
  activeGroup.value = 'basic'
}

async function save() {
  saving.value = true
  try {
    const payload: MpPayload = {
      name: form.name.trim(),
      appid: form.appid.trim(),
      isDefault: form.isDefault,
      status: form.enabled ? 1 : 0,
    }
    // 仅当真正输入新值才提交 AppSecret（留空则保留原配置）。
    const sec = form.app_secret.trim()
    if (sec !== '') payload.app_secret = sec

    // 图片审核配置
    if (form.moderationEnabled) {
      payload.moderationEnabled = 1
      payload.moderationProvider = form.moderationProvider || 'baidu'
      const cfg: Record<string, any> = {}
      const ak = form.modApiKey.trim()
      const sk = form.modSecretKey.trim()
      if (ak !== '') cfg.api_key = ak
      if (sk !== '' && sk !== MOD_MASK) cfg.secret_key = sk
      if (form.modStrategyId !== '' && form.modStrategyId != null)
        cfg.strategy_id = Number(form.modStrategyId)
      payload.moderationConfig = cfg
    } else {
      payload.moderationEnabled = 0
    }

    if (isNew.value) {
      const r = await createMiniProgram(payload)
      await loadList()
      const created =
        list.value.find((m) => m.id === (r as any)?.id) ||
        list.value.find((m) => m.appid === payload.appid)
      if (created) select(created)
      showToast('已创建', 'ok')
    } else if (editing.value) {
      await updateMiniProgram(editing.value.id, payload)
      await loadList()
      const reloaded = list.value.find((m) => m.id === editing.value!.id)
      if (reloaded) {
        editing.value = reloaded
        // 保存后重置敏感字段（回到掩码态），并刷新标志位。
        form.app_secret = ''
        form.modApiKey = ''
        form.modSecretKey = ''
        form.modStrategyId = ''
        secretSet.value = reloaded.secretSet
        form.modConfigSet = reloaded.moderationConfigSet
      }
      showToast('已保存', 'ok')
    }
  } catch (e: any) {
    showToast('保存失败：' + (e?.message || e), 'err')
  } finally {
    saving.value = false
  }
}

async function testModeration() {
  const appid = editing.value?.appid || form.appid.trim()
  if (!appid) {
    showToast('请先填写 AppID 并保存', 'err')
    return
  }
  testing.value = true
  try {
    const r = await moderateImage({ appid, imgUrl: DEMO_IMG })
    const label =
      r.result === 'pass'
        ? '审核通过（合规）'
        : r.result === 'reject'
          ? '审核不通过（不合规）'
          : r.result === 'review'
            ? '疑似，需人工复核'
            : '审核异常'
    showToast(`配置可用：${label}`, 'ok')
  } catch (e: any) {
    showToast('测试失败：' + (e?.message || e), 'err')
  } finally {
    testing.value = false
  }
}

const confirmOpen = ref(false)
const confirmMessage = ref('')

function askRemove() {
  if (!editing.value) return
  confirmMessage.value = `确认删除小程序「${editing.value.name || editing.value.appid}」？该操作不可恢复。`
  confirmOpen.value = true
}
async function doRemove() {
  if (!editing.value) return
  try {
    await deleteMiniProgram(editing.value.id)
    showToast('已删除', 'ok')
    editing.value = null
    activeId.value = null
    await loadList()
  } catch (e: any) {
    showToast('删除失败：' + (e?.message || e), 'err')
  } finally {
    confirmOpen.value = false
  }
}

onMounted(loadList)
</script>

<style scoped>
/* ===== 小程序选择条 ===== */
.app-bar {
  display: flex;
  align-items: center;
}
.app-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}
.pill {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 36px;
  padding: 0 14px;
  font-size: 13px;
  color: var(--text-2);
  background: var(--card);
  border: 1px solid var(--border);
  border-radius: 999px;
  cursor: pointer;
  transition: all 0.18s;
}
.pill:hover {
  border-color: var(--primary);
  color: var(--primary);
}
.pill.active {
  background: var(--primary);
  border-color: var(--primary);
  color: #fff;
  box-shadow: 0 4px 12px rgba(43, 92, 254, 0.22);
}
.pill-name {
  font-weight: 500;
  max-width: 160px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pill-tag {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: 4px;
  background: #e8eeff;
  color: var(--primary);
}
.pill.active .pill-tag {
  background: rgba(255, 255, 255, 0.22);
  color: #fff;
}
.pill-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
}
.pill-dot.on {
  background: #34c77b;
}
.pill-dot.off {
  background: #c8cdd9;
}
.pill.active .pill-dot.on {
  background: #b6f0cf;
}
.pill.add {
  border-style: dashed;
}

/* ===== 双栏布局 ===== */
.settings-layout {
  display: flex;
  gap: 20px;
  align-items: flex-start;
  min-height: 420px;
}

/* ===== 设置分组区 ===== */
.group-nav {
  width: 208px;
  flex-shrink: 0;
  background: var(--card);
  border: 1px solid var(--border);
  border-radius: var(--radius-card);
  padding: 10px;
  position: sticky;
  top: 24px;
}
.gn-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--text-3);
  padding: 8px 10px 10px;
  letter-spacing: 0.04em;
}
.gn-item {
  display: flex;
  align-items: center;
  gap: 11px;
  width: 100%;
  padding: 11px 12px;
  margin-bottom: 4px;
  font-size: 13px;
  color: var(--text-2);
  background: transparent;
  border: none;
  border-radius: 8px;
  cursor: pointer;
  text-align: left;
  transition: all 0.16s;
}
.gn-item:hover {
  background: #f4f7fb;
  color: var(--text);
}
.gn-item.active {
  background: #e8eeff;
  color: var(--primary);
  font-weight: 500;
}
.gn-item.active .gn-icon {
  background: #fff;
  color: var(--primary);
}
.gn-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border-radius: 8px;
  background: #f0f3f9;
  color: var(--text-3);
  flex-shrink: 0;
}
.gn-label {
  white-space: nowrap;
}

/* ===== 配置区 ===== */
.config-panel {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.config-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  background: var(--card);
  border: 1px solid var(--border);
  border-radius: var(--radius-card);
  padding: 12px 18px;
}
.cb-titles {
  display: flex;
  align-items: baseline;
  gap: 10px;
  min-width: 0;
}
.cb-app {
  font-size: 15px;
  font-weight: 600;
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.cb-group {
  font-size: 12px;
  color: var(--text-3);
}
.cb-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-shrink: 0;
}

.cfg-card {
  background: var(--card);
  border: 1px solid var(--border);
  border-radius: var(--radius-card);
  overflow: hidden;
}
.cfg-head {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 16px 18px;
  border-bottom: 1px solid var(--border);
}
.cci {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 38px;
  height: 38px;
  border-radius: 10px;
  background: #e8eeff;
  color: var(--primary);
  flex-shrink: 0;
}
.cci.lock {
  background: #fff4e5;
  color: #ff9933;
}
.cci.shield {
  background: #ffeaea;
  color: #ff3d3d;
}
.cct {
  font-size: 14px;
  font-weight: 600;
  color: var(--text);
}
.ccs {
  font-size: 12px;
  color: var(--text-3);
  margin-top: 2px;
}
.cfg-body {
  padding: 6px 18px 18px;
}

.field {
  padding: 14px 0;
  border-bottom: 1px dashed var(--border);
}
.field:last-child {
  border-bottom: none;
}
.f-label {
  display: block;
  font-size: 13px;
  font-weight: 500;
  color: var(--text);
  margin-bottom: 8px;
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
}
.inp:focus {
  border-color: var(--primary);
  box-shadow: 0 0 0 3px rgba(43, 92, 254, 0.12);
}
.mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12px;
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
.f-help {
  margin-top: 7px;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-3);
}

/* 开关行 */
.switch-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px 0;
  border-bottom: 1px dashed var(--border);
}
.switch-row:last-child {
  border-bottom: none;
}
.si-text {
  min-width: 0;
}
.si-title {
  font-size: 13px;
  font-weight: 500;
  color: var(--text);
}
.si-desc {
  font-size: 12px;
  color: var(--text-3);
  margin-top: 3px;
}
.toggle {
  width: 42px;
  height: 24px;
  border-radius: 999px;
  background: #d7dce6;
  position: relative;
  cursor: pointer;
  transition: background 0.2s;
  flex-shrink: 0;
}
.toggle.on {
  background: var(--primary);
}
.knob {
  position: absolute;
  top: 2px;
  left: 2px;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  background: #fff;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.2);
  transition: transform 0.2s;
}
.toggle.on .knob {
  transform: translateX(18px);
}

.danger-zone {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: 18px;
  padding: 14px 16px;
  border: 1px solid #ffd9d9;
  background: #fff6f6;
  border-radius: 10px;
}
.dz-text {
  font-size: 12px;
  color: #c0392b;
  line-height: 1.6;
}

/* 按钮 */
.btn-primary,
.btn-ghost {
  height: 36px;
  padding: 0 18px;
  font-size: 13px;
  border-radius: var(--radius-btn);
  cursor: pointer;
  border: 1px solid transparent;
  display: inline-flex;
  align-items: center;
  gap: 5px;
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
.btn-ghost.danger {
  color: var(--red);
  border-color: #ffd9d9;
}
.btn-ghost.danger:hover:not(:disabled) {
  background: #fff0f0;
}

/* Toast */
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

.fade-enter-active,
.fade-leave-active {
  transition: opacity 0.18s, transform 0.18s;
}
.fade-enter-from {
  opacity: 0;
  transform: translateY(6px);
}
.fade-leave-to {
  opacity: 0;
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

/* 窄屏：上下堆叠 */
@media (max-width: 900px) {
  .settings-layout {
    flex-direction: column;
  }
  .group-nav {
    width: 100%;
    position: static;
    display: flex;
    gap: 8px;
    overflow-x: auto;
  }
  .gn-title {
    display: none;
  }
  .gn-item {
    width: auto;
    margin-bottom: 0;
  }
}
</style>
