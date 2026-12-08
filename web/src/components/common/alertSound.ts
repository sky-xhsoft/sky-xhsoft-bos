/** Plays a short tone for a sound option value (sound1, sound2, ...); "off" is silent. */
export function playAlertSound(name: string | undefined) {
  if (name === 'off') return
  try {
    const audio = new AudioContext()
    const oscillator = audio.createOscillator()
    const gain = audio.createGain()
    gain.gain.value = 0.03
    oscillator.frequency.value = 330 + (Number((name || 'sound1').replace('sound', '')) || 1) * 110
    oscillator.connect(gain)
    gain.connect(audio.destination)
    oscillator.start()
    oscillator.stop(audio.currentTime + 0.1)
    oscillator.onended = () => {
      void audio.close()
    }
  } catch {
    /* Browsers may require a prior user gesture. */
  }
}
