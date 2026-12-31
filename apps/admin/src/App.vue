<script setup lang="ts">
import { computed, watchEffect } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Alert,
  Button,
  Card,
  ConfigProvider,
  Dropdown,
  Input,
  Menu,
  MenuItem,
  theme as antTheme,
} from 'ant-design-vue'
import zh from 'ant-design-vue/es/locale/zh_CN'
import en from 'ant-design-vue/es/locale/en_US'
import { ChevronDown, Languages, LogOut, Moon, Sun } from 'lucide-vue-next'
import { adminTokens, sharedTokens } from '@stuhelper/design-tokens'
import { languageName } from '@stuhelper/i18n'
import {
  useSession,
  useCapabilities,
  useNavigation,
  useTheme,
  useRuntime,
  useOidcLogin,
  useErrorText,
  AccountForm,
  ContentGuardSlot,
  oidcLoginUrl,
} from '@stuhelper/vue-core'
import logo from '../../../assets/logo/mark.svg'
import AdminShell from './shell/AdminShell.vue'

const { t } = useI18n()
const { locale, locales, sessionEpoch } = useRuntime()
const { principal, login, logout, logoutUnconfirmed, loading } = useSession()
const capabilities = useCapabilities()
const { menus, current, localAuth, oidc, ready } = useNavigation()
const { theme, toggle } = useTheme()
const oidcStart = useOidcLogin()
const errorText = useErrorText()
const tokenTheme = computed(() => {
  const dark = theme.value === 'dark'
  const palette = dark ? adminTokens.dark : adminTokens.light
  return {
    algorithm: dark ? antTheme.darkAlgorithm : antTheme.defaultAlgorithm,
    components: dark ? undefined : { Tag: { 'orange-7': palette['tag-orange'] } },
    token: {
      colorPrimary: palette.primary,
      ...(dark && {
        colorBgContainer: palette.background,
        colorBgElevated: palette.elevated,
        colorLink: palette.link,
        colorLinkHover: palette['link-hover'],
        colorLinkActive: palette['link-active'],
      }),
      borderRadius: parseInt(adminTokens.shared['control-radius'], 10),
      controlHeight: parseInt(adminTokens.shared['control-height'], 10),
      fontSize: parseInt(adminTokens.shared['font-size'], 10),
      motionDurationMid: adminTokens.shared['motion-duration-mid'],
      motionEaseOut: sharedTokens['ease-out'],
      wireframe: false,
    },
  }
})
watchEffect(() => {
  document.title = 'StuHelper · ' + t(current.value?.title ?? 'common.admin')
})
</script>
<template>
  <ConfigProvider
    :locale="locale === 'zh-CN' ? zh : en"
    :theme="tokenTheme"
    :auto-insert-space-in-button="false"
  >
    <ContentGuardSlot :key="sessionEpoch">
      <AdminShell :key="sessionEpoch" :menus="menus" :current="current" :ready="ready">
      <template #tools>
        <Button
          type="text"
          size="small"
          class="inline-flex! items-center justify-center"
          data-testid="theme"
          :aria-label="t('common.theme')"
          :title="theme === 'dark' ? t('preferences.theme.light') : t('preferences.theme.dark')"
          :aria-pressed="theme === 'dark'"
          @click="toggle"
        >
          <Sun v-if="theme === 'dark'" :size="16" />
          <Moon v-else :size="16" />
        </Button>
        <Dropdown :trigger="['click']" placement="bottomRight">
          <Button
            type="text"
            size="small"
            class="inline-flex! items-center justify-center"
            data-testid="language"
            :aria-label="t('preferences.language')"
          >
            <Languages :size="16" />
          </Button>
          <template #overlay>
            <Menu :selected-keys="[locale]">
              <MenuItem v-for="lang in locales" :key="lang" @click="locale = lang">
                <span :lang="lang">{{ languageName(lang) }}</span>
              </MenuItem>
            </Menu>
          </template>
        </Dropdown>
        <Dropdown v-if="principal" :trigger="['click']" placement="bottomRight">
          <Button
            type="text"
            size="small"
            data-testid="account"
            class="inline-flex! items-center gap-1 max-w-[31vw] sm:max-w-56"
          >
            <bdi class="truncate">{{ principal.display_name }}</bdi><ChevronDown :size="14" />
          </Button>
          <template #overlay>
            <Menu>
              <MenuItem key="logout" @click="logout.mutate()">
                <template #icon><LogOut :size="16" /></template>
                {{ t('auth.logout') }}
              </MenuItem>
            </Menu>
          </template>
        </Dropdown>
      </template>
      <Card v-if="!loading" class="signin">
        <div class="identity flex items-center">
          <img width="52" :src="logo" alt="" />StuHelper · {{ t('common.admin') }}
        </div>
        <h1>{{ t('auth.login') }}</h1>
        <Alert v-if="!ready && capabilities.error.value" type="error" :message="errorText(capabilities.error.value)">
          <template #action><Button @click="capabilities.refetch()">{{ t('page.common.retry') }}</Button></template>
        </Alert>
        <p v-else-if="!ready" role="status">{{ t('page.common.loading') }}</p>
        <Alert v-else-if="!oidc && !localAuth" type="warning" :message="t('capability.auth') + ' · ' + t('page.common.empty')" />
        <Alert
          v-if="logoutUnconfirmed"
          type="warning"
          show-icon
          :message="t('auth.logoutUnconfirmed')"
        >
          <template #action>
            <Button
              size="small"
              class="inline-flex! items-center justify-center"
              :disabled="logout.isPending.value"
              @click="logout.mutate()"
            >
              {{ t('auth.retryLogout') }}
            </Button>
          </template>
        </Alert>
        <Button
          v-if="oidc && !localAuth"
          type="primary"
          size="large"
          block
          :loading="oidcStart.isPending.value"
          :href="oidcLoginUrl()"
          @click="oidcStart.handleClick($event)"
        >
          {{ t('auth.login') }}
        </Button>
        <Button
          v-else-if="oidc"
          size="large"
          :loading="oidcStart.isPending.value"
          :href="oidcLoginUrl()"
          @click="oidcStart.handleClick($event)"
          >{{ t('capability.auth.oidc') }}</Button
        >
        <Alert v-if="oidcStart.error.value" type="error" show-icon :message="errorText(oidcStart.error.value)" />
        <AccountForm
          v-if="localAuth"
          :input-component="Input"
          :busy="login.isPending.value"
          :error="login.error.value"
          @login="login.mutate($event)"
          @clear-error="login.reset()"
        >
          <template #submit>
            <Button html-type="submit" type="primary" size="large" :loading="login.isPending.value">
              {{ t('auth.login') }}
            </Button>
          </template>
        </AccountForm>
      </Card>
      </AdminShell>
    </ContentGuardSlot>
  </ConfigProvider>
</template>
