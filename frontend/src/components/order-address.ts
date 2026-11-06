// Customer ownership is rechecked in the order transaction; this guides selection.
export function initializeOrderAddress(signal: AbortSignal): void {
    const form = document.querySelector<HTMLFormElement>('[data-order-address]');
    if (!form) return;
    const customer = form.querySelector<HTMLSelectElement>('[name="customer_id"]')!;
    const address = form.querySelector<HTMLSelectElement>('[name="address_id"]')!;
    const fields = form.querySelector<HTMLFieldSetElement>('[data-new-address]');
    const hint = form.querySelector<HTMLElement>('[data-address-hint]');

    function updateAddress(): void {
        const create = Boolean(customer.value) && address.value === 'new';
        if (fields) {
            fields.hidden = !create;
            fields.disabled = !create;
        }
        if (hint) hint.hidden = Boolean(customer.value);
    }

    function updateCustomer(preserve = false): void {
        if (address.dataset?.lookupUrl) {
            if (!preserve) {
                for (const option of [...address.options]) if (option.value && option.value !== 'new') option.remove();
                address.value = '';
            }
            address.disabled = !customer.value;
            address.dispatchEvent(new Event('lookup:reset'));
            address.dispatchEvent(new Event('change', {bubbles:true}));
            updateAddress();
            return;
        }
        const selected = preserve ? address.value : '';
        for (const option of address.options) {
            const available = !option.value || option.value === 'new' || option.dataset.parentValue === customer.value;
            option.hidden = !available;
            option.disabled = !available;
        }
        const available = [...address.options].filter(option => option.value && !option.disabled);
        address.disabled = !customer.value;
        address.value = customer.value ? (available.some(option => option.value === selected) ? selected : available[0]?.value || '') : '';
        if (address._autocompleteInput) address._autocompleteInput.disabled = address.disabled;
        address.dispatchEvent(new Event('change', {bubbles: true}));
        updateAddress();
    }

    customer.addEventListener('change', () => updateCustomer(), {signal});
    customer.addEventListener('input', () => {
        if (!customer.value) updateCustomer();
    }, {signal});
    address.addEventListener('change', updateAddress, {signal});
    form.addEventListener('reset', () => requestAnimationFrame(() => updateCustomer()), {signal});
    updateCustomer(true);
}
