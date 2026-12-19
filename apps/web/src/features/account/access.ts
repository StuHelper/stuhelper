import { computed, inject, provide, ref, watch, type InjectionKey } from 'vue'
import { answerConfirm } from '../../shared/ui/confirm'
import { clearToasts } from '../../shared/ui/toast'
import { useRoute, useRouter } from 'vue-router'
import { oidcLoginUrl, useNavigation, useSession } from '@stuhelper/vue-core'

const accessKey: InjectionKey<ReturnType<typeof createAccess>> = Symbol('web-access')

function createAccess() {
  const route = useRoute()
  const router = useRouter()
  const session = useSession()
  const navigation = useNavigation()
  const { principal, login } = session
  const { localAuth, oidc } = navigation
  const recent = ref<{ path: string; title: string; kind: 'course' | 'teacher' }[]>([])
  watch(
    () => principal.value?.id,
    () => {
      recent.value = []
      answerConfirm(false)
      clearToasts()
    },
    { flush: 'sync' },
  )
  const signInOpen = ref(false)
  const returnTo = computed(() => router.resolve(route.fullPath).href.split('#')[0])
  const signInUrl = computed(() =>
    oidc.value && !localAuth.value ? oidcLoginUrl(returnTo.value) : '',
  )
  watch([principal, () => route.path], () => {
    signInOpen.value = false
  })
  watch(signInOpen, () => login.reset())
  return { recent, ...session, ...navigation, signInOpen, signInUrl, returnTo }
}

export function provideAccess() {
  const access = createAccess()
  provide(accessKey, access)
  return access
}

export function useAccess() {
  return inject(accessKey)!
}
