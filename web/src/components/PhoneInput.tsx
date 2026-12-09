import { useId } from 'react';
import { Phone } from 'lucide-react';

export interface CountryDialOption {
  iso: string;
  name: string;
  dial: string;
  placeholder: string;
}

export const COUNTRY_DIALS: CountryDialOption[] = [
  { iso: 'MX', name: 'México', dial: '+52', placeholder: '999 123 4567' },
  { iso: 'US', name: 'EE. UU. / Canadá', dial: '+1', placeholder: '555 234 5678' },
  { iso: 'CO', name: 'Colombia', dial: '+57', placeholder: '300 123 4567' },
  { iso: 'AR', name: 'Argentina', dial: '+54', placeholder: '11 2345 6789' },
  { iso: 'CL', name: 'Chile', dial: '+56', placeholder: '9 1234 5678' },
  { iso: 'PE', name: 'Perú', dial: '+51', placeholder: '987 654 321' },
  { iso: 'ES', name: 'España', dial: '+34', placeholder: '612 345 678' },
  { iso: 'GT', name: 'Guatemala', dial: '+502', placeholder: '5123 4567' },
  { iso: 'CR', name: 'Costa Rica', dial: '+506', placeholder: '8123 4567' },
  { iso: 'EC', name: 'Ecuador', dial: '+593', placeholder: '99 123 4567' },
  { iso: 'PA', name: 'Panamá', dial: '+507', placeholder: '6123 4567' },
  { iso: 'SV', name: 'El Salvador', dial: '+503', placeholder: '7123 4567' },
  { iso: 'HN', name: 'Honduras', dial: '+504', placeholder: '9123 4567' },
  { iso: 'UY', name: 'Uruguay', dial: '+598', placeholder: '91 234 567' },
];

interface PhoneInputProps {
  label?: string;
  helperText?: string;
  countryCode: string;
  localNumber: string;
  onCountryChange: (dial: string) => void;
  onLocalNumberChange: (digits: string) => void;
  required?: boolean;
  disabled?: boolean;
}

/**
 * Construye el formato E.164 (+529991234567) ocultando la complejidad al usuario final.
 */
export function buildE164Phone(dial: string, localNumber: string): string {
  const digits = localNumber.replace(/\D/g, '');
  if (!digits) return '';
  return `${dial}${digits}`;
}

export function PhoneInput({
  label = 'Número de teléfono',
  helperText,
  countryCode,
  localNumber,
  onCountryChange,
  onLocalNumberChange,
  required = true,
  disabled = false,
}: PhoneInputProps) {
  const inputId = useId();
  const selectId = useId();
  const selected = COUNTRY_DIALS.find((c) => c.dial === countryCode) ?? COUNTRY_DIALS[0];

  return (
    <div className="space-y-1.5">
      {label && (
        <label htmlFor={inputId} className="block text-sm font-medium text-slate-700">
          {label}
        </label>
      )}
      <div className="flex items-stretch gap-2">
        <div className="w-[104px] shrink-0">
          <label htmlFor={selectId} className="sr-only">
            Lada del país
          </label>
          <select
            id={selectId}
            disabled={disabled}
            value={countryCode}
            onChange={(e) => onCountryChange(e.target.value)}
            aria-label="Seleccionar país y lada"
            className="min-h-[44px] w-full rounded-xl border border-slate-300 bg-slate-50 px-2.5 py-2 text-sm font-semibold text-slate-800 transition-colors hover:bg-slate-100 focus:border-indigo-500 focus:bg-white cursor-pointer"
          >
            {COUNTRY_DIALS.map((c) => (
              <option key={c.iso} value={c.dial}>
                {c.iso} {c.dial}
              </option>
            ))}
          </select>
        </div>

        <div className="relative min-w-0 flex-1">
          <Phone
            aria-hidden="true"
            className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400"
          />
          <input
            id={inputId}
            type="tel"
            inputMode="tel"
            autoComplete="tel-national"
            required={required}
            disabled={disabled}
            value={localNumber}
            onChange={(e) => onLocalNumberChange(e.target.value.replace(/[^\d\s-]/g, ''))}
            placeholder={selected.placeholder}
            className="min-h-[44px] w-full rounded-xl border border-slate-300 bg-white pl-9 pr-3.5 py-2 text-base sm:text-sm text-slate-900 placeholder:text-slate-400 transition-colors focus:border-indigo-500"
          />
        </div>
      </div>
      {helperText && <p className="text-xs text-slate-500">{helperText}</p>}
    </div>
  );
}
