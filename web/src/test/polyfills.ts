// Loaded before anything imports React (see setupFiles in vite.config.ts).
// jsdom has no AnimationEvent; without it React never listens to
// animationend, and the wheel could not report that it stopped.
if (!('AnimationEvent' in window)) {
  Object.defineProperty(window, 'AnimationEvent', { value: class AnimationEvent extends Event {} })
}

// Model the dialog lifecycle for page tests; focus and layout are checked in the browser.
if (typeof HTMLDialogElement.prototype.showModal !== 'function') {
  Object.defineProperties(HTMLDialogElement.prototype, {
    showModal: { value(this: HTMLDialogElement) { this.open = true } },
    close: { value(this: HTMLDialogElement) {
      if (!this.open) return
      this.open = false
      this.dispatchEvent(new Event('close'))
    } },
  })
}
