<template>
  <div class="login-wrap">
    <div class="login-card">
      <div class="login-brand">
        <span class="logo"><span class="ring"></span><span class="dot"></span></span>
        <div>
          <div class="login-title">万能工具箱</div>
          <div class="login-sub">管理后台</div>
        </div>
      </div>

      <form class="login-form" @submit.prevent="onSubmit">
        <div class="form-row">
          <label class="form-label">用户名<span class="req">*</span></label>
          <input
            v-model="form.username"
            class="form-control"
            placeholder="请输入管理员用户名"
            autocomplete="username"
          />
        </div>
        <div class="form-row">
          <label class="form-label">密码<span class="req">*</span></label>
          <input
            v-model="form.password"
            type="password"
            class="form-control"
            placeholder="请输入密码"
            autocomplete="current-password"
          />
        </div>

        <div v-if="error" class="login-error">{{ error }}</div>

        <button class="btn-primary login-btn" type="submit" :disabled="loading">
          {{ loading ? '登录中…' : '登 录' }}
        </button>

        <div class="login-tip">默认账号：admin / admin123</div>
      </form>
    </div>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'

const router = useRouter()
const auth = useAuthStore()

const form = reactive({ username: '', password: '' })
const error = ref('')
const loading = ref(false)

async function onSubmit() {
  error.value = ''
  if (!form.username || !form.password) {
    error.value = '请输入用户名和密码'
    return
  }
  loading.value = true
  try {
    await auth.login(form.username, form.password)
    router.push('/dashboard')
  } catch (e: any) {
    error.value = e?.message || '登录失败'
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.login-wrap {
  height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  background: linear-gradient(135deg, #2b5cfe 0%, #1e47d9 100%);
}
.login-card {
  width: 380px;
  background: #fff;
  border-radius: 16px;
  padding: 36px 32px;
  box-shadow: 0 20px 60px rgba(20, 28, 48, 0.28);
}
.login-brand {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 28px;
}
.login-brand .logo {
  width: 40px;
  height: 40px;
  position: relative;
  flex: 0 0 40px;
}
.login-brand .logo .ring {
  position: absolute;
  inset: 4px;
  border: 2px solid var(--primary);
  border-radius: 50%;
}
.login-brand .logo .dot {
  position: absolute;
  left: 16px;
  top: 16px;
  width: 8px;
  height: 8px;
  background: var(--primary);
  border-radius: 50%;
}
.login-title {
  font-size: 18px;
  font-weight: 700;
  color: var(--text);
}
.login-sub {
  font-size: 13px;
  color: var(--text-3);
}
.login-btn {
  width: 100%;
  height: 42px;
  justify-content: center;
  font-size: 15px;
  margin-top: 6px;
}
.login-error {
  color: var(--red);
  font-size: 13px;
  margin-bottom: 4px;
}
.login-tip {
  margin-top: 14px;
  text-align: center;
  font-size: 12px;
  color: var(--text-3);
}
</style>
