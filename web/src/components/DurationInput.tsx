import { digits, type HMS } from '@/lib/hours'
import { Input, RequiredMark } from './ui'

/** Hours, minutes and seconds in three small fields; only digits go in. */
export function DurationInput({
  label,
  value,
  onChange,
  disabled,
  required = false,
  stacked = false,
  clock = false,
}: {
  label: string
  value: HMS
  onChange: (v: HMS) => void
  disabled?: boolean
  /** Marks it «обязательно»; any one of the three parts may hold the time, so the inputs are not `required`. */
  required?: boolean
  stacked?: boolean
  clock?: boolean
}) {
  const part = (key: keyof HMS, unit: string, name: string, max?: number) => (
    <label className={clock ? 'min-w-0' : stacked ? 'flex min-w-0 flex-col items-center gap-1 text-[11px]' : 'flex items-center gap-1'}>
      <Input
        aria-label={`${label}: ${name}`}
        inputMode="numeric"
        className={clock ? 'w-full min-w-0 px-1 text-center font-mono' : stacked ? 'min-w-0 text-center font-mono' : 'w-16 font-mono'}
        maxLength={max === undefined ? 5 : 2}
        value={value[key]}
        disabled={disabled}
        onChange={(e) => onChange({ ...value, [key]: digits(e.target.value) })}
      />
      {!clock && <span className="text-muted">{stacked ? unit[0]?.toUpperCase() + unit.slice(1) : unit}</span>}
    </label>
  )
  return (
    <fieldset className="flex min-w-0 flex-col gap-1 text-sm">
      <legend className={clock ? 'mb-2 text-[11px] text-sub' : stacked ? 'mb-2 text-xs font-semibold uppercase tracking-wider text-sub' : 'mb-1 font-medium'}>
        {clock ? 'Установить время таймера (ЧЧ : ММ : СС)' : label}
        {required && <RequiredMark />}
      </legend>
      <div className={clock ? 'grid max-w-56 grid-cols-[1fr_auto_1fr_auto_1fr] items-center gap-2 font-mono' : stacked ? 'grid grid-cols-3 gap-2' : 'flex flex-wrap items-center gap-2'}>
        {part('h', 'ч', 'часы')}
        {clock && <span aria-hidden className="text-dim">:</span>}
        {part('m', 'мин', 'минуты', 59)}
        {clock && <span aria-hidden className="text-dim">:</span>}
        {part('s', 'с', 'секунды', 59)}
      </div>
    </fieldset>
  )
}
