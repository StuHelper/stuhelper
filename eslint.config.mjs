import ts from 'typescript-eslint'
import vue from 'eslint-plugin-vue'
const restrictedImports = [
  {
    name: 'axios',
    message: 'Use @stuhelper/client-core and @stuhelper/vue-core instead of axios.',
  },
  {
    name: 'openapi-fetch',
    message: 'Use @stuhelper/client-core instead of instantiating openapi-fetch directly.',
  },
  {
    name: '@tanstack/vue-query',
    importNames: ['useQuery', 'useMutation', 'useInfiniteQuery'],
    message: 'Use useScopedQuery / useScopedMutation from @stuhelper/vue-core.',
  },
]
const prefix =
  '/^(review_|resource_|community_|group_|reviews[.]|resources[.]|community[.]|groups[.])/'
const domain = {
  selector: `Literal[value=${prefix}], TemplateElement[value.cooked=${prefix}]`,
  message: 'Use moderation metadata and module-specific translations.',
}
export default [
  {
    files: ['apps/web/src/features/**/*.vue'],
    rules: { 'vue/no-restricted-html-elements': ['error', 'select', 'dialog'] },
  },
  {
    files: ['apps/admin/src/features/moderation/**/*.{ts,vue}'],
    rules: { 'no-restricted-syntax': ['error', domain] },
  },
  {
    files: ['apps/admin/src/features/moderation/**/*.vue'],
    rules: {
      'vue/no-restricted-syntax': [
        'error',
        domain,
        {
          selector:
            'VElement[name="a"] > VStartTag > VAttribute[key.name="target"][value.value="_blank"]',
          message: 'Open attachments in AttachmentPreviewModal.',
        },
      ],
    },
  },
  { ignores: ['**/dist/**', '**/generated/**'] },
  ...ts.configs.recommended,
  ...vue.configs['flat/essential'],
  { files: ['**/*.vue'], languageOptions: { parserOptions: { parser: ts.parser } } },
  { rules: { 'vue/multi-word-component-names': 'off' } },
  {
    files: ['apps/**/*.{ts,tsx,vue}', 'frontend/**/*.{ts,tsx,vue}'],
    rules: {
      'no-restricted-globals': [
        'error',
        {
          name: 'fetch',
          message: 'Use @stuhelper/client-core and @stuhelper/vue-core instead of raw fetch.',
        },
        {
          name: 'XMLHttpRequest',
          message: 'Use @stuhelper/client-core and @stuhelper/vue-core instead of XMLHttpRequest.',
        },
      ],
      'no-restricted-imports': [
        'error',
        {
          paths: restrictedImports,
        },
      ],
    },
  },
  {
    files: ['apps/admin/src/features/moderation/**/*.{ts,vue}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: restrictedImports,
          patterns: [
            {
              group: ['**/academic/**', '**/resources/**', '**/community/**'],
              message: 'Use the injected moderation adapter.',
            },
          ],
        },
      ],
    },
  },
]
