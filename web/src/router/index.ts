import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { SK } from '../utils/storage-keys'

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    {
      path: '/login',
      name: 'Login',
      component: () => import('../views/LoginView.vue'),
      meta: { requiresAuth: false }
    },
    {
      path: '/register',
      name: 'Register',
      component: () => import('../views/RegisterView.vue'),
      meta: { requiresAuth: false }
    },
    {
      path: '/forgot-password',
      name: 'ForgotPassword',
      component: () => import('../views/ForgotPasswordView.vue'),
      meta: { requiresAuth: false }
    },
    {
      path: '/pending-approval',
      name: 'PendingApproval',
      component: () => import('../views/PendingApprovalView.vue'),
      meta: { requiresAuth: true },
    },
    {
      // 后台路由统一前缀为 /admin，需要登录。
      path: '/admin',
      component: () => import('../layouts/MainLayout.vue'),
      meta: { requiresAuth: true },
      children: [
        { path: '', name: 'Home', component: () => import('../views/HomeView.vue') },
        { path: 'collect', name: 'CollectList', component: () => import('../views/CollectListView.vue') },
        { path: 'datasets', name: 'Datasets', component: () => import('../views/DatasetsView.vue') },
        { path: 'records', name: 'Records', component: () => import('../views/RecordsView.vue') },
        { path: 'recycle', name: 'RecycleBin', component: () => import('../views/RecycleBinView.vue') },
        { path: 'auto-export', name: 'AutoExport', component: () => import('../views/AutoExportView.vue') },
        // 编辑器：collect/edit/new（新建）与 collect/edit/:id（编辑）共用一条路由
        { path: 'collect/edit/:id?', name: 'CollectEdit', component: () => import('../views/CollectEditorView.vue') },
        { path: 'collect/:id/responses', name: 'CollectResponses', component: () => import('../views/CollectResponsesView.vue') },
        { path: 'collect/:id/units', name: 'CollectUnits', component: () => import('../views/CollectUnitsView.vue') },
        { path: 'collect/:id/labels', name: 'CollectLabels', component: () => import('../views/CollectLabelsView.vue') },
        { path: 'profile', name: 'Profile', component: () => import('../views/ProfileView.vue') },
        { path: 'settings', name: 'Settings', component: () => import('../views/SettingsView.vue') },
        { path: 'users', name: 'AdminUsers', component: () => import('../views/AdminUsersView.vue'), meta: { requiresAdmin: true } },
        { path: 'configs', name: 'AdminConfigs', component: () => import('../views/AdminConfigView.vue'), meta: { requiresAdmin: true } },
        { path: 'backups', name: 'AdminBackups', component: () => import('../views/AdminBackupView.vue'), meta: { requiresAdmin: true } },
        { path: 'audit', name: 'AdminAudit', component: () => import('../views/AdminAuditView.vue'), meta: { requiresAdmin: true } },
      ]
    },
    {
      // 打印视图：需要登录，但不套后台侧栏，便于直接打印。
      path: '/print/records',
      name: 'RecordsPrint',
      component: () => import('../views/RecordsPrintView.vue'),
      meta: { requiresAuth: true },
    },
    {
      // 公开填写页：免登录，独立于后台布局（手机优先）。
      path: '/f/:token',
      name: 'CollectForm',
      component: () => import('../views/CollectFormView.vue'),
      meta: { requiresAuth: false }
    },
    {
      // 扫码短码：二维码只带 8 位短码，服务端反查出表单与维度组合
      path: '/s/:code',
      name: 'CollectScanForm',
      component: () => import('../views/CollectFormView.vue'),
      meta: { requiresAuth: false }
    },
    {
      // 后期 / 用于免登录的门户或前端页面，当前先重定向到后台首页。
      path: '/',
      redirect: '/admin',
      meta: { requiresAuth: false }
    }
  ]
})

router.beforeEach(async (to, from, next) => {
  const authStore = useAuthStore()
  await authStore.init()

  const fnosEnabled = import.meta.env.VITE_FNOS_APP === 'true'
  if (authStore.setupRequired && to.name !== 'Register') {
    // 只有在跳板页带回票据时才直接进入「创建管理员并绑定 NAS」流程；没有票据
    // 时给出普通注册页，页面上另有「使用飞牛 NAS 授权登录」入口去取票。
    const pendingTicket = !!sessionStorage.getItem(SK.fnosTicket)
    next({
      name: 'Register',
      query: fnosEnabled && pendingTicket ? { fnos: 'bind', fnos_mode: 'register' } : {},
    })
    return
  }

  const pendingApproval = to.name === 'PendingApproval'
  if (to.meta.requiresAuth !== false && !authStore.isAuthenticated) {
    next({ name: 'Login' })
  } else if (to.meta.requiresAuth !== false && authStore.isAuthenticated && !authStore.isApproved && !pendingApproval) {
    next({ name: 'PendingApproval' })
  } else if (pendingApproval && authStore.isApproved) {
    next({ name: 'Home' })
  } else if (to.meta.requiresAdmin && !authStore.isAdmin) {
    next({ name: 'Home' })
  } else {
    next()
  }
})

export default router
