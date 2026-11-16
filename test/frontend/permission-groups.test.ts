import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {transform} from 'esbuild';
import vm from 'node:vm';

const source = (await transform(
    await readFile(new URL('../../frontend/src/components/permission-groups.ts', import.meta.url), 'utf8'),
    {
        loader: 'ts',
        format: 'iife',
        globalName: 'Permissions'
    }
)).code;

class Checkbox extends EventTarget {
    checked = false;
    disabled = false;
    indeterminate = false;
}

function group(locked = false) {
    const toggle = new Checkbox();
    const count = {textContent: ''};
    const items = [new Checkbox(), new Checkbox(), new Checkbox()];
    if (locked) {
        items[0].checked = true;
        items[0].disabled = true;
    }
    return {
        toggle, count, items,
        querySelector: (selector: string) => selector.includes('select-all') ? toggle : count,
        querySelectorAll: () => items
    };
}

test('permission groups check all, partial selection, locked grants and SPA cleanup', () => {
    const products = group(true), orders = group();
    const context = vm.createContext({document: {querySelectorAll: () => [products, orders]}});
    vm.runInContext(source, context);
    const controller = new AbortController();
    context.Permissions.initializePermissionGroups(controller.signal);
    assert.equal(products.toggle.indeterminate, true);
    assert.equal(products.count.textContent, '1 / 3');
    products.toggle.checked = true;
    products.toggle.dispatchEvent(new Event('change'));
    assert.equal(products.items.every(input => input.checked), true);
    assert.equal(products.count.textContent, '3 / 3');
    assert.equal(orders.items.some(input => input.checked), false);
    products.toggle.checked = false;
    products.toggle.dispatchEvent(new Event('change'));
    assert.deepEqual(products.items.map(input => input.checked), [true, false, false]);
    assert.equal(products.toggle.indeterminate, true);
    orders.items[0].checked = true;
    orders.items[0].dispatchEvent(new Event('change'));
    assert.equal(orders.toggle.indeterminate, true);
    assert.equal(orders.count.textContent, '1 / 3');
    controller.abort();
    orders.toggle.checked = true;
    orders.toggle.dispatchEvent(new Event('change'));
    assert.equal(orders.items[1].checked, false, 'aborted SPA listener still changed grants');
});

test('group with only required grants cannot uncheck them', () => {
    const required = group(true);
    for (const input of required.items) {
        input.checked = true;
        input.disabled = true;
    }
    const context = vm.createContext({
        document: {querySelectorAll: () => [required]}
    });
    vm.runInContext(source, context);
    context.Permissions.initializePermissionGroups(new AbortController().signal);
    assert.equal(required.toggle.checked, true);
    assert.equal(required.toggle.disabled, true);
    assert.equal(required.count.textContent, '3 / 3');
});
