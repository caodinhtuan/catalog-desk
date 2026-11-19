import {mkdir, readdir, readFile, rm, writeFile} from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import path from 'node:path';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const coverageDir = path.join(root, 'coverage', 'v8');
if (process.argv.includes('--clean')) {
    await rm(coverageDir, {recursive: true, force: true});
    await mkdir(coverageDir, {recursive: true});
    process.exit(0);
}
const reports = (await readdir(coverageDir)).filter(file => file.endsWith('.json'));
const reportData = await Promise.all(reports.map(async report =>
    JSON.parse(await readFile(path.join(coverageDir, report), 'utf8'))
));
const scripts = new Map();

for (const data of reportData) {
    for (const script of data.result ?? []) {
        if (!script.url.startsWith('file://')) continue;
        const filename = fileURLToPath(script.url);
        if (!filename.startsWith(path.join(root, 'frontend', 'src') + path.sep) || !filename.endsWith('.ts')) continue;
        const executions = scripts.get(filename) ?? [];
        executions.push(script);
        scripts.set(filename, executions);
    }
}

const files = await Promise.all([...scripts].map(async ([filename, executions]) => {
    const source = await readFile(filename, 'utf8');
    const starts = [0];
    for (let index = 0; index < source.length; index++) if (source[index] === '\n') starts.push(index + 1);
    const counts = starts.map(() => 0);
    for (const script of executions) {
        const ranges = (script.functions ?? []).flatMap(fn => fn.ranges ?? []);
        ranges.sort((a, b) => (a.endOffset - a.startOffset) - (b.endOffset - b.startOffset));
        starts.forEach((offset, index) => {
            const innermost = ranges.find(range => offset >= range.startOffset && offset < range.endOffset);
            counts[index] += innermost?.count ?? 0;
        });
    }
    return [filename, counts];
}));

const lines = [];
for (const [filename, counts] of files.toSorted(([a], [b]) => a.localeCompare(b))) {
    lines.push(`SF:${filename}`);
    counts.forEach((count, index) => lines.push(`DA:${index + 1},${count}`));
    lines.push('end_of_record');
}
await writeFile(path.join(root, 'coverage', 'lcov.info'), `${lines.join('\n')}\n`);
console.log(`Wrote LCOV for ${files.length} directly imported TypeScript files.`);
