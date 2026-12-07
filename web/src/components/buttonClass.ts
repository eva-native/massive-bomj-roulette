import { cn } from '@/lib/cn'

export type ButtonVariant = 'primary' | 'secondary' | 'discord' | 'success' | 'danger'

const variants: Record<ButtonVariant, string> = {
  primary: 'border border-[var(--button-primary-bg)] bg-[var(--button-primary-bg)] text-[color:var(--button-primary-text)] hover:bg-[var(--button-primary-hover)]',
  secondary: 'surface-2 text-main hover:border-[var(--border-strong)] hover:bg-[var(--bg-hover)]',
  success: 'border border-[var(--accent-success)] bg-[var(--accent-success)] text-white',
  danger: 'border border-[var(--accent-danger)] bg-[var(--accent-danger-soft)] text-danger',
  discord: 'bg-[#5865F2] text-white hover:bg-[#4752c4]',
}

/** Button styles, also used for links that look like buttons. */
export const buttonClass = (variant: ButtonVariant = 'primary', className?: string) =>
  cn(
    'inline-flex min-h-11 items-center justify-center gap-2 rounded-md px-4 py-2 text-sm font-semibold wrap-normal transition-colors md:min-h-9',
    'disabled:cursor-not-allowed disabled:opacity-50',
    variants[variant],
    className,
  )
