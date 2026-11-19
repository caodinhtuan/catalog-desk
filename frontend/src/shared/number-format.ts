export const numbers = {
    raw(value: string | null | undefined) {
        return String(value ?? '').replaceAll(',', '');
    },
    format(value: string | null | undefined) {
        const raw = this.raw(value);
        if (!/^-?\d+$/.test(raw)) return raw;
        const negative = raw.startsWith('-');
        const digits = negative ? raw.slice(1) : raw;
        let grouped = '';
        for (let index = 0; index < digits.length; index++) {
            if (index > 0 && (digits.length - index) % 3 === 0) grouped += ',';
            grouped += digits[index];
        }
        return negative ? `-${grouped}` : grouped;
    },
};

