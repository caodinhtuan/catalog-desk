import {initializeAutocomplete} from './autocomplete.ts';

// Refresh only stock results so an adjustment draft and its retry key stay intact.
export function initializeInventoryFilters(signal: AbortSignal): void {
    const filters = document.querySelector<HTMLFormElement>('[data-inventory-filter]');
    const results = document.querySelector<HTMLElement>('[data-inventory-results]');
    if (!filters || !results) return;
    const adjust = document.querySelector<HTMLFormElement>('[data-inventory-adjust]');
    const error = filters.querySelector<HTMLElement>('[data-inventory-filter-error]')!;
    const loading = document.querySelector<HTMLElement>('[data-inventory-filter-loading]')!;
    const names = ['warehouse_id', 'product_id'];
    let pending: AbortController | null = null;
    signal.addEventListener('abort', () => pending?.abort(), {once: true});

    function synchronize(source: HTMLFormElement, destination: HTMLFormElement | null): void {
        if (!destination) return;
        for (const name of names) {
            const from = source.elements.namedItem(name) as HTMLSelectElement;
            const to = destination.elements.namedItem(name) as HTMLSelectElement;
            if (from.value && ![...to.options].some(o => o.value === from.value)) {
                const selected = from.selectedOptions[0];
                if (selected) to.add(selected.cloneNode(true) as HTMLOptionElement);
            }
            to.value = from.value;
            if (to.dataset?.lookupUrl) {
                for (const option of [...to.options]) if (option.value && option.value !== to.value) option.remove();
            }
            if (to._autocompleteInput) {
                to._autocompleteInput.value = to.value ? to.selectedOptions[0]?.textContent?.trim() || '' : '';
            }
        }
    }

    async function refresh(requestedURL?: URL): Promise<void> {
        pending?.abort();
        const request = new AbortController();
        pending = request;
        const url = requestedURL ?? new URL(filters!.action, location.href);
        const size = (filters!.elements.namedItem('page_size') as HTMLInputElement | null)?.value;
        const pageSize = size || new URL(location.href).searchParams.get('page_size');
        if (pageSize) url.searchParams.set('page_size', pageSize);
        for (const name of ['sort', 'direction']) {
            const input = filters!.elements.namedItem(name) as HTMLInputElement | null;
            const value = requestedURL ? requestedURL.searchParams.get(name) : input?.value || new URL(location.href).searchParams.get(name);
            if (value) url.searchParams.set(name, value);
            else url.searchParams.delete(name);
        }
        for (const name of names) {
            const value = (filters!.elements.namedItem(name) as HTMLSelectElement).value;
            if (value) url.searchParams.set(name, value);
        }
        error.hidden = true;
        loading.hidden = false;
        results!.hidden = true;
        results!.setAttribute('aria-busy', 'true');
        try {
            const response = await fetch(url, {signal: request.signal, headers: {Accept: 'text/html'}});
            if (request.signal.aborted || signal.aborted) return;
            if (response.redirected && new URL(response.url).pathname !== '/inventory') {
                location.assign(response.url);
                return;
            }
            if (!response.ok) throw new Error('Inventory filter request failed');
            const html = new DOMParser().parseFromString(await response.text(), 'text/html');
            const next = html.querySelector('[data-inventory-results]');
            if (!next) throw new Error('Inventory results missing');
            if (request.signal.aborted || signal.aborted) return;
            results!.innerHTML = next.innerHTML;
            results!.hidden = false;
            initializeAutocomplete(signal);
            for (const form of requestedURL ? [filters, adjust] : []) {
                if (!form) continue;
                for (const name of ['sort', 'direction']) {
                    let input = form.querySelector<HTMLInputElement>(`input[name="${name}"]`);
                    if (!input) {
                        input = document.createElement('input');
                        input.type = 'hidden';
                        input.name = name;
                        form.append(input);
                    }
                    input.value = url.searchParams.get(name) || '';
                }
            }
            if (requestedURL) history.pushState({...history.state}, '', url.href);
            else history.replaceState({...history.state}, '', url.href);
        } catch {
            if (!request.signal.aborted && !signal.aborted) error.hidden = false;
        } finally {
            if (pending === request) {
                loading.hidden = true;
                results!.removeAttribute('aria-busy');
            }
        }
    }

    results.addEventListener('click', event => {
        if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
        if (!(event.target instanceof Element)) return;
        const link = event.target.closest<HTMLAnchorElement>('a[data-sort-link], a[data-page-link]');
        if (!link) return;
        event.preventDefault();
        void refresh(new URL(link.href, location.href));
    }, {signal});

    results.addEventListener('submit', event => {
        if (event.defaultPrevented || !(event.target instanceof HTMLFormElement) || !event.target.matches('[data-page-jump-form]')) return;
        event.preventDefault();
        const url = new URL(event.target.action, location.href);
        for (const [key, value] of new FormData(event.target)) {
            if (typeof value === 'string') url.searchParams.set(key, value);
        }
        void refresh(url);
    }, {signal});

    filters.addEventListener('submit', event => {
        if (event.defaultPrevented) return;
        event.preventDefault();
        synchronize(filters, adjust);
        void refresh();
    }, {signal});
    for (const source of [filters, adjust]) {
        if (!source) continue;
        source.addEventListener('change', event => {
            const control = event.target;
            if (!(control instanceof HTMLSelectElement) || !names.includes(control.name)) return;
            synchronize(source, source === filters ? adjust : filters);
            void refresh();
        }, {signal});
    }
    filters.querySelector('[data-inventory-clear]')?.addEventListener('click', event => {
        event.preventDefault();
        for (const name of names) {
            const select = filters.elements.namedItem(name) as HTMLSelectElement;
            select.value = '';
            if (select._autocompleteInput) select._autocompleteInput.value = '';
        }
        synchronize(filters, adjust);
        void refresh();
    }, {signal});
}
