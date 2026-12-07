import type { ComponentPropsWithRef } from 'react'
import { buttonClass, type ButtonVariant } from './buttonClass'

type Props = ComponentPropsWithRef<'button'> & { variant?: ButtonVariant }

export function Button({ variant, className, type = 'button', ...props }: Props) {
  return <button type={type} className={buttonClass(variant, className)} {...props} />
}
