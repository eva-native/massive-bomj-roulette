import { GameCover } from './GameCover'

export function CatalogArt({ title, cover, subtitle, movie }: { title: string; cover?: string; subtitle?: string; movie?: boolean }) {
  const words = title.trim().split(/\s+/)
  const initials = words.length === 1 ? title.slice(0, 2) : words.slice(0, 4).map((word) => word[0]).join('')
  const index = patternFor(title)
  const color = ['#F97316', '#3B82F6', '#10B981', '#8B5CF6'][index]
  const patterns = [
    <path d="M0 40H320M0 80H320M0 120H320M0 160H320M64 0V200M128 0V200M192 0V200M256 0V200" stroke={color} opacity=".16" />,
    <path d="M-20 200L180 0M60 200L260 0M140 200L340 0" stroke={color} opacity=".18" strokeWidth="14" />,
    <g fill="none" stroke={color}><circle cx="255" cy="45" r="70" opacity=".22" strokeWidth="10" /><circle cx="255" cy="45" r="40" opacity=".35" strokeWidth="6" /></g>,
    <g fill={color}><rect x="210" y="20" width="90" height="50" rx="6" opacity=".2" /><rect x="240" y="85" width="60" height="60" rx="6" opacity=".14" /></g>,
  ]
  return <div className="catalog-art">
    <svg viewBox="0 0 320 200" className="block size-full" aria-hidden>
      <rect width="320" height="200" fill="#131922" />
      {patterns[movie ? 3 : index]}
      <rect width="8" height="200" fill={color} />
      <rect x="24" y="24" width="44" height="6" rx="3" fill={color} />
      <text x="24" y="128" fill="#F8FAFC" className="font-mono" fontWeight="700" fontSize="34" letterSpacing="1">{initials.toLocaleUpperCase('ru')}</text>
      <text x="24" y="162" fill="#94A3B8" fontWeight="600" fontSize="14">{(subtitle ?? (cover ? 'Обложка игры' : 'MBR')).slice(0, 32)}</text>
    </svg>
    {cover && <GameCover url={cover} title={title} />}
  </div>
}

/** Pick one of the four patterns; FNV-1a keeps neighbouring titles apart (a plain first-letter key does not). */
function patternFor(title: string) {
  let hash = 2166136261
  for (const char of title) {
    hash ^= char.codePointAt(0) ?? 0
    hash = Math.imul(hash, 16777619)
  }
  return (hash >>> 9) % 4
}
