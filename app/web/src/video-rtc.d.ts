// The player of go2rtc (MIT), vendored from eve-cam-to-mqtt.
export class VideoRTC extends HTMLElement {
  mode: string
  media: string
  background: boolean
  video: HTMLVideoElement
  ws: WebSocket | null
  wsState: number
  pc: RTCPeerConnection | null
  pcState: number
  onmessage: Record<string, (msg: { type: string; value: string }) => void>
  set src(value: string | URL)
  onconnect(): boolean
  ondisconnect(): void
  onopen(): string[]
  onclose(): boolean
  onpcvideo(ev: Event): void
}
