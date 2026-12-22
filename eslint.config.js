import js from '@eslint/js';
import stylistic from '@stylistic/eslint-plugin';
import prettier from 'eslint-config-prettier/flat';
import { createTypeScriptImportResolver } from 'eslint-import-resolver-typescript';
import consistentTypeSpecifierStyle from 'eslint-plugin-import-x/rules/consistent-type-specifier-style';
import importOrder from 'eslint-plugin-import-x/rules/order';
import reactHooks from 'eslint-plugin-react-hooks';
import tseslint from 'typescript-eslint';

const controlStatements = [
    'if',
    'return',
    'for',
    'while',
    'do',
    'switch',
    'try',
    'throw',
];
const paddingAroundControl = [
    ...controlStatements.flatMap((stmt) => [
        { blankLine: 'always', prev: '*', next: stmt },
        { blankLine: 'always', prev: stmt, next: '*' },
    ]),
];

const nodeGlobals = {
    AbortController: 'readonly',
    AbortSignal: 'readonly',
    Buffer: 'readonly',
    clearImmediate: 'readonly',
    clearInterval: 'readonly',
    clearTimeout: 'readonly',
    console: 'readonly',
    crypto: 'readonly',
    DOMException: 'readonly',
    Event: 'readonly',
    EventTarget: 'readonly',
    fetch: 'readonly',
    globalThis: 'readonly',
    Headers: 'readonly',
    performance: 'readonly',
    process: 'readonly',
    Request: 'readonly',
    Response: 'readonly',
    setImmediate: 'readonly',
    setInterval: 'readonly',
    setTimeout: 'readonly',
    structuredClone: 'readonly',
    TextDecoder: 'readonly',
    TextEncoder: 'readonly',
    TransformStream: 'readonly',
    URL: 'readonly',
    URLSearchParams: 'readonly',
};

const workerGlobals = {
    AbortController: 'readonly',
    AbortSignal: 'readonly',
    atob: 'readonly',
    btoa: 'readonly',
    caches: 'readonly',
    clearInterval: 'readonly',
    clearTimeout: 'readonly',
    console: 'readonly',
    crypto: 'readonly',
    DOMException: 'readonly',
    Event: 'readonly',
    EventTarget: 'readonly',
    fetch: 'readonly',
    globalThis: 'readonly',
    Headers: 'readonly',
    performance: 'readonly',
    Request: 'readonly',
    Response: 'readonly',
    scheduler: 'readonly',
    setInterval: 'readonly',
    setTimeout: 'readonly',
    structuredClone: 'readonly',
    TextDecoder: 'readonly',
    TextEncoder: 'readonly',
    TransformStream: 'readonly',
    URL: 'readonly',
    URLSearchParams: 'readonly',
};

export default tseslint.config(
    js.configs.recommended,
    ...tseslint.configs.recommended,
    {
        plugins: {
            'react-hooks': reactHooks,
            // Load the two rules used here. The full preset imports minimatch's removed makeRe API.
            import: {
                rules: {
                    order: importOrder,
                    'consistent-type-specifier-style':
                        consistentTypeSpecifierStyle,
                },
            },
        },
        settings: {
            'import-x/resolver-next': [
                createTypeScriptImportResolver({
                    alwaysTryTypes: true,
                    project: './tsconfig.json',
                }),
            ],
        },
        rules: {
            ...reactHooks.configs.recommended.rules,
            '@typescript-eslint/no-explicit-any': 'off',
            '@typescript-eslint/consistent-type-imports': [
                'error',
                {
                    prefer: 'type-imports',
                    fixStyle: 'separate-type-imports',
                },
            ],
            'import/order': [
                'error',
                {
                    groups: [
                        'builtin',
                        'external',
                        'internal',
                        'parent',
                        'sibling',
                        'index',
                    ],
                    alphabetize: { order: 'asc', caseInsensitive: true },
                },
            ],
            'import/consistent-type-specifier-style': [
                'error',
                'prefer-top-level',
            ],
        },
    },
    {
        files: ['cloudflare-*.js'],
        languageOptions: {
            globals: workerGlobals,
        },
    },
    {
        files: ['.github/scripts/**/*.mjs', 'tests/**/*.mjs'],
        languageOptions: {
            globals: nodeGlobals,
        },
    },
    {
        plugins: {
            '@stylistic': stylistic,
        },
        rules: {
            '@stylistic/brace-style': ['error', '1tbs', { allowSingleLine: false }],
            '@stylistic/padding-line-between-statements': [
                'error',
                ...paddingAroundControl,
            ],
        },
    },
    {
        ignores: [
            '.wrangler/**',
            'vendor/**',
            'third_party/**',
            'node_modules/**',
            'public/**',
            'bootstrap/ssr/**',
            'storage/**',
            'tailwind.config.js',
            'vite.config.ts',
            'resources/js/components/ui/*',
        ],
    },
    prettier,
    {
        plugins: {
            '@stylistic': stylistic,
        },
        rules: {
            curly: ['error', 'all'],
            '@stylistic/brace-style': ['error', '1tbs', { allowSingleLine: false }],
        },
    },
);
