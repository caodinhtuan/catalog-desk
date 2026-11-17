import {mkdtemp, readFile, rm} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {spawn} from 'node:child_process';
import assert from 'node:assert/strict';
const profile = await mkdtemp(join(tmpdir(), 'catalog-bdd-chrome-'));
const chrome = spawn('/usr/bin/google-chrome', [
    '--no-first-run',
    '--no-default-browser-check',
    '--disable-search-engine-choice-screen',
    '--no-sandbox',
    '--disable-gpu',
    '--disable-dev-shm-usage',
    '--remote-debugging-port=0',
    `--user-data-dir=${profile}`,
    'about:blank',
], {stdio: ['ignore', 'ignore', 'pipe']});
let chromeError = '';
chrome.stderr.on('data', chunk => { chromeError += chunk.toString(); });
const pause = ms => new Promise(resolve => setTimeout(resolve, ms));

async function until(fn, deadline = Date.now() + 10000) {
    if (chrome.exitCode !== null) throw new Error(`Chrome exited with ${chrome.exitCode}: ${chromeError}`);
    try {
        const value = await fn();
        if (value) return value;
    } catch {
    }
    if (Date.now() >= deadline) throw new Error('Timed out waiting for visible Chrome scenario');
    await pause(50);
    return until(fn, deadline);
}

let socket;
try {
    const port = await until(async () => Number((await readFile(join(profile, 'DevToolsActivePort'), 'utf8')).split('\n')[0]));
    const debuggerURL = await until(async () => {
        const targets = await (await fetch(`http://127.0.0.1:${port}/json`)).json();
        return targets.find(target => target.type === 'page')?.webSocketDebuggerUrl;
    });
    socket = new WebSocket(debuggerURL);
    await new Promise((resolve, reject) => {
        socket.addEventListener('open', resolve, {once: true});
        socket.addEventListener('error', reject, {once: true});
    });

    let nextID = 0;
    const pending = new Map();
    socket.addEventListener('message', event => {
        const response = JSON.parse(event.data);
        if (!response.id) return;
        const request = pending.get(response.id);
        pending.delete(response.id);
        response.error ? request.reject(new Error(JSON.stringify(response.error))) : request.resolve(response.result);
    });
    const call = (method, params = {}) => new Promise((resolve, reject) => {
        const id = ++nextID;
        pending.set(id, {resolve, reject});
        socket.send(JSON.stringify({id, method, params}));
    });
    const evaluate = async expression => {
        const result = await call('Runtime.evaluate', {expression, returnByValue: true, awaitPromise: true});
        if (result.exceptionDetails) throw new Error(JSON.stringify(result.exceptionDetails));
        return result.result.value;
    };

    await call('Page.enable');
    await call('Runtime.enable');
    await call('Page.bringToFront');
    await call('Page.navigate', {url: `${process.env.BDD_BASE}/login`});
    await until(() => evaluate(`document.readyState === 'complete' && !!document.querySelector('#email') && !!document.querySelector('#password') && !!document.querySelector('#email').closest('.field').querySelector('.control-wrap')`));
    await evaluate(`{
        const form = document.querySelector('#email').form;
        form.noValidate = true;
        document.querySelector('#email').value = '';
        document.querySelector('#password').value = 'secret';
        form.requestSubmit();
    }`);
    await until(() => evaluate(`document.querySelector('#error-email')?.textContent.trim() === 'This field is required.'`));
    const message = await evaluate(`document.querySelector('#error-email').textContent.trim()`);
    assert.equal(message, 'This field is required.', 'login field validation is visible');
    console.log('Visible Chrome scenario passed: required email validation is shown.');

    await call('Network.enable');
    const cookie = await call('Network.setCookie', {
        name: 'catalog_session', value: process.env.BDD_SESSION, url: process.env.BDD_BASE,
        path: '/', httpOnly: true, sameSite: 'Strict',
    });
    assert.equal(cookie.success, true, 'manager session cookie is installed');
    const screens = [
        ['/', 'Recent orders'],
        ['/products', 'All Products'],
        ['/products/new', 'Record Information'],
        [`/products/${process.env.BDD_PRODUCT_ID}`, 'Coffee beans'],
        ['/categories', 'All Categories'],
        ['/categories/new', 'Record Information'],
        ['/brands', 'All Brands'],
        ['/brands/new', 'Record Information'],
        ['/tags', 'All Tags'],
        ['/tags/new', 'Record Information'],
        ['/customers', 'All Customers'],
        ['/customers/new', 'Record Information'],
        ['/customer_addresses', 'All Customer addresses'],
        ['/customer_addresses/new', 'Record Information'],
        ['/warehouses', 'All Warehouses'],
        ['/warehouses/new', 'Record Information'],
        ['/orders', 'All orders'],
        ['/orders/new', 'Create draft order'],
    ];
    const showScreen = async ([path, expected]) => {
        await call('Page.navigate', {url: `${process.env.BDD_BASE}${path}`});
        try {
            await until(() => evaluate(`document.readyState === 'complete' && document.body.innerText.includes(${JSON.stringify(expected)})`));
        } catch (error) {
            const state = await evaluate(`JSON.stringify({url:location.href, title:document.title, body:document.body.innerText.slice(0,400)})`);
            throw new Error(`screen ${path} did not show ${JSON.stringify(expected)}: ${state}; ${error.message}`);
        }
        console.log(`Visible Chrome screen passed: ${path}`);
        await pause(700);
    };
    await screens.reduce((sequence, screen) => sequence.then(() => showScreen(screen)), Promise.resolve());
    await pause(1500);
    console.log(`Visible Chrome walkthrough passed: ${screens.length} business screens.`);
} finally {
    socket?.close();
    chrome.kill('SIGTERM');
    await new Promise(resolve => chrome.once('exit', resolve));
    await pause(250);
    await rm(profile, {recursive: true, force: true, maxRetries: 5, retryDelay: 100});
}
