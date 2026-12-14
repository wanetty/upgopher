// Shared controls for the embedded manager. Keep row actions independent of ZIP selection.
const byID = (id) => document.getElementById(id);
const table = document.querySelector('.styled-table');
const menu = byID('actions');
const operation = byID('operation');
const themeChoice = byID('theme-choice');
const systemTheme = matchMedia('(prefers-color-scheme: dark)');

function applyTheme() {
    const theme =
        themeChoice.value === 'system' ? (systemTheme.matches ? 'dark' : 'light') : themeChoice.value;
    document.documentElement.dataset.theme = theme;
    updateThemeIcon(theme);
}
themeChoice.value = localStorage.getItem('upgopher_theme') || 'system';
themeChoice.onchange = () => {
    localStorage.setItem('upgopher_theme', themeChoice.value);
    applyTheme();
};
systemTheme.addEventListener('change', applyTheme);
applyTheme();

if (byID('terminal-example')) {
    byID('terminal-example').textContent =
        'curl -X POST -F "file=@[/path/to/file]" "' + location.origin + '/"';
}
function setUploadPanel(open) {
    byID('upload-panel').hidden = !open;
    byID('upload-toggle').setAttribute('aria-expanded', open);
}
if (byID('upload-toggle')) {
    byID('upload-toggle').onclick = () => setUploadPanel(byID('upload-panel').hidden);
    byID('files-tab').ondragover = (event) => {
        if (event.dataTransfer.types.includes('Files')) {
            event.preventDefault();
            setUploadPanel(true);
        }
    };
    byID('files-tab').ondrop = (event) => {
        if (!event.defaultPrevented && event.dataTransfer.files.length) dropHandler(event);
    };
}
function updateSummary() {
    const rows = byID('fileTableBody').rows;
    let folders = 0,
        bytes = 0;
    for (const row of rows) {
        if (row.dataset.kind === 'folder') folders++;
        else bytes += Number(row.dataset.bytes);
    }
    const files = rows.length - folders;
    const unit = Math.min(4, Math.floor(Math.log(Math.max(1, bytes)) / Math.log(1000)));
    const size = (bytes / 1000 ** unit).toLocaleString('en', { maximumFractionDigits: 2 });
    byID('folder-summary').textContent = rows.length
        ? folders +
          ' folder' +
          (folders === 1 ? '' : 's') +
          ' · ' +
          files +
          ' file' +
          (files === 1 ? '' : 's') +
          ' · ' +
          size +
          ' ' +
          ['B', 'KB', 'MB', 'GB', 'TB'][unit]
        : 'This folder is empty';
}
updateSummary();

let listingRequest = 0;
async function refreshListing() {
    const request = ++listingRequest;
    try {
        const response = await fetch(location.href, { cache: 'no-store' });
        if (!response.ok) throw Error();
        const doc = new DOMParser().parseFromString(await response.text(), 'text/html');
        const body = doc.getElementById('fileTableBody');
        if (!body) throw Error();
        if (request !== listingRequest) return;
        const old = byID('fileTableBody');
        const { column, sortOrder } = old.dataset;
        const focused = document.activeElement;
        const row = focused.closest('tr[data-kind]');
        const index = row?.sectionRowIndex;
        const path = row?.querySelector('input').dataset.path;
        old.replaceWith(body);
        if (column) sortTable(Number(column), column === '3' ? 'number' : 'string', sortOrder);
        initCheckboxes();
        updateSummary();
        if (row) {
            const match = Array.from(body.rows).find((r) => r.querySelector('input').dataset.path === path);
            const next = match || body.rows[Math.min(index, body.rows.length - 1)];
            const control = focused.matches('input') ? 'input' : '[data-action="more"]';
            (next?.querySelector(control) || byID('treeBrowseBtn')).focus({ preventScroll: true });
        }
        _treeLoaded = false;
    } catch {
        showToast('Refresh to view changes', 'error');
    }
}

function decodePath(value) {
    return new TextDecoder()
        .decode(Uint8Array.from(atob(value), (c) => c.charCodeAt(0)))
        .replaceAll('\\', '/');
}
function encodePath(value) {
    return btoa(Array.from(new TextEncoder().encode(value), (b) => String.fromCharCode(b)).join(''));
}
function itemFromRow(row) {
    const path = row.querySelector('input').dataset.path;
    return {
        path,
        source: decodePath(path),
        name: row.dataset.name,
        folder: row.dataset.kind === 'folder',
        preview: row.dataset.preview === 'true',
        writable: row.dataset.writable === 'true',
    };
}

function itemActions(item) {
    const { path, name, source, folder, preview, writable } = item;
    const download = () => downloadFile('/download/?path=' + encodeURIComponent(path));
    const view = () => openFileViewer(path, name);
    const groups = [
        [
            preview && ['Preview', 'eye', view],
            !folder && ['Download', 'download', download],
            preview && ['Search in file', 'search', () => showSearchModal(path, name)],
        ],
        [
            !folder && [
                'Copy link',
                'link',
                () =>
                    copyValue(
                        location.origin + '/raw/' + source.split('/').map(encodeURIComponent).join('/'),
                    ),
            ],
            !folder && ['Create temporary link', 'clock', () => shareItem(item)],
            !folder && writable && ['Create custom path', 'magic', () => customPath(item)],
        ],
        writable
            ? [
                  ['Rename', 'edit', () => changeLocation(item, 'Rename')],
                  ['Move to…', 'folder', () => changeLocation(item, 'Move')],
                  ['Copy to…', 'copy', () => changeLocation(item, 'Copy')],
              ]
            : [],
        [
            ['Properties', 'info-circle', () => inspectItem(item, 'info')],
            !folder && ['Calculate SHA-256', 'hash', () => inspectItem(item, 'hash')],
        ],
        writable ? [['Delete', 'trash', () => removeItem(item)]] : [],
    ];
    return { groups, download, open: preview ? view : download };
}

function openActions(row, pointer) {
    const trigger = row.querySelector('[data-action="more"]');
    trigger.focus({ preventScroll: true });
    const item = itemFromRow(row);
    menu.innerHTML =
        '<header><strong id="item-title"></strong><button title="Close" aria-label="Close"><i class="icon icon-times"></i></button></header>';
    byID('item-title').textContent = item.name;
    menu.querySelector('button').onclick = () => menu.close();
    for (const group of itemActions(item).groups) {
        const section = document.createElement('section');
        for (const [label, icon, run] of group.filter(Boolean)) {
            const button = document.createElement('button');
            button.innerHTML = '<i class="icon icon-' + icon + '"></i>';
            button.append(label);
            if (icon === 'trash') button.className = 'destructive';
            button.onclick = () => {
                menu.close();
                run();
            };
            section.append(button);
        }
        if (section.childElementCount) menu.append(section);
    }
    menu.showModal();
    menu.scrollTop = 0;
    const box = trigger.getBoundingClientRect();
    const x = pointer ? pointer.clientX : box.right - menu.offsetWidth;
    const y = pointer ? pointer.clientY : box.bottom;
    menu.style.left = Math.max(8, Math.min(x, innerWidth - menu.offsetWidth - 8)) + 'px';
    menu.style.top = Math.max(8, Math.min(y, innerHeight - menu.offsetHeight - 8)) + 'px';
    menu.querySelector('section button').focus();
}
menu.onkeydown = (event) => {
    if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return;
    event.preventDefault();
    const buttons = Array.from(menu.querySelectorAll('section button'));
    const next = buttons.indexOf(document.activeElement) + (event.key === 'ArrowDown' ? 1 : -1);
    buttons[
        event.key === 'Home'
            ? 0
            : event.key === 'End'
              ? buttons.length - 1
              : (next + buttons.length) % buttons.length
    ].focus();
};
window.addEventListener('resize', () => {
    if (menu.open) menu.close();
});
table.oncontextmenu = (event) => {
    const row = event.target.closest('tr[data-kind]');
    if (row) {
        event.preventDefault();
        openActions(row, event);
    }
};
table.onclick = (event) => {
    const button = event.target.closest('[data-action]');
    if (!button) return;
    const row = button.closest('tr');
    if (button.dataset.action === 'more') openActions(row);
    else itemActions(itemFromRow(row))[button.dataset.action]();
};
table.onchange = (event) => {
    if (event.target.matches('.file-select-checkbox')) onCheckboxChange(event.target);
};
table.onkeydown = (event) => {
    if (event.target.matches('th[tabindex]') && ['Enter', ' '].includes(event.key)) {
        event.preventDefault();
        event.target.click();
    }
};

for (const dialog of document.querySelectorAll('dialog')) {
    const heading = dialog.querySelector('h2,h3');
    if (heading) {
        heading.id = dialog.id + '-title';
        dialog.setAttribute('aria-labelledby', heading.id);
    }
    dialog.addEventListener('click', (event) => {
        if (event.target !== dialog || dialog.id === 'tokenRevealModal' || dialog.hasAttribute('aria-busy'))
            return;
        const r = dialog.getBoundingClientRect();
        if (
            event.clientX < r.left ||
            event.clientX > r.right ||
            event.clientY < r.top ||
            event.clientY > r.bottom
        )
            dialog.close();
    });
}

operation.oncancel = (event) => {
    if (operation.hasAttribute('aria-busy')) event.preventDefault();
};

// Only static markup goes into fields. File names, responses and paths use textContent/value.
function operationForm(title, description, fields, submit, run) {
    operation.removeAttribute('aria-busy');
    operation.innerHTML =
        '<h2 id="operation-title"></h2><p></p><form>' +
        fields +
        '<div role="alert"></div><footer><button type="button"></button><button class="primary"></button></footer></form>';
    byID('operation-title').textContent = title;
    operation.querySelector('p').textContent = description;
    const form = operation.querySelector('form');
    const [cancel, save] = form.querySelectorAll('footer button');
    cancel.textContent = submit ? 'Cancel' : 'Close';
    cancel.onclick = () => operation.close();
    save.textContent = submit;
    save.hidden = !submit;
    form.onsubmit = async (event) => {
        event.preventDefault();
        if (!run || save.disabled) return;
        const error = form.querySelector('[role=alert]');
        error.textContent = '';
        cancel.disabled = save.disabled = true;
        operation.setAttribute('aria-busy', 'true');
        try {
            await run(form);
        } catch (e) {
            error.textContent = e.message;
        } finally {
            cancel.disabled = save.disabled = false;
            if (form.isConnected) operation.removeAttribute('aria-busy');
        }
    };
    if (!operation.open) operation.showModal();
    else cancel.focus();
    return form;
}

async function copyValue(value, title = 'Copy link') {
    const activeForm = operation.open && operation.querySelector('form');
    try {
        await navigator.clipboard.writeText(value);
        if (activeForm && activeForm.isConnected) operation.close();
        showToast('Copied to clipboard');
    } catch {
        const form = operationForm(
            title,
            'Select and copy the text below.',
            '<textarea readonly aria-label="Value"></textarea>',
        );
        form.querySelector('textarea').value = value;
        form.querySelector('textarea').select();
    }
}
function showValue(title, description, value) {
    const form = operationForm(title, description, '<output></output>', 'Copy', () =>
        copyValue(value, title),
    );
    form.querySelector('output').textContent = value;
    form.querySelector('.primary').focus();
}
function confirmRemoval(message) {
    return new Promise((resolve) => {
        const form = operationForm('Delete', message, '', 'Delete', () => operation.close('delete'));
        operation.returnValue = '';
        form.querySelector('.primary').className = 'danger';
        form.querySelector('button').focus();
        operation.addEventListener('close', () => resolve(operation.returnValue === 'delete'), {
            once: true,
        });
    });
}
async function checkedFetch(url, options) {
    const response = await fetch(url, options);
    if (response.status >= 500) throw Error('Operation failed. Check permissions and try again.');
    if (!response.ok) throw Error((await response.text()).trim() || 'Operation failed');
    return response;
}
async function manageItem(item, action, options = {}) {
    const response = await checkedFetch('/api/v1/manage', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ action, path: item.path, ...options }),
    });
    return response.json();
}
async function inspectItem(item, action) {
    const form = operationForm(
        action === 'hash' ? 'SHA-256' : 'Properties',
        item.name,
        '<output>Loading…</output>',
    );
    const output = form.querySelector('output');
    try {
        const data = await manageItem(item, action);
        if (!form.isConnected || !operation.open) return;
        if (action === 'hash') showValue('SHA-256', item.name, data.sha256);
        else
            output.textContent =
                (data.folder ? 'Folder' : data.size.toLocaleString('en') + ' bytes') +
                '\nModified ' +
                new Date(data.modified).toLocaleString('en') +
                '\nLocation  /' +
                item.source;
    } catch (e) {
        output.textContent = e.message;
    }
}
function shareItem(item) {
    const form = operationForm(
        'Create temporary link',
        item.name,
        '<label>Expires in<select name="duration"><option value="30">30 minutes</option><option value="60">1 hour</option><option value="1440">1 day</option><option value="custom">Custom</option></select></label>' +
            '<label hidden>Minutes (1–10080)<input name="minutes" type="number" min="1" max="10080" value="30" required disabled></label>' +
            '<label>Maximum downloads<input name="limit" type="number" min="1" max="10000" value="1" required></label>' +
            '<small>Server authentication still applies. Restarting the server expires the link. The original file stays available.</small>',
        'Create link',
        async (form) => {
            const minutes = Number(form.minutes.disabled ? form.duration.value : form.minutes.value);
            const limit = Number(form.limit.value);
            const result = await manageItem(item, 'share', { minutes, limit });
            if (form.isConnected && operation.open)
                showValue(
                    'Temporary link',
                    item.name + ' · ' + minutes + ' min · Download limit ' + limit,
                    location.origin + result.url,
                );
        },
    );
    form.duration.onchange = () => {
        form.minutes.parentElement.hidden = form.minutes.disabled = form.duration.value !== 'custom';
    };
}
function customPath(item) {
    operationForm(
        'Create custom path',
        item.name,
        '<label>Custom path<input name="alias" required></label>',
        'Create',
        async (form) => {
            const customPath = form.alias.value.trim();
            await checkedFetch('/custom-path', {
                method: 'POST',
                headers: { Accept: 'application/json' },
                body: new URLSearchParams({ originalPath: item.source, customPath }),
            });
            if (form.isConnected && operation.open)
                showValue('Custom link', item.name, location.origin + '/' + customPath);
            refreshListing();
        },
    );
}
function forgetItem(item) {
    setSelectedFiles(
        getSelectedFiles().filter(
            (path) => path !== item.path && !(item.folder && decodePath(path).startsWith(item.source + '/')),
        ),
    );
}
async function removeItem(item) {
    if (
        !(await confirmRemoval(
            'Delete “' +
                item.name +
                '”' +
                (item.folder ? ' and all its contents' : '') +
                '? This cannot be undone.',
        ))
    )
        return;
    try {
        await checkedFetch('/delete/?path=' + encodeURIComponent(item.path));
        forgetItem(item);
        await refreshListing();
        showToast('Deleted ' + item.name);
    } catch (e) {
        showToast(e.message, 'error');
    }
}

function changeLocation(item, action) {
    const rename = action === 'Rename';
    const parent = item.source.slice(0, item.source.lastIndexOf('/') + 1);
    const picker = rename
        ? ''
        : '<label>Destination folder<select name="folder"></select></label>' +
          '<details><summary>Enter folder path manually</summary><label>Relative to Home<input name="manual" placeholder="Home"></label></details>';
    const form = operationForm(
        action,
        'From /' + item.source,
        picker + '<label>Name<input name="filename" required></label>',
        action,
        async (form) => {
            const name = form.filename.value;
            if (/[\\/]/.test(name) || name === '.' || name === '..')
                throw Error('Enter a single file or folder name.');
            const destination = rename
                ? parent + name
                : [form.manual.value.replace(/\/+$/, ''), name].filter(Boolean).join('/');
            if (destination === item.source) throw Error('Choose a different name or folder.');
            const copy = action === 'Copy';
            await manageItem(item, copy ? 'copy' : 'move', { destination: encodePath(destination) });
            if (!copy) forgetItem(item);
            if (form.isConnected) operation.close();
            await refreshListing();
            showToast(copy ? 'Copied' : rename ? 'Renamed' : 'Moved');
        },
    );
    form.filename.value = item.name;
    form.filename.focus();
    const dot = item.name.lastIndexOf('.');
    form.filename.setSelectionRange(0, !item.folder && dot > 0 ? dot : item.name.length);
    if (rename) return;

    // Browse one level at a time using the same lazy tree as the sidebar.
    let revision = 0;
    async function browse(path) {
        const current = ++revision;
        form.manual.value = path;
        const select = form.folder;
        select.replaceChildren(new Option('/' + path, path));
        if (path) select.add(new Option('Parent folder', path.split('/').slice(0, -1).join('/')));
        try {
            const response = await checkedFetch(
                '/api/v1/tree?depth=1&path=' + encodeURIComponent(encodePath(path)),
            );
            const node = await response.json();
            if (current !== revision) return;
            for (const child of node.children || []) {
                if (child.path !== item.path) select.add(new Option(child.name, decodePath(child.path)));
            }
        } catch {
            form.querySelector('[role=alert]').textContent = 'Unable to list folders. Enter a path manually.';
        }
    }
    form.folder.onchange = () => browse(form.folder.value);
    form.manual.oninput = () => {
        revision++;
        form.folder.replaceChildren(new Option('/' + form.manual.value, form.manual.value));
    };
    browse(parent.slice(0, -1));
}
