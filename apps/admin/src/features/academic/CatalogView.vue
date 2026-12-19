<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AdminPage from '../../shared/ui/AdminPage.vue'
import ScopedCampus from './ScopedCampus.vue'
import CatalogList from './CatalogList.vue'

const { t } = useI18n()
</script>
<template>
  <AdminPage :title="t('page.catalog.title')" :description="t('page.catalog.intro')">
    <ScopedCampus v-slot="{ structure }">
      <div class="flex flex-col gap-4">
        <CatalogList :key="structure.id" :structure="structure" />
      </div>
    </ScopedCampus>
  </AdminPage>
</template>
