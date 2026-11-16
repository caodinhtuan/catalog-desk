import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import vm from 'node:vm';
import {transform} from 'esbuild';

const source = (await transform(await readFile(new URL('../../frontend/src/components/order-address.ts', import.meta.url), 'utf8'), {
    loader: 'ts', format: 'iife', globalName: 'OrderAddressModule'
})).code;

function fixture(customerValue = '', addressValue = '', canCreate = true) {
    const customer = Object.assign(new EventTarget(), {value: customerValue});
    const option = (value: string, parent?: string) => (
        {value, dataset: {parentValue: parent}, hidden: false, disabled: false});
    const address = Object.assign(new EventTarget(), {
        value: addressValue, disabled: false,
        options: [option(''),
            option('latest-1', '1'),
            option('older-1', '1'),
            option('address-2', '2'),
            ...(canCreate ? [option('new')] : [])],
        _autocompleteInput: {disabled: false}
    });
    const fields = {hidden: true, disabled: true};
    const hint = {hidden: false};
    const form = Object.assign(new EventTarget(), {
        querySelector(selector: string) {
            if (selector.includes('customer_id')) return customer;
            if (selector.includes('address_id')) return address;
            if (selector === '[data-new-address]') return canCreate ? fields : null;
            return hint;
        }
    });
    const context = vm.createContext({
        document: {querySelector: () => form},
        Event, requestAnimationFrame: (callback: () => void) => callback()
    });
    vm.runInContext(source, context);
    const signal = new AbortController();
    context.signal = signal.signal;
    vm.runInContext('OrderAddressModule.initializeOrderAddress(signal)', context);
    return {customer, address, fields, hint, signal, choose(value: string) {customer.value = value; customer.dispatchEvent(new Event('change'));}};
}

test('customer changes choose newest matching address and clear old ownership', () => {
    const f = fixture();
    assert.equal(f.address.disabled, true);
    f.choose('1'); assert.equal(f.address.value, 'latest-1');
    assert.equal(f.address.options.find(option => option.value === 'address-2')?.disabled, true);
    f.choose('2'); assert.equal(f.address.value, 'address-2');
    assert.equal(f.address.options.find(option => option.value === 'latest-1')?.hidden, true);
    f.customer.value = ''; f.customer.dispatchEvent(new Event('input'));
    assert.equal(f.address.value, ''); assert.equal(f.address._autocompleteInput.disabled, true);
    assert.equal(f.hint.hidden, false);
});

test('new address fields enabled only for selected new address and customer', () => {
    const f = fixture(); f.choose('no-address');
    assert.equal(f.address.value, 'new'); assert.equal(f.fields.disabled, false);
    f.choose('1'); assert.equal(f.fields.hidden, true); assert.equal(f.fields.disabled, true);
    f.address.value = 'new'; f.address.dispatchEvent(new Event('change'));
    assert.equal(f.fields.hidden, false);
});

test('422 selection is preserved, absent create permission adds no address action', () => {
    const f = fixture('1', 'older-1'); assert.equal(f.address.value, 'older-1');
    const denied = fixture('', '', false); denied.choose('no-address');
    assert.equal(denied.address.value, ''); assert.equal(denied.fields.hidden, true);
    f.signal.abort(); f.choose('2'); assert.equal(f.address.value, 'older-1');
});
