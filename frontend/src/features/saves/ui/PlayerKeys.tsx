import { useRef, useState, type FormEvent } from 'react'
import { recoveryCodeOf, keysActions, usePlayerKeys } from '@/entities/keys'
import { Alert, Button, Field } from '@/shared/ui'

// The player's saves open with their login: the login password opens them on any
// device and this browser keeps a key of its own. This shows only when it did not happen: this
// browser keeps no key and the password does not open them — after site data was cleared, or a
// password reset by email. The recovery file's code opens them; a browser that
// still holds a key does too, once the player logs in there with the new password; or the player
// plays without them, the copies in the hub kept as they are.

const LIMITS = [
  'Games start with a fresh profile. Progress in games without Steam Cloud is gone when the session ends.',
  'Steam Cloud keeps saving as usual; Steam asks you to sign in by QR each time.',
  'Your saves on PixelCloud stay as they are: the recovery file opens them whenever you find it.',
]

export function OpenSaves({
  account,
  onWithoutSaves,
  className = '',
  afterReset = false,
  titled = true,
}: {
  account: string
  onWithoutSaves?: () => void
  className?: string
  afterReset?: boolean
  // The screen around it says what is locked and why.
  titled?: boolean
}) {
  const keys = usePlayerKeys(account)
  const [code, setCode] = useState('')
  const [password, setPassword] = useState('')
  const [fileError, setFileError] = useState<string>()
  const file = useRef<HTMLInputElement>(null)

  if (keys.status === 'changed') {
    return <Alert kind="error">{keys.error}</Alert>
  }
  if (keys.status !== 'locked') return null

  const pickFile = async (picked: File | undefined) => {
    if (!picked) return
    try {
      setCode(recoveryCodeOf(await picked.text()))
      setFileError(undefined)
    } catch (err) {
      setFileError(err instanceof Error ? err.message : String(err))
    }
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const done = (ok: boolean) => ok && (setPassword(''), setCode(''))
    if (code.trim()) void keysActions.openWithRecovery(code.trim(), password).then(done)
    else void keysActions.openWithPassword(password).then(done)
  }

  return (
    <section className={`w-full shrink-0 text-left ${className}`}>
      {titled && !afterReset && (
        <>
          <h2 className="text-h2 font-bold tracking-[-0.01em]">Your saves are locked</h2>
          <p className="mt-1 text-[14px] text-muted">
            This browser keeps no key to them yet: a new browser, a private window or an app added to the home screen.
            Enter your password to open them here.
          </p>
        </>
      )}
      <form onSubmit={submit} className={`space-y-3 ${titled ? 'mt-4' : ''}`} noValidate>
        <div className="flex items-end gap-3">
          <div className="min-w-0 flex-1">
            <Field
              label={afterReset ? 'Recovery code' : 'Recovery code (if the password does not work)'}
              name="recovery-code"
              autoComplete="off"
              spellCheck={false}
              value={code}
              onChange={(e) => setCode(e.target.value)}
              error={fileError}
            />
          </div>
          <input
            ref={file}
            type="file"
            accept=".txt,text/plain"
            hidden
            onChange={(e) => void pickFile(e.target.files?.[0])}
          />
          <Button type="button" variant="outline" className="mb-6 shrink-0" onClick={() => file.current?.click()}>
            Choose file
          </Button>
        </div>
        <Field
          label={afterReset ? 'New password' : 'Your password'}
          name="saves-password"
          type="password"
          autoComplete="current-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        <Button type="submit" className="w-full" disabled={keys.busy || !password}>
          {keys.busy ? 'Opening…' : 'Open saves'}
        </Button>
        {keys.error && <Alert kind="error">{keys.error}</Alert>}
      </form>
      {onWithoutSaves && (
        <div className="mt-6 border-t border-line pt-5">
          <ul className="space-y-1 text-[13px] leading-snug text-muted">
            {LIMITS.map((l) => (
              <li key={l}>· {l}</li>
            ))}
          </ul>
          <Button type="button" variant="outline" className="mt-4 w-full" onClick={onWithoutSaves}>
            Play without saves
          </Button>
        </div>
      )}
    </section>
  )
}
