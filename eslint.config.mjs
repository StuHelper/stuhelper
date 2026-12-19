import ts from 'typescript-eslint'
import vue from 'eslint-plugin-vue'
export default [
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
          message:
            'Use @stuhelper/client-core and @stuhelper/vue-core instead of XMLHttpRequest.',
        },
      ],
      'no-restricted-imports': [
        'error',
        {
          paths: [
            {
              name: 'axios',
              message: 'Use @stuhelper/client-core and @stuhelper/vue-core instead of axios.',
            },
            {
              name: 'openapi-fetch',
              message:
                'Use @stuhelper/client-core instead of instantiating openapi-fetch directly.',
            },
            {
              name: '@tanstack/vue-query',
              importNames: ['useQuery', 'useMutation', 'useInfiniteQuery'],
              message: 'Use useScopedQuery / useScopedMutation from @stuhelper/vue-core.',
            },
          ],
        },
      ],
    },
  },
]
