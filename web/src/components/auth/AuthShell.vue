<template>
  <div class="auth-root">
    <!-- Immersive background layers -->
    <div class="bg-stack">
      <div class="bg-base"></div>
      <div class="aurora aurora-1"></div>
      <div class="aurora aurora-2"></div>
      <div class="aurora aurora-3"></div>
      <div class="grid-overlay"></div>
      <div class="grain"></div>
      <div class="vignette"></div>
    </div>

    <!-- Content -->
    <div class="auth-content relative z-10 min-h-screen flex flex-col items-center justify-center px-4 py-3 sm:px-6 sm:py-12">
      <div class="w-full max-w-md">
        <!-- Brand -->
        <div class="flex flex-col items-center text-center mb-4 animate-fade-in sm:mb-7">
          <div class="logo-badge">
            <span class="font-display font-extrabold text-xl text-white">{{ siteInitial }}</span>
          </div>
          <h1 class="mt-2 font-display text-base font-bold tracking-tight text-white/90 sm:mt-4 sm:text-lg">{{ authStore.siteTitle }}</h1>
        </div>

        <!-- Glass card -->
        <div class="card-wrap animate-scale-in">
          <div class="card-glow"></div>
          <div class="auth-card">
            <div class="relative z-10">
              <h2 class="font-display text-2xl leading-tight font-extrabold tracking-tight text-white sm:text-[1.75rem]">{{ title }}</h2>
              <p v-if="subtitle" class="mt-1 text-xs leading-relaxed text-white/50 sm:mt-2 sm:text-sm">{{ subtitle }}</p>
              <div class="mt-4 sm:mt-7">
                <slot />
              </div>
            </div>
          </div>
        </div>

        <!-- Footer -->
        <div v-if="$slots.footer" class="mt-4 text-center text-xs text-white/50 sm:mt-7 sm:text-sm">
          <slot name="footer" />
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useAuthStore } from '../../stores/auth'

defineProps<{ title: string; subtitle?: string }>()

const authStore = useAuthStore()
const siteInitial = computed(() => (authStore.siteTitle || 'S').charAt(0).toUpperCase())
</script>

<style scoped>
@property --bd-angle {
  syntax: '<angle>';
  initial-value: 0deg;
  inherits: false;
}

.auth-root {
  position: relative;
  min-height: 100vh;
  min-height: 100dvh;
  overflow-x: hidden;
  background: #04100f;
  color: #fff;
}

.bg-stack {
  position: absolute;
  inset: 0;
  overflow: hidden;
  pointer-events: none;
}

/* base radial wash */
.bg-base {
  position: absolute;
  inset: 0;
  background:
    radial-gradient(125% 125% at 50% -10%, #0e2a27 0%, #071614 45%, #04100f 100%);
}

/* drifting aurora orbs */
.aurora {
  position: absolute;
  border-radius: 9999px;
  will-change: transform;
}
.aurora-1 {
  width: 42rem;
  height: 42rem;
  top: -12rem;
  left: -8rem;
  background: radial-gradient(circle at 30% 30%, rgba(13, 148, 136, 0.5), transparent 70%);
  animation: float-1 20s ease-in-out infinite;
}
.aurora-2 {
  width: 38rem;
  height: 38rem;
  bottom: -14rem;
  right: -10rem;
  background: radial-gradient(circle at 70% 70%, rgba(16, 185, 129, 0.42), transparent 70%);
  animation: float-2 24s ease-in-out infinite;
}
.aurora-3 {
  width: 30rem;
  height: 30rem;
  top: 40%;
  left: 45%;
  background: radial-gradient(circle at 50% 50%, rgba(245, 158, 11, 0.3), transparent 70%);
  animation: float-3 28s ease-in-out infinite;
}
@keyframes float-1 {
  0%, 100% { transform: translate(0, 0) scale(1); }
  50% { transform: translate(5rem, 4rem) scale(1.12); }
}
@keyframes float-2 {
  0%, 100% { transform: translate(0, 0) scale(1); }
  50% { transform: translate(-6rem, -3rem) scale(1.06); }
}
@keyframes float-3 {
  0%, 100% { transform: translate(-50%, -50%) scale(1); }
  50% { transform: translate(-58%, -42%) scale(1.18); }
}

/* faint grid that fades toward the edges */
.grid-overlay {
  position: absolute;
  inset: 0;
  background-image:
    linear-gradient(rgba(255, 255, 255, 0.035) 1px, transparent 1px),
    linear-gradient(90deg, rgba(255, 255, 255, 0.035) 1px, transparent 1px);
  background-size: 58px 58px;
  -webkit-mask: radial-gradient(circle at 50% 42%, #000 0%, transparent 72%);
  mask: radial-gradient(circle at 50% 42%, #000 0%, transparent 72%);
}

/* fine film grain */
.grain {
  position: absolute;
  inset: 0;
  opacity: 0.16;
  background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='160' height='160'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='0.85' numOctaves='3' stitchTiles='stitch'/%3E%3C/filter%3E%3Crect width='100%25' height='100%25' filter='url(%23n)'/%3E%3C/svg%3E");
}

/* edge darkening */
.vignette {
  position: absolute;
  inset: 0;
  pointer-events: none;
  background: radial-gradient(125% 110% at 50% 50%, transparent 48%, rgba(0, 0, 0, 0.55) 100%);
}

/* card + glow */
.card-wrap {
  position: relative;
}
.card-glow {
  position: absolute;
  inset: -28px;
  z-index: 0;
  border-radius: 40px;
  background: radial-gradient(60% 55% at 50% 0%, rgba(20, 184, 166, 0.4), transparent 72%);

}
.auth-card {
  position: relative;
  z-index: 1;
  border-radius: 26px;
  padding: 2.25rem;
  background: rgba(10, 23, 25, 0.55);

  border: 1px solid rgba(255, 255, 255, 0.07);
  box-shadow:
    0 30px 80px -24px rgba(0, 0, 0, 0.75),
    inset 0 1px 0 rgba(255, 255, 255, 0.06);
  overflow: hidden;
}
/* rotating conic flow border */
.auth-card::before {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: inherit;
  padding: 1px;
  background: conic-gradient(
    from var(--bd-angle),
    transparent 0%,
    rgba(13, 148, 136, 0) 18%,
    #14b8a6 32%,
    #10b981 44%,
    #f59e0b 56%,
    rgba(245, 158, 11, 0) 70%,
    transparent 100%
  );
  -webkit-mask: linear-gradient(#000 0 0) content-box, linear-gradient(#000 0 0);
  -webkit-mask-composite: xor;
  mask-composite: exclude;
  animation: border-rotate 7s linear infinite;
  pointer-events: none;
}
@keyframes border-rotate {
  to { --bd-angle: 360deg; }
}

/* logo */
.logo-badge {
  width: 3.5rem;
  height: 3.5rem;
  border-radius: 1.1rem;
  display: flex;
  align-items: center;
  justify-content: center;
  background: linear-gradient(135deg, #0d9488 0%, #14b8a6 50%, #22c55e 100%);
  box-shadow:
    0 0 0 1px rgba(255, 255, 255, 0.12),
    0 12px 36px -8px rgba(13, 148, 136, 0.7);
}

@media (min-width: 641px) {
  .aurora { filter: blur(90px); }
  .card-glow { filter: blur(46px); }
  .auth-card {
    background: rgba(10, 23, 25, 0.55);
    backdrop-filter: blur(26px) saturate(140%);
    -webkit-backdrop-filter: blur(26px) saturate(140%);
  }
}

@media (max-width: 640px) {
  .auth-root { overflow: visible; }
  .auth-content { justify-content: flex-start !important; padding-top: 0.75rem; padding-bottom: 1rem; }
  .aurora, .auth-card::before, .grid-overlay, .grain, .vignette, .card-glow { display: none; }
  .animate-fade-in, .animate-scale-in { animation: none !important; }
  .auth-card {
    background: #0b1719;
    border-radius: 20px;
    padding: 1.25rem;
    box-shadow: 0 18px 44px -28px rgba(0, 0, 0, 0.85);
  }
  .logo-badge { width: 3rem; height: 3rem; border-radius: 0.9rem; }
  .auth-card input { font-size: 16px; }
}

@media (prefers-reduced-motion: reduce) {
  .aurora { animation: none; }
  .auth-card::before { animation: none; }
}
</style>
