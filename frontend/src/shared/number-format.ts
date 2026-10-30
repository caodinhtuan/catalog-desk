export const numbers = {
    raw(value: string | null | undefined) {
        return String(value ?? '').replaceAll(',', '');
    },
    format(value: string | null | undefined) {
        const raw = this.raw(value);
        if (!/^-?\d+$/.test(raw)) return raw;
        return raw.replace(/\B(?=(\d{3})+(?!\d))/g, ',');
    },
};

