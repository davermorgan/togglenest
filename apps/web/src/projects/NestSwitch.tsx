// The flag switch, in the brand (ADR 0018): off is an egg in the nest, on is
// a chick that has hatched. A button with role="switch", so it's announced
// and tested like any other switch; the words beside it say the state too,
// as the drawing never does that alone (ADR 0018, ADR 0020).

const EGG = "M0-100C55-100 80-30 80 20C80 70 45 100 0 100C-45 100-80 70-80 20C-80-30-55-100 0-100Z";
const SPOTS: [number, number, number][] = [
  [-26, -44, 8],
  [18, -62, 6],
  [34, -14, 9],
  [-44, 6, 6],
  [-4, 2, 7],
  [-30, 48, 9],
  [22, 46, 6],
];

export function NestSwitch({
  checked,
  onChange,
  label,
  disabled = false,
}: {
  checked: boolean;
  onChange: (checked: boolean) => void;
  /** The accessible name, e.g. "new-checkout in Production". */
  label: string;
  disabled?: boolean;
}) {
  return (
    <span className="flex items-center gap-2">
      <button
        type="button"
        role="switch"
        aria-checked={checked}
        aria-label={label}
        disabled={disabled}
        onClick={() => onChange(!checked)}
        className="nest-switch"
      >
        <svg viewBox="0 0 120 68" width="60" height="34" aria-hidden="true" focusable="false">
          <rect className="track" x="0" y="4" width="104" height="60" rx="30" />
          <g className="knob">
            <g className="egg" transform="translate(30 34) scale(.235)">
              <path d={EGG} fill="#fff" />
              {SPOTS.map(([cx, cy, r]) => (
                <circle key={`${cx},${cy}`} cx={cx} cy={cy} r={r} fill="#3e95a0" />
              ))}
            </g>
            <g className="chick">
              <circle cx="30" cy="34" r="23" fill="#ffcb2d" />
              <circle cx="35" cy="28" r="4.2" fill="#0b2e3b" />
              <path
                transform="translate(51 35) scale(1.05)"
                d="M0-8L20 0L0 8Z"
                fill="#f4681e"
                stroke="#f4681e"
                strokeWidth="4"
                strokeLinejoin="round"
              />
            </g>
          </g>
        </svg>
      </button>
      <span aria-hidden="true" className="text-xs text-stone-600">
        {checked ? "On · hatched" : "Off · in the nest"}
      </span>
    </span>
  );
}
