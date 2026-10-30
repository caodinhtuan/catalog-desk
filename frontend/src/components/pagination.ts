export function initializePagination(signal: AbortSignal): void {
    for (const form of document.querySelectorAll<HTMLFormElement>('[data-page-size-form]')) {
        const apply = form.querySelector<HTMLElement>('[data-page-size-apply]');
        if (apply) apply.hidden = true;
        form.addEventListener('change', event => {
            if (event.target instanceof Element && event.target.matches('[data-page-size]')) form.requestSubmit();
        }, {signal});
    }
}
