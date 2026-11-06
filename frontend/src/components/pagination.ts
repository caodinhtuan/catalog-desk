export function initializePagination(signal: AbortSignal): void {
    for (const form of document.querySelectorAll<HTMLFormElement>('[data-page-size-form]')) {
        const apply = form.querySelector<HTMLElement>('[data-page-size-apply]');
        if (apply) apply.hidden = true;
    }
    // Inventory replaces its results region without replacing the page. Delegate
    // so the new pagination form keeps working after a filter refresh.
    document.addEventListener('change', event => {
        if (!(event.target instanceof Element) || !event.target.matches('[data-page-size]')) return;
        event.target.closest<HTMLFormElement>('[data-page-size-form]')?.requestSubmit();
    }, {signal});
}
