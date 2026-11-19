import {initializeAutocomplete} from './autocomplete.ts';

const inventoryFilterNames = new Set(['warehouse_id', 'product_id']);

interface InventoryFiltersContext {
    filters: HTMLFormElement;
    adjust: HTMLFormElement | null;
    results: HTMLElement;
    error: HTMLElement;
    loading: HTMLElement;
    signal: AbortSignal;
    pending: {current: AbortController | null};
}

function preserveSelectedOption(from: HTMLSelectElement, to: HTMLSelectElement): void {
    if (!from.value || [...to.options].some(option => option.value === from.value)) return;
    const selected = from.selectedOptions[0];
    if (selected) to.add(selected.cloneNode(true) as HTMLOptionElement);
}

function removeOtherLookupOptions(select: HTMLSelectElement): void {
    for (let index = select.options.length - 1; index >= 0; index--) {
        const option = select.options[index];
        if (option.value && option.value !== select.value) option.remove();
    }
}

function updateAutocompleteLabel(select: HTMLSelectElement): void {
    const input = select._autocompleteInput;
    if (!input) return;
    input.value = select.value ? select.selectedOptions[0]?.textContent?.trim() || '' : '';
}

function synchronizeInventoryField(source: HTMLFormElement, destination: HTMLFormElement, name: string): void {
    const from = source.elements.namedItem(name) as HTMLSelectElement;
    const to = destination.elements.namedItem(name) as HTMLSelectElement;
    preserveSelectedOption(from, to);
    to.value = from.value;
    if (to.dataset?.lookupUrl) removeOtherLookupOptions(to);
    updateAutocompleteLabel(to);
}

function synchronizeInventoryForms(source: HTMLFormElement, destination: HTMLFormElement | null): void {
    if (!destination) return;
    for (const name of inventoryFilterNames) synchronizeInventoryField(source, destination, name);
}

function inventoryRequestURL(filters: HTMLFormElement, requestedURL?: URL): URL {
    const url = requestedURL ?? new URL(filters.action, location.href);
    const size = (filters.elements.namedItem('page_size') as HTMLInputElement | null)?.value;
    const pageSize = size || new URL(location.href).searchParams.get('page_size');
    if (pageSize) url.searchParams.set('page_size', pageSize);
    for (const name of ['sort', 'direction']) {
        const input = filters.elements.namedItem(name) as HTMLInputElement | null;
        const value = requestedURL ? requestedURL.searchParams.get(name) : input?.value || new URL(location.href).searchParams.get(name);
        if (value) url.searchParams.set(name, value);
        else url.searchParams.delete(name);
    }
    for (const name of inventoryFilterNames) {
        const value = (filters.elements.namedItem(name) as HTMLSelectElement).value;
        if (value) url.searchParams.set(name, value);
    }
    return url;
}

function updateSortInputs(forms: Array<HTMLFormElement | null>, url: URL): void {
    for (const form of forms) {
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
}

async function renderInventoryResponse(
    context: InventoryFiltersContext,
    request: AbortController,
    url: URL,
    requestedURL?: URL,
): Promise<void> {
    const {filters, adjust, results, signal} = context;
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
    results.innerHTML = next.innerHTML;
    results.hidden = false;
    initializeAutocomplete(signal);
    if (requestedURL) updateSortInputs([filters, adjust], url);
    if (requestedURL) history.pushState({...history.state}, '', url.href);
    else history.replaceState({...history.state}, '', url.href);
}

async function refreshInventory(context: InventoryFiltersContext, requestedURL?: URL): Promise<void> {
    context.pending.current?.abort();
    const request = new AbortController();
    context.pending.current = request;
    const url = inventoryRequestURL(context.filters, requestedURL);
    context.error.hidden = true;
    context.loading.hidden = false;
    context.results.hidden = true;
    context.results.setAttribute('aria-busy', 'true');
    try {
        await renderInventoryResponse(context, request, url, requestedURL);
    } catch {
        if (!request.signal.aborted && !context.signal.aborted) context.error.hidden = false;
    } finally {
        if (context.pending.current === request) {
            context.loading.hidden = true;
            context.results.removeAttribute('aria-busy');
        }
    }
}

function bindInventoryResultEvents(context: InventoryFiltersContext): void {
    context.results.addEventListener('click', event => {
        if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
        if (!(event.target instanceof Element)) return;
        const link = event.target.closest<HTMLAnchorElement>('a[data-sort-link], a[data-page-link]');
        if (!link) return;
        event.preventDefault();
        void refreshInventory(context, new URL(link.href, location.href));
    }, {signal: context.signal});
    context.results.addEventListener('submit', event => {
        if (event.defaultPrevented || !(event.target instanceof HTMLFormElement) || !event.target.matches('[data-page-jump-form]')) return;
        event.preventDefault();
        const url = new URL(event.target.action, location.href);
        for (const [key, value] of new FormData(event.target)) {
            if (typeof value === 'string') url.searchParams.set(key, value);
        }
        void refreshInventory(context, url);
    }, {signal: context.signal});
}

function bindInventoryFilterEvents(context: InventoryFiltersContext): void {
    const {filters, adjust, signal} = context;
    filters.addEventListener('submit', event => {
        if (event.defaultPrevented) return;
        event.preventDefault();
        synchronizeInventoryForms(filters, adjust);
        void refreshInventory(context);
    }, {signal});
    for (const source of [filters, adjust]) {
        if (!source) continue;
        source.addEventListener('change', event => {
            const control = event.target;
            if (!(control instanceof HTMLSelectElement) || !inventoryFilterNames.has(control.name)) return;
            synchronizeInventoryForms(source, source === filters ? adjust : filters);
            void refreshInventory(context);
        }, {signal});
    }
    filters.querySelector('[data-inventory-clear]')?.addEventListener('click', event => {
        event.preventDefault();
        for (const name of inventoryFilterNames) {
            const select = filters.elements.namedItem(name) as HTMLSelectElement;
            select.value = '';
            if (select._autocompleteInput) select._autocompleteInput.value = '';
        }
        synchronizeInventoryForms(filters, adjust);
        void refreshInventory(context);
    }, {signal});
}

// Refresh only stock results so an adjustment draft and its retry key stay intact.
export function initializeInventoryFilters(signal: AbortSignal): void {
    const filters = document.querySelector<HTMLFormElement>('[data-inventory-filter]');
    const results = document.querySelector<HTMLElement>('[data-inventory-results]');
    if (!filters || !results) return;
    const context: InventoryFiltersContext = {
        filters,
        adjust: document.querySelector<HTMLFormElement>('[data-inventory-adjust]'),
        results,
        error: filters.querySelector<HTMLElement>('[data-inventory-filter-error]')!,
        loading: document.querySelector<HTMLElement>('[data-inventory-filter-loading]')!,
        signal,
        pending: {current: null},
    };
    signal.addEventListener('abort', () => context.pending.current?.abort(), {once: true});
    bindInventoryResultEvents(context);
    bindInventoryFilterEvents(context);
}
