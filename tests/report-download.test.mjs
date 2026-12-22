import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import ts from 'typescript';
import { isReportPending } from '../resources/js/types/report.ts';

async function loadReportDownload() {
    const source = await readFile(
        new URL(
            '../resources/js/components/common/ReportDownload.tsx',
            import.meta.url,
        ),
        'utf8',
    );
    const { outputText } = ts.transpileModule(source, {
        compilerOptions: {
            module: ts.ModuleKind.CommonJS,
            jsx: ts.JsxEmit.ReactJSX,
            target: ts.ScriptTarget.ES2022,
        },
    });

    const mod = { exports: {} };
    const fn = new Function('require', 'module', 'exports', outputText);
    fn(
        (specifier) => {
            if (specifier === '@/types/report') {
                return { isReportPending };
            }

            if (specifier === 'react/jsx-runtime') {
                return {
                    jsx: React.createElement,
                    jsxs: React.createElement,
                };
            }

            throw new Error(`Unexpected import: ${specifier}`);
        },
        mod,
        mod.exports,
    );

    return mod.exports.ReportDownload;
}

test('isReportPending treats queued and generating as pending only', () => {
    assert.equal(isReportPending('queued'), true);
    assert.equal(isReportPending('generating'), true);
    assert.equal(isReportPending('ready'), false);
    assert.equal(isReportPending('failed'), false);
});

test('ReportDownload renders pending state for generating reports instead of failure', async () => {
    const ReportDownload = await loadReportDownload();

    const queuedHtml = renderToStaticMarkup(
        React.createElement(ReportDownload, {
            report: { status: 'queued', failure_message: null },
            href: '/team/exports/1',
            format: 'XLSX',
        }),
    );
    assert.match(queuedHtml, /Preparing XLSX…/);
    assert.doesNotMatch(queuedHtml, /Generation failed/);

    const generatingHtml = renderToStaticMarkup(
        React.createElement(ReportDownload, {
            report: { status: 'generating', failure_message: null },
            href: '/team/exports/1',
            format: 'PDF',
        }),
    );
    assert.match(generatingHtml, /Generating PDF…/);
    assert.doesNotMatch(generatingHtml, /Generation failed/);

    const failedHtml = renderToStaticMarkup(
        React.createElement(ReportDownload, {
            report: { status: 'failed', failure_message: 'Boom' },
            href: '/team/exports/1',
            format: 'XLSX',
        }),
    );
    assert.match(failedHtml, /Boom/);

    const readyHtml = renderToStaticMarkup(
        React.createElement(ReportDownload, {
            report: { status: 'ready', failure_message: null },
            href: '/team/exports/1',
            format: 'XLSX',
        }),
    );
    assert.match(readyHtml, /Download XLSX/);
});

test('all export and statement pages poll using isReportPending', async () => {
    for (const rel of [
        '../resources/js/pages/field-diary/Exports.tsx',
        '../resources/js/pages/finance/BudgetExports.tsx',
        '../resources/js/pages/harvests/Exports.tsx',
        '../resources/js/pages/investor-portal/Statements.tsx',
    ]) {
        const content = await readFile(new URL(rel, import.meta.url), 'utf8');
        assert.match(
            content,
            /isReportPending\(item\.status\)/,
            `${rel} must poll for queued and generating via isReportPending`,
        );
        assert.doesNotMatch(
            content,
            /item\.status\s*===\s*'queued'/,
            `${rel} must not poll only for queued`,
        );
    }
});
