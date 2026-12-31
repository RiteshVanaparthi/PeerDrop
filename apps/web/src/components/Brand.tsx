interface BrandMarkProps {
  readonly className?: string;
}

export function BrandMark({ className = 'size-8' }: BrandMarkProps) {
  return (
    <svg
      viewBox="0 0 64 64"
      className={className}
      role="img"
      aria-label="PeerDrop"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
    >
      <rect width="64" height="64" rx="17" fill="#0A101E" />
      <rect
        x="1"
        y="1"
        width="62"
        height="62"
        rx="16"
        stroke="url(#brand-ring)"
        strokeOpacity="0.7"
        strokeWidth="2"
      />
      <circle cx="20" cy="22" r="5" fill="#4EE6F5" />
      <circle cx="44" cy="42" r="5" fill="#8B6CFF" />
      <path
        d="M24 25.5 40 38.5"
        stroke="url(#brand-line)"
        strokeWidth="3.5"
        strokeLinecap="round"
      />
      <path
        d="M40 25.5 24 38.5"
        stroke="#E9EFFC"
        strokeOpacity="0.82"
        strokeWidth="3.5"
        strokeLinecap="round"
      />
      <defs>
        <linearGradient
          id="brand-ring"
          x1="8"
          y1="6"
          x2="56"
          y2="58"
          gradientUnits="userSpaceOnUse"
        >
          <stop stopColor="#4C8DFF" />
          <stop offset="0.55" stopColor="#4EE6F5" />
          <stop offset="1" stopColor="#8B6CFF" />
        </linearGradient>
        <linearGradient
          id="brand-line"
          x1="24"
          y1="25"
          x2="40"
          y2="39"
          gradientUnits="userSpaceOnUse"
        >
          <stop stopColor="#4EE6F5" />
          <stop offset="1" stopColor="#8B6CFF" />
        </linearGradient>
      </defs>
    </svg>
  );
}
