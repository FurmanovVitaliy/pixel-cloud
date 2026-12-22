import { useState } from 'react'
import { MAX_TEXT, textProblem } from '@/features/play'
import { Button, Field } from '@/shared/ui'

// TextPanel lets a player without a keyboard type text into the game, such as a character's
// name: select the game's text field with the gamepad first, then send.
export function TextPanel({ onSend, onClose }: { onSend: (text: string) => boolean; onClose: () => void }) {
  const [text, setText] = useState('')
  const [error, setError] = useState<string>()
  const submit = (e: { preventDefault: () => void }) => {
    e.preventDefault()
    const problem = textProblem(text)
    if (problem) return setError(problem)
    if (!onSend(text)) setError('The game is not connected yet.')
  }
  return (
    <form
      onSubmit={submit}
      className="absolute top-16 left-1/2 w-[min(420px,calc(100%-32px))] -translate-x-1/2 rounded-xl bg-black/80 p-4 backdrop-blur-md"
    >
      <Field
        label="Type into the game"
        name="game-text"
        autoFocus
        autoComplete="off"
        autoCapitalize="none"
        spellCheck={false}
        maxLength={MAX_TEXT}
        value={text}
        onChange={(e) => {
          setText(e.target.value)
          setError(undefined)
        }}
        error={error}
        hint="Select the game's text field first. Latin letters, digits and symbols."
      />
      <div className="mt-2 flex justify-end gap-2">
        <Button type="button" variant="quiet" onClick={onClose}>
          Cancel
        </Button>
        <Button type="submit">Send</Button>
      </div>
    </form>
  )
}
