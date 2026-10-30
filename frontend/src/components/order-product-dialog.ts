import {numbers} from "../shared/number-format.ts";
import {quantityError} from "../shared/order-quantity.ts";

export function initializeOrderProductDialog(signal: AbortSignal): void {
    const dialog = document.querySelector<HTMLDialogElement>('[data-product-status-dialog]');
    const form = dialog?.querySelector<HTMLFormElement>('form');
    if (!dialog || !form) return;
    const input = form.querySelector<HTMLInputElement>('[data-product-edit-quantity]');
    const feedback = form.querySelector<HTMLElement>('[data-product-quantity-error]');
    const messages: Record<string, string> = JSON.parse(document.body.dataset.validationMessages || '{}');
    let trigger: HTMLElement | undefined;
    const error = (message: string): void => {
        if (!input || !feedback) return;
        feedback.textContent = messages[message] || message;
        feedback.hidden = !message;
        input.setAttribute('aria-invalid', String(Boolean(message)));
        if (message) input.setAttribute('aria-describedby', feedback.id);
        else input.removeAttribute('aria-describedby');
    };
    const open = (link: HTMLElement, restore = false): void => {
        trigger = link;
        form.reset();
        form.action = `/products/${encodeURIComponent(link.dataset.productId ?? '')}/status`;
        const status = restore ? dialog.dataset.editStatus : link.dataset.productStatus;
        for (const radio of form.querySelectorAll<HTMLInputElement>('input[name="status"]')) radio.checked = radio.value === status;
        if (input) {
            input.value = numbers.format(restore ? dialog.dataset.editQuantity ?? '' : link.dataset.productQuantity ?? '');
            input.dispatchEvent(new Event('input', {bubbles: true}));
        }
        error(restore && input ? quantityError(input.value) : '');
        const name = dialog.querySelector<HTMLElement>('[data-edit-product-name]');
        if (name) name.textContent = link.dataset.productName ?? '';
        dialog.showModal();
    };
    for (const link of document.querySelectorAll<HTMLElement>('[data-edit-product-status]')) {
        link.addEventListener('click', event => {
            event.preventDefault();
            open(link);
        }, {signal});
    }
    for (const button of dialog.querySelectorAll('[data-close-product-status]')) {
        button.addEventListener('click', () => dialog.close(), {signal});
    }
    dialog.addEventListener('close', () => trigger?.focus(), {signal});
    input?.addEventListener('input', () => error(quantityError(input.value)), {signal});
    form.addEventListener('submit', event => {
        const message = input ? quantityError(input.value) : '';
        error(message);
        if (message) {
            event.preventDefault();
            event.stopImmediatePropagation();
            input?.focus();
        }
    }, {capture: true, signal});
    if (dialog.dataset.editId) {
        const link = [...document.querySelectorAll<HTMLElement>('[data-edit-product-status]')].find(link => link.dataset.productId === dialog.dataset.editId);
        if (link) open(link, true);
    }
}
