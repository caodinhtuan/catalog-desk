export function initializeSidebar(signal: AbortSignal): void {
    const sidebar = document.querySelector<HTMLElement>('[data-sidebar]');
    const toggle = sidebar?.querySelector<HTMLButtonElement>('[data-sidebar-toggle]');
    const brand = sidebar?.querySelector<HTMLElement>('[data-sidebar-brand]');
    if (!sidebar || !toggle) return;

    const setCollapsed = (collapsed: boolean): void => {
        sidebar.dataset.collapsed = String(collapsed);
        brand?.toggleAttribute('hidden', collapsed);
        toggle.setAttribute('aria-expanded', String(!collapsed));
        const label = collapsed ? toggle.dataset.expandLabel : toggle.dataset.collapseLabel;
        const accessibleLabel = label ?? '';
        toggle.setAttribute('aria-label', accessibleLabel);
        if (collapsed) toggle.title = accessibleLabel;
        else toggle.removeAttribute('title');
        for (const item of sidebar.querySelectorAll<HTMLElement>('[data-sidebar-tooltip]')) {
            if (collapsed) item.title = item.dataset.sidebarTooltip ?? '';
            else item.removeAttribute('title');
        }
        const text = toggle.querySelector<HTMLElement>('[data-sidebar-label]');
        if (text) text.textContent = accessibleLabel;
    };

    try {
        setCollapsed(localStorage.getItem('catalog_sidebar_collapsed') === 'true');
    } catch {
        setCollapsed(false);
    }
    toggle.addEventListener('click', () => {
        const collapsed = sidebar.dataset.collapsed !== 'true';
        setCollapsed(collapsed);
        try {
            localStorage.setItem('catalog_sidebar_collapsed', String(collapsed));
        } catch {
        }
    }, {signal});
}
