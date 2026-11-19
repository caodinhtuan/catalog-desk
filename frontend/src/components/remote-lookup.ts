export interface LookupItem {
    id: string;
    label: string;
    status?: string;
    parent_id?: string
}

export interface LookupPage {
    items: LookupItem[];
    has_more: boolean;
    next_cursor?: string
}

// One generation per search/filter. Abort alone is insufficient when a response
// has already reached the client or a transport ignores cancellation.
export class LookupSearch {
    private controller: AbortController | null = null;
    private generation = 0;

    constructor(private readonly signal: AbortSignal) {
        signal.addEventListener('abort', () => this.cancel(), {once: true});
    }

    cancel(): void {
        this.generation++;
        this.controller?.abort();
    }

    async load(url: URL): Promise<LookupPage | null> {
        this.cancel();
        if (this.signal.aborted) return null;
        const generation = this.generation;
        const request = new AbortController();
        this.controller = request;
        try {
            const response = await fetch(url, {signal: request.signal, headers: {Accept: 'application/json'}});
            if (!response.ok ||
                !response.headers.get('content-type')?.includes('application/json'))
                throw new Error('Lookup failed');
            const page = await response.json() as LookupPage;
            if (this.signal.aborted || request.signal.aborted || generation !== this.generation) return null;
            if (!Array.isArray(page.items) || page.items.length > 50) throw new Error('Invalid lookup response');
            return page;
        } catch (error) {
            if (this.signal.aborted || request.signal.aborted || generation !== this.generation) return null;
            throw error;
        }
    }
}
