import {LookupSearch} from './remote-lookup.ts';
import {setActionButton} from '../shared/button.ts';

export function initializeTags(signal: AbortSignal): void {
    for (const picker of document.querySelectorAll<HTMLElement>('[data-tag-picker]')) {
        const search=picker.querySelector<HTMLInputElement>('[data-tag-search]');
        if(!search)continue;
        search.hidden=false;
        if(!picker.dataset.lookupUrl)continue;
        const messages: Record<string,string>=JSON.parse(document.body.dataset.validationMessages||'{}');
        const t=(key:string)=>messages[key]||key;
        const client=new LookupSearch(signal);
        const selected=document.createElement('div'), results=document.createElement('div'), state=document.createElement('p');
        selected.className=results.className='mt-3 flex max-h-48 flex-wrap gap-2 overflow-y-auto py-1';
        state.setAttribute('role','status');state.className='text-xs text-slate-500';
        const more=document.createElement('button');more.type='button';more.className='btn btn-secondary btn-small';setActionButton(more,t('Load more'),'chevron-down');more.hidden=true;
        for(const label of picker.querySelectorAll<HTMLElement>('[data-tag-option]')){
            const input=label.querySelector<HTMLInputElement>('input')!;
            if(input.checked)selected.append(label);else label.remove();
        }
        picker.querySelector('div')?.remove();
        picker.querySelector('[data-tag-empty]')?.remove();
        picker.append(selected,results,state,more);
        let timer:ReturnType<typeof setTimeout>|undefined,cursor='',query='';
        function pin(label:HTMLElement){const input=label.querySelector<HTMLInputElement>('input')!;
            input.addEventListener('change',()=>{
                if(input.checked){
                    if(selected.querySelectorAll('input:checked').length>=50){input.checked=false;state.textContent=t('Choose at most 50 tags.');return;}
                    selected.append(label);
                }else results.append(label);
            },{signal});
        }
        selected.querySelectorAll<HTMLElement>('[data-tag-option]').forEach(pin);
        async function load(next=''){
            const url=new URL(picker.dataset.lookupUrl!,location.href);url.searchParams.set('q',query);if(next)url.searchParams.set('cursor',next);
            state.textContent=t('Loading…');more.hidden=true;
            try{
                const page=await client.load(url);if(!page)return;
                results.replaceChildren();
                const chosen=new Set([...selected.querySelectorAll<HTMLInputElement>('input:checked')].map(i=>i.value));
                for(const item of page.items){if(chosen.has(item.id))continue;
                    const label=document.createElement('label');label.className='tag-choice';label.dataset.tagOption='';
                    const checkbox=document.createElement('input');checkbox.type='checkbox';checkbox.name='tags';checkbox.value=item.id;
                    label.append(checkbox,document.createTextNode(item.label));pin(label);results.append(label);
                }
                cursor=page.next_cursor||'';setActionButton(more,t('Load more'),'chevron-down');more.hidden=!cursor;
                state.textContent=page.items.length?'':t('No results found.');
            }catch{state.textContent=t('Could not load choices.');setActionButton(more,t('Retry'),'refresh');more.hidden=false;}
        }
        search.addEventListener('input',()=>{client.cancel();clearTimeout(timer);query=search.value;cursor='';timer=setTimeout(()=>void load(),250);},{signal});
        more.addEventListener('click',()=>void load(cursor),{signal});
        signal.addEventListener('abort',()=>clearTimeout(timer),{once:true});
        void load();
    }
}
