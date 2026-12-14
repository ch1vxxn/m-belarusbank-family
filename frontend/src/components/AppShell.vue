<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterView, useRoute } from 'vue-router'
import BottomTabBar from '@/components/BottomTabBar.vue'
import { useFamilyStore } from '@/stores/family'

defineProps<{ starting: boolean }>()

const route = useRoute()
const family = useFamilyStore()

// Скрываем меню на внутренних экранах
const hideTabBar = computed(() => {
  const p = route.path
  return ['/child', '/goal', '/card', '/family', '/notifications', '/tasks', '/add-child', '/child-dashboard'].includes(p)
})

const direction = ref<'push' | 'pop' | 'fade'>('fade')

watch(
  () => route.path,
  (to, from) => {
    const fromPath = from || '';

    // 1. Переходы между табами (Главная -> Платежи и тд) — просто fade
    const tabPaths = ['/', '/payments', '/history', '/finances', '/more']
    if (tabPaths.includes(to) && tabPaths.includes(fromPath)) {
      direction.value = 'fade'
      return
    }

    // 2. Определяем "глубину" экранов (чем больше число, тем глубже мы зашли)
    const getDepth = (path: string) => {
      if (path === '/') return 0
      if (path === '/family' || path === '/notifications') return 1
      if (path === '/child' || path === '/child-dashboard') return 2
      if (path === '/card' || path === '/goal' || path === '/tasks' || path === '/add-child') return 3
      return 0
    }

    const depthTo = getDepth(to)
    const depthFrom = getDepth(fromPath)

    // 3. Если мы идем ГЛУБЖЕ (например, с Главной на Семью, или с Семьи на Профиль) — это Push (влево)
    if (depthTo > depthFrom) {
      direction.value = 'push'
      return
    }

    // 4. Если мы возвращаемся НАЗАД (например, с Профиля на Семью) — это Pop (вправо)
    if (depthTo < depthFrom) {
      direction.value = 'pop'
      return
    }

    // 5. Если мы переходим на тот же уровень (например, внутри табов) — Fade
    direction.value = 'fade'
  },
  { immediate: true }
)

const transitionName = computed(() => `ios-${direction.value}`)

// Безопасно берем дизайн текущей карты (с проверкой на пустоту)
const activeCardDesign = computed(() => {
  const card = family.cards[family.currentCardIndex]
  return card ? card.design : 'emerald'
})

const prevCardDesign = ref(activeCardDesign.value)
watch(activeCardDesign, (newVal, oldVal) => {
  prevCardDesign.value = oldVal // Когда карта меняется, сохраняем старую
})

// Функция для генерации стиля
const getGradient = (design: string) => {
  const isDark = window.matchMedia('(prefers-color-scheme: dark)').matches
  const endColor = isDark ? '#0A0A0A' : '#F2F2F7'
  
  switch (design) {
    case 'sunset': return { background: `radial-gradient(circle at top, #DD2476 0%, ${endColor} 70%)` }
    case 'sky': return { background: `radial-gradient(circle at top, #2193b0 0%, ${endColor} 70%)` }
    case 'glass': return { background: `radial-gradient(circle at top, #8e9eab 0%, ${endColor} 70%)` }
    case 'silver': return { background: `radial-gradient(circle at top, #bdc3c7 0%, ${endColor} 70%)` }
    default: return { background: `radial-gradient(circle at top, #1a7a72 0%, ${endColor} 70%)` }
  }
}

// Стиль для текущего градиента
const currentBgStyle = computed(() => getGradient(activeCardDesign.value))
// Стиль для предыдущего градиента
const prevBgStyle = computed(() => getGradient(prevCardDesign.value))

// Показывать серый фон (когда свайпнули на "Добавить")
const showGrayBg = computed(() => {
  return route.path !== '/' || family.currentCardIndex >= family.cards.length 
})
</script>

<template>
  <div class="fixed inset-0 flex items-center justify-center overflow-hidden bg-gray-100 transition-colors duration-300 dark:bg-[#0a0e14]">
    <div class="device-frame relative h-full w-full">
      <div class="device-screen relative flex h-full w-full flex-col overflow-hidden bg-white text-black transition-colors duration-300 dark:bg-[#0A0A0A] dark:text-white">
        <div class="dynamic-island" aria-hidden="true"></div>

        <div class="absolute inset-0 z-0 pointer-events-none">
          <div
            class="absolute inset-0 transition-opacity duration-700 ease-in-out"
            :class="showGrayBg ? 'opacity-0' : 'opacity-100'"
            :style="prevBgStyle"
          ></div>
          <div
            class="absolute inset-0 transition-opacity duration-700 ease-in-out"
            :class="showGrayBg ? 'opacity-0' : 'opacity-100'"
            :style="currentBgStyle"
          ></div>
          <div
            class="absolute inset-0 transition-opacity duration-700 ease-in-out bg-[#F2F2F7] dark:bg-[#1C1C1E]"
            :class="showGrayBg ? 'opacity-100' : 'opacity-0'"
          ></div>
        </div>

        <main class="flex-1 overflow-y-auto overflow-x-hidden relative z-10 pb-24" :class="{ 'overflow-hidden': family.isAnyModalOpen }" :inert="starting">
          <RouterView v-slot="{ Component, route }">
            <Transition :name="transitionName">
              <component
                :is="Component"
                :key="route.path"
                class="absolute inset-0 w-full h-full overflow-y-auto pb-24 transition-colors duration-300"
                :class="route.path !== '/' ? 'bg-gray-50 dark:bg-[#0A0A0A]' : 'bg-transparent'"
              />
            </Transition>
          </RouterView>
        </main>

        <BottomTabBar v-if="!hideTabBar" :inert="starting" />

        <Transition name="startup">
          <div v-if="starting" class="startup-screen" role="status" aria-label="Загрузка приложения">
            <div class="startup-logo" aria-hidden="true"></div>
          </div>
        </Transition>
      </div>
    </div>
  </div>
</template>

<style>
.startup-screen {
  position: absolute;
  z-index: 55;
  inset: 0;
  display: grid;
  place-items: center;
  background: var(--startup-background);
}

.startup-logo {
  --logo-size: clamp(76px, 24vw, 100px);
  width: var(--logo-size);
  aspect-ratio: 1;
  border-radius: 12%;
  /* Show the 126 px logo from the 472 × 994 reference. */
  background: url('@/assets/splash-reference.png') no-repeat;
  background-size: calc(var(--logo-size) * 472 / 126) auto;
  background-position: calc(var(--logo-size) * -164 / 126) calc(var(--logo-size) * -413 / 126);
  animation: startup-logo-in 420ms 140ms cubic-bezier(0.22, 1, 0.36, 1) both;
}

@keyframes startup-logo-in {
  from { opacity: 0; transform: scale(0.88); }
  to { opacity: 1; transform: scale(1); }
}

.startup-leave-active {
  transition: opacity 320ms ease;
  pointer-events: none;
}

.startup-leave-to {
  opacity: 0;
}

@media (prefers-reduced-motion: reduce) {
  .startup-logo { animation: none; }
  .startup-leave-active { transition: none; }
}

.dynamic-island {
  display: none;
}

@media (min-width: 48rem) and (hover: hover) and (pointer: fine) {
  .device-frame {
    box-sizing: content-box;
    width: 390px;
    height: 844px;
    max-height: min(90dvh, calc(100dvh - 52px));
    padding: 8px;
    border: 1px solid #545860;
    border-radius: 51px;
    background: linear-gradient(145deg, #4e5159, #15171a 24%, #222429 72%, #494d55);
    box-shadow: inset 0 0 0 1px #ffffff24, inset 0 0 0 4px #0c0d10,
      0 22px 56px #00000040, 0 4px 12px #00000030;
  }

  .device-frame::before,
  .device-frame::after {
    position: absolute;
    width: 3px;
    border-radius: 2px;
    background: #3b3d44;
    content: '';
  }

  .device-frame::before {
    top: 120px;
    left: -3px;
    height: 29px;
    box-shadow: 0 38px #3b3d44;
  }

  .device-frame::after {
    top: 151px;
    right: -3px;
    height: 55px;
  }

  .device-screen {
    contain: paint;
    padding-top: 44px;
    border-radius: 42px;
  }

  .dynamic-island {
    position: absolute;
    z-index: 60;
    top: 10px;
    left: 50%;
    display: block;
    width: 114px;
    height: 30px;
    transform: translateX(-50%);
    border-radius: 999px;
    background: #08090b;
    box-shadow: 0 0 0 1px #ffffff16;
    pointer-events: none;
  }

  .dynamic-island::after {
    position: absolute;
    top: 10px;
    right: 10px;
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: radial-gradient(circle at 42% 40%, #343b56, #181c2a 36%, #0e1017 64%);
    content: '';
  }
}

/* PUSH */
.ios-push-enter-active, .ios-push-leave-active {
  transition: all 0.4s cubic-bezier(0.25, 1, 0.5, 1);
}
.ios-push-enter-from { transform: translateX(100%); }
.ios-push-leave-to { transform: translateX(-30%); opacity: 0.6; }
.ios-push-enter-active { z-index: 2; }
.ios-push-leave-active { z-index: 1; }

/* POP */
.ios-pop-enter-active, .ios-pop-leave-active {
  transition: all 0.4s cubic-bezier(0.25, 1, 0.5, 1);
}
.ios-pop-enter-from { transform: translateX(-30%); opacity: 0.6; }
.ios-pop-leave-to { transform: translateX(100%); }
.ios-pop-enter-active { z-index: 1; }
.ios-pop-leave-active { z-index: 2; }

/* FADE */
.ios-fade-enter-active, .ios-fade-leave-active {
  transition: opacity 0.15s ease;
}
.ios-fade-enter-from, .ios-fade-leave-to { opacity: 0; }
</style>
