// Pictures of some cameras for every trigger (motion at an external sensor,
// the door) of the last hours, newest first. Every trigger takes a series,
// because a person is often only in the picture a few seconds later.
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Activity, BellRing, ChevronLeft, ChevronRight, DoorOpen, Images, Zap } from 'lucide-react'
import { Dialog } from './eve'
import { useI18n, type Key } from '@/lib/i18n'

interface TimelineImage {
  camera: string
  file: string
  time: number
}

interface TimelineEntry {
  time: number
  triggers: string[] | null
  images: TimelineImage[] | null
}

interface TimelineData {
  title: string
  entries: TimelineEntry[] | null
}

/** One picture in the order of the big view. */
interface Frame {
  entry: TimelineEntry
  image: TimelineImage
}

const PAGE = 6
const src = (file: string) => `./api/timeline/${encodeURIComponent(file)}`

const TRIGGERS: Record<string, { icon: typeof Activity; label: Key }> = {
  motion: { icon: Activity, label: 'tl.trigger.motion' },
  door: { icon: DoorOpen, label: 'tl.trigger.door' },
  ring: { icon: BellRing, label: 'tl.trigger.ring' },
}

function Triggers({ kinds }: { kinds: string[] | null }) {
  const { t } = useI18n()
  if (!kinds || kinds.length === 0) return null
  return (
    <span className="tl-k">
      {kinds.map((kind) => {
        const known = TRIGGERS[kind]
        const Icon = known?.icon ?? Zap
        return (
          <span key={kind} className={`tl-chip ${known ? kind : ''}`}>
            <Icon aria-hidden="true" />
            {known ? t(known.label) : kind}
          </span>
        )
      })}
    </span>
  )
}

/** The pictures of an entry by camera, in the order of the cameras. */
function byCamera(entry: TimelineEntry): TimelineImage[][] {
  const groups: TimelineImage[][] = []
  for (const image of entry.images ?? []) {
    const group = groups.find((g) => g[0].camera === image.camera)
    if (group) group.push(image)
    else groups.push([image])
  }
  return groups
}

/** The picture shown for a series: not the first, a person needs a moment to get into it. */
const cover = (series: TimelineImage[]) => series[Math.min(1, series.length - 1)]

export function Timeline({ refresh }: { refresh: number }) {
  const { t, ago, when, locale } = useI18n()
  const [data, setData] = useState<TimelineData | null>(null)
  const [all, setAll] = useState(false)
  // the file of the picture in the big view
  const [open, setOpen] = useState<string | null>(null)

  useEffect(() => {
    fetch('./api/timeline')
      .then((r) => r.json())
      .then((d) => { if (d && typeof d === 'object') setData(d as TimelineData) })
      .catch(() => {})
  }, [refresh])

  const entries = useMemo(() => (data && Array.isArray(data.entries) ? data.entries : []), [data])
  const frames = useMemo<Frame[]>(
    () => entries.flatMap((entry) => (entry.images ?? []).map((image) => ({ entry, image }))),
    [entries],
  )

  if (!data) return null
  const shown = all ? entries : entries.slice(0, PAGE)
  const time = (ms: number) => new Date(ms).toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })
  const index = open ? frames.findIndex((f) => f.image.file === open) : -1

  return (
    <section>
      <div className="sec-title">
        <h2>{data.title ? t('tl.title', { title: data.title }) : t('tl.titlePlain')}</h2>
        {entries.length > 0 && <span className="r num">{t('tl.count', { n: entries.length })}</span>}
      </div>
      {entries.length === 0 ? (
        <div className="card card-b text-sm text-muted-foreground" style={{ paddingTop: 14 }}>{t('tl.empty')}</div>
      ) : (
        <>
          <div className="tl">
            {shown.map((entry) => (
              <article key={entry.time} className="card tl-e">
                <div className="tl-h num">
                  <span className="tl-t">{time(entry.time)}</span>
                  <Triggers kinds={entry.triggers} />
                  <span className="tl-a" title={when(entry.time)}>{ago(entry.time)}</span>
                </div>
                <div className="tl-i">
                  {byCamera(entry).map((series) => {
                    const image = cover(series)
                    return (
                      <button key={image.camera} type="button" onClick={() => setOpen(image.file)} title={image.camera}>
                        <img src={src(image.file)} alt={image.camera} loading="lazy" />
                        <span>{image.camera}</span>
                        {series.length > 1 && (
                          <span className="tl-n num" title={t('tl.shots', { n: series.length })}>
                            <Images aria-hidden="true" />{series.length}
                          </span>
                        )}
                      </button>
                    )
                  })}
                </div>
              </article>
            ))}
          </div>
          {entries.length > PAGE && (
            <div style={{ marginTop: 12, textAlign: 'center' }}>
              <button type="button" className="btn" onClick={() => setAll((v) => !v)}>
                {all ? t('tl.less') : t('tl.all', { n: entries.length })}
              </button>
            </div>
          )}
        </>
      )}
      {index >= 0 && <Viewer frames={frames} index={index} onSelect={setOpen} onClose={() => setOpen(null)} />}
    </section>
  )
}

/** The big view: one picture, with the previous and the next one a key, a tap or a swipe away. */
function Viewer({ frames, index, onSelect, onClose }: {
  frames: Frame[]
  index: number
  onSelect: (file: string) => void
  onClose: () => void
}) {
  const { t, locale } = useI18n()
  const { entry, image } = frames[index]
  const touch = useRef<{ x: number; y: number } | null>(null)
  const strip = useRef<HTMLDivElement>(null)

  useEffect(() => {
    strip.current?.querySelector('[aria-current]')?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }, [image.file])

  const go = useCallback((step: number) => {
    const next = frames[index + step]
    if (next) onSelect(next.image.file)
  }, [frames, index, onSelect])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.altKey || e.ctrlKey || e.metaKey) return
      if (e.key === 'ArrowLeft') { e.preventDefault(); go(-1) }
      if (e.key === 'ArrowRight') { e.preventDefault(); go(1) }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [go])

  // the neighbours are there before they are asked for
  useEffect(() => {
    for (const step of [1, -1]) {
      const near = frames[index + step]
      if (near) new Image().src = src(near.image.file)
    }
  }, [frames, index])

  const clock = new Date(image.time).toLocaleString(locale, {
    day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23',
  })
  const after = Math.round((image.time - entry.time) / 1000)
  const series = entry.images ?? []

  return (
    <Dialog wide title={`${image.camera} · ${clock}`} onClose={onClose}>
      <div
        className="tl-view"
        onTouchStart={(e) => { touch.current = { x: e.touches[0].clientX, y: e.touches[0].clientY } }}
        onTouchEnd={(e) => {
          const start = touch.current
          touch.current = null
          if (!start) return
          const dx = e.changedTouches[0].clientX - start.x
          const dy = e.changedTouches[0].clientY - start.y
          if (Math.abs(dx) > 48 && Math.abs(dx) > 1.5 * Math.abs(dy)) go(dx < 0 ? 1 : -1)
        }}
      >
        <img className="tl-big" src={src(image.file)} alt={image.camera} />
        <button type="button" className="tl-nav prev" aria-label={t('tl.prev')} title={t('tl.prev')} disabled={index === 0} onClick={() => go(-1)}>
          <ChevronLeft aria-hidden="true" />
        </button>
        <button type="button" className="tl-nav next" aria-label={t('tl.next')} title={t('tl.next')} disabled={index === frames.length - 1} onClick={() => go(1)}>
          <ChevronRight aria-hidden="true" />
        </button>
      </div>
      <div className="tl-m num">
        <Triggers kinds={entry.triggers} />
        {after > 0 && <span>{t('tl.after', { s: after })}</span>}
        <span className="tl-a">{t('tl.pos', { i: index + 1, n: frames.length })}</span>
      </div>
      {series.length > 1 && (
        <div className="tl-s" ref={strip}>
          {series.map((other) => (
            <button
              key={other.file} type="button" title={other.camera}
              aria-current={other.file === image.file ? 'true' : undefined}
              onClick={() => onSelect(other.file)}
            >
              <img src={src(other.file)} alt={other.camera} loading="lazy" />
            </button>
          ))}
        </div>
      )}
    </Dialog>
  )
}
