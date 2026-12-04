<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <div class="flex justify-center items-center h-screen">
    <div class="h-1/2 w-[min(86vw,12rem)] sm:w-[min(82vw,18rem)] md:w-[15rem]">
      <h1
        class="text-6xl italic font-bold text-center text-[var(--color-text-muted)] mb-4 font-serif"
      >
        Ech0
      </h1>
      <div v-if="AuthMode === 'login'">
        <div class="flex items-center justify-between gap-3 mb-3">
          <h2 class="text-lg font-bold text-[var(--color-text-muted)] leading-tight">
            {{ t('authPage.login') }}
          </h2>
          <button
            @click="AuthMode = 'register'"
            class="text-[var(--color-text-secondary)] hover:text-[var(--color-text-primary)] transition duration-200 whitespace-nowrap flex-shrink-0"
          >
            <div class="flex flex-row gap-1 items-center leading-tight">
              <span>{{ t('authPage.register') }}</span>
              <Arrow class="text-xl" />
            </div>
          </button>
        </div>
        <BaseInput
          v-model="username"
          type="text"
          :placeholder="t('authPage.usernamePlaceholder')"
          class="mb-4"
        />
        <BaseInput
          v-model="password"
          type="password"
          :placeholder="t('authPage.passwordPlaceholder')"
          class="mb-4"
        />
        <CapWidget v-if="loginNeedsCaptcha" ref="captchaWidget" :lang="locale" />
        <div class="flex justify-between items-center">
          <BaseButton
            @click="router.push({ name: 'home' })"
            :tooltip="t('authPage.backHome')"
            :icon="Home"
            class="rounded-md w-9 h-9 flex-shrink-0"
          />
          <div class="w-full flex items-center justify-end gap-1">
            <BaseButton
              :icon="Passkey"
              v-if="passkeySupported"
              @click="handlePasskeyLogin"
              :disabled="!passkeyEnabled"
              class="rounded-md w-9 h-9"
              :tooltip="t('authPage.passkeyLoginTitle')"
            />
          </div>
          <BaseButton @click="handleLogin" class="min-w-fit px-3 h-9 rounded-md ml-1 flex-shrink-0">
            <span class="text-[var(--color-text-secondary)]">{{ t('authPage.login') }}</span>
          </BaseButton>
        </div>
      </div>
      <div v-else-if="AuthMode === 'register'">
        <div class="flex items-center justify-between gap-3 mb-3">
          <h2 class="text-lg font-bold text-[var(--color-text-muted)] leading-tight">
            {{ t('authPage.register') }}
          </h2>
          <button
            @click="AuthMode = 'login'"
            class="text-[var(--color-text-secondary)] hover:text-[var(--color-text-primary)] transition duration-200 whitespace-nowrap flex-shrink-0"
          >
            <div class="flex flex-row gap-1 items-center leading-tight">
              <span>{{ t('authPage.login') }}</span>
              <Arrow class="text-xl rotate-180" />
            </div>
          </button>
        </div>
        <BaseInput
          v-model="username"
          type="text"
          :placeholder="t('authPage.usernamePlaceholder')"
          class="mb-4"
        />
        <BaseInput
          v-model="password"
          type="password"
          :placeholder="t('authPage.passwordPlaceholder')"
          class="mb-4"
        />
        <CapWidget v-if="registerNeedsCaptcha" ref="captchaWidget" :lang="locale" />
        <div class="flex justify-between items-center px-0.5">
          <BaseButton
            @click="router.push({ name: 'home' })"
            :tooltip="t('authPage.backHome')"
            :icon="Home"
            class="rounded-md w-9 h-9"
          />
          <BaseButton @click="handleRegister" class="rounded-md min-w-fit px-3">
            <span class="text-[var(--color-text-secondary)]">{{ t('authPage.register') }}</span>
          </BaseButton>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import BaseInput from '@/components/common/BaseInput.vue'
import BaseButton from '@/components/common/BaseButton.vue'
import CapWidget from '@/components/common/CapWidget.vue'
import { useUserStore } from '@/stores'
import Arrow from '@/components/icons/arrow.vue'
import Passkey from '@/components/icons/passkey.vue'
import Home from '@/components/icons/home.vue'
import {
  ApiError,
  beginPasskeyLogin,
  finishPasskeyLogin,
  listAuthMethods,
  type CaptchaPolicy,
} from '@/api'
import { theToast } from '@/utils/toast'
import { base64urlToUint8Array, uint8ArrayToBase64url } from '@/utils/other'
import { useI18n } from 'vue-i18n'

const AuthMode = ref<'login' | 'register'>('login')
const username = ref<string>('')
const password = ref<string>('')
const userStore = useUserStore()
const router = useRouter()
const { t, locale } = useI18n()
const passkeySupported = !!(window.PublicKeyCredential && navigator.credentials)

const passkeyEnabled = ref<boolean>(false)
const registering = ref<boolean>(false)

const NO_CAPTCHA: CaptchaPolicy = { enabled: false, protectLogin: false, protectRegister: false }
const captcha = ref<CaptchaPolicy>(NO_CAPTCHA)
const captchaWidget = ref<InstanceType<typeof CapWidget> | null>(null)
const loginNeedsCaptcha = computed(() => captcha.value.enabled && captcha.value.protectLogin)
const registerNeedsCaptcha = computed(() => captcha.value.enabled && captcha.value.protectRegister)

/** Solves a challenge, or returns undefined after telling the user why not. */
async function solveCaptcha(): Promise<string | undefined> {
  try {
    return await captchaWidget.value?.solve()
  } catch (error) {
    captchaWidget.value?.reset()
    theToast.error(error instanceof Error ? error.message : String(t('common.requestFailed')))
    return undefined
  }
}

type RequestOptionsJSON = Omit<
  PublicKeyCredentialRequestOptions,
  'challenge' | 'allowCredentials'
> & {
  challenge: string
  allowCredentials?: Array<{
    type: PublicKeyCredentialType
    id: string
    transports?: AuthenticatorTransport[]
  }>
}

function normalizeRequestOptions(raw: unknown): PublicKeyCredentialRequestOptions {
  if (!raw || typeof raw !== 'object') throw new Error(String(t('authPage.invalidPublicKey')))
  const o = raw as RequestOptionsJSON
  const { challenge, allowCredentials, ...rest } = o

  const allow = Array.isArray(allowCredentials)
    ? allowCredentials.map((c) => ({
        ...c,
        id: base64urlToUint8Array(c.id) as BufferSource,
      }))
    : undefined

  return {
    ...rest,
    challenge: base64urlToUint8Array(challenge) as BufferSource,
    ...(allow ? { allowCredentials: allow } : {}),
  } as PublicKeyCredentialRequestOptions
}

function credentialToJSON(cred: PublicKeyCredential) {
  const obj: Record<string, unknown> = {
    id: cred.id,
    rawId: uint8ArrayToBase64url(cred.rawId),
    type: cred.type,
    clientExtensionResults: cred.getClientExtensionResults?.() ?? {},
  }

  const response: Record<string, unknown> = {}
  response.clientDataJSON = uint8ArrayToBase64url(cred.response.clientDataJSON)

  if ('authenticatorData' in cred.response) {
    const r = cred.response as AuthenticatorAssertionResponse
    response.authenticatorData = uint8ArrayToBase64url(r.authenticatorData)
    response.signature = uint8ArrayToBase64url(r.signature)
    if (r.userHandle && r.userHandle.byteLength > 0) {
      response.userHandle = uint8ArrayToBase64url(r.userHandle)
    }
  }

  obj.response = response
  return obj
}

const handleLogin = async () => {
  const captchaToken = loginNeedsCaptcha.value ? await solveCaptcha() : undefined
  if (loginNeedsCaptcha.value && !captchaToken) return
  try {
    await userStore.login(username.value, password.value, captchaToken)
  } catch (error) {
    // The token is single-use: a failed attempt always burns it.
    captchaWidget.value?.reset()
    if (error instanceof ApiError && error.message) theToast.error(error.message)
  }
}

const handlePasskeyLogin = async () => {
  if (!passkeySupported || !passkeyEnabled.value) return
  try {
    const begin = await beginPasskeyLogin(username.value)
    const options = normalizeRequestOptions(begin.options)
    const got = await navigator.credentials.get({ publicKey: options })
    if (!got) throw new Error(String(t('authPage.getCredentialFailed')))
    const cred = got as PublicKeyCredential

    await finishPasskeyLogin(begin.ceremonyId, credentialToJSON(cred))
    await userStore.refresh()
    router.push({ name: 'home' })
  } catch (e: unknown) {
    const msg = e instanceof Error ? e.message : String(t('authPage.passkeyLoginFailed'))
    theToast.error(msg)
  }
}

const handleRegister = async () => {
  if (registering.value) return
  const captchaToken = registerNeedsCaptcha.value ? await solveCaptcha() : undefined
  if (registerNeedsCaptcha.value && !captchaToken) return
  registering.value = true
  try {
    if (
      await userStore.signup({ username: username.value, password: password.value, captchaToken })
    ) {
      AuthMode.value = 'login'
    }
  } catch (error) {
    captchaWidget.value?.reset()
    if (error instanceof ApiError && error.message) theToast.error(error.message)
  } finally {
    registering.value = false
  }
}

onMounted(async () => {
  try {
    const methods = await listAuthMethods()
    passkeyEnabled.value = methods.passkey
    captcha.value = methods.captcha ?? NO_CAPTCHA
  } catch {
    passkeyEnabled.value = false
  }
})
</script>
