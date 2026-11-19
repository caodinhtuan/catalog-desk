
import { spawn } from "node:child_process";
import { readFile } from "node:fs/promises";
import assert from "node:assert/strict";

const profile = process.env.SORT_CHROME_PROFILE;

const chrome = spawn(
    "/usr/bin/google-chrome",
    [
        "--headless=new",
        "--no-sandbox",
        "--disable-gpu",
        "--disable-dev-shm-usage",
        "--remote-debugging-port=0",
        `--user-data-dir=${profile}`,
        "about:blank",
    ],
    { stdio: "ignore", env: { ...process.env, PATH: "/usr/bin:/bin" } },
);

const pause = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function until(fn) {
    const deadline = Date.now() + 10_000;

    while (Date.now() < deadline) {
        try {
            const value = await fn();

            if (value) return value;
        } catch {
            // Retry until timeout.
        }

        await pause(30);
    }

    throw Error("Condition timed out");
}

let ws;

try {
    const port = await until(async () =>
        Number(
            (
                await readFile(`${profile}/DevToolsActivePort`, "utf8")
            ).split("\n")[0],
        ),
    );

    const targets = await (
        await fetch(`http://127.0.0.1:${port}/json`)
    ).json();

    ws = new WebSocket(
        targets.find((target) => target.type === "page")
            .webSocketDebuggerUrl,
    );

    await new Promise((resolve) =>
        ws.addEventListener("open", resolve, { once: true }),
    );

    let id = 0;
    const pending = new Map();

    ws.addEventListener("message", (event) => {
        const response = JSON.parse(event.data);

        if (!response.id) return;

        const promise = pending.get(response.id);

        pending.delete(response.id);

        if (!promise) return;

        response.error
            ? promise.reject(Error(JSON.stringify(response.error)))
            : promise.resolve(response.result);
    });

    const call = (method, params = {}) =>
        new Promise((resolve, reject) => {
            const requestId = ++id;

            pending.set(requestId, { resolve, reject });

            ws.send(
                JSON.stringify({
                    id: requestId,
                    method,
                    params,
                }),
            );
        });

    const js = async (expression) => {
        const response = await call("Runtime.evaluate", {
            expression,
            returnByValue: true,
            awaitPromise: true,
        });

        if (response.exceptionDetails) {
            throw Error(JSON.stringify(response.exceptionDetails));
        }

        return response.result.value;
    };

    const base = process.env.SORT_BASE;

    await call("Network.enable");
    await call("Page.enable");
    await call("Page.bringToFront");

    for (const [name, value] of [
        ["catalog_session", process.env.SORT_SESSION],
        ["catalog_csrf", process.env.SORT_CSRF],
        ["catalog_locale", "en"],
    ]) {
        await call("Network.setCookie", {
            name,
            value,
            url: base,
        });
    }

    const navigate = async (path) => {
        await call("Page.navigate", {
            url: base + path,
        });

        await until(() =>
            js(`
                document.readyState === "complete" &&
                location.pathname === ${JSON.stringify(path.split("?")[0])} &&
                document.querySelector("[data-sort-link]")
            `),
        );
    };

    const sortColumn = (key) =>
        `[data-sort-link][href*="sort=${key}"]`;

    const headerFor = (key) =>
        `Array.from(document.querySelectorAll("[data-sort-link]"))
            .find(a => new URL(a.href).searchParams.get("sort") === ${JSON.stringify(key)})`;

    const firstBrand = () =>
        js('document.querySelector("tbody tr td:nth-child(2)")?.textContent.trim()');

    for (const [width, height] of [
        [1440, 1000],
        [390, 844],
    ]) {
        await call("Emulation.setDeviceMetricsOverride", {
            width,
            height,
            deviceScaleFactor: 1,
            mobile: false,
        });

        await navigate("/brands?q=Sort+brand&page=2&page_size=10");

        for (const state of ["asc", "desc", "none"]) {
            await js(`
                document.querySelectorAll("thead [data-sort-link]")[1].click()
            `);

            await until(() =>
                js(`
                    !document.body.hasAttribute("aria-busy") &&
                    (new URL(location.href).searchParams.get("direction") || "none") === ${JSON.stringify(state)}
                `),
            );

            const expected =
                state === "desc" ? "Sort brand 041" : "Sort brand 001";

            assert.equal(await firstBrand(), expected);

            assert.equal(
                await js(`
                    document
                        .querySelector('.pagination-number[aria-current="page"]')
                        .textContent
                        .trim()
                `),
                "1",
            );
            assert.ok(
                await js(`
                    (() => {
                        const nav = document.querySelector(".pagination-controls");

                        const items = [...nav.children].filter(
                            (el) => getComputedStyle(el).display !== "none"
                        );

                        const centers = items.map((el) => {
                            const rect = el.getBoundingClientRect();
                            return rect.y + rect.height / 2;
                        });

                        return (
                            nav.getBoundingClientRect().width <= innerWidth &&
                            centers.every((y) => Math.abs(y - centers[0]) < 1)
                        );
                    })()
                `),
                "pagination items stay on one row and fit mobile",
            );

            assert.equal(
                await js(
                    'new URL(location.href).searchParams.has("page")',
                ),
                false,
            );

            assert.equal(
                await js(
                    'new URL(location.href).searchParams.get("q")',
                ),
                "Sort brand",
            );

            assert.equal(
                await js(
                    'document.querySelectorAll("thead th")[1].getAttribute("aria-sort")',
                ),
                state === "asc"
                    ? "ascending"
                    : state === "desc"
                        ? "descending"
                        : "none",
            );
        }

        await js("history.back()");

        await until(() =>
            js(`
                new URL(location.href).searchParams.get("direction") === "desc" &&
                !document.body.hasAttribute("aria-busy")
            `),
        );

        assert.equal(await firstBrand(), "Sort brand 041");

        await js("history.forward()");

        await until(() =>
            js(`
                !new URL(location.href).searchParams.has("sort") &&
                !document.body.hasAttribute("aria-busy")
            `),
        );

        for (const theme of ["light", "dark"]) {
            await js(`
                document.documentElement.dataset.theme = ${JSON.stringify(theme)}
            `);

            assert.equal(
                await js(
                    'getComputedStyle(document.querySelector(".table-pagination")).borderTopWidth',
                ),
                theme === "dark" ? "0px" : "1px",
            );

            assert.ok(
                await js(`
                    Array.from(document.querySelectorAll("[data-sort-link]")).every(a => {
                        const label = a.querySelector("span").getBoundingClientRect();
                        const icon = a.querySelector("svg").getBoundingClientRect();
                        const rect = a.getBoundingClientRect();

                        return (
                            icon.width === 20 &&
                            icon.height === 20 &&
                            Math.abs(
                                (label.y + label.height / 2) -
                                (icon.y + icon.height / 2)
                            ) < 1 &&
                            icon.left >= label.right &&
                            Math.abs(rect.right - icon.right - 20) < 1
                        );
                    })
                `),
                "20px icons aligned right on one row",
            );
        }

        await js(`
            document.querySelectorAll("thead [data-sort-link]")[1].click()
        `);

        await until(() =>
            js(`
                new URL(location.href).searchParams.get("direction") === "asc" &&
                !document.body.hasAttribute("aria-busy")
            `),
        );

        await js(`
            document.querySelector('a.pagination-number[href*="page=2"]').click()
        `);

        await until(() =>
            js(`
                new URL(location.href).searchParams.get("page") === "2" &&
                !document.body.hasAttribute("aria-busy")
            `),
        );

        assert.equal(await firstBrand(), "Sort brand 011");

        await js(`
            const size = document.querySelector("[data-page-size]");
            size.value = "20";
            size.dispatchEvent(new Event("change", { bubbles: true }));
        `);

        await until(() =>
            js(`
                new URL(location.href).searchParams.get("page_size") === "20" &&
                !document.body.hasAttribute("aria-busy")
            `),
        );

        assert.equal(
            await js('new URL(location.href).searchParams.get("direction")'),
            "asc",
        );

        assert.equal(await firstBrand(), "Sort brand 001");

        await js(`
            const q = document.querySelector('input[name="q"]');
            q.value = "Sort brand 00";
            q.form.requestSubmit();
        `);

        await until(() =>
            js(`
                new URL(location.href).searchParams.get("q") === "Sort brand 00" &&
                !document.body.hasAttribute("aria-busy")
            `),
        );

        assert.equal(
            await js('new URL(location.href).searchParams.get("direction")'),
            "asc",
        );

        assert.equal(
            await js('document.querySelectorAll("tbody tr").length'),
            9,
        );


        await navigate('/brands?q=Sort+brand&sort=name&direction=asc&page_size=10');
        assert.ok(await js(`Array.from(document.querySelectorAll('.table-pagination input,.table-pagination select,.pagination-arrow,.pagination-number')).filter(el=>getComputedStyle(el).display!=='none'&&el.type!=='hidden').every(el=>Math.abs(el.getBoundingClientRect().height-32)<1)`),'paging controls are 32px high');
        await js(`const picker=document.querySelector('[data-page-number]');picker.value='3';picker.dispatchEvent(new Event('change',{bubbles:true}))`);
        await until(()=>js(`new URL(location.href).searchParams.get('page')==='3'&&!document.body.hasAttribute('aria-busy')`));
        assert.equal(await firstBrand(),'Sort brand 021');
        await js(`document.querySelector('a[aria-label="Last page"]').click()`);
        await until(()=>js(`new URL(location.href).searchParams.get('page')==='5'&&!document.body.hasAttribute('aria-busy')`));
        assert.equal(await firstBrand(),'Sort brand 041');
        assert.ok(await js(`!!document.querySelector('[aria-label="Last page"][aria-disabled="true"]')`));
        await js(`document.querySelector('a[aria-label="First page"]').click()`);
        await until(()=>js(`new URL(location.href).searchParams.get('page')==='1'&&!document.body.hasAttribute('aria-busy')`));
        assert.equal(await firstBrand(),'Sort brand 001');
        await navigate('/brands?q=Jump+brand&sort=name&direction=asc&page_size=10');
        assert.equal(await js(`document.querySelectorAll('[data-page-jump-form] select').length`),0);
        assert.equal(await js(`document.querySelector('[data-page-jump-form] input[name="page"]').max`),'101');
        await js(`const input=document.querySelector('[data-page-jump-form] input[name="page"]');input.value='101';input.form.requestSubmit()`);
        await until(()=>js(`new URL(location.href).searchParams.get('page')==='101'&&!document.body.hasAttribute('aria-busy')`));
        assert.equal(await firstBrand(),'Jump brand 1001');
        assert.ok(await js(`!!document.querySelector('[aria-label="Last page"][aria-disabled="true"]')`));
        await navigate("/inventory?page_size=10");

        await js(`
            window.sortDraftKey = document.querySelector(
                "[data-inventory-adjust] [name=key]"
            ).value;

            document.querySelector(
                "[data-inventory-adjust] [name=delta]"
            ).value = "17";
        `);

        for (const state of ["asc", "desc", "none"]) {
            await js(`
                document.querySelectorAll(
                    "[data-inventory-results] [data-sort-link]"
                )[3].click()
            `);

            await until(() =>
                js(`
                    !document.querySelector("[data-inventory-results]").hidden &&
                    (new URL(location.href).searchParams.get("direction") || "none") === ${JSON.stringify(state)}
                `),
            );

            assert.equal(
                await js(
                    'document.querySelector("[data-inventory-adjust] [name=delta]").value',
                ),
                "17",
            );

            assert.ok(
                await js(`
                    document.querySelector(
                        "[data-inventory-adjust] [name=key]"
                    ).value === window.sortDraftKey
                `),
            );
        }

        await js(`
            const warehouse = document.querySelector("#inventory-filter-warehouse");

            warehouse.value = warehouse.options[1].value;

            warehouse.dispatchEvent(
                new Event("change", { bubbles: true })
            );
        `);

        await until(() =>
            js(`
                new URL(location.href).searchParams.has("warehouse_id") &&
                !document.querySelector("[data-inventory-results]").hidden
            `),
        );

        assert.equal(
            await js('new URL(location.href).searchParams.has("sort")'),
            false,
        );

        assert.equal(
            await js(
                'document.querySelector("[data-inventory-adjust] [name=delta]").value',
            ),
            "17",
        );

        await js(`
            document.querySelectorAll(
                "[data-inventory-results] [data-sort-link]"
            )[3].click()
        `);

        await until(() =>
            js(`
                new URL(location.href).searchParams.get("direction") === "asc" &&
                !document.querySelector("[data-inventory-results]").hidden
            `),
        );

        assert.equal(
            await js('new URL(location.href).searchParams.has("warehouse_id")'),
            true,
        );


        await js(`document.querySelector('a[aria-label="Last page"]').click()`);
        await until(()=>js(`new URL(location.href).searchParams.get('page')==='3'&&!document.querySelector('[data-inventory-results]').hidden`));
        assert.equal(await js(`document.querySelector('[data-inventory-adjust] [name=delta]').value`),'17');
        await js(`const picker=document.querySelector('[data-page-number]');picker.value='2';picker.dispatchEvent(new Event('change',{bubbles:true}))`);
        await until(()=>js(`new URL(location.href).searchParams.get('page')==='2'&&!document.querySelector('[data-inventory-results]').hidden`));
        assert.equal(await js(`document.querySelector('[data-inventory-adjust] [name=delta]').value`),'17');
        assert.ok(await js(`document.querySelector('[data-inventory-adjust] [name=key]').value===window.sortDraftKey`));
        console.log(
            JSON.stringify({
                viewport: [width, height],
                cycle: true,
                history: true,
                globalPagination: true,
                search: true,
                pageSize: true,
                firstLast: true,
                jumpPage: true,
                largePageInput: true,
                controls32px: true,
                icons20px: true,
                headerSingleLine: true,
                inventoryDraftPreserved: true,
                filterAfterClear: true,
            }),
        );
    }
} finally {
    ws?.close();

    chrome.kill("SIGTERM");

    await new Promise((resolve) => chrome.once("exit", resolve));
}
