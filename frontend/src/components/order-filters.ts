// Keep filters available without consuming the mobile table viewport.
export function initializeOrderFilters(signal: AbortSignal): void {
    const panel = document.querySelector<HTMLDetailsElement>('[data-order-filters-panel]');
    if (!panel) return;
    const desktop = window.matchMedia('(min-width: 64rem)');
    const synchronize = () => { panel.open = desktop.matches || Boolean(panel.querySelector('[role=alert]')); };
    desktop.addEventListener('change', synchronize, {signal});
    synchronize();
}
