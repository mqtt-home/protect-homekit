// Pictures of some cameras for every trigger (motion at an external sensor)
// of the last hours, newest first.
import { useEffect, useState } from 'react'
import { Dialog } from './eve'
import { useI18n } from '@/lib/i18n'

interface TimelineImage {
  camera: string
  file: string
}

interface TimelineEntry {
  time: number
  images: TimelineImage[] | null
}

interface TimelineData {
  title: string
  entries: TimelineEntry[] | null
}

const PAGE = 6
const src = (file: string) => `./api/timeline/${encodeURIComponent(file)}`

export function Timeline({ refresh }: { refresh: number }) {
  const { t, ago, when, locale } = useI18n()
  const [data, setData] = useState<TimelineData | null>(null)
  const [all, setAll] = useState(false)
  const [open, setOpen] = useState<{ entry: TimelineEntry; image: TimelineImage } | null>(null)

  useEffect(() => {
    fetch('./api/timeline')
      .then((r) => r.json())
      .then((d) => { if (d && typeof d === 'object') setData(d as TimelineData) })
      .catch(() => {})
  }, [refresh])

  if (!data) return null
  const entries = Array.isArray(data.entries) ? data.entries : []
  const shown = all ? entries : entries.slice(0, PAGE)
  const time = (ms: number) => new Date(ms).toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })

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
                  <span title={when(entry.time)}>{ago(entry.time)}</span>
                </div>
                <div className="tl-i">
                  {(entry.images ?? []).map((image) => (
                    <button key={image.file} type="button" onClick={() => setOpen({ entry, image })} title={image.camera}>
                      <img src={src(image.file)} alt={image.camera} loading="lazy" />
                      <span>{image.camera}</span>
                    </button>
                  ))}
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
      {open && (
        <Dialog wide title={`${open.image.camera} · ${when(open.entry.time)}`} onClose={() => setOpen(null)}>
          <img className="tl-big" src={src(open.image.file)} alt={open.image.camera} />
        </Dialog>
      )}
    </section>
  )
}
