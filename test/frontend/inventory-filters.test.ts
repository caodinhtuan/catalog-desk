import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {transform} from 'esbuild';
import vm from 'node:vm';

const source = (await transform(
    await readFile(
        new URL('../../frontend/src/components/inventory-filters.ts', import.meta.url), 'utf8'), {
        loader: 'ts', format: 'iife', globalName: 'Inventory'
    })).code;

class Select {
    value = '';
    options = [{value: '7'}, {value: '9'}];
    _autocompleteInput = {value: ''};
    selectedOptions = [{textContent: 'Selected option', cloneNode: () => ({value: this.value})}];
    add(option: {value: string}) {this.options.push(option);}
    name: string;

    constructor(name: string) {
        this.name = name;
    }
}

class Form extends EventTarget {
    action = 'http://localhost/inventory';
    controls = new Map(['warehouse_id', 'product_id'].map(name => [name, new Select(name)]));
    elements = {namedItem: (name: string) => this.controls.get(name)!};
    extra = {delta: '-5', key: 'unchanged-retry-key'};
    error = {hidden: true};
    clear = new EventTarget();

    querySelector(selector: string) {
        return selector.includes('error') ? this.error : this.clear;
    }
}

function fixture() {
    const filters = new Form(), adjust = new Form();
    const results = Object.assign(new EventTarget(), {
        hidden: false, innerHTML: 'initial', setAttribute() {
        }, removeAttribute() {
        }
    });
    const loading = {hidden: true};
    const requests: Array<{ url: URL; signal: AbortSignal; finish: (value: unknown) => void }> = [];
    let location = '';
    const context = vm.createContext({
        require: (name: string) => {
            assert.equal(name, './autocomplete.ts');
            return {initializeAutocomplete: (signal: AbortSignal) => {
                assert.equal(signal.aborted, false);
            }};
        },
        URL, AbortController, HTMLSelectElement: Select,
        location: {
            href: 'http://localhost/inventory?page=5&page_size=50', assign() {
            }
        },
        history: {
            state: {}, replaceState(_state: unknown, _unused: string, url: string) {
                location = url;
            }
        },
        document: {
            querySelector(selector: string) {
                if (selector.includes('filter-loading')) return loading;
                if (selector.includes('inventory-adjust')) return adjust;
                if (selector.includes('inventory-results')) return results;
                return filters;
            }
        },
        DOMParser: class {
            parseFromString(html: string) {
                return {querySelector: () => ({innerHTML: html})};
            }
        },
        fetch: (url: URL, options: { signal: AbortSignal }) =>
            new Promise(resolve => requests.push({
                url,
                signal: options.signal,
                finish: resolve
            }))
    });
    vm.runInContext(source, context);
    const controller = new AbortController();
    context.Inventory.initializeInventoryFilters(controller.signal);
    const submit = () => filters.dispatchEvent(new Event('submit', {cancelable: true}));
    const complete = async (index: number, html: string, ok = true) => {
        requests[index].finish({ok, redirected: false, text: async () => html});
        await new Promise(resolve => setImmediate(resolve));
    };
    return {filters, adjust, results, loading, requests, controller, submit, complete, location: () => location};
}

test('inventory filters synchronize selectors and preserve adjustment draft and key', async () => {
    const f = fixture();
    f.filters.elements.namedItem('warehouse_id').value = '7';
    f.filters.elements.namedItem('product_id').value = '9';
    f.submit();
    assert.equal(f.adjust.elements.namedItem('warehouse_id').value, '7');
    assert.equal(f.adjust.elements.namedItem('product_id')._autocompleteInput.value, 'Selected option');
    assert.deepEqual(f.adjust.extra, {delta: '-5', key: 'unchanged-retry-key'});
    assert.equal(f.requests[0].url.searchParams.get('product_id'), '9');
    assert.equal(f.requests[0].url.searchParams.get('page_size'), '50');
    assert.equal(f.requests[0].url.searchParams.has('page'), false);
    await f.complete(0, 'scoped rows');
    assert.equal(f.results.innerHTML, 'scoped rows');
    assert.equal(f.results.hidden, false);
    assert.match(f.location(), /warehouse_id=7&product_id=9/);
    f.controller.abort();
});

test('inventory stale responses are ignored, failures hide old stock, SPA cleanup aborts requests', async () => {
    const f = fixture();
    f.submit();
    f.filters.elements.namedItem('warehouse_id').value = '2';
    f.submit();
    assert.equal(f.requests[0].signal.aborted, true);
    await f.complete(1, 'latest rows');
    await f.complete(0, 'stale rows');
    assert.equal(f.results.innerHTML, 'latest rows');
    f.submit();
    await f.complete(2, '', false);
    assert.equal(f.results.hidden, true);
    assert.equal(f.filters.error.hidden, false);
    f.submit();
    f.controller.abort();
    assert.equal(f.requests[3].signal.aborted, true);
});
