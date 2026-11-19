import {app} from "./runtime.ts";
import {numbers} from "../shared/number-format.ts";
import {formField, formParameters} from "../shared/dom.ts";
import {setButtonLabel} from "../shared/button.ts";
import type {NavigationOptions, ScrollPosition, ScrollState, Theme} from "../shared/types.ts";

function eligibleNavigationURL(url: URL): boolean {
    return url.origin === location.origin && !url.pathname.startsWith('/static/') && !['/favicon.ico', '/healthz'].includes(url.pathname);
}

function isInactiveOrderProduct(form: HTMLFormElement): HTMLSelectElement | null {
    const url = new URL(form.action || location.href, location.href);
    if (form.method.toUpperCase() !== 'POST' || !/\/orders\/\d+\/items$/.test(url.pathname)) return null;
    const product = formField<HTMLSelectElement>(form, 'product_id');
    const quantity = Number(numbers.raw(formField(form, 'quantity')?.value));
    return quantity > 0 && product?.selectedOptions[0]?.dataset.status === 'inactive' ? product : null;
}

function disableNavigationButtons(form: HTMLFormElement): void {
    for (const button of form.querySelectorAll<HTMLButtonElement>('button[type="submit"], button:not([type])')) {
        if (button.disabled) continue;
        button.disabled = true;
        button.dataset.navigationDisabled = '';
        button.setAttribute('aria-busy', 'true');
    }
}

export function startNavigation(): void {
    if (!window.fetch || !window.history.pushState) {
        app.refresh();
        return;
    }
    let currentRequest: { method: "GET" | "POST"; controller: AbortController } | null = null;
    let revision = 0;
    let scrollFrame: number | null = null;
    const submitting = new WeakSet<HTMLFormElement>();
    history.scrollRestoration = 'manual';

    function scrollState(): ScrollState {
        const position = (node: HTMLElement): ScrollPosition => ({top: node.scrollTop, left: node.scrollLeft});
        return {
            main: document.querySelector('main') ? position(document.querySelector<HTMLElement>('main')!) : null,
            tables: [...document.querySelectorAll<HTMLElement>('.table-container')].map(position),
        };
    }

    function rememberScroll() {
        history.replaceState({...history.state, catalogScroll: scrollState()}, '', location.href);
    }

    function restoreScroll(state?: ScrollState) {
        const restore = (node: HTMLElement | null, position?: ScrollPosition | null) => {
            if (node && position) {
                node.scrollTop = position.top;
                node.scrollLeft = position.left;
            }
        };
        restore(document.querySelector('main'), state?.main);
        document.querySelectorAll<HTMLElement>('.table-container').forEach((node, index) => restore(node, state?.tables?.[index]));
    }

    function resetBusy(form?: HTMLFormElement) {
        if (!form?.isConnected) return;
        for (const button of form.querySelectorAll<HTMLButtonElement>('[data-navigation-disabled]')) {
            button.disabled = false;
            delete button.dataset.navigationDisabled;
            button.removeAttribute('aria-busy');
            if (button.dataset.originalLabel) setButtonLabel(button, button.dataset.originalLabel);
        }
    }

    function syncThemeToggle(form: HTMLFormElement, theme: Theme) {
        const button = form.querySelector<HTMLButtonElement>('button[name="theme"]');
        if (!button) return;
        button.value = theme === 'dark' ? 'light' : 'dark';
        button.setAttribute('aria-label', theme === 'dark' ? button.dataset.lightLabel ?? 'Light theme' : button.dataset.darkLabel ?? 'Dark theme');
        for (const icon of button.querySelectorAll<SVGElement>('[data-theme-icon]')) {
            icon.toggleAttribute('hidden', icon.dataset.themeIcon !== theme);
        }
    }

    async function saveTheme(form: HTMLFormElement, submitter: HTMLElement | null) {
        if (submitting.has(form)) return;
        const previousTheme: Theme = document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light';
        const data = formParameters(form, submitter);
        const theme = data.get('theme');
        if (theme !== 'light' && theme !== 'dark') return;

        submitting.add(form);
        const button = form.querySelector<HTMLButtonElement>('button[name="theme"]');
        if (button) {
            button.disabled = true;
            button.setAttribute('aria-busy', 'true');
        }
        document.documentElement.dataset.theme = theme;
        syncThemeToggle(form, theme);

        try {
            const response = await fetch(form.action, {
                method: 'POST',
                body: data,
                credentials: 'same-origin',
                headers: {'Accept': 'text/html'},
            });
            const target = new URL(response.url || form.action, location.href);
            if (!response.ok || target.origin !== location.origin ||
                !response.headers.get('content-type')?.includes('text/html')) {
                throw new Error('Unable to save theme preference');
            }
            if (target.pathname === '/login' && location.pathname !== '/login') location.assign(target.href);
        } catch (error) {
            document.documentElement.dataset.theme = previousTheme;
            syncThemeToggle(form, previousTheme);
            const notice = document.createElement('p');
            notice.className = 'notice notice-error';
            notice.setAttribute('role', 'alert');
            const messages = JSON.parse(document.body.dataset.validationMessages || '{}');
            notice.textContent = messages['Unable to connect. Please try again.'] || 'Unable to connect. Please try again.';
            (form.closest('header, main, body') || document.body).prepend(notice);
            console.error('Unable to save theme preference', error);
        } finally {
            submitting.delete(form);
            if (button?.isConnected) {
                button.disabled = false;
                button.removeAttribute('aria-busy');
            }
        }
    }

    function applyDocument(next: Document): void {
        document.title = next.title;
        for (const attribute of ['lang', 'dir', 'data-theme']) {
            const value = next.documentElement.getAttribute(attribute);
            if (value !== null) document.documentElement.setAttribute(attribute, value);
        }
        for (let index = document.body.attributes.length - 1; index >= 0; index--) {
            document.body.removeAttribute(document.body.attributes[index].name);
        }
        for (const attribute of next.body.attributes) document.body.setAttribute(attribute.name, attribute.value);
        document.body.replaceChildren(...next.body.childNodes);
    }

    function updateNavigationHistory(target: URL, method: string, response: Response, pop: boolean): void {
        if (pop && target.href !== location.href) history.replaceState({catalogScroll: null}, '', target.href);
        if (pop || (method !== 'GET' && !response.ok)) return;
        if (target.href !== location.href) history.pushState({catalogScroll: null}, '', target.href);
        else history.replaceState({catalogScroll: null}, '', target.href);
    }

    function focusNavigationResult(status: number): void {
        const invalid = status === 422 ? document.querySelector<HTMLElement>('.field [aria-invalid="true"]:not([hidden])') : null;
        const focus = invalid || document.querySelector<HTMLElement>('main h1, form[action="/login"] input:not([type="hidden"])');
        if (!focus) return;
        if (!focus.matches('input, select, textarea, button, a')) focus.tabIndex = -1;
        focus.focus({preventScroll: true});
        if (invalid) focus.scrollIntoView({block: 'nearest'});
    }

    async function applyNavigationResponse(response: Response, url: string, method: string, id: number, pop: boolean, state?: NavigationOptions['state']): Promise<void> {
        if (!response.headers.get('content-type')?.includes('text/html')) {
            if (method === 'GET') location.assign(response.url || url);
            else throw new Error('Expected an HTML response');
            return;
        }
        const html = await response.text();
        if (id !== revision) return;
        const next = new DOMParser().parseFromString(html, 'text/html');
        if (!next.body || !next.querySelector('main, form[action="/login"]')) throw new Error('Invalid page response');
        const target = new URL(response.url || url, location.href);
        if (target.origin !== location.origin) throw new Error('Unexpected redirect');
        if (scrollFrame !== null) cancelAnimationFrame(scrollFrame);
        scrollFrame = null;
        applyDocument(next);
        updateNavigationHistory(target, method, response, pop);
        app.refresh();
        if (pop) restoreScroll(state?.catalogScroll);
        else focusNavigationResult(response.status);
        document.dispatchEvent(new CustomEvent('catalog:navigated', {
            detail: {url: location.href, status: response.status}
        }));
    }

    function showNavigationError(form?: HTMLFormElement): void {
        resetBusy(form);
        const notice = document.createElement('p');
        notice.className = 'notice notice-error';
        notice.setAttribute('role', 'alert');
        const messages = JSON.parse(document.body.dataset.validationMessages || '{}');
        notice.textContent = messages['Unable to connect. Please try again.'] || 'Unable to connect. Please try again.';
        (form || document.querySelector('main') || document.body).prepend(notice);
    }

    function handleNavigationError(error: unknown, id: number, method: string, url: string, form?: HTMLFormElement): void {
        if ((error instanceof DOMException && error.name === 'AbortError') || id !== revision) return;
        if (method === 'GET') location.assign(url);
        else showNavigationError(form);
    }

    async function navigate(url: string, {
        method = 'GET',
        body,
        form,
        pop = false,
        state
    }: NavigationOptions = {}): Promise<void> {
        const id = ++revision;
        if (!pop) rememberScroll();
        if (currentRequest?.method === 'GET') currentRequest.controller.abort();
        const controller = new AbortController();
        currentRequest = {method, controller};
        document.documentElement.dataset.navigating = 'true';
        document.body.setAttribute('aria-busy', 'true');
        try {
            const response = await fetch(url, {
                method,
                body,
                signal: controller.signal,
                credentials: 'same-origin',
                headers: {'Accept': 'text/html'}
            });
            await applyNavigationResponse(response, url, method, id, pop, state);
        } catch (error) {
            handleNavigationError(error, id, method, url, form);
        } finally {
            if (form) submitting.delete(form);
            if (id === revision) {
                currentRequest = null;
                delete document.documentElement.dataset.navigating;
                document.body.removeAttribute('aria-busy');
            }
        }
    }

    // Page initializers install local validation/focus handlers before navigation delegation.
    app.refresh();
    document.addEventListener('click', event => {
        if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
        if (!(event.target instanceof Element)) return;
        const link = event.target.closest<HTMLAnchorElement>('a[href]');
        if (!link || link.hasAttribute('download') || (link.target && link.target !== '_self') || link.dataset.nativeNavigation !== undefined) return;
        const url = new URL(link.href, location.href);
        if (!eligibleNavigationURL(url) || (url.hash && url.pathname === location.pathname && url.search === location.search)) return;
        event.preventDefault();
        void navigate(url.href);
    });
    document.addEventListener('submit', event => {
        const form = event.target;
        if (!(form instanceof HTMLFormElement) || event.defaultPrevented || form.dataset.nativeNavigation !== undefined || (form.target && form.target !== '_self')) return;
        const inactiveProduct = isInactiveOrderProduct(form);
        if (inactiveProduct) {
            const messages = JSON.parse(document.body.dataset.validationMessages || '{}');
            window.alert(messages['Only active products can be added to orders.'] || 'Only active products can be added to orders.');
            (inactiveProduct._autocompleteInput || inactiveProduct).focus();
            event.preventDefault();
            return;
        }
        if (form.dataset.themeToggle !== undefined) {
            event.preventDefault();
            void saveTheme(form, event.submitter);
            return;
        }
        const url = new URL(form.action || location.href, location.href);
        const method = (form.method || 'GET').toUpperCase();
        if (!eligibleNavigationURL(url) || (method !== 'GET' && method !== 'POST')) return;
        event.preventDefault();
        if (submitting.has(form)) return;
        const data = formParameters(form, event.submitter);
        if (method === 'GET') {
            url.search = data.toString();
            void navigate(url.href);
        } else {
            submitting.add(form);
            disableNavigationButtons(form);
            void navigate(url.href, {method, body: data, form});
        }
    });
    window.addEventListener('popstate', event => void navigate(location.href, {pop: true, state: event.state}));
    document.addEventListener('scroll', event => {
        if (currentRequest || !(event.target instanceof Element) || !event.target.matches('main, .table-container') || scrollFrame) return;
        scrollFrame = requestAnimationFrame(() => {
            scrollFrame = null;
            rememberScroll();
        });
    }, {capture: true, passive: true});
}
