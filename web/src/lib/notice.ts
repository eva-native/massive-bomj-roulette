export type Notice = { text: string; tone: 'info' | 'success' | 'danger' }
export const noticeEvent = 'mbr:notice'

export function showNotice(text: string, tone: Notice['tone'] = 'info') {
  window.dispatchEvent(new CustomEvent<Notice>(noticeEvent, { detail: { text, tone } }))
}
