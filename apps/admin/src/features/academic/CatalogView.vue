<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AdminTabs from '../../shared/ui/AdminTabs.vue'
import CatalogImports from './CatalogImports.vue'
import AdminPage from '../../shared/ui/AdminPage.vue'
import ScopedCampus from './ScopedCampus.vue'
import DirectoryPanel from './DirectoryPanel.vue'
import CatalogList from './CatalogList.vue'
import SearchHeatPanel from './SearchHeatPanel.vue'

const { t } = useI18n()
</script>
<template>
  <AdminPage :title="t('page.catalog.title')" :description="t('page.catalog.intro')">
    <div class="flex flex-col gap-4">
      <SearchHeatPanel />
      <ScopedCampus v-slot="{ structure }">
        <div class="flex flex-col gap-4">
          <AdminTabs>
            <template #imports><CatalogImports /></template>
            <template #default>
              <DirectoryPanel :key="structure.slug" />
              <CatalogList :key="structure.id" :structure="structure" />
            </template>
          </AdminTabs>
        </div>
      </ScopedCampus>
    </div>
  </AdminPage>
</template>
