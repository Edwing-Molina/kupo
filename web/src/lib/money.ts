/**
 * Convierte un texto decimal (ej. "125.50") a unidades mínimas enteras (centavos)
 * sin aritmética de punto flotante imprecisa.
 */
export function parseMoneyToCents(raw: string): number | null {
  const cleaned = raw.trim().replace(/,/g, '');
  if (!/^\d+(\.\d{1,2})?$/.test(cleaned)) {
    return null;
  }
  const [wholePart, fracPart = ''] = cleaned.split('.');
  const centsStr = fracPart.padEnd(2, '0');
  const whole = Number.parseInt(wholePart, 10);
  const cents = Number.parseInt(centsStr, 10);
  const total = whole * 100 + cents;
  if (!Number.isSafeInteger(total)) {
    return null;
  }
  return total;
}

export function formatCents(amount: number, currency = 'MXN'): string {
  const sign = amount < 0 ? '-' : '';
  const abs = Math.abs(Math.trunc(amount));
  const whole = Math.floor(abs / 100);
  const cents = String(abs % 100).padStart(2, '0');
  const formatted = `${sign}$${whole.toLocaleString('es-MX')}.${cents}`;
  return currency ? `${formatted} ${currency}` : formatted;
}

export function formatDateTimeLocal(isoUtc: string): string {
  const d = new Date(isoUtc);
  if (Number.isNaN(d.getTime())) return isoUtc;
  return d.toLocaleString('es-MX', {
    year: 'numeric',
    month: 'short',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}
