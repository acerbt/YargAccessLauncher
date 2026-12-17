# Changelog

12/16/2026 (0.1.11.1):

- This is Acer's build of the launcher. It checks acerbt/YargAccessLauncher for its own updates, and installs and updates the accessibility mod from acerbt/YargAccess by default. A mod repository you already saved in Settings is kept.
- The song preview follows Note Sound Key: the same key for every song, or the song's own keys, changing where the song does. It also follows Held Note Sound: a hiss, or the note's own pitch held, for guitar, bass, keys and pro keys.
- The song preview plays Beat Ticks as the game does: a woodblock on every beat, higher and louder on the first beat of a bar, chart based or time signature based as you set Beat Tick Interval, and off when Beat Ticks is off.
- The song preview follows Beat Tick Sound: Woodblock, Click (a very short, barely tonal sine click, like a studio or stage metronome), Hi-hat tick, Square click, Mechanical metronome (a synthesized pendulum metronome, a click of noise on every tick and a bell on the first beat of a bar), or a profile of your own.
- New on the Game tab: Edit the beat tick sounds (your own metronome profiles), a window like a DAW's metronome settings. A profile is a file in UserData\YargAccessBeatTicks, listed in the game's Beat Tick Sound after the stock sounds; its WAV samples are in UserData\YargAccessBeatSamples\<its name>, so a profile and its samples can be shared together. The window makes, renames and deletes profiles, and starts a new one from the current settings or from a template: Beep, Logic-style click, Reaper-style click, a Mechanical metronome in the Roland style and in the Yamaha style, XG-style and GS-style metronomes, and the stock sounds. Each profile sets the waveform and length for all ticks, the volume, the relative gain of ticks B, C and D, a frequency, a WAV sample or an analog click for each of the four ticks A to D, and a pattern of ticks for each time signature (with Note buttons for the frequencies, and for the analog click's click length, pitch, noise and its sharpness, and a bell with its own pitch, second pitch and ring time). The single file of earlier test builds becomes the profile Custom. Play test plays it.
- The Documents tab, read me, contributing guide and licences describe Acer's builds of the mod and the launcher, and keep Michael Johann's copyright for the original work. The Documents tab shows this mod's changelog, not the original's.
- New on the Download songs through Chorus tab: Preview look-ahead now also offers a sixteenth, eighth or quarter note, or a bar, as well as 150 to 300 milliseconds, and Preview look-ahead multiplier, from 1 to 8, multiplies it. Each has a choice that follows the game's setting, which is where they start.
- New on the Documents tab: Refresh documents fetches the mod's and the launcher's changelogs, read me, contributing guide and licences from GitHub, from each repository's latest release (or its main branch when it has none), so you can read the mod's changelog before you update the mod or the launcher. Opening a document says whether it is built into the launcher or fetched, and when. The launcher also checks for newer documents a few seconds after it starts, and says so only when some changed; a document that has not changed is left alone. The saved copies, else the documents built in, stay as the fallback when there is no network, and the launcher's own fetched documents are ignored after a launcher update.
- Updates are found by every number in the version, so 0.1.10.2 is offered to someone on 0.1.10.1. Before, only the first three numbers were compared.
- The song preview follows the Look-ahead and Drums Look-ahead you saved in the game: a time in milliseconds, a sixteenth, eighth or quarter note, or a number of bars, times the Look-ahead Multiplier (1 to 8). A note value follows the song's tempo. A bar follows the song's time signatures, and Larger Bar Handling works as in the game: Compress squeezes a longer bar's sounds, and Clip takes the notes that do not fit out of the chart. The hit bar sounds, the lead-ins and Cue Loudness Balance are not in the preview yet.

12/13/2026 (0.1.11):

- The song preview sounds like YargAccess 0.1.10: every song in the same key, held notes as a soft hiss with no pitch, and no beat ticks.
- The Preview key list is removed.
- Preview look-ahead offers the game's Look-ahead setting or 150, 200, 250 or 300 milliseconds. The preview reads your Look-ahead in milliseconds again.
- The preview starts on Play What You Hear when the game has no Play Style saved.
- The Documents tab has the YargAccess 0.1.10 changelog.

12/12/2026 (0.1.10):

- The Documents tab has the YargAccess 0.1.9 changelog: improved logging for profiles.

12/12/2026 (0.1.9):

- The song preview uses your Look-ahead and Drums Look-ahead as note values at the song's tempo, as YargAccess 0.1.8 does.
- New on the Download songs through Chorus tab: Preview look-ahead, a sixteenth, eighth or quarter note, or the game's Look-ahead setting. It is remembered for each chart until you close the launcher.
- The Documents tab has the YargAccess 0.1.8 changelog: look-ahead as note values, cues that keep their volume when the music is turned down, disabled settings that say why, and F3 to open the YargAccess settings.

12/9/2026 (0.1.8):

- The song preview follows a song's key changes, as YargAccess 0.1.7 does. With Play What You Hear the new key starts with the first note after the change. With Listen and Repeat a pattern you hear before the change stays in the old key.
- New on the Download songs through Chorus tab: Preview key and Preview call length, like the game's Accessibility Modifiers but for the preview only. Preview key plays the note sounds in a key you pick, and Preview call length sets how many bars each Listen and Repeat pattern lasts. Both are remembered for each chart until you close the launcher.
- The preview picks the same key as the game for more songs: a sung note that slides to another pitch now counts as one note, as it does in YARG.
- The preview's Beat Ticks are the game's woodblock, higher and louder on the first beat of each bar. They were still the old soft ticks.
- The preview's spoken summary says how many bars each Listen and Repeat pattern has. It said notes before.
- The Documents tab has the YargAccess 0.1.7 changelog: Accessibility Modifiers on the difficulty screen, note sounds that follow a song's key changes, and menu music keys on the computer keyboard only.

12/3/2026 (0.1.7):

- The Documents tab has the YargAccess 0.1.6 changelog: Listen and Repeat with other players cuts only player one's part.

11/30/2026 (0.1.6):

- The song preview's Listen and Repeat plan matches YargAccess 0.1.5 again at time signature changes.
- The DLC notes and details boxes are big enough to read whole lines, instead of one word per line.
- The Documents tab has the YargAccess 0.1.5 changelog.

11/27/2026 (0.1.5):

- The Documents tab has the YargAccess 0.1.4 read me and changelog: tutorial practice lists the computer keyboard and asks which device to use when more than one fits.

11/27/2026 (0.1.4):

- The Documents tab has the YargAccess 0.1.3 changelog: calibrator fixes for controllers and Back, and the new Setting your timing page in Getting Started.

11/27/2026 (0.1.3):

- The song preview's Listen and Repeat matches YargAccess 0.1.2 at time signature changes: each listen bar is as long as the bar you answer.
- The song preview follows the Mono Sound setting.
- Fixed: after you closed a document on the Documents tab, Tab moved into an empty page (about:blank) that you could not leave.

11/20/2026 (0.1.2):

- The song preview's Listen and Repeat now matches YargAccess 0.1.1: patterns are whole bars that start on a bar line, and Call Length is 1, 2 or 4 bars, 2 by default.

11/18/2026 (0.1.1):

- The Download songs through Chorus tab lists the newest charts when it first opens, so you can browse without searching. Browse all charts clears the search boxes and lists every chart in the chosen order, and Go to page jumps to a page number.
- Search and browse results no longer list the same chart twice. Chorus Encore sends a chart once for every pack it is in.

11/17/2026 (0.1.0):

- Initial test release of the YARG Access launcher.
