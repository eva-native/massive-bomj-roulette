import { useState } from 'react'
import { useItems } from '@/api/events'
import type { ItemDef } from '@/api/types.gen'
import { ItemIcon } from '@/components/ItemIcon'
import { CatalogArt } from '@/components/CatalogArt'
import { RuleText } from '@/components/RuleText'
import { Badge, ErrorText, Loading, Field, Input } from '@/components/ui'
import { cn } from '@/lib/cn'
import { kindLabels } from '@/lib/items'
import { RULES_URL } from '@/lib/links'
import { useEventContext } from './context'

export function RulesTab() {
  const { event } = useEventContext()
  const items = useItems(event.slug)
  const [search, setSearch] = useState('')
  const [category, setCategory] = useState('')

  if (items.isPending) return <Loading />
  if (items.isError) return <ErrorText error={items.error} />

  const query = search.trim().toLocaleLowerCase('ru')
  const shown = items.data.filter((it) => `${it.name} ${it.concept}`.toLocaleLowerCase('ru').includes(query))
  const total = (kind: string) => items.data.filter((it) => it.enabled && (kind === 'drop' ? it.kind === 'drop' : it.kind !== 'drop')).reduce((n, it) => n + it.weight, 0)
  return (
    <div className="flex flex-col gap-4">
      <div className="flat-panel flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-sm font-bold uppercase tracking-wider">Каталог предметов и эффектов</h2>
        <div role="group" aria-label="Виды предметов" className="no-scrollbar flex max-w-full gap-1.5 overflow-x-auto">
        {Object.entries({ '': 'Все', ...kindLabels }).map(([kind, label]) => <button key={kind} type="button" className="filter-pill"
          aria-pressed={category === kind} onClick={() => setCategory(kind)}>{kind === 'effect' ? 'Предметы' : label}</button>)}
        </div>
        <Field label="Найти предмет" className="w-full sm:max-w-64"><Input type="search" value={search} onChange={(e) => setSearch(e.target.value)} /></Field>
      </div>
      {!shown.some((it) => !category || it.kind === category) && <p role="status">Ничего не найдено.</p>}
      <div className="catalog-grid">
        {Object.keys(kindLabels).flatMap((kind) => shown.filter((it) => it.kind === kind && (!category || it.kind === category))
          .sort((a, b) => Number(b.enabled) - Number(a.enabled))).map((item) =>
          <ItemCard key={item.id} item={item} total={total(item.kind)} icons={event.settings.icons} />)}
      </div>
      <p className="text-xs text-sub">В каталоге указан базовый шанс по весам ивента. На колесе игрока шанс зависит от доступных ему предметов. Подробнее — в <a href={RULES_URL} target="_blank" rel="noreferrer" className="text-link underline">общих правилах ивента</a>.</p>
    </div>
  )
}

function ItemCard({ item, icons, total }: { item: ItemDef; icons: Record<string, string>; total: number }) {
  return (
    <article
      // A disabled item stays readable: a dashed border and the «выключен» badge mark it, not transparency.
      className={cn(
        'surface overflow-hidden rounded-lg',
        !item.enabled && 'border-dashed border-stone-300 dark:border-stone-700',
      )}
    >
      <div className="border-b border-base"><CatalogArt title={item.name} subtitle={kindLabels[item.kind]} /></div>
      <div className="p-3.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="flex items-center gap-2 font-medium">
          <ItemIcon defId={item.id} kind={item.kind} icons={icons} />
          {item.name}
        </h3>
        <div className="flex gap-2">
          {!item.enabled && <Badge>выключен</Badge>}
          <Badge><span className="font-mono">шанс {((item.enabled && total > 0 ? item.weight / total : 0) * 100).toLocaleString('ru', { maximumFractionDigits: 2 })} %</span></Badge>
        </div>
      </div>
      <RuleText text={item.concept} className="mt-1 text-xs text-sub" />
      </div>
    </article>
  )
}
