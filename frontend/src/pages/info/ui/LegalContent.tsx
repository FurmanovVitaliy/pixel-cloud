import { PROSE } from './prose'

// The site's legal texts, one document each, open to everyone, logged in or not. The tab's
// address is /details#legal (/info#legal redirects). Every fact in a document is a promise: change it together
// with the code it describes.

type Doc = { id: string; title: string; updated: string; sections: [string, string[]][] }

const DOCS: Doc[] = [
  {
    // The policy the Steam Web API Terms of Use ask for: what the site keeps of a
    // player's Steam data, where, for how long, and the "as is" terms of that data.
    id: 'steam',
    title: 'Privacy: Steam data',
    updated: '27 November 2026',
    sections: [
      [
        'What this covers',
        [
          'This site is a self-hosted PixelCloud deployment. This policy describes the data the site gets from Steam when you link your Steam account.',
        ],
      ],
      [
        'What we get from Steam, and when',
        [
          'Your Steam ID: Steam tells it to us when you link your account on Steam’s own sign-in page. We never see or keep your Steam password.',
          'The picture of your Steam profile: we ask Steam for its address when the site shows you, at most once an hour, and show it as your picture on the site in place of the one from your other sign-in.',
          'When you open the library, start a game or press Refresh, we ask Steam which games you own. We use this to check what you can play and display playtime and last played dates when available.',
        ],
      ],
      [
        'Where it is kept, and for how long',
        [
          'Your Steam ID is kept encrypted in the site’s database, on the server hosting this deployment, until you unlink Steam or your account is deleted. The address of your Steam profile picture is kept on the same server for no longer than an hour, as the list of your games is, and not in the database; the picture itself stays on Steam’s servers, and your browser loads it from them. The site operator may keep encrypted backups of the database.',
          'The list of your games is kept on the same server for at most one hour, then asked for again. It is not in the backups.',
          'Opening Steam achievements requests your unlocks for that game. The site shows counts and recent unlocks to you. The server does not store them. Playtime and last played dates expire with the cached list of games.',
          'When you play, the Steam client runs on the station running your game. It keeps its sign-in files there during the game; between games they are kept encrypted with your saved games on the server and in the operator’s backups.',
        ],
      ],
      [
        'Who sees it',
        [
          'No one outside the site. Other users of the site do not see your Steam ID or your games. We do not sell or share Steam data and never use it to send you messages.',
        ],
      ],
      [
        'Removing it',
        [
          'Unlink Steam on your account page: your Steam ID is removed at once, your profile picture and the list of your games within an hour. To have your account and everything kept for it deleted, contact the site operator.',
        ],
      ],
      [
        'Steam data is provided as is',
        [
          'Steam data is provided “as is”, “with all faults” and “as available”: it may be wrong, late or missing. To the extent the law allows, PixelCloud, Valve, the publishers and developers of Steam games and their suppliers give no warranty of any kind for it, express or implied, and are not liable for any damage, direct or indirect, arising from its use.',
        ],
      ],
      [
        'Valve and Steam',
        [
          'PixelCloud uses the Steam Web API. It is not affiliated with or endorsed by Valve or Steam. Valve, Steam and the Steam logo are trademarks of Valve Corporation.',
        ],
      ],
      ['Questions', ['Contact the site operator. When this part changes, its date changes too.']],
    ],
  },
]

// The Legal tab of the Info page.
export function LegalContent() {
  return (
    <>
      {DOCS.length > 1 && (
        // Buttons, not anchors: the hash of this page names the tab, not a document.
        <nav aria-label="Documents" className="flex flex-wrap gap-x-6 gap-y-2">
          {DOCS.map((d) => (
            <button
              key={d.id}
              type="button"
              onClick={() => document.getElementById(d.id)?.scrollIntoView()}
              className="transition-colors duration-(--dur-2) ease-out-expo text-[15px] font-semibold text-ink/75 hover:text-ink"
            >
              {d.title}
            </button>
          ))}
        </nav>
      )}
      {DOCS.map((d) => (
        <article key={d.id} id={d.id} className={`${PROSE} scroll-mt-6`}>
          <h2 className="text-[22px] font-bold tracking-[-0.01em]">{d.title}</h2>
          {d.sections.map(([title, paragraphs]) => (
            <section key={title} className="mt-4 border-t border-line/70 pt-4 sm:pt-6">
              <h3 className="text-[16px] font-semibold sm:text-[17px]">{title}</h3>
              {paragraphs.map((p) => (
                <p key={p} className="mt-1.5 text-[14px] leading-relaxed text-muted sm:mt-2 sm:text-[15px]">
                  {p}
                </p>
              ))}
            </section>
          ))}
          <p className="mt-4 border-t border-line/70 pt-4 text-[13px] text-faint">Updated {d.updated}</p>
        </article>
      ))}
    </>
  )
}
