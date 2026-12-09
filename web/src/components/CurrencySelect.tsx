import { useId } from 'react';

export interface CurrencyOption {
  code: string;
  label: string;
  shortLabel: string;
}

export const CURRENCY_OPTIONS: CurrencyOption[] = [
  { code: 'MXN', label: 'MXN — Peso mexicano ($)', shortLabel: 'MXN ($)' },
  { code: 'USD', label: 'USD — Dólar estadounidense ($)', shortLabel: 'USD ($)' },
  { code: 'COP', label: 'COP — Peso colombiano ($)', shortLabel: 'COP ($)' },
  { code: 'ARS', label: 'ARS — Peso argentino ($)', shortLabel: 'ARS ($)' },
  { code: 'CLP', label: 'CLP — Peso chileno ($)', shortLabel: 'CLP ($)' },
  { code: 'PEN', label: 'PEN — Sol peruano (S/)', shortLabel: 'PEN (S/)' },
  { code: 'EUR', label: 'EUR — Euro (€)', shortLabel: 'EUR (€)' },
];

interface CurrencySelectProps {
  id?: string;
  label?: string;
  value: string;
  onChange: (code: string) => void;
  compact?: boolean;
  disabled?: boolean;
}

export function CurrencySelect({
  id,
  label = 'Moneda',
  value,
  onChange,
  compact = false,
  disabled = false,
}: CurrencySelectProps) {
  const generatedId = useId();
  const selectId = id ?? generatedId;

  return (
    <div>
      {label && (
        <label
          htmlFor={selectId}
          className={compact ? 'mb-1 block text-xs font-medium text-slate-700' : 'mb-1.5 block text-sm font-medium text-slate-700'}
        >
          {label}
        </label>
      )}
      <select
        id={selectId}
        disabled={disabled}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className="min-h-[44px] w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm text-slate-900 transition-colors focus:border-indigo-500 cursor-pointer"
      >
        {CURRENCY_OPTIONS.map((c) => (
          <option key={c.code} value={c.code}>
            {compact ? c.shortLabel : c.label}
          </option>
        ))}
      </select>
    </div>
  );
}
