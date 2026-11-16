import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {transform} from 'esbuild';
import vm from 'node:vm';

const source = (await transform(
        await readFile(new URL('../../frontend/src/components/remote-lookup.ts', import.meta.url), 'utf8'),
        {
            loader: 'ts',
            format: 'iife',
            globalName: 'Lookup'
        })
).code;
function fixture(){
 const requests: Array<{signal:AbortSignal;resolve:(r:unknown)=>void}>=[];
    const context = vm.createContext(
        {
            AbortController,
            fetch: (_url: URL, opts: { signal: AbortSignal }) => new Promise(resolve => requests.push({
                signal: opts.signal,
                resolve
            }))
        });
 vm.runInContext(source,context);
 const controller=new AbortController(),client=new context.Lookup.LookupSearch(controller.signal);
    const finish = (n: number, id: string, ok = true) => requests[n].resolve({
        ok,
        headers: {get: () => 'application/json'},
        json: async () => ({
            items: [{
                id,
                label: id
            }],
            has_more: false
        })
    });
 return {client,controller,requests,finish};
}
test('lookup ignores older responses even if transport completes after cancellation',async()=>{
    const f = fixture();
    const first = f.client.load(new URL('http://localhost/?q=old'));
    const latest = f.client.load(new URL('http://localhost/?q=new'));
    assert.equal(f.requests[0].signal.aborted, true);
    f.finish(1, 'new');
    assert.equal((await latest).items[0].id, 'new');
    f.finish(0, 'old');
    assert.equal(await first, null);
});
test('SPA abort and customer filter reset prevent pending lookup updates',async()=>{
    const f = fixture();
    const a = f.client.load(new URL('http://localhost/?customer_id=1'));
    f.client.cancel();
    f.finish(0, 'wrong-address');
    assert.equal(await a, null);
    const b = f.client.load(new URL('http://localhost/?customer_id=2'));
    f.controller.abort();
    f.finish(1, 'detached');
    assert.equal(await b, null);
    assert.equal(f.requests[1].signal.aborted, true);
});
test('lookup surfaces server failure and can retry',async()=>{
    const f = fixture();
    const a = f.client.load(new URL('http://localhost/'));
    f.finish(0, '', false);
    await assert.rejects(a, /Lookup failed/);
    const b = f.client.load(new URL('http://localhost/'));
    f.finish(1, 'retry');
    assert.equal((await b).items[0].id, 'retry');
});
