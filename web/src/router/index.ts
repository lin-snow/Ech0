// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { createRouter, createWebHistory } from 'vue-router'
import { useUserStore } from '@/stores/user'
import { useEchoStore } from '@/stores/echo'

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  scrollBehavior(to, _from, savedPosition) {
    if (to.name === 'home' || to.name === 'zen') {
      return false
    }
    if (savedPosition) {
      return savedPosition
    }
    return { top: 0 }
  },
  routes: [
    {
      path: '/',
      name: 'home',
      component: () => import('../views/home/HomeView.vue'),
      meta: {
        title: 'Home',
        description: 'Ech0 home timeline for publishing and browsing thoughts, notes, and links.',
        optionalAuth: true,
      },
    },
    {
      path: '/publish',
      name: 'publish',
      redirect: { name: 'home', query: { tab: 'publish' } },
    },
    {
      path: '/panel',
      name: 'panel',
      component: () => import('../views/panel/PanelView.vue'),
      redirect: () => (useUserStore().isAdmin ? '/panel/setting' : '/panel/user'),
      meta: {
        title: 'Panel',
        description: 'Ech0 management panel.',
        requiresAuth: true,
        noindex: true,
      },
      children: [
        {
          path: 'dashboard',
          name: 'panel-dashboard',
          component: () => import('../views/panel/modules/TheDashboard.vue'),
          meta: { requiresAdmin: true },
        },
        {
          path: 'setting',
          name: 'panel-setting',
          component: () => import('../views/panel/modules/TheSetting.vue'),
          meta: { requiresAdmin: true },
        },
        {
          path: 'user',
          name: 'panel-user',
          component: () => import('../views/panel/modules/TheUser.vue'),
        },
        {
          path: 'storage',
          name: 'panel-storage',
          component: () => import('../features/storage/StoragePage.vue'),
          meta: { requiresAdmin: true },
        },
        {
          path: 'data-management',
          name: 'panel-data-management',
          component: () => import('../views/panel/modules/TheDataManagement.vue'),
          meta: { requiresAdmin: true },
        },
        {
          path: 'comment',
          name: 'panel-comment',
          component: () => import('../views/panel/modules/TheCommentManager.vue'),
          meta: { requiresAdmin: true },
        },
        {
          path: 'sso',
          name: 'panel-sso',
          component: () => import('../views/panel/modules/TheSSO.vue'),
          meta: { requiresAdmin: true },
        },
        {
          path: 'extension',
          name: 'panel-extension',
          component: () => import('../views/panel/modules/TheExtension.vue'),
          meta: { requiresAdmin: true },
        },
        {
          path: 'advance',
          name: 'panel-advance',
          component: () => import('../views/panel/modules/TheAdvance.vue'),
          meta: { requiresAdmin: true },
        },
        {
          path: 'system-log',
          name: 'panel-system-log',
          component: () => import('../views/panel/modules/TheSystemLog.vue'),
          meta: { requiresAdmin: true },
        },
      ],
    },
    {
      path: '/auth',
      name: 'auth',
      component: () => import('../views/auth/AuthView.vue'),
      meta: {
        title: 'Sign In',
        description: 'Sign in to your Ech0 workspace.',
        noindex: true,
      },
    },
    {
      path: '/device',
      name: 'device',
      component: () => import('../views/device/DeviceView.vue'),
      meta: {
        title: 'Device Authorization',
        description: 'Approve a CLI sign-in request for this Ech0 instance.',
        requiresAuth: true,
        noindex: true,
      },
    },
    {
      path: '/zen',
      name: 'zen',
      component: () => import('../views/zen/ZenView.vue'),
      meta: {
        title: 'Zen',
        description: 'Browse all echos in an immersive masonry view.',
        optionalAuth: true,
        noindex: true,
      },
    },
    {
      path: '/echo/:echoId',
      name: 'echo',
      component: () => import('../views/echo/EchoView.vue'),
      beforeEnter: (to) => {
        const echoId = String(to.params.echoId ?? '').trim()
        if (echoId) {
          useEchoStore().prefetchEcho(echoId)
        }
        return true
      },
      meta: {
        title: 'Echo',
        description: 'Read a shared Ech0 post.',
      },
    },
    {
      path: '/about',
      name: 'about',
      component: () => import('../views/about/AboutView.vue'),
      meta: {
        title: 'About',
        description: 'Copyright, license and author information for this Ech0 instance.',
      },
    },
    {
      path: '/privacy',
      name: 'privacy',
      component: () => import('../views/privacy/PrivacyView.vue'),
      meta: {
        title: 'Privacy Policy',
        description: 'Privacy policy for this Ech0 instance.',
      },
    },
    {
      path: '/:pathMatch(.*)*',
      name: 'not-found',
      component: () => import('../views/404/NotFoundView.vue'),
      meta: {
        title: '404',
        description: 'Requested page was not found.',
        noindex: true,
      },
    },
  ],
})

router.beforeEach(async (to) => {
  const userStore = useUserStore()

  if (!userStore.initialized) {
    await userStore.init()
  }

  if (to.meta.requiresAdmin === true && userStore.isLogin && !userStore.isAdmin) {
    return { name: 'panel-user' }
  }

  if (to.meta.requiresAuth && !userStore.isLogin) {
    // Keep the full target so protected deep links (e.g. /device?code=...) survive login.
    return { name: 'auth', query: { redirect: to.fullPath } }
  }

  return true
})

export default router
