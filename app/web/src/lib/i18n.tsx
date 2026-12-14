import { useMemo } from 'react'
import { createI18n, LangSwitch as BaseLangSwitch, type I18n as BaseI18n } from '@mqtt-home/ui/i18n'

export { LANGS, resolveText, type Lang, type Text } from '@mqtt-home/ui/i18n'

// UI strings only. Camera names, models, NVR names and browser/stream error
// details come from elsewhere and stay as they are.

// German is the house language; English stays one tap away (per device).
const dict = {
  de: {
    title: 'Kameras',
    'conn.live': 'verbunden',
    'conn.connecting': 'Verbindung wird aufgebaut …',
    'conn.reconnect': 'Erneut verbinden',
    'nvr': '{nvr} · Protect {version}',
    pairing: 'HomeKit-Kopplung',
    'pairing.close': 'Kopplung schließen',
    'pairing.hint': 'In der Home-App „Gerät hinzufügen“ wählen und den Code scannen oder eingeben.',
    'pairing.code': 'Setup-Code',
    'pairing.qr': 'HomeKit-Kopplungscode als QR-Code',
    'stat.cameras': 'Kameras',
    'stat.online': '{ok} von {n} online',
    'stat.motion': 'Bewegung',
    'stat.motionNow': 'gerade erkannt',
    'stat.motionNone': 'keine aktuell',
    'stat.last': 'Letzte Bewegung',
    'stat.homekit': 'HomeKit',
    'stat.healthy': 'bereit',
    'stat.unhealthy': 'gestört',
    cameras: 'Kameras',
    'cameras.waiting': 'Warte auf Kameras …',
    'cam.live': 'Livebild',
    'cam.motion': 'Bewegung',
    'cam.offline': 'Offline',
    'cam.doorbell': 'Klingel',
    'cam.startLive': 'Livebild starten',
    'cam.stopLive': 'Livebild beenden',
    'cam.lastMotion': 'Bewegung {ago}',
    'cam.lastRing': 'Klingel {ago}',
    'cam.unsupported': 'Livebild wird von diesem Browser nicht unterstützt',
    'cam.snapshotFailed': 'Kein Standbild',
    'eve.light': 'Flutlicht',
    'eve.offIn': 'aus in {time}',
    'eve.night': 'Nachtsicht',
    'eve.settings': 'Kamera-Einstellungen',
    'eve.close': 'Schließen',
    'eve.on': 'An',
    'eve.off': 'Aus',
    'eve.battery': 'Batterie {n} %',
    'eve.liveEnded': 'Livebild beendet: {reason}',
    'eve.homekit.title': '{name} zu Apple Home',
    'eve.homekit.hint': 'Fügt die Kamera mit Secure Video zu Apple Home hinzu: in der Home-App „Gerät hinzufügen“ wählen und den Code scannen.',
    'eve.set.title': 'Einstellungen {name}',
    'eve.set.ownLight': 'Eigenes Bewegungslicht der Kamera',
    'eve.set.lightMode': 'Licht bei Bewegung',
    'eve.set.mode1': 'An (Modus 1)',
    'eve.set.brightness': 'Helligkeit',
    'eve.set.duration': 'Dauer',
    'eve.set.motion': 'Bewegungserkennung',
    'eve.set.sensitivity': 'Empfindlichkeit',
    'eve.set.high': 'Hoch',
    'eve.set.medium': 'Mittel',
    'eve.set.low': 'Niedrig',
    'eve.set.reading': 'Lese von der Kamera …',
    'eve.set.saving': 'Speichere …',
    'eve.set.saved': 'Gespeichert.',
    'eve.set.rejected': 'Die Kamera hat nicht alle Werte übernommen.',
    'eve.set.save': 'Speichern',
    'tl.title': '{title} · letzte 24 Stunden',
    'tl.titlePlain': 'Letzte 24 Stunden',
    'tl.count': '{n} Ereignisse',
    'tl.empty': 'Noch nichts aufgezeichnet.',
    'tl.trigger.motion': 'Bewegung',
    'tl.trigger.door': 'Türe',
    'tl.trigger.ring': 'Klingel',
    'tl.shots': '{n} Bilder',
    'tl.prev': 'Voriges Bild',
    'tl.next': 'Nächstes Bild',
    'tl.after': '+{s} s',
    'tl.pos': '{i} von {n}',
    'tl.all': 'Alle {n} anzeigen',
    'tl.less': 'Weniger anzeigen',
    'ago.never': 'nie',
    'crash.title': 'Die Seite ist auf einen Fehler gestoßen',
    'crash.body': 'Die Bridge läuft weiter. Rohdaten:',
    'crash.reload': 'Neu laden',
  },
  en: {
    title: 'Cameras',
    'conn.live': 'connected',
    'conn.connecting': 'Connecting …',
    'conn.reconnect': 'Reconnect',
    'nvr': '{nvr} · Protect {version}',
    pairing: 'HomeKit pairing',
    'pairing.close': 'Close pairing',
    'pairing.hint': 'In the Home app choose “Add Accessory” and scan or enter the code.',
    'pairing.code': 'Setup code',
    'pairing.qr': 'HomeKit pairing code as QR code',
    'stat.cameras': 'Cameras',
    'stat.online': '{ok} of {n} online',
    'stat.motion': 'Motion',
    'stat.motionNow': 'detected now',
    'stat.motionNone': 'none right now',
    'stat.last': 'Last motion',
    'stat.homekit': 'HomeKit',
    'stat.healthy': 'ready',
    'stat.unhealthy': 'unhealthy',
    cameras: 'Cameras',
    'cameras.waiting': 'Waiting for cameras …',
    'cam.live': 'Live',
    'cam.motion': 'Motion',
    'cam.offline': 'Offline',
    'cam.doorbell': 'Doorbell',
    'cam.startLive': 'Start live view',
    'cam.stopLive': 'Stop live view',
    'cam.lastMotion': 'Motion {ago}',
    'cam.lastRing': 'Ring {ago}',
    'cam.unsupported': 'Live view is not supported in this browser',
    'cam.snapshotFailed': 'No snapshot',
    'eve.light': 'Flood light',
    'eve.offIn': 'off in {time}',
    'eve.night': 'Night vision',
    'eve.settings': 'Camera settings',
    'eve.close': 'Close',
    'eve.on': 'On',
    'eve.off': 'Off',
    'eve.battery': 'Battery {n} %',
    'eve.liveEnded': 'Live view ended: {reason}',
    'eve.homekit.title': 'Add {name} to Apple Home',
    'eve.homekit.hint': 'Adds the camera with Secure Video to Apple Home: choose “Add Accessory” in the Home app and scan the code.',
    'eve.set.title': 'Settings {name}',
    'eve.set.ownLight': "Camera's own motion light",
    'eve.set.lightMode': 'Light on motion',
    'eve.set.mode1': 'On (mode 1)',
    'eve.set.brightness': 'Brightness',
    'eve.set.duration': 'Duration',
    'eve.set.motion': 'Motion detection',
    'eve.set.sensitivity': 'Sensitivity',
    'eve.set.high': 'High',
    'eve.set.medium': 'Medium',
    'eve.set.low': 'Low',
    'eve.set.reading': 'Reading from the camera …',
    'eve.set.saving': 'Saving …',
    'eve.set.saved': 'Saved.',
    'eve.set.rejected': 'The camera did not take over all values.',
    'eve.set.save': 'Save',
    'tl.title': '{title} · last 24 hours',
    'tl.titlePlain': 'Last 24 hours',
    'tl.count': '{n} events',
    'tl.empty': 'Nothing recorded yet.',
    'tl.trigger.motion': 'Motion',
    'tl.trigger.door': 'Door',
    'tl.trigger.ring': 'Doorbell',
    'tl.shots': '{n} pictures',
    'tl.prev': 'Previous picture',
    'tl.next': 'Next picture',
    'tl.after': '+{s} s',
    'tl.pos': '{i} of {n}',
    'tl.all': 'Show all {n}',
    'tl.less': 'Show less',
    'ago.never': 'never',
    'crash.title': 'The page hit an error',
    'crash.body': 'The bridge keeps running. Raw data:',
    'crash.reload': 'Reload',
  },
}

export type Key = keyof (typeof dict)['de']

/** The house helper, with times as Unix milliseconds (the camera API's unit). */
export type I18n = Omit<BaseI18n<Key>, 'num' | 'ago'> & {
  /** A number in the current locale; null counts as 0. */
  num: (n: number | null | undefined, decimals?: number) => string
  /** "vor 3 min" / "3 min ago" for a Unix time in milliseconds; 0 = never. */
  ago: (ms: number | null | undefined, now?: number) => string
  /** Date and 24h time for a Unix time in milliseconds: "18.10., 11:49". */
  when: (ms: number | null | undefined) => string
}

const base = createI18n(dict)
export const I18nProvider = base.I18nProvider

export function useI18n(): I18n {
  const i = base.useI18n()
  return useMemo(() => {
    const num: I18n['num'] = (n, decimals) => i.num(n ?? 0, decimals)
    const ago: I18n['ago'] = (ms, now) => (ms ? i.ago(new Date(ms).toISOString(), now) : i.t('ago.never'))
    const dtf = new Intl.DateTimeFormat(i.locale, {
      day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
    })
    const when: I18n['when'] = (ms) => (ms ? dtf.format(new Date(ms)) : '–')
    return { ...i, num, ago, when }
  }, [i])
}

/** The DE/EN switch. */
export function LangSwitch() {
  return <BaseLangSwitch i18n={base.useI18n()} />
}
