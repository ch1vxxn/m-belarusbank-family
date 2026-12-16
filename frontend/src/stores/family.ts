import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { fetchFamilyState, fetchFamilyTransfers, addChildApi, removeChildApi, transferMoney, addCardApi, isDemoMode } from '@/api/familyApi'
import type { 
  ChildProfile, 
  ChildCard, 
  ChildCardDesign,
  Transaction, 
  SpendingCategory, 
  SavingsGoal, 
  GoalContribution, 
  Chore, 
  AgeGroup,
  ParentCard,
  ServerChild
} from '@/types'

type ChildSavingsGoal = SavingsGoal & { history: GoalContribution[] }

export interface Notification {
  id: string
  title: string
  message: string
  time: string
  isRead: boolean
  type: 'request' | 'info'
  payload?:
    | { kind: 'money'; childId: string; amount: number }
    | { kind: 'design'; childId: string; design: ChildCardDesign }
}

export const useFamilyStore = defineStore('family', () => {
  // ── СОСТОЯНИЕ ──
  const cards = ref<ParentCard[]>([])
  
  const children = ref<(ServerChild & { card: ChildCard; permissions: Record<string, boolean>; limits: Record<string, number> })[]>([])
  
  const activeChildIndex = ref(0)
  let demoInitialized = false
  let transferPending = false

  // ── ГЕТТЕРЫ АКТИВНОГО РЕБЁНКА ──
  const child = computed(() => {
    const c = children.value[activeChildIndex.value] || children.value[0]
    return c as ChildProfile & { balance: number; card: ChildCard; permissions: Record<string, boolean>; limits: Record<string, number> }
  })
  
  const childBalance = computed({
    get: () => child.value?.balance || 0,
    set: (val) => { if (child.value) child.value.balance = val }
  })
  
  const card = computed(() => child.value?.card)
  const permissions = computed(() => child.value?.permissions)
  const limits = computed(() => child.value?.limits)

  // ── ОСТАЛЬНОЕ СОСТОЯНИЕ ──
  const isAnyModalOpen = ref(false)
  const allowances = ref({ isActive: true, amount: 10 })

  const transactionsByChild = ref<Record<string, Transaction[]>>(isDemoMode ? {
    'child-1': [
      { id: 't1', merchant: 'Мама: Молодец!', category: 'topup', amount: 10.0, date: '2026-10-24', time: '15:05' },
      { id: 't2', merchant: 'Минский метрополитен', category: 'transport', amount: -1.6, date: '2026-10-24', time: '10:05' },
      { id: 't3', merchant: 'Бургерная «Обед»', category: 'food', amount: -7.9, date: '2026-10-23', time: '17:05' },
    ],
  } : {})
  const transfersByChild = ref<Record<string, Transaction[]>>({})
  const transactions = computed(() => {
    const id = child.value?.id ?? ''
    return [...(transfersByChild.value[id] ?? []), ...(transactionsByChild.value[id] ?? [])]
      .sort((first, second) => second.date.localeCompare(first.date) || second.time.localeCompare(first.time))
  })

  const spendingCategories = ref<SpendingCategory[]>([
    { id: 'food', label: 'Еда', isAllowed: true },
    { id: 'clothes', label: 'Одежда', isAllowed: true },
    { id: 'cafe', label: 'Кафе', isAllowed: false },
  ])

  const goalsByChild = ref<Record<string, ChildSavingsGoal[]>>({
    'child-1': [{
      id: 'goal-1', title: 'Новый велосипед', icon: '🚲', current: 120, target: 300,
      createdAt: '2026-09-01', history: [],
    }],
  })
  const savingsGoals = computed(() => goalsByChild.value[child.value?.id ?? ''] ?? [])
  let nextGoalId = 2
  let nextContributionId = 1

  const choresByChild = ref<Record<string, Chore[]>>({
    'child-1': [
      { id: 'ch1', title: 'Помыть посуду', reward: 5, completed: false },
      { id: 'ch2', title: 'Сделать уроки', reward: 3, completed: false },
    ],
  })
  const chores = computed(() => choresByChild.value[child.value?.id ?? ''] ?? [])

  const notifications = ref<Notification[]>([])
  
  const notice = ref<{ kind: 'success' | 'error'; text: string } | null>(null)
  const currentCardIndex = ref(0)
  const cardColor = ref<'emerald' | 'gold' | 'purple'>('emerald')

  // ── ГЕТТЕРЫ ──
  const formatMoney = (val: number) =>
    new Intl.NumberFormat('ru-RU', { style: 'currency', currency: 'BYN', minimumFractionDigits: 2 }).format(val)

  const childBalanceFormatted = computed(() => formatMoney(childBalance.value))
  const parentBalance = computed(() => cards.value[currentCardIndex.value]?.balance ?? 0)
  const parentBalanceFormatted = computed(() => formatMoney(parentBalance.value))

  const transactionsGrouped = computed(() => {
    const groups: Record<string, Transaction[]> = {}
    for (const t of transactions.value) {
      if (!groups[t.date]) groups[t.date] = []
      groups[t.date]!.push(t)
    }
    return Object.entries(groups).map(([date, items]) => ({ date, items }))
  })

  // ── ХЕЛПЕРЫ ──
  function nowTime(): string {
    return new Date().toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' })
  }
  function todayISO(): string {
    return new Date().toISOString().slice(0, 10)
  }
  function pushTransaction(childId: string, merchant: string, amount: number) {
    const transaction: Transaction = {
      id: `t-${Date.now()}`, merchant, category: amount >= 0 ? 'topup' : 'food', amount, date: todayISO(), time: nowTime(),
    }
    transactionsByChild.value[childId] = [transaction, ...(transactionsByChild.value[childId] ?? [])]
  }

  function transferTransaction(id: number, amount: number, timestamp: Date): Transaction {
    return {
      id: `transfer-${id}`,
      merchant: 'Перевод от родителя',
      category: 'topup',
      amount,
      date: timestamp.toISOString().slice(0, 10),
      time: timestamp.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' }),
    }
  }
  function setNotice(kind: 'success' | 'error', text: string) {
    notice.value = { kind, text }
    setTimeout(() => { notice.value = null }, 3000)
  }
  function clearNotice() { notice.value = null }

  // ── ИНТЕГРАЦИЯ С GO ──

  // 1. Загрузка данных при старте (GET)
  async function initFamilyData() {
    if (isDemoMode && demoInitialized) return true

    try {
      const [data, transfers] = await Promise.all([
        fetchFamilyState(),
        isDemoMode ? Promise.resolve([]) : fetchFamilyTransfers(),
      ])
      const history: Record<string, Transaction[]> = {}
      for (const entry of transfers) {
        const timestamp = new Date(entry.createdAt.replace(' ', 'T') + 'Z')
        const childHistory = history[entry.childId] ??= []
        childHistory.push(transferTransaction(entry.id, entry.amount, timestamp))
      }
      transfersByChild.value = history
      
      cards.value = data.cards || []
      
      if (data.children && data.children.length > 0) {
        children.value = data.children.map((c: ServerChild) => ({
          ...c,
          card: children.value.find((entry) => entry.id === c.id)?.card ?? {
            maskedNumber: '**** **** **** 1111', balance: 0, currency: 'BYN', paymentSystem: 'VISA', isActive: true, design: 'emerald',
          },
          permissions: {
            qrPay: true, cardPay: true, onlinePay: c.ageGroup === '14-17', friendsTransfer: c.ageGroup === '14-17', cashWithdrawal: false
          },
          limits: {
            perPurchase: 30, dailyLimit: 50, monthlyLimit: 250, approvalThreshold: 25
          }
        }))
      }
      demoInitialized = isDemoMode
      return true
    } catch (e) {
      console.error('Go-сервер недоступен:', e)
      setNotice('error', 'Сервер не отвечает')
      return false
    }
  }

  // 2. Добавление карты (POST)
  async function addCard(design: string) {
    try {
      const newCard = await addCardApi(design)
      cards.value.push(newCard)
      setNotice('success', 'Карта добавлена')
    } catch (e) {
      setNotice('error', 'Ошибка при добавлении карты')
    }
  }

  // 3. Добавление ребёнка (POST)
  async function addChild(data: { name: string; age: number; ageGroup: AgeGroup; initials: string }) {
    try {
      const newChild = await addChildApi(data)
      const isTeen = data.ageGroup === '14-17'
      
      children.value.push({
        ...newChild,
        ageGroup: data.ageGroup,
        card: { maskedNumber: '**** **** **** 1111', balance: 0, currency: 'BYN', paymentSystem: 'VISA', isActive: true, design: 'emerald' },
        permissions: { qrPay: true, cardPay: true, onlinePay: isTeen, friendsTransfer: isTeen, cashWithdrawal: isTeen },
        limits: { perPurchase: isTeen ? 100 : 30, dailyLimit: isTeen ? 150 : 50, monthlyLimit: isTeen ? 1000 : 250, approvalThreshold: isTeen ? 100 : 25 },
      })
      setNotice('success', `Ребёнок ${data.name} добавлен!`)
      return true
    } catch (e) {
      setNotice('error', 'Ошибка при добавлении ребёнка')
      return false
    }
  }

  // 4. Перевод (POST)
  async function removeChild(id: string) {
    await removeChildApi(id)
    const activeId = child.value?.id
    children.value = children.value.filter((entry) => entry.id !== id)
    activeChildIndex.value = Math.max(0, children.value.findIndex((entry) => entry.id === activeId))
  }

  async function transfer(amount: number) {
    const activeCard = cards.value[currentCardIndex.value]
    const recipient = child.value
    if (transferPending) return false
    if (recipient && !recipient.card.isActive) {
      setNotice('error', 'Детская карта заблокирована. Разблокируйте её для переводов.')
      return false
    }
    const amountInKopecks = Math.round(amount * 100)
    if (!recipient || !activeCard?.isActive || !Number.isFinite(amount) || amount <= 0
      || amount !== amountInKopecks / 100 || amount > activeCard.balance) {
      setNotice('error', 'Проверьте сумму перевода и баланс карты')
      return false
    }

    transferPending = true
    try {
      if (isDemoMode) {
        activeCard.balance = (Math.round(activeCard.balance * 100) - amountInKopecks) / 100
        recipient.balance = (Math.round(recipient.balance * 100) + amountInKopecks) / 100
        pushTransaction(recipient.id, 'Перевод от родителя', amount)
      } else {
        const response = await transferMoney({ amount, childId: recipient.id, cardId: activeCard.id })
        activeCard.balance = response.parentBalance
        recipient.balance = response.childBalance
        const entry = transferTransaction(response.transferId, amount, new Date())
        transfersByChild.value[recipient.id] = [entry, ...(transfersByChild.value[recipient.id] ?? [])]
      }
      setNotice('success', `Переведено ${formatMoney(amount)}`)
      return true
    } catch (e) {
      const message = e instanceof Error ? e.message : 'Ошибка перевода'
      setNotice('error', message)
      return false
    } finally {
      transferPending = false
    }
  }

  // ── ЛОКАЛЬНЫЕ ЭКШЕНЫ ──
  function addSavingsGoal(title: string, target: number) {
    const owner = child.value
    if (!owner || !title.trim() || !Number.isFinite(target) || target <= 0) return false

    const goal: ChildSavingsGoal = {
      id: `goal-${nextGoalId++}`, title: title.trim(), icon: '🎯', current: 0,
      target, createdAt: todayISO(), history: [],
    }
    goalsByChild.value[owner.id] = [...savingsGoals.value, goal]
    return true
  }

  function depositToGoal(goalId: string, amount: number, source: 'parent' | 'child' = 'parent') {
    const recipient = child.value
    const goal = savingsGoals.value.find((entry) => entry.id === goalId)
    const payer = source === 'parent' ? cards.value[currentCardIndex.value] : recipient
    const kopecks = Math.round(amount * 100)
    if (!recipient || !goal || !payer || !Number.isFinite(amount) || amount <= 0
      || amount !== kopecks / 100 || amount > payer.balance) return false
    if (source === 'parent' && !recipient.card.isActive) return false

    payer.balance = (Math.round(payer.balance * 100) - kopecks) / 100
    goal.current = (Math.round(goal.current * 100) + kopecks) / 100

    goal.history.unshift({
      id: `gc-${nextContributionId++}`, date: todayISO(), amount, source,
      sourceLabel: source === 'parent' ? 'Пополнение от родителя' : 'Пополнение со своей карты',
    })
    if (source === 'parent') pushTransaction(recipient.id, 'Пополнение копилки', amount)
    return true
  }

  function addChore(title: string, reward: number) {
    const owner = child.value
    if (!owner || !title.trim() || !Number.isFinite(reward) || reward < 0) return false

    choresByChild.value[owner.id] = [...chores.value, {
      id: `ch-${Date.now()}`, title: title.trim(), reward, completed: false,
    }]
    return true
  }

  function completeChore(id: string) {
    const chore = chores.value.find((c) => c.id === id)
    const recipient = child.value
    if (!recipient || !chore || chore.completed) return false
    chore.completed = true
    recipient.balance += chore.reward
    pushTransaction(recipient.id, `Задание: ${chore.title}`, chore.reward)
    setNotice('success', `Награда ${formatMoney(chore.reward)} начислена`)
    return true
  }

  function resolveRequest(id: string, approve: boolean) {
    const n = notifications.value.find((x) => x.id === id)
    if (!n) return false

    const request = n.payload
    if (approve && request) {
      const recipient = children.value.find((entry) => entry.id === request.childId)
      if (!recipient) {
        setNotice('error', 'Профиль ребёнка не найден')
        return false
      }

      if (request.kind === 'money') {
        recipient.balance += request.amount
        pushTransaction(recipient.id, 'Одобрен запрос ребёнка', request.amount)
        setNotice('success', 'Запрос одобрен')
      } else {
        recipient.card.design = request.design
        setNotice('success', `Дизайн «${request.design}» утверждён`)
      }
    } else if (!approve) {
      setNotice('error', 'Запрос отклонён')
    }
    notifications.value = notifications.value.filter((x) => x.id !== id)
    return true
  }

  function clearNotifications() { notifications.value = [] }
  function setDailyLimit(val: number) { if (child.value) child.value.limits.dailyLimit = val }
  function setPerPurchase(val: number) { if (child.value) child.value.limits.perPurchase = val }
  function setMonthlyLimit(val: number) { if (child.value) child.value.limits.monthlyLimit = val }
  function setApprovalThreshold(val: number) { if (child.value) child.value.limits.approvalThreshold = val }
  
  function toggleSpendingCategory(id: string) {
    const cat = spendingCategories.value.find((c) => c.id === id)
    if (cat) cat.isAllowed = !cat.isAllowed
  }
  function togglePermission(key: string) {
    if (child.value) child.value.permissions[key] = !child.value.permissions[key]
  }
  function toggleAllowance() { allowances.value.isActive = !allowances.value.isActive }
  function setAllowanceAmount(val: number) { allowances.value.amount = val }
  
  function toggleCardActive() {
    if (child.value) {
      child.value.card.isActive = !child.value.card.isActive
      children.value = [...children.value]
    }
  }
  
  function setCurrentCardIndex(index: number) { currentCardIndex.value = index }
  function setCardColor(color: 'emerald' | 'gold' | 'purple') { cardColor.value = color }
  function deleteNotification(id: string) { notifications.value = notifications.value.filter((n) => n.id !== id) }
  function setModalState(isOpen: boolean) { isAnyModalOpen.value = isOpen }

  return {
    cards, addCard, card, childBalance, child, children, activeChildIndex, addChild, removeChild, limits,
    transactions, spendingCategories, savingsGoals, addSavingsGoal, chores, addChore, notifications, notice,
    currentCardIndex, cardColor, childBalanceFormatted, parentBalance, parentBalanceFormatted,
    transactionsGrouped, isAnyModalOpen, transfer, depositToGoal, completeChore,
    resolveRequest, clearNotifications, setNotice, setDailyLimit, toggleSpendingCategory, clearNotice,
    setCurrentCardIndex, deleteNotification, toggleCardActive, setCardColor,
    setPerPurchase, setMonthlyLimit, setApprovalThreshold, permissions, togglePermission,
    toggleAllowance, setAllowanceAmount, allowances, setModalState, initFamilyData,
  }
})
