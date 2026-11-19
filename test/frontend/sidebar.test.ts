import test from 'node:test';
import assert from 'node:assert/strict';
import {initializeSidebar} from '../../frontend/src/components/sidebar.ts';
type FakeToggle = EventTarget & {
    dataset: { expandLabel: string; collapseLabel: string };
    title?: string;
    setAttribute(key: string, value: string): void;
    removeAttribute(key: string): void;
    querySelector(): null;
};
type FakeTooltip = { dataset: { sidebarTooltip: string }; title?: string; removeAttribute(key: string): void };

function fixture(saved: string | null, storageAvailable = true) {
    const attributes = new Map<string, string>();
    const toggle = new EventTarget() as FakeToggle;
    toggle.dataset = {expandLabel: 'Expand sidebar', collapseLabel: 'Collapse sidebar'};
    toggle.setAttribute = (key, value) => attributes.set(key, value);
    toggle.removeAttribute = key => {
        attributes.delete(key);
        if (key === 'title') delete toggle.title;
    };
    toggle.querySelector = () => null;
    const brand = {
        hidden: false, toggleAttribute(key: string, value: boolean) {
            if (key === 'hidden') this.hidden = value;
        }
    };
    const item: FakeTooltip = {
        dataset: {sidebarTooltip: 'Products'}, removeAttribute(key) {
            if (key === 'title') delete this.title;
        }
    };
    const sidebar = {
        dataset: {} as Record<string, string>,
        querySelectorAll: () => [item],
        querySelector(selector: string) {
            return selector === '[data-sidebar-toggle]' ? toggle : brand;
        }
    };
    let persisted = saved;
    Object.defineProperties(globalThis, {
        document: {configurable: true, value: {querySelector: () => sidebar}},
        localStorage: {configurable: true, value: {
            getItem() {
                if (!storageAvailable) throw Error('blocked');
                return persisted;
            },
            setItem(_key: string, value: string) {
                if (!storageAvailable) throw Error('blocked');
                persisted = value;
            },
        }}
    });
    const initialize = initializeSidebar;
    return {sidebar, toggle, brand, item, attributes, initialize, saved: () => persisted};
}

test('collapse hides brand, switches aria/icon state, and persists through SPA refresh', () => {
    const f = fixture('false');
    const first = new AbortController();
    f.initialize(first.signal);
    assert.equal(f.brand.hidden, false);
    assert.equal(f.item.title, undefined);
    assert.equal(f.toggle.title, undefined);
    f.toggle.dispatchEvent(new Event('click'));
    assert.equal(f.sidebar.dataset.collapsed, 'true');
    assert.equal(f.brand.hidden, true);
    assert.equal(f.attributes.get('aria-expanded'), 'false');
    assert.equal(f.toggle.title, 'Expand sidebar');
    assert.equal(f.item.title, 'Products');
    assert.equal(f.saved(), 'true');
    first.abort();
    f.initialize(new AbortController().signal);
    assert.equal(f.brand.hidden, true);
    f.toggle.dispatchEvent(new Event('click'));
    assert.equal(f.sidebar.dataset.collapsed, 'false');
    assert.equal(f.brand.hidden, false);
    assert.equal(f.attributes.get('aria-expanded'), 'true');
    assert.equal(f.item.title, undefined);
    assert.equal(f.toggle.title, undefined);
});

test('sidebar remains usable when browser storage is unavailable', () => {
    const f = fixture(null, false);
    f.initialize(new AbortController().signal);
    assert.equal(f.sidebar.dataset.collapsed, 'false');
    f.toggle.dispatchEvent(new Event('click'));
    assert.equal(f.brand.hidden, true);
});
