// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import {
  getSession,
  login as loginRequest,
  logout as logoutRequest,
  register as registerRequest,
  updateCurrentUser,
  type RegisterInput,
} from '@/api'
import type { Session, User } from '@/api'
import { theToast } from '@/utils/toast'
import router from '@/router'
import { useEchoStore } from './echo'
import { i18n, setI18nLocale } from '@/locales'
import {
  HOME_TIMELINE_ANCHOR_KEY,
  HOME_TIMELINE_CURSORS_KEY,
  HOME_TIMELINE_PAGE_KEY,
} from '@/utils/timeline'

export const useUserStore = defineStore('userStore', () => {
  const user = ref<User | null>(null)
  const session = ref<Session | null>(null)
  const initialized = ref<boolean>(false)

  const isLogin = computed(() => !!user.value)
  const isAdmin = computed(() => user.value?.role === 'owner' || user.value?.role === 'admin')
  const isOwner = computed(() => user.value?.role === 'owner')

  /** Returns to the deep link captured by the auth guard, else the home page. */
  function navigateAfterLogin() {
    const target = router.currentRoute.value.query.redirect
    if (typeof target === 'string' && target.startsWith('/') && !target.startsWith('//')) {
      router.push(target)
      return
    }
    router.push({ name: 'home' })
  }

  async function applySession(next: Session | null) {
    session.value = next
    user.value = next?.user ?? null
    if (next?.user?.locale) {
      await setI18nLocale(next.user.locale)
    }
  }

  async function login(username: string, password: string, captchaToken?: string) {
    const next = await loginRequest(username, password, captchaToken)
    await applySession(next)
    theToast.success(String(i18n.global.t('auth.loginSuccess')))
    useEchoStore().clearEchos()
    navigateAfterLogin()
  }

  async function signup(input: RegisterInput) {
    const next = await registerRequest(input)
    await applySession(next)
    theToast.success(String(i18n.global.t('auth.signupSuccess')))
    return next
  }

  async function logout() {
    try {
      await logoutRequest()
    } finally {
      await applySession(null)
    }

    // The timeline is about to reload as anonymous; a restored anchor/count
    // belongs to the previous session and must not seed that feed.
    sessionStorage.removeItem(HOME_TIMELINE_ANCHOR_KEY)
    sessionStorage.removeItem(HOME_TIMELINE_PAGE_KEY)
    sessionStorage.removeItem(HOME_TIMELINE_CURSORS_KEY)

    const echoStore = useEchoStore()
    // "Only mine" has no author once the session ends; drop it before the
    // anonymous timeline reloads.
    echoStore.resetMineFilter()
    echoStore.refreshEchos()
  }

  async function refresh() {
    await applySession(await getSession())
  }

  async function updateProfile(input: Parameters<typeof updateCurrentUser>[0]) {
    user.value = await updateCurrentUser(input)
    return user.value
  }

  const init = async () => {
    await refresh().catch(() => applySession(null))
    initialized.value = true
  }

  return {
    user,
    session,
    initialized,
    isLogin,
    isAdmin,
    isOwner,
    login,
    signup,
    logout,
    refresh,
    updateProfile,
    navigateAfterLogin,
    init,
  }
})
