interface KupoLogoProps {
  size?: 'sm' | 'md' | 'lg';
  showWordmark?: boolean;
  className?: string;
}

const iconSizes = {
  sm: 'h-8 w-8',
  md: 'h-9 w-9',
  lg: 'h-11 w-11',
} as const;

const textSizes = {
  sm: 'text-lg',
  md: 'text-xl',
  lg: 'text-2xl',
} as const;

export function KupoLogo({ size = 'md', showWordmark = true, className = '' }: KupoLogoProps) {
  return (
    <span className={`inline-flex select-none items-center gap-2.5 ${className}`}>
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 64 64"
        fill="none"
        aria-hidden="true"
        className={`${iconSizes[size]} shrink-0 rounded-xl shadow-xs`}
      >
        <defs>
          <linearGradient id="kupo-mark-grad" x1="6" y1="6" x2="58" y2="58" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="#4F46E5" />
            <stop offset="100%" stopColor="#7C3AED" />
          </linearGradient>
        </defs>
        <rect width="64" height="64" rx="16" fill="url(#kupo-mark-grad)" />
        <path
          d="M15 22a4 4 0 0 1 4-4h26a4 4 0 0 1 4 4v5.5a4.5 4.5 0 0 0 0 9V42a4 4 0 0 1-4 4H19a4 4 0 0 1-4-4v-5.5a4.5 4.5 0 0 0 0-9V22Z"
          fill="#FFFFFF"
        />
        <path
          d="M24 24.5v15M24 32l7.5-7.5M27.2 29.2L33 39.5"
          stroke="#4F46E5"
          strokeWidth="3.6"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
        <circle cx="40.5" cy="27.5" r="3" fill="#7C3AED" />
        <circle cx="40.5" cy="36.5" r="2" fill="#A5B4FC" />
      </svg>
      {showWordmark && (
        <span
          className={`font-extrabold tracking-tight text-slate-900 ${textSizes[size]}`}
          style={{ fontFamily: 'var(--font-display)' }}
        >
          Kupo
        </span>
      )}
    </span>
  );
}
