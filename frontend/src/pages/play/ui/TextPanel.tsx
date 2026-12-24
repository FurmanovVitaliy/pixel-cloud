import { useEffect, useState } from 'react'
import { MAX_TEXT, textProblem } from '@/features/play'

// TextPanel lets a player without a keyboard type text into the game, such as a character's
// name: select the game's text field with the gamepad first, then send.
export function TextPanel({ onSend, onClose }: { onSend: (text: string) => boolean; onClose: () => void }) {
  const [text, setText] = useState('')
  const [error, setError] = useState<string>()
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])
  const submit = (e: { preventDefault: () => void }) => {
    e.preventDefault()
    const problem = textProblem(text)
    if (problem) return setError(problem)
    if (!onSend(text)) setError('The game is not connected yet.')
  }
  return (
    <form onSubmit={submit} className="play-type glass">
      <label htmlFor="game-text">Type into the game</label>
      <input
        id="game-text"
        name="game-text"
        autoFocus
        autoComplete="off"
        autoCapitalize="none"
        spellCheck={false}
        maxLength={MAX_TEXT}
        value={text}
        aria-invalid={!!error}
        aria-describedby="game-text-note"
        onChange={(e) => {
          setText(e.target.value)
          setError(undefined)
        }}
      />
      <p id="game-text-note" data-error={error ? '' : undefined} role={error ? 'alert' : undefined}>
        {error ?? 'Select the game’s text field first. Latin letters, digits and symbols.'}
      </p>
      <div>
        <button type="button" className="stage-btn" onClick={onClose}>
          <span>Cancel</span>
        </button>
        <button type="submit" className="stage-btn play-send">
          <span>Send</span>
        </button>
      </div>
    </form>
  )
}
