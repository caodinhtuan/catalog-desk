import {execFileSync, spawn} from 'node:child_process';
import {readFile, writeFile} from 'node:fs/promises';
import assert from 'node:assert/strict';
import {join} from 'node:path';

const base = process.env.INVOICE_BASE;
const ids = JSON.parse(process.env.INVOICE_IDS);
const artifacts = process.env.INVOICE_ARTIFACT_DIR;
const profile = process.env.INVOICE_PROFILE;
const chrome = spawn('/usr/bin/google-chrome',
    ['--headless=new',
        '--no-sandbox',
        '--disable-gpu',
        '--disable-dev-shm-usage',
        '--remote-debugging-port=0',
        `--user-data-dir=${profile}`,
        'about:blank'
    ], {stdio: 'ignore'});
const pause = ms => new Promise(resolve => setTimeout(resolve, ms));

// All scenarios share one browser tab and must finish before the next navigation.
function runInOrder(items, run) {
    return items.reduce((previous, item) => previous.then(() => run(item)), Promise.resolve());
}

async function until(fn, deadline = Date.now() + 15000) {
    if (Date.now() >= deadline) throw new Error('Browser condition timed out');
    const result = await fn().catch(() => false);
    if (result) return result;
    await pause(30);
    return until(fn, deadline);
}

let ws;
try {
    const port = await until(async () => Number((await readFile(join(profile, 'DevToolsActivePort'), 'utf8')).split('\n')[0]));
    const targets = await (await fetch(`http://127.0.0.1:${port}/json`)).json();
    ws = new WebSocket(targets.find(target => target.type === 'page').webSocketDebuggerUrl);
    await new Promise(resolve => ws.addEventListener('open', resolve, {once: true}));
    let serial = 0;
    const pending = new Map();
    const exceptions = [];
    ws.addEventListener('message', event => {
        const response = JSON.parse(event.data);
        if (response.method === 'Runtime.exceptionThrown') exceptions.push(response.params.exceptionDetails);
        if (!response.id) return;
        const request = pending.get(response.id);
        pending.delete(response.id);
        clearTimeout(request.timeout);
        response.error ? request.reject(new Error(JSON.stringify(response.error))) : request.resolve(response.result);
    });
    const call = (method, params = {}) => new Promise((resolve, reject) => {
        const id = ++serial;
        const timeout = setTimeout(() => {
            pending.delete(id);
            reject(new Error(`CDP timeout: ${method}`));
        }, 20000);
        pending.set(id, {resolve, reject, timeout});
        ws.send(JSON.stringify({id, method, params}));
    });
    const js = async expression => {
        const result = await call('Runtime.evaluate', {expression, returnByValue: true, awaitPromise: true});
        if (result.exceptionDetails) throw new Error(JSON.stringify(result.exceptionDetails));
        return result.result.value;
    };
    await call('Network.enable');
    await call('Page.enable');
    await call('Page.bringToFront');
    await call('Emulation.setFocusEmulationEnabled', {enabled: true});
    await call('Runtime.enable');
    await runInOrder([['catalog_session', process.env.INVOICE_SESSION], ['catalog_csrf', process.env.INVOICE_CSRF]], async ([name, value]) => {
        await call('Network.setCookie', {name, value, url: base});
    });

    async function navigate(path, ready) {
        await call('Page.navigate', {url: base + path});
        await until(() => js(`location.pathname===${JSON.stringify(path.split('?')[0])} && document.readyState==='complete' && (${ready})`));
    }

    async function screenshot(name) {
        const result = await call('Page.captureScreenshot', {format: 'png'});
        await writeFile(join(artifacts, name + '.png'), Buffer.from(result.data, 'base64'));
    }

    // List: both themes and viewports; scroll the body under an opaque sticky header.
    await runInOrder([1440, 390], async (width) => {
        await call('Emulation.setDeviceMetricsOverride', {
            width,
            height: 960,
            deviceScaleFactor: 1,
            mobile: width < 500
        });
        await runInOrder(['light', 'dark'], async (theme) => {
            await navigate('/orders?page_size=50', `document.querySelectorAll('.orders-table tbody tr[data-order-status]').length===22`);
            await js(`document.documentElement.dataset.theme=${JSON.stringify(theme)}`);
            const colors = await js(`['draft','confirmed','cancelled'].map(status => getComputedStyle(document.querySelector('[data-order-status="'+status+'"]')).backgroundColor)`);
            assert.equal(new Set(colors).size, 3, 'distinct status row colors');
            assert.ok(await js(`document.documentElement.scrollWidth<=innerWidth`), 'list fits viewport');
            await js(`document.querySelector('.table-container').scrollTop=180`);
            await pause(120);
            const header = await js(`(() => {
                const table=document.querySelector('.orders-table'), head=table.tHead, region=table.closest('.table-container');
                const box=head.getBoundingClientRect(), container=region.getBoundingClientRect();
                const hit=document.elementFromPoint(container.left+24,box.top+12);
                return {top:box.top,containerTop:container.top,inside:head.contains(hit),bg:getComputedStyle(head).backgroundColor,collapse:getComputedStyle(table).borderCollapse,scroll:region.scrollTop};
            })()`);
            assert.ok(header.scroll > 0, 'list actually scrolled');
            assert.ok(Math.abs(header.top - header.containerTop) < 2, 'header stays pinned');
            assert.ok(header.inside, 'header paints above rows');
            assert.notEqual(header.bg, 'rgba(0, 0, 0, 0)', 'opaque header background');
            assert.equal(header.collapse, 'separate', 'no collapsed-border paint bleed');
            await screenshot(`orders-${width}-${theme}-scrolled`);
            console.log(JSON.stringify({list: true, width, theme, stickyHeader: header}));
        });
    });
    // Native document transition from a filtered/sorted second page and browser Back.
    await call('Emulation.setDeviceMetricsOverride', {width: 1440, height: 960, deviceScaleFactor: 1, mobile: false});
    const listPath = '/orders?status=draft&page=2&page_size=10&sort=id&direction=desc';
    await navigate(listPath, `!!document.querySelector('.orders-table a[data-native-navigation]')`);
    const invoicePath = await js(`document.querySelector('.orders-table a[data-native-navigation]').getAttribute('href')`);
    await js(`window.adminDocumentMarker=true;document.querySelector('.orders-table a[data-native-navigation]').click()`);
    await until(() => js(`location.pathname===${JSON.stringify(invoicePath)} && !!document.querySelector('[data-print-invoice]:not([hidden])')`));
    assert.equal(await js(`typeof window.adminDocumentMarker`), 'undefined', 'invoice bypasses SPA');
    assert.equal(await js(`!!document.querySelector('.app-shell')`), false);
    await js('history.back()');
    await until(() => js(`location.pathname==='/orders' && location.search===${JSON.stringify(listPath.slice('/orders'.length))} && !!document.querySelector('.orders-table')`));
    await navigate(`/orders/${ids.draft}`, `!!document.querySelector('a[href$="/invoice"]')`);
    assert.equal(await js(`document.querySelector('a[href$="/invoice"]').getAttribute('href')`), `/orders/${ids.draft}/invoice`);
    // Verify the button delegates once to print, with no status write or auto printing.
    await navigate(`/orders/${ids.draft}/invoice`, `!!document.querySelector('[data-print-invoice]:not([hidden])')`);
    await js(`window.printCalls=0;window.print=()=>{window.printCalls++};document.querySelector('[data-print-invoice]').focus();`);
    assert.ok(await js(`document.activeElement===document.querySelector('[data-print-invoice]')`), 'print button accepts focus');
    await call('Input.dispatchKeyEvent', {
        type: 'keyDown',
        key: 'Enter',
        code: 'Enter',
        windowsVirtualKeyCode: 13,
        text: '\r'
    });
    await call('Input.dispatchKeyEvent', {type: 'keyUp', key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13});
    assert.equal(await js('window.printCalls'), 1, 'keyboard print handler fires once');
    // Real Chromium print pipeline, background graphics disabled like a paper printer.
    await runInOrder(['draft', 'confirmed', 'cancelled', 'empty', 'many', 'large'], async (kind) => {
        await navigate(`/orders/${ids[kind]}/invoice`, `!!document.querySelector('[data-print-invoice]:not([hidden])')`);
        const count = await js(`document.querySelector('.invoice-table tbody').rows.length`);
        if (kind === 'many') assert.equal(count, 61);
        if (kind === 'empty') assert.ok(await js(`document.body.textContent.includes('This order has no items.')`));
        if (kind === 'large') assert.ok(await js(`document.querySelector('.invoice-summary').textContent.includes('9,223,372,036,854,775,807')`));
        await screenshot(`invoice-${kind}`);
        const pdf = await call('Page.printToPDF', {
            preferCSSPageSize: true,
            printBackground: false,
            displayHeaderFooter: false
        });
        const file = join(artifacts, `invoice-${kind}.pdf`);
        await writeFile(file, Buffer.from(pdf.data, 'base64'));
        const info = execFileSync('/usr/bin/pdfinfo', [file], {encoding: 'utf8'});
        const pages = Number(info.match(/Pages:\s+(\d+)/)[1]);
        assert.match(info, /Page size:.*\(A4\)/);
        const dimensions = info.match(/Page size:\s+([\d.]+) x ([\d.]+)/).slice(1).map(Number);
        assert.ok(Math.abs(dimensions[0] - 595.28) < 1 && Math.abs(dimensions[1] - 841.89) < 1, 'A4 dimensions');
        const text = execFileSync('/usr/bin/pdftotext', ['-layout', file, '-'], {encoding: 'utf8'});
        assert.ok(text.includes(`ORD-${ids[kind]}`), 'PDF order reference');
        assert.ok(!text.includes('Back to order') && !text.includes('Print / Save PDF'), 'toolbar absent from PDF');
        if (kind === 'draft') assert.ok(text.includes('DRAFT'));
        if (kind === 'cancelled') assert.ok(text.includes('CANCELLED'));
        if (kind === 'many') {
            assert.ok(pages > 1);
            assert.ok(text.includes('INVOICE-060'), 'last item retained');
            assert.ok(text.includes('258,000'), 'multi-page total retained');
            assert.ok((text.match(/SKU/g) || []).length >= pages - 1, 'table header repeats');
            assert.ok(text.includes('Cà phê tiếng Việt'), 'Vietnamese font/text retained');
        } else assert.equal(pages, 1, 'short invoice fits one A4 page');
        if (kind === 'large') assert.ok(text.includes('9,223,372,036,854,775,807'), 'large PDF amount retained');
        await writeFile(join(artifacts, `invoice-${kind}.txt`), text);
        console.log(JSON.stringify({pdf: kind, pages, a4: true, items: count}));
    });
    await js(`fetch('/preferences',{method:'POST',body:new URLSearchParams({csrf:${JSON.stringify(process.env.INVOICE_CSRF)},locale:'vi',theme:'dark',return_to:'/orders'})}).then(response=>{if(!response.ok)throw new Error('Preferences failed')})`);
    await navigate(`/orders/${ids.draft}/invoice`, `!!document.querySelector('[data-print-invoice]:not([hidden])')`);
    assert.equal(await js(`document.documentElement.lang`), 'vi');
    assert.equal(await js(`document.documentElement.dataset.theme`), 'light');
    assert.ok(await js(`document.querySelector('.invoice-summary').textContent.includes('240.000')`));
    const viPDF = await call('Page.printToPDF', {
        preferCSSPageSize: true,
        printBackground: false,
        displayHeaderFooter: false
    });
    await writeFile(join(artifacts, 'invoice-vi.pdf'), Buffer.from(viPDF.data, 'base64'));
    assert.ok(execFileSync('/usr/bin/pdftotext', [join(artifacts, 'invoice-vi.pdf'), '-'], {encoding: 'utf8'}).includes('BẢN NHÁP'));
    // Mobile invoice remains readable when the account prefers dark mode; document stays light.
    await call('Emulation.setDeviceMetricsOverride', {width: 390, height: 844, deviceScaleFactor: 1, mobile: true});
    await navigate(`/orders/${ids.many}/invoice`, `!!document.querySelector('[data-print-invoice]:not([hidden])')`);
    assert.ok(await js(`document.documentElement.scrollWidth<=innerWidth`), 'invoice scroll is contained');
    await screenshot('invoice-mobile');
    // Audit rendered buttons, including shared controls and JS-generated password toggles.
    await call('Emulation.setDeviceMetricsOverride', {width: 1440, height: 960, deviceScaleFactor: 1, mobile: false});
    await runInOrder(['/orders', `/orders/${ids.draft}`, '/orders/new', '/products', '/products/new', '/customers/new', '/inventory', '/users', '/users/new', '/roles/new', '/permissions', '/permissions/new', '/settings', '/authorization', '/profile'], async (path) => {
        await navigate(path, `!!document.querySelector('main h1')`);
        const missing = await js(`[...document.querySelectorAll('button, a.btn, summary.btn')].filter(button=>!button.querySelector('svg')).map(button=>button.textContent.trim())`);
        assert.deepEqual(missing, [], `all action buttons have semantic icons: ${path}`);
    });
    await js(`document.querySelector('input[type="password"]')?.dispatchEvent(new Event('input',{bubbles:true}))`);
    // Simulate a failed request: busy and restored submit buttons retain their SVG.
    const originalLabel = await js(`document.querySelector('form[action="/profile"] button[type="submit"], form[action="/profile"] button:not([type])').textContent.trim()`);
    await js(`window.savedFetch=window.fetch;window.fetch=()=>new Promise((_,reject)=>{window.rejectButtonRequest=reject});
        {const form=document.querySelector('form[action="/profile"]');form.requestSubmit(form.querySelector('button[type="submit"], button:not([type])'));}`);
    await until(() => js(`!!window.rejectButtonRequest && !!document.querySelector('form[action="/profile"] button[aria-busy="true"] svg')`));
    await js(`window.rejectButtonRequest(new Error('Expected button recovery test'));window.fetch=window.savedFetch`);
    await until(() => js(`!document.querySelector('form[action="/profile"] button[aria-busy="true"]')`));
    assert.equal(await js(`document.querySelector('form[action="/profile"] button[type="submit"], form[action="/profile"] button:not([type])').textContent.trim()`), originalLabel);
    assert.ok(await js(`!!document.querySelector('form[action="/profile"] button[type="submit"] svg, form[action="/profile"] button:not([type]) svg')`));
    await call('Network.deleteCookies', {name: 'catalog_session', url: base});
    await runInOrder(['/login', '/register'], async (path) => {
        await navigate(path, `!!document.querySelector('form')`);
        assert.deepEqual(await js(`[...document.querySelectorAll('button, a.btn, summary.btn')].filter(button=>!button.querySelector('svg')).map(button=>button.textContent.trim())`), [], `auth button icons: ${path}`);
    });
    assert.deepEqual(exceptions, [], 'no uncaught browser errors');
    console.log(JSON.stringify({
        nativeNavigationAndBack: true,
        keyboardPrint: true,
        mobilePreview: true,
        allButtonIcons: true,
        busyButtonRecovery: true,
        artifacts
    }));
} finally {
    if (ws) ws.close();
    const exited = new Promise(resolve => chrome.once('exit', resolve));
    chrome.kill('SIGTERM');
    await exited;
}
