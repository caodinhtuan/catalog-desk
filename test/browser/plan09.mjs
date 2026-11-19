import {spawn} from 'node:child_process';
import {readFile} from 'node:fs/promises';
import assert from 'node:assert/strict';

const profile = process.env.PLAN09_CHROME_PROFILE;
const chrome = spawn('/usr/bin/google-chrome', ['--headless=new', '--no-sandbox', '--disable-gpu', '--disable-dev-shm-usage', '--remote-debugging-port=0', `--user-data-dir=${profile}`, 'about:blank'], {
    stdio: 'ignore',
    env: {...process.env, PATH: '/usr/bin:/bin'},
});
const pause = ms => new Promise(r => setTimeout(r, ms));

async function until(fn) {
    const deadline = Date.now() + 10000;
    while (Date.now() < deadline) {
        try {
            const value = await fn();
            if (value) return value;
        } catch {
        }
        await pause(30);
    }
    throw new Error('Condition timed out');
}

let ws;
try {
    const port = await until(async () => Number((await readFile(`${profile}/DevToolsActivePort`, 'utf8')).split('\n')[0]));
    const targets = await (await fetch(`http://127.0.0.1:${port}/json`)).json();
    ws = new WebSocket(targets.find(t => t.type === 'page').webSocketDebuggerUrl);
    await new Promise(r => ws.addEventListener('open', r, {once: true}));
    let id = 0;
    const pending = new Map();
    ws.addEventListener('message', e => {
        const r = JSON.parse(e.data);
        if (!r.id) return;
        const p = pending.get(r.id);
        pending.delete(r.id);
        r.error ? p.reject(new Error(JSON.stringify(r.error))) : p.resolve(r.result);
    });
    const call = (method, params = {}) => new Promise((resolve, reject) => {
        const n = ++id;
        pending.set(n, {resolve, reject});
        ws.send(JSON.stringify({id: n, method, params}));
    });
    const js = async expression => {
        const r = await call('Runtime.evaluate', {expression, returnByValue: true, awaitPromise: true});
        if (r.exceptionDetails) throw new Error(JSON.stringify(r.exceptionDetails));
        return r.result.value;
    };
    const base = process.env.PLAN09_BASE;
    await call('Network.enable');
    await call('Page.enable');
    await call('Page.bringToFront');
    for (const [name, value] of [['catalog_session', process.env.PLAN09_SESSION], ['catalog_csrf', process.env.PLAN09_CSRF], ['catalog_locale', 'en']]) await call('Network.setCookie', {
        name,
        value,
        url: base
    });
    for (const [width, height] of [[1440, 1000], [390, 844]]) {
        await call('Emulation.setDeviceMetricsOverride', {width, height, deviceScaleFactor: 1, mobile: width < 500});
        await call('Page.navigate', {url: base + '/inventory?page_size=50'});
        await until(() => js(`document.querySelector('[data-inventory-results] tbody')?.rows.length===50 && !!document.querySelector('#product_id-search')`));
        await js(`window.plan09Marker=123;document.querySelector('[data-inventory-results] a[href*="page=2"]').click()`);
        await until(() => js(`location.search.includes('page=2') && document.querySelector('[data-inventory-results] tbody')?.rows.length===50 && !document.body.hasAttribute('aria-busy')`));
        assert.equal(await js('window.plan09Marker'), 123, 'Next uses SPA');
        await js(`history.back()`);
        await until(() => js(`!location.search.includes('page=2') && !document.body.hasAttribute('aria-busy')`));
        await js(`history.forward()`);
        await until(() => js(`location.search.includes('page=2') && !document.body.hasAttribute('aria-busy')`));
        await js(`document.querySelector('[data-inventory-results] a[href*="page=1"]').click()`);
        await until(() => js(`location.search.includes('page=1') && !document.body.hasAttribute('aria-busy')`));
        await js(`const input=document.querySelector('[data-inventory-adjust] [name=delta]');input.value='-5';const product=document.querySelector('#inventory-filter-product');product.value=product.options[1].value;product.dispatchEvent(new Event('change',{bubbles:true}));`);
        await until(() => js(`location.search.includes('product_id=') && document.querySelector('[data-inventory-results] tbody')?.rows.length===1 && !document.querySelector('[data-inventory-results]').hidden`));
        assert.equal(await js(`new URL(location.href).searchParams.has('page')`), false);
        assert.equal(await js(`new URL(location.href).searchParams.get('page_size')`), '50');
        assert.equal(await js(`document.querySelector('[name=delta]').value`), '-5');
        assert.ok(await js(`document.documentElement.scrollWidth<=innerWidth`), 'no horizontal page overflow');
        console.log(JSON.stringify({
            phase: '09B',
            viewport: [width, height],
            rowsPerPage: 50,
            spaNextPrevious: true,
            backForward: true,
            filterReset: true,
            draftPreserved: true
        }));
        // Search/select an inventory product beyond the initial 20 options.
        await js(`{const size=document.querySelector('[data-inventory-results] [data-page-size]');size.value='20';size.dispatchEvent(new Event('change',{bubbles:true}));}`);
        await until(() => js(`new URL(location.href).searchParams.get('page_size')==='20' && !document.body.hasAttribute('aria-busy')`));
        const type = async (selector, value) => js(`{const i=document.querySelector(${JSON.stringify(selector)});i.focus();i.value=${JSON.stringify(value)};i.dispatchEvent(new Event('input',{bubbles:true}));}`);
        const chooseText = async (text) => {
            await until(() => js(`[...document.querySelectorAll('[role="option"]')].some(b=>b.textContent.includes(${JSON.stringify(text)}))`));
            await js(`[...document.querySelectorAll('[role="option"]')].find(b=>b.textContent.includes(${JSON.stringify(text)})).click()`);
        };
        await type('#inventory-filter-product-search', '');
        await until(() => js(`document.querySelectorAll('#inventory-filter-product-options [role=option]').length===21`));
        const firstPage = await js(`document.querySelector('#inventory-filter-product-options').textContent`);
        await call('Input.dispatchKeyEvent', {
            type: 'rawKeyDown',
            key: 'PageDown',
            code: 'PageDown',
            windowsVirtualKeyCode: 34
        });
        await until(async () => {
            const now = await js(`document.querySelector('#inventory-filter-product-options').textContent`);
            return now !== firstPage && !now.includes('Loading');
        });
        await type('#inventory-filter-product-search', 'PAGE-0237');
        await chooseText('PAGE-0237');
        await until(() => js(`document.querySelector('[data-inventory-results]').textContent.includes('PAGE-0237') && !document.querySelector('[data-inventory-results]').hidden`));
        assert.equal(await js(`document.querySelector('#product_id').value===document.querySelector('#inventory-filter-product').value`), true);
        assert.ok(await js(`document.querySelectorAll('select[data-lookup-url] option').length<=50`));
        await call('Page.navigate', {url: base + '/orders/new'});
        await until(() => js(`!!document.querySelector('#customer_id-search')`));
        await type('#customer_id-search', 'Browser customer 060');
        await until(() => js(`[...document.querySelectorAll('[role="option"]')].some(b=>b.textContent.includes('Browser customer 060'))`));

        await call('Input.dispatchKeyEvent', {
            type: 'rawKeyDown',
            key: 'ArrowDown',
            code: 'ArrowDown',
            windowsVirtualKeyCode: 40,
            nativeVirtualKeyCode: 40
        });

        await call('Input.dispatchKeyEvent', {type: 'keyDown', key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13});
        await until(() => js(`!!document.querySelector('#customer_id').value`));
        await type('#address_id-search', 'Browser address 060');
        await chooseText('Browser address 060');
        await type('#customer_id-search', 'Browser customer 059');
        await chooseText('Browser customer 059');
        assert.equal(await js(`document.querySelector('#address_id').value`), '');
        await type('#address_id-search', '');
        await chooseText('Add a new address');
        assert.equal(await js(`document.querySelector('[data-new-address]').disabled`), false);
        const orderURL = await js(`(async()=>{const form=document.querySelector('[data-order-address]');const data=new URLSearchParams(new FormData(form));data.set('warehouse_id',document.querySelector('#warehouse_id').options[1].value);for(const [k,v] of Object.entries({recipient_name:'Browser recipient',phone:'123',address_line:'Browser new street',city:'HCM'}))data.set(k,v);const r=await fetch('/orders',{method:'POST',body:data});if(!r.ok)throw Error('Order create failed');return r.url;})()`);
        await call('Page.navigate', {url: orderURL});
        await until(() => js(`!!document.querySelector('#product_id-search')`));
        await type('#product_id-search', 'PAGE-0237');
        await chooseText('PAGE-0237');
        assert.ok(await js(`!!document.querySelector('#product_id').value`));
        await call('Page.navigate', {url: base + '/products/new'});
        await until(() => js(`!!document.querySelector('#category_id-search')`));
        await type('#category_id-search', 'Browser category 060');
        await chooseText('Browser category 060');
        await type('#tag-search', 'Browser tag 060');
        await until(() => js(`[...document.querySelectorAll('[data-tag-option]')].some(b=>b.textContent.includes('Browser tag 060'))`));
        await js(`[...document.querySelectorAll('[data-tag-option]')].find(b=>b.textContent.includes('Browser tag 060')).querySelector('input').click()`);
        assert.equal(await js(`document.querySelectorAll('[name="tags"]:checked').length`), 1);
        await type('#tag-search', 'Browser tag 001');
        await until(() => js(`[...document.querySelectorAll('[data-tag-option]')].some(b=>b.textContent.includes('Browser tag 001'))`));
        assert.equal(await js(`document.querySelectorAll('[name="tags"]:checked').length`), 1);
        console.log(JSON.stringify({
            phase: '09C',
            viewport: [width, height],
            inventoryBeyondFirstPage: true,
            orderCustomerKeyboard: true,
            addressReset: true,
            newAddress: true,
            catalogReference: true,
            tagsPreserved: true
        }));
    }
} finally {
    ws?.close();
    chrome.kill('SIGTERM');
    await new Promise(r => chrome.once('exit', r));
}
