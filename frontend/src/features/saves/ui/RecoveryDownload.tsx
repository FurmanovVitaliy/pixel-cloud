import { Download } from 'lucide-react'
import { useState } from 'react'
import { downloadRecoveryFile } from '@/entities/keys'
import { Button } from '@/shared/ui'

// RecoveryDownload hands the player their recovery file, once: the only way back to
// the saves the site keeps for them if the password is lost.
export function RecoveryDownload({ email, code, onDone }: { email: string; code: string; onDone: () => void }) {
  const [saved, setSaved] = useState(false)
  return (
    <div className="flex flex-col items-start gap-4">
      <p className="text-[15px] text-ink">
        Your saves are locked with your password: nobody else can read them, not even this site. So if you lose the
        password, only your recovery file brings them back.
      </p>
      <p className="text-[14px] text-muted">
        It matters most for games that do not keep saves in Steam Cloud. Keep the file somewhere safe and private. It is
        shown only now.
      </p>
      <Button
        onClick={() => {
          downloadRecoveryFile(email, code)
          setSaved(true)
        }}
      >
        <Download className="size-4" aria-hidden /> Download recovery file
      </Button>
      <Button variant="outline" disabled={!saved} onClick={onDone}>
        Continue
      </Button>
    </div>
  )
}
