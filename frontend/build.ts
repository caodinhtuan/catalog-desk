import {copyFile, mkdir} from "node:fs/promises";
import {build} from "esbuild";

const output = new URL("../internal/web/view/static/", import.meta.url);
await mkdir(output, {recursive: true});
await build({
    entryPoints: [new URL("./src/main.ts", import.meta.url).pathname],
    outfile: new URL("app.js", output).pathname,
    bundle: true, minify: true, target: "es2022", format: "iife",
});
await build({
    entryPoints: [new URL("./src/invoice.ts", import.meta.url).pathname],
    outfile: new URL("invoice.js", output).pathname,
    bundle: true, minify: true, target: "es2022", format: "iife",
});
await Promise.all(["favicon.svg", "favicon.ico"].map(name =>
    copyFile(new URL(`./images/${name}`, import.meta.url), new URL(name, output)),
));
