import { forgetBroken, markBroken, useBrokenImages } from '@/lib/brokenImages'
import { cn } from '@/lib/cn'
import { itemEmoji, itemPicture, kindEmoji } from '@/lib/items'

/**
 * The judge's picture, the bundled picture, or an emoji. The page remembers
 * failed URLs (lib/brokenImages), so other icons do not request them again.
 */
export function ItemIcon({
  defId,
  kind,
  icons,
  size = 'md',
}: {
  defId: string
  kind: string
  icons?: Record<string, string>
  size?: 'sm' | 'md' | 'lg'
}) {
  const isBroken = useBrokenImages()
  const box = { sm: 'size-5 text-base', md: 'size-8 text-2xl', lg: 'size-16 text-4xl' }[size]
  const url = itemPicture(defId, icons?.[defId], isBroken)
  if (url) {
    return (
      <img
        // A new element per link: a late error of the previous picture cannot mark this one.
        key={url}
        src={url}
        alt=""
        loading="lazy"
        referrerPolicy="no-referrer"
        onError={() => markBroken(url)}
        onLoad={() => forgetBroken(url)}
        className={cn(box, 'shrink-0 rounded object-cover')}
      />
    )
  }
  return (
    <span aria-hidden className={cn(box, 'inline-flex shrink-0 items-center justify-center leading-none')}>
      {itemEmoji[defId] ?? kindEmoji[kind] ?? '❔'}
    </span>
  )
}
