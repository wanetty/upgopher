// Run with node --test scripts/test-clipboard-ui.mjs. No browser dependency.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import vm from 'node:vm';
import { setImmediate as tick } from 'node:timers/promises';

const source = readFileSync(new URL('../internal/statics/js/main.js', import.meta.url), 'utf8');

function clipboard() {
    const editor = { value: '', classList: { add() {}, remove() {} } };
    const fields = { 'shared-clipboard-textarea': editor };
    const writes = [];
    let timer;
    const ui = vm.createContext({
        document: {
            addEventListener() {},
            querySelectorAll: () => [],
            getElementById: id => fields[id] ??= { style: {} },
        },
        setTimeout(callback) { timer = callback; },
        clearTimeout() { timer = undefined; },
        fetch: async (url, options) => {
            if (options.method === 'POST') writes.push([url, options.body]);
            return { ok: true, text: async () => 'remote' };
        },
        console,
    });
    vm.runInContext(source, ui);
    ui.connectClipboardSSE = ui.loadClipboardTabs = ui.showToast = () => {};
    function edit(value) {
        editor.value = value;
        ui.onClipboardInput();
    }
    return { ui, editor, writes, edit, fireTimer: () => timer?.() };
}

test('switch before debounce sends one write to the original tab', async () => {
    const { ui, editor, writes, edit, fireTimer } = clipboard();
    edit('first');
    ui.selectClipboardTab('second');
    await tick();
    fireTimer();
    await tick();
    assert.deepEqual(writes, [['/clipboard?tab=default', 'first']]);
    assert.equal(editor.value, 'remote');
});

test('manual drafts survive a tab switch without being published', async () => {
    const { ui, editor, writes, edit } = clipboard();
    ui._autoSaveEnabled = false;
    edit('local');
    ui.selectClipboardTab('second');
    await tick();
    assert.equal(editor.value, 'remote');
    ui.selectClipboardTab('default');
    await tick();
    assert.equal(editor.value, 'local');
    assert.deepEqual(writes, []);
});

test('a late background read cannot overwrite newer typing', async () => {
    const { ui, editor, edit } = clipboard();
    ui.fetchClipboardContent('default');
    edit('newer');
    await tick();
    assert.equal(editor.value, 'newer');
});

test('an earlier save cannot clear the draft created while it was in flight', async () => {
    const { ui, writes, edit } = clipboard();
    edit('first');
    const pending = ui.saveToSharedClipboard();
    edit('second');
    await pending;
    ui.selectClipboardTab('other');
    await tick();
    assert.deepEqual(writes.map(([, text]) => text), ['first', 'second']);
});
