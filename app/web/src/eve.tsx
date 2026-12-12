// Cams of an eve-cam-to-mqtt bridge, reached through this server's /eve proxy.
// Unlike the Protect cams they have a flood light, night vision and their own
// settings, and only a single video stream slot: live video runs for a
// limited time and is never reconnected automatically.
import { useCallback, useEffect, useRef, useState } from 'react'
import { Lightbulb, Moon, Play, QrCode, Settings, Square, X } from 'lucide-react'
import { VideoRTC } from './video-rtc.js'
import { useI18n, type Key } from '@/lib/i18n'

const EVE = './eve'

export interface EveSensor {
  name: string
  presence?: boolean
  last_motion?: string
  temperature?: number
  lux?: number
  battery?: number
}

export interface EveCamera {
  name: string
  connected: boolean
  light: { state: string; brightness?: number; off_at?: string }
  motion: boolean
  night_vision?: boolean
  homekit: boolean
  live_video: boolean
  settings?: boolean
  sensor?: EveSensor
}

interface EveSettings {
  motion_light_mode?: number
  motion_light_brightness?: number
  motion_light_duration?: number
  motion_sensitivity?: number
  motion_duration?: number
}

const tint = (c: string) => ({ ['--c' as string]: c }) as React.CSSProperties
const camUrl = (name: string, path: string) => `${EVE}/api/cameras/${encodeURIComponent(name)}/${path}`
const clock = (seconds: number) => `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`

async function request<T>(url: string, body?: unknown): Promise<T> {
  const res = await fetch(url, body === undefined ? undefined : { method: 'POST', body: JSON.stringify(body) })
  if (!res.ok) throw new Error((await res.text()).trim() || `HTTP ${res.status}`)
  return res.json() as Promise<T>
}

export function useEveCameras(enabled: boolean) {
  const [cameras, setCameras] = useState<Record<string, EveCamera>>({})

  const update = useCallback((camera: EveCamera) => {
    if (camera && typeof camera.name === 'string') setCameras((prev) => ({ ...prev, [camera.name]: camera }))
  }, [])

  useEffect(() => {
    if (!enabled) return
    let source: EventSource | null = null
    let retry: ReturnType<typeof setTimeout> | null = null
    let stopped = false

    const connect = () => {
      request<EveCamera[]>(`${EVE}/api/cameras`)
        .then((list) => { if (!stopped && Array.isArray(list)) list.forEach(update) })
        .catch(() => {})
      source = new EventSource(`${EVE}/api/events`)
      source.onmessage = (event) => {
        try { update(JSON.parse(event.data)) } catch { /* ignore malformed events */ }
      }
      source.onerror = () => {
        source?.close()
        if (!stopped) retry = setTimeout(connect, 5000)
      }
    }
    connect()
    return () => {
      stopped = true
      if (retry) clearTimeout(retry)
      source?.close()
    }
  }, [enabled, update])

  return {
    cameras: Object.values(cameras).sort((a, b) => a.name.localeCompare(b.name)),
    update,
  }
}

// ---- live video ----

class EveVideo extends VideoRTC {
    onStreamEnd?: (reason: string) => void

  onopen() {
    const result = super.onopen()
    this.onmessage['info'] = (msg) => {
      if (msg.type === 'error') this.onStreamEnd?.(msg.value)
    }
    return result
  }

  // No automatic reconnect: the cam has a single stream slot, and retrying
  // while someone else holds it floods the cam with connections.
  onclose() {
    const streaming = this.pc !== null && this.pcState === WebSocket.OPEN // WebRTC continues without the socket
    this.wsState = WebSocket.CLOSED
    this.ws = null
    if (!streaming) this.onStreamEnd?.('connection closed')
    return false
  }
}
if (!customElements.get('eve-video')) customElements.define('eve-video', EveVideo)

function Switch({ checked, disabled, label, onChange }: { checked: boolean; disabled?: boolean; label: string; onChange: (on: boolean) => void }) {
  return (
    <button type="button" role="switch" className="sw" aria-checked={checked} aria-label={label} disabled={disabled} onClick={() => onChange(!checked)} />
  )
}

export function Dialog({ title, onClose, children, wide }: { title: string; onClose: () => void; children: React.ReactNode; wide?: boolean }) {
  const { t } = useI18n()
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const dialog = ref.current
    if (dialog && !dialog.open) dialog.showModal()
  }, [])
  return (
    <dialog ref={ref} className={`sheet${wide ? ' wide' : ''}`} onClose={onClose} onClick={(e) => { if (e.target === ref.current) onClose() }}>
      <div className="sheet-h">
        <h3>{title}</h3>
        <button type="button" className="icon-btn" aria-label={t('eve.close')} onClick={onClose}><X className="h-4 w-4" /></button>
      </div>
      {children}
    </dialog>
  )
}

function HomeKitDialog({ camera, onClose }: { camera: EveCamera; onClose: () => void }) {
  const { t } = useI18n()
  const [pin, setPin] = useState('')
  useEffect(() => {
    request<{ pin: string }>(camUrl(camera.name, 'homekit')).then((d) => setPin(d.pin)).catch(() => {})
  }, [camera.name])
  return (
    <Dialog title={t('eve.homekit.title', { name: camera.name })} onClose={onClose}>
      <div className="pairing" style={{ justifyContent: 'center' }}>
        <img src={camUrl(camera.name, 'homekit/qr.png')} alt={t('pairing.qr')} width={168} height={168} />
        <div className="min-w-0" style={{ flex: '1 1 160px' }}>
          <div className="text-sm text-muted-foreground">{t('pairing.code')}</div>
          <div className="setup-code" style={{ fontSize: 22 }}>{pin || '…'}</div>
          <p className="mt-2 text-sm" style={{ color: 'var(--ink-2)' }}>{t('eve.homekit.hint')}</p>
        </div>
      </div>
    </Dialog>
  )
}

const SETTING_FIELDS: { key: keyof EveSettings; label: Key; unit?: string; min?: number; max?: number; options?: [number, Key][]; section?: Key }[] = [
  { key: 'motion_light_mode', label: 'eve.set.lightMode', section: 'eve.set.ownLight', options: [[0, 'eve.off'], [2, 'eve.on'], [1, 'eve.set.mode1']] },
  { key: 'motion_light_brightness', label: 'eve.set.brightness', unit: '%', min: 1, max: 100 },
  { key: 'motion_light_duration', label: 'eve.set.duration', unit: 's', min: 5, max: 3600 },
  { key: 'motion_sensitivity', label: 'eve.set.sensitivity', section: 'eve.set.motion', options: [[0, 'eve.set.high'], [4, 'eve.set.medium'], [7, 'eve.set.low']] },
  { key: 'motion_duration', label: 'eve.set.duration', unit: 's', min: 1, max: 3600 },
]

function SettingsDialog({ camera, onClose }: { camera: EveCamera; onClose: () => void }) {
  const { t } = useI18n()
  const [loaded, setLoaded] = useState<EveSettings | null>(null)
  const [values, setValues] = useState<EveSettings>({})
  const [status, setStatus] = useState<{ text: string; error?: boolean } | null>({ text: t('eve.set.reading') })
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    request<EveSettings>(camUrl(camera.name, 'settings'))
      .then((s) => { setLoaded(s); setValues(s); setStatus(null) })
      .catch((err: Error) => setStatus({ text: err.message, error: true }))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [camera.name])

  const save = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!loaded) return
    const changed: EveSettings = {}
    for (const { key } of SETTING_FIELDS) {
      if (values[key] != null && values[key] !== loaded[key]) changed[key] = values[key]
    }
    if (Object.keys(changed).length === 0) { onClose(); return }
    setSaving(true)
    setStatus({ text: t('eve.set.saving') })
    try {
      const saved = await request<EveSettings>(camUrl(camera.name, 'settings'), changed)
      setLoaded(saved)
      setValues(saved)
      const rejected = (Object.keys(changed) as (keyof EveSettings)[]).some((k) => saved[k] !== changed[k])
      setStatus(rejected ? { text: t('eve.set.rejected'), error: true } : { text: t('eve.set.saved') })
    } catch (err) {
      setStatus({ text: (err as Error).message, error: true })
    } finally {
      setSaving(false)
    }
  }

  return (
    <Dialog title={t('eve.set.title', { name: camera.name })} onClose={onClose}>
      <form onSubmit={save}>
        <fieldset disabled={!loaded || saving} className="form">
          {loaded && SETTING_FIELDS.filter((f) => loaded[f.key] != null).map((f) => (
            <div key={f.key}>
              {f.section && <div className="kicker form-sec">{t(f.section)}</div>}
              <label className="form-row">
                <span>{t(f.label)}</span>
                <span className="field">
                  {f.options ? (
                    <select value={values[f.key]} onChange={(e) => setValues((v) => ({ ...v, [f.key]: Number(e.target.value) }))}>
                      {f.options.map(([value, label]) => <option key={value} value={value}>{t(label)}</option>)}
                      {!f.options.some(([value]) => value === values[f.key]) && <option value={values[f.key]}>{values[f.key]}</option>}
                    </select>
                  ) : (
                    <>
                      <input
                        type="number" inputMode="numeric" required min={f.min} max={f.max} className="num"
                        value={values[f.key] ?? ''}
                        onChange={(e) => setValues((v) => ({ ...v, [f.key]: e.target.value === '' ? undefined : Number(e.target.value) }))}
                      />
                      <span className="unit">{f.unit}</span>
                    </>
                  )}
                </span>
              </label>
            </div>
          ))}
        </fieldset>
        {status && <p className={`form-status${status.error ? ' error' : ''}`}>{status.text}</p>}
        <div className="form-actions">
          <button type="button" className="btn" onClick={onClose}>{t('eve.close')}</button>
          <button type="submit" className="btn primary" disabled={!loaded || saving}>{t('eve.set.save')}</button>
        </div>
      </form>
    </Dialog>
  )
}

export function EveCameraCard({ camera, onUpdate }: { camera: EveCamera; onUpdate: (camera: EveCamera) => void }) {
  const { t, ago, when, num } = useI18n()
  const [error, setError] = useState<string | null>(null)
  const [dialog, setDialog] = useState<'settings' | 'homekit' | null>(null)
  const [now, setNow] = useState(() => Date.now())

  // ---- still image: refreshed regularly and on motion, not while live or hidden ----
  const [tick, setTick] = useState(() => Date.now())
  const [snapFailed, setSnapFailed] = useState(false)
  const [liveUntil, setLiveUntil] = useState(0)
  const live = liveUntil > 0
  useEffect(() => {
    if (live) return
    const refresh = () => { if (!document.hidden) setTick(Date.now()) }
    const interval = setInterval(refresh, 5000)
    document.addEventListener('visibilitychange', refresh)
    return () => { clearInterval(interval); document.removeEventListener('visibilitychange', refresh) }
  }, [live])
  useEffect(() => { if (camera.motion) setTick(Date.now()) }, [camera.motion])

  // ---- countdowns (light timer, live window) ----
  const offAt = camera.light.off_at ? Date.parse(camera.light.off_at) : 0
  const counting = live || offAt > now
  useEffect(() => {
    if (!counting) return
    setNow(Date.now())
    const interval = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(interval)
  }, [counting])

  // ---- live video ----
  const hostRef = useRef<HTMLSpanElement>(null)
  const stopLive = useCallback((reason?: string) => {
    setLiveUntil(0)
    setError(reason ?? null)
    setTick(Date.now())
  }, [])

  useEffect(() => {
    if (!live || !hostRef.current) return
    const player = document.createElement('eve-video') as unknown as EveVideo
    player.media = 'video'
    // Safari fails to decode the cam's H264 via MSE, its native HLS works
    const safari = /^((?!chrome|android).)*safari/i.test(navigator.userAgent)
    player.mode = safari ? 'webrtc,hls' : 'webrtc,mse'
    player.onStreamEnd = (reason) => stopLive(t('eve.liveEnded', { reason }))
    hostRef.current.append(player) // creates the <video>
    player.video.muted = true
    player.video.controls = false
    player.video.addEventListener('error', () => stopLive(t('eve.liveEnded', { reason: player.video.error?.message || 'player' })))
    player.src = new URL(`${EVE}/go2rtc/api/ws?src=${encodeURIComponent(camera.name)}`, location.href)

    const onHide = () => stopLive()
    window.addEventListener('pagehide', onHide)
    return () => {
      window.removeEventListener('pagehide', onHide)
      player.onStreamEnd = undefined
      player.ondisconnect() // closes socket and peer connection, frees the stream slot
      player.remove()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [live, camera.name])

  useEffect(() => {
    if (live && now >= liveUntil) stopLive()
  }, [live, now, liveUntil, stopLive])

  const [starting, setStarting] = useState(false)
  const toggleLive = async () => {
    if (live) { stopLive(); return }
    if (starting) return
    setStarting(true)
    setError(null)
    try {
      const { until } = await request<{ until: string }>(camUrl(camera.name, 'live'), null)
      setNow(Date.now())
      setLiveUntil(Date.parse(until))
    } catch (err) {
      setError((err as Error).message)
    } finally {
      setStarting(false)
    }
  }

  // ---- controls ----
  const post = (path: string, body: unknown, optimistic?: EveCamera) => {
    if (optimistic) onUpdate(optimistic)
    setError(null)
    request<EveCamera>(camUrl(camera.name, path), body)
      .then(onUpdate)
      .catch((err: Error) => { setError(err.message); onUpdate(camera) })
  }

  const lightOn = camera.light.state === 'ON'
  const [dragging, setDragging] = useState<number | null>(null)
  const brightness = dragging ?? camera.light.brightness ?? 100
  const lightLeft = Math.max(0, Math.round((offAt - now) / 1000))
  const liveLeft = Math.max(0, Math.round((liveUntil - now) / 1000))
  const canLive = camera.connected && camera.live_video
  const sensor = camera.sensor
  const lastMotion = sensor?.last_motion ? Date.parse(sensor.last_motion) : 0

  return (
    <article className={`card cam${camera.motion ? ' motion' : ''}`}>
      {camera.connected ? (
        <button
          type="button"
          className="shot"
          onClick={canLive ? toggleLive : undefined}
          aria-label={live ? t('cam.stopLive') : t('cam.startLive')}
          title={canLive ? (live ? t('cam.stopLive') : t('cam.startLive')) : undefined}
        >
          {live ? (
            <span ref={hostRef} className="eve-live" />
          ) : (
            <img
              src={`${camUrl(camera.name, 'snapshot.jpg')}?t=${tick}`}
              alt={camera.name}
              style={snapFailed ? { visibility: 'hidden' } : undefined}
              onError={() => setSnapFailed(true)}
              onLoad={() => setSnapFailed(false)}
            />
          )}
          {!live && snapFailed && (
            <span className="absolute inset-0 grid place-items-center text-sm" style={{ color: '#8B95A7' }}>
              {t('cam.snapshotFailed')}
            </span>
          )}
          <span className="ov">
            {live && <span className="chip num"><span className="dot live" style={tint('var(--ok)')} />{t('cam.live')} {clock(liveLeft)}</span>}
            {camera.motion && <span className="chip"><span className="dot live" style={tint('var(--alert)')} />{t('cam.motion')}</span>}
          </span>
          {canLive && <span className="play">{live ? <Square /> : <Play />}</span>}
          {error && !live && <span className="err">{error}</span>}
        </button>
      ) : (
        <div className="shot off">{t('cam.offline')}</div>
      )}

      <div className="card-b space-y-1" style={{ paddingTop: 12 }}>
        <div className="flex items-center gap-2">
          <span className={`dot${camera.connected ? '' : ' bad'}`} />
          <h3 className="min-w-0 flex-1 truncate text-[15px] font-semibold capitalize">{camera.name}</h3>
          {!camera.connected && <span className="chip alert">{t('cam.offline')}</span>}
          {camera.homekit && (
            <button type="button" className="icon-btn sm" aria-label={t('pairing')} title={t('pairing')} onClick={() => setDialog('homekit')}>
              <QrCode />
            </button>
          )}
          {camera.settings && (
            <button type="button" className="icon-btn sm" aria-label={t('eve.settings')} title={t('eve.settings')} onClick={() => setDialog('settings')}>
              <Settings />
            </button>
          )}
        </div>
        <div className="meta num">Eve Outdoor Cam</div>
        {sensor && (
          <div className="meta num flex flex-wrap items-center gap-x-3">
            <span>{sensor.name}</span>
            {sensor.temperature != null && <span>{num(sensor.temperature, 1)} °C</span>}
            {sensor.lux != null && <span>{num(sensor.lux, sensor.lux < 10 ? 1 : 0)} lx</span>}
            {sensor.presence
              ? <span className="chip alert" style={{ height: 20 }}>{t('cam.motion')}</span>
              : lastMotion > 0 && <span title={when(lastMotion)}>{t('cam.lastMotion', { ago: ago(lastMotion) })}</span>}
            {sensor.battery != null && sensor.battery <= 20 && <span style={{ color: 'var(--warn)' }}>{t('eve.battery', { n: sensor.battery })}</span>}
          </div>
        )}

        <div className="ctl">
          <Lightbulb style={lightOn ? { color: 'var(--warn)' } : undefined} />
          <span className="ctl-l">
            {t('eve.light')}
            {lightLeft > 0 && <span className="ctl-t num">{t('eve.offIn', { time: clock(lightLeft) })}</span>}
          </span>
          <input
            type="range" className="rng" min={1} max={100} value={brightness} disabled={!camera.connected}
            aria-label={t('eve.set.brightness')}
            style={{ ['--p' as string]: `${brightness}%` } as React.CSSProperties}
            onChange={(e) => setDragging(Number(e.target.value))}
            onPointerUp={() => { if (dragging != null) { post('light', { brightness: dragging }); setDragging(null) } }}
            onKeyUp={() => { if (dragging != null) { post('light', { brightness: dragging }); setDragging(null) } }}
          />
          <span className="ctl-v num">{brightness}</span>
          <Switch
            checked={lightOn} disabled={!camera.connected} label={t('eve.light')}
            onChange={(on) => post('light', { state: on ? 'ON' : 'OFF' }, { ...camera, light: { ...camera.light, state: on ? 'ON' : 'OFF', off_at: undefined } })}
          />
        </div>
        {camera.night_vision != null && (
          <div className="ctl">
            <Moon />
            <span className="ctl-l">{t('eve.night')}</span>
            <Switch
              checked={camera.night_vision} disabled={!camera.connected} label={t('eve.night')}
              onChange={(on) => post('night-vision', { state: on ? 'ON' : 'OFF' }, { ...camera, night_vision: on })}
            />
          </div>
        )}
      </div>

      {dialog === 'settings' && <SettingsDialog camera={camera} onClose={() => setDialog(null)} />}
      {dialog === 'homekit' && <HomeKitDialog camera={camera} onClose={() => setDialog(null)} />}
    </article>
  )
}
