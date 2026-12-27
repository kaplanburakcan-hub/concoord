import { useLayoutEffect, useRef } from "react";
import { formatTRAmount } from "../lib/money";

// Yazdıkça binlik ayraç koyan tutar alanı. Ortadan düzeltme yapılırken imleç
// sona atlamasın diye imlecin solundaki rakam/virgül sayısı korunur.
export default function MoneyInput({ value, onChange, className, testId, placeholder, disabled }: {
  value: string; onChange: (v: string) => void; className: string; testId?: string; placeholder?: string; disabled?: boolean;
}) {
  const ref = useRef<HTMLInputElement>(null);
  const anlamli = useRef<number | null>(null);

  useLayoutEffect(() => {
    const el = ref.current;
    if (!el || anlamli.current == null || document.activeElement !== el) return;
    let pos = 0;
    for (let n = 0; pos < value.length && n < anlamli.current; pos++) {
      if (/[\d,]/.test(value[pos])) n++;
    }
    el.setSelectionRange(pos, pos);
    anlamli.current = null;
  });

  return (
    <input
      ref={ref}
      type="text"
      inputMode="decimal"
      autoComplete="off"
      data-testid={testId}
      disabled={disabled}
      placeholder={placeholder}
      className={`${className} tabular-nums`}
      value={value}
      onChange={(e) => {
        const caret = e.target.selectionStart ?? e.target.value.length;
        anlamli.current = e.target.value.slice(0, caret).replace(/[^\d,]/g, "").length;
        onChange(formatTRAmount(e.target.value));
      }}
    />
  );
}
