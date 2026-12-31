interface TrustCardProps {
  readonly className?: string;
  readonly icon: React.ReactNode;
  readonly index: string;
  readonly title: string;
  readonly body: string;
  readonly footnote: string;
}

export function TrustCard({ className = '', icon, index, title, body, footnote }: TrustCardProps) {
  return (
    <article className={`glass-panel flex flex-col p-6 sm:p-7 ${className}`}>
      <div className="flex items-center justify-between gap-4">
        <div className="flex size-11 items-center justify-center rounded-2xl border border-pd-cyan/15 bg-pd-cyan/[0.06] text-pd-cyan">
          {icon}
        </div>
        <span className="font-mono text-[0.64rem] tracking-[0.2em] text-mist-400">{index}</span>
      </div>
      <h3 className="mt-6 text-xl font-semibold tracking-[-0.03em] text-mist-50">{title}</h3>
      <p className="mt-3 text-sm leading-7 text-mist-300">{body}</p>
      <p className="mt-5 border-t border-white/8 pt-4 font-mono text-[0.66rem] leading-5 text-mist-400">
        {footnote}
      </p>
    </article>
  );
}

interface PrimitiveRowProps {
  readonly label: string;
  readonly value: string;
  readonly detail: string;
}

export function PrimitiveRow({ label, value, detail }: PrimitiveRowProps) {
  return (
    <div className="flex items-center justify-between gap-4 rounded-2xl border border-white/8 bg-white/[0.025] px-4 py-3.5">
      <div>
        <dt className="font-mono text-[0.6rem] tracking-[0.14em] text-mist-400 uppercase">
          {label}
        </dt>
        <dd className="mt-1 text-sm font-semibold text-mist-50">{value}</dd>
      </div>
      <span className="text-right font-mono text-[0.62rem] text-mist-400">{detail}</span>
    </div>
  );
}
