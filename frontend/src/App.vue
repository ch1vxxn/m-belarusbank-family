<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import AppShell from '@/components/AppShell.vue'
import { useFamilyStore } from '@/stores/family'

const family = useFamilyStore()
const router = useRouter()
const starting = ref(true)

function wait(ms: number) {
  return new Promise<void>((resolve) => window.setTimeout(resolve, ms))
}

async function prepareRoute() {
  await router.isReady()
  const [navigation] = performance.getEntriesByType('navigation') as PerformanceNavigationTiming[]

  if (navigation?.type === 'reload' && router.currentRoute.value.name !== 'parent-dashboard') {
    await router.replace({ name: 'parent-dashboard' })
  }
}

onMounted(async () => {
  const reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches

  try {
    await Promise.all([
      prepareRoute(),
      wait(reduceMotion ? 250 : 950),
      Promise.race([family.initFamilyData(), wait(2000)]),
    ])
  } finally {
    starting.value = false
  }
})
</script>

<template>
  <AppShell :starting="starting" />
</template>
