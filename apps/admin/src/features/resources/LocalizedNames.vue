<script setup lang="ts">
import { computed } from 'vue'
import { Input, Select } from 'ant-design-vue'
import { useI18n } from 'vue-i18n'
import { languageName } from '@stuhelper/i18n'

const names = defineModel<Record<string, string>>({ required: true })
const { t } = useI18n()
const extra = ['zh-TW', 'fr-FR', 'ru-RU', 'ja-JP', 'ko-KR', 'es-ES', 'ar-EG']
const visible = computed(() => ['zh-CN', 'en-US', ...extra.filter((lang) => lang in names.value)])
const remaining = computed(() =>
  extra
    .filter((lang) => !(lang in names.value))
    .map((value) => ({ value, label: languageName(value) })),
)
function add(lang: string) {
  names.value = { ...names.value, [lang]: '' }
}
</script>
<template>
  <label v-for="lang in visible" :key="lang"
    >{{ lang }}
    <Input
      v-model:value="names[lang]"
      :name="lang"
      :placeholder="lang"
      :required="lang === 'zh-CN'"
      :lang="lang"
      dir="auto"
    />
  </label>
  <Select
    v-if="remaining.length"
    size="small"
    class="w-40"
    :value="undefined"
    :options="remaining"
    :placeholder="t('resources.addLanguage')"
    :aria-label="t('resources.addLanguage')"
    @select="add(String($event))"
  />
</template>
