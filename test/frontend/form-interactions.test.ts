import assert from 'node:assert/strict';
import test, {type TestContext} from 'node:test';
import {Window, type HTMLInputElement} from 'happy-dom';
import {initializeAutocomplete} from '../../frontend/src/components/autocomplete.ts';
import {initializeForms} from '../../frontend/src/components/forms.ts';
import {initializeInvoicePreview} from '../../frontend/src/invoice-preview.ts';
import {initializeOrderProductDialog} from '../../frontend/src/components/order-product-dialog.ts';

function browser(t: TestContext, html: string) {
    const window = new Window({url: 'http://localhost/'});
    window.document.body.innerHTML = html;
    const controller = new AbortController();
    const globals = {
        window, document: window.document, CSS: window.CSS, Event: window.Event,
        DOMParser: window.DOMParser, HTMLDialogElement: window.HTMLDialogElement,
        Element: window.Element, HTMLInputElement: window.HTMLInputElement, SVGElement: window.SVGElement,
    };
    const originals = Object.keys(globals).map(key => [key, Object.getOwnPropertyDescriptor(globalThis, key)] as const);
    for (const [key, value] of Object.entries(globals)) {
        Object.defineProperty(globalThis, key, {configurable: true, value});
    }
    t.after(async () => {
        controller.abort();
        for (const [key, descriptor] of originals) {
            if (descriptor) Object.defineProperty(globalThis, key, descriptor);
            else Reflect.deleteProperty(globalThis, key);
        }
        await window.happyDOM.close();
    });
    return {window, document: window.document, signal: controller.signal};
}

test('invalid fields block submission, link to their inputs and clear when corrected', t => {
    const {document, window, signal} = browser(t, `
        <form method="post" action="/products">
            <div data-validation-summary hidden><p data-validation-description></p><ul data-validation-links></ul></div>
            <div class="field"><label for="sku">SKU *</label><input id="sku" name="sku" required></div>
            <div class="field"><input id="delta" name="delta" data-number-field min="-10" max="10" value="0"></div>
            <div class="field"><input name="email" type="email" value="invalid"></div>
            <button type="submit"><svg></svg>Save</button>
        </form>`);
    initializeForms(signal);
    const form = document.querySelector('form')!;
    const sku = document.querySelector<HTMLInputElement>('#sku')!;
    const delta = document.querySelector<HTMLInputElement>('#delta')!;
    const email = document.querySelector<HTMLInputElement>('[name=email]')!;
    const summary = document.querySelector('[data-validation-summary]')!;
    const submit = () => form.dispatchEvent(new window.Event('submit', {cancelable: true}));
    const change = (input: HTMLInputElement, value: string) => {
        input.value = value;
        input.dispatchEvent(new window.Event('change'));
    };

    assert.equal(submit(), false);
    assert.equal(document.activeElement, sku);
    assert.equal(summary.querySelectorAll('li').length, 3);
    assert.match(summary.textContent, /SKU · This field is required/);
    assert.match(summary.textContent, /Enter a nonzero quantity/);
    assert.match(summary.textContent, /Enter a valid email address/);
    change(sku, 'bad sku!');
    assert.match(summary.textContent, /uppercase letters/);
    change(delta, '11');
    assert.match(summary.textContent, /no greater than 10/);
    change(delta, '-11');
    assert.match(summary.textContent, /at least -10/);
    change(delta, '1.5');
    assert.match(summary.textContent, /whole number/);
    change(delta, '-2');
    change(email, 'buyer@example.test');
    change(sku, 'PART-001');
    assert.equal(submit(), true);
    assert.equal(summary.hasAttribute('hidden'), true);
    const button = form.querySelector('button')!;
    assert.equal(button.getAttribute('aria-busy'), 'true');
    assert.equal(button.textContent, 'Saving…');
    window.dispatchEvent(new window.Event('pageshow'));
    assert.equal(button.getAttribute('aria-busy'), null);
    assert.equal(button.textContent, 'Save');
    assert.ok(button.querySelector('svg'));
});

test('autocomplete filters options and supports keyboard selection and dismissal', t => {
    const {document, window, signal} = browser(t, `
        <form><label for="warehouse">Warehouse</label><div class="control-wrap">
            <select id="warehouse" class="pagination-select" required aria-describedby="hint">
                <option value="">Choose</option><option value="1">North</option>
                <option value="2">South</option><option value="3" disabled>Closed</option>
            </select>
        </div></form>`);
    initializeAutocomplete(signal);
    const select = document.querySelector('select')!;
    const input = document.querySelector('input')!;
    const list = document.querySelector('[role=listbox]')!;
    const press = (key: string) => input.dispatchEvent(new window.KeyboardEvent('keydown', {key, cancelable: true}));
    const type = (value: string) => {
        input.value = value;
        input.dispatchEvent(new window.Event('input'));
    };
    assert.equal(document.querySelector('label')?.htmlFor, input.id);
    assert.equal(input.getAttribute('aria-describedby'), 'hint');
    input.dispatchEvent(new window.Event('focus'));
    assert.deepEqual([...list.querySelectorAll('button')].map(button => button.textContent), ['North', 'South']);
    press('ArrowUp');
    assert.equal(input.getAttribute('aria-activedescendant'), 'warehouse-options-1');
    press('Enter');
    assert.equal(select.value, '2');
    assert.equal(input.getAttribute('aria-expanded'), 'false');
    type('missing');
    assert.match(list.textContent, /No results found/);
    press('Escape');
    assert.equal(input.getAttribute('aria-expanded'), 'false');
    type('north');
    press('Enter');
    assert.equal(select.value, '1');
    assert.equal(input.value, 'North');
    input.dispatchEvent(new window.Event('click'));
    press('Tab');
    assert.equal(input.getAttribute('aria-expanded'), 'false');
});

test('product status dialog uses the selected product and rejects invalid quantity', t => {
    const {document, window, signal} = browser(t, `
        <a href="/products/5" data-edit-product-status data-product-id="5" data-product-name="Cable"
            data-product-status="active" data-product-quantity="1000">Edit</a>
        <dialog data-product-status-dialog><form>
            <b data-edit-product-name></b>
            <input type="radio" name="status" value="active"><input type="radio" name="status" value="inactive">
            <input data-product-edit-quantity><small id="quantity-error" data-product-quantity-error></small>
            <button type="button" data-close-product-status>Close</button>
        </form></dialog>`);
    initializeOrderProductDialog(signal);
    const dialog = document.querySelector('dialog')!;
    const form = document.querySelector('form')!;
    const quantity = document.querySelector<HTMLInputElement>('[data-product-edit-quantity]')!;
    document.querySelector('a')!.click();
    assert.equal(dialog.open, true);
    assert.match(form.action, /\/products\/5\/status$/);
    assert.equal(form.querySelector('[data-edit-product-name]')!.textContent, 'Cable');
    assert.equal(quantity.value, '1,000');
    quantity.value = '0';
    assert.equal(form.dispatchEvent(new window.Event('submit', {cancelable: true})), false);
    assert.equal(quantity.getAttribute('aria-describedby'), 'quantity-error');
    quantity.value = '2';
    quantity.dispatchEvent(new window.Event('input'));
    assert.equal(quantity.getAttribute('aria-invalid'), 'false');
    document.querySelector('button')!.click();
    assert.equal(dialog.open, false);
});

test('invoice preview renders the fetched invoice, prints and resets after closing', async t => {
    const {document, window, signal} = browser(t, `
        <a data-invoice-preview href="/orders/5/invoice">Preview</a>
        <dialog id="invoice-preview-dialog" data-loading-message="Loading" data-error-message="Unavailable">
            <p data-invoice-preview-status hidden></p><div data-invoice-preview-content></div>
            <button data-print-invoice-dialog hidden>Print</button>
        </dialog>`);
    t.mock.method(globalThis, 'fetch', async () => new Response(
        '<main class="invoice-sheet" data-invoice-status="draft">ORD-5</main>',
    ));
    const printPage = t.mock.fn();
    Object.defineProperty(window, 'print', {value: printPage});
    initializeInvoicePreview(signal);
    const link = document.querySelector('a')!;
    const dialog = document.querySelector('dialog')!;
    const status = document.querySelector('[data-invoice-preview-status]')!;
    const content = document.querySelector('[data-invoice-preview-content]')!;
    const print = document.querySelector('button')!;
    const open = () => link.dispatchEvent(new window.MouseEvent('click', {bubbles: true, cancelable: true}));
    const settle = () => new Promise<void>(resolve => setImmediate(resolve));

    assert.equal(open(), false);
    assert.equal(dialog.open, true);
    assert.equal(status.textContent, 'Loading');
    await settle();
    assert.equal(content.textContent, 'ORD-5');
    assert.equal(print.hidden, false);
    print.click();
    assert.equal(printPage.mock.callCount(), 1);
    dialog.close();
    await settle();
    assert.equal(content.textContent, '');
    assert.equal(print.hidden, true);

    t.mock.method(globalThis, 'fetch', async () => new Response('', {status: 404}));
    open();
    await settle();
    assert.equal(status.textContent, 'Unavailable');
    assert.equal(print.hidden, true);
});

test('profile changes require the current password and matching confirmation', t => {
    const {document, window, signal} = browser(t, `
        <form method="post" data-current-email="old@example.test">
            <div class="field"><input name="email" type="email" value="new@example.test"></div>
            <div class="field"><input name="current_password" type="password"></div>
            <div class="field"><input name="new_password" type="password" value="a long password"></div>
            <div class="field"><input name="confirm_password" type="password" value="mismatch"></div>
            <button type="submit">Save</button>
        </form>`);
    initializeForms(signal);
    const form = document.querySelector('form')!;
    const current = document.querySelector<HTMLInputElement>('[name=current_password]')!;
    const confirmation = document.querySelector<HTMLInputElement>('[name=confirm_password]')!;
    const submit = () => form.dispatchEvent(new window.Event('submit', {cancelable: true}));

    assert.equal(submit(), false);
    assert.match(current.closest('.field')!.textContent, /Enter your current password/);
    assert.match(confirmation.closest('.field')!.textContent, /Passwords do not match/);
    current.value = 'existing password';
    confirmation.value = 'a long password';
    assert.equal(submit(), true);
});
