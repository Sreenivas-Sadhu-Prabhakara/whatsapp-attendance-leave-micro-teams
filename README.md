# Attendance &amp; Leave for Micro-Teams

An append-only attendance and leave register for a five-to-thirty-person team, and the WhatsApp
messages that run it — **prepared for you to send, never sent by this tool.**

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/), free and open-source
software for micro and small businesses in India and the Philippines.
Explainer: <https://sreenivas-sadhu-prabhakara.github.io/whatsapp-attendance-leave-micro-teams/>

---

## What it does

A team of nine has no attendance system. Biometric is overkill, a dedicated app goes uninstalled,
and the notebook behind the counter has three different handwritings in it. So staff message the
owner — *"IN 08:05, at the Pasay job"* — and the owner has a WhatsApp thread instead of a record.

This turns that thread into a register.

- **A ledger you cannot quietly rewrite.** Every check-in, check-out, leave request, decision,
  correction and note is appended with its own number, the working day it is about, the day and
  time it was written up, and where it came from. There is no edit and no delete anywhere in this
  tool. A mistake is fixed by appending a **correction** that names the entry it supersedes and
  says what was wrong; both stay in the register.
- **No silent back-dating.** Writing up Saturday on Monday is ordinary and the register takes it —
  but never invisibly. An entry for a past day will not go in without a reason, it carries the day
  it was actually written, and every sheet it appears on marks it. An entry for a day that has not
  happened yet is refused outright.
- **Tamper evidence.** Each entry is hashed together with the one before it. Edit the data file in
  a text editor and the chain breaks from that entry onwards — the tool reports it on screen, in
  the CSV export and on the face of the monthly sheet. It does not undo the edit and it does not
  offer to "repair" the chain, because a repair button is a hide-the-edit button.
- **The day's roster.** Who is in, who is out, who has a check-in with no check-out against it,
  who is on approved leave, who has nothing recorded at all. A day with no check-out carries **no
  hours**: an end time nobody gave is not a number this tool will invent.
- **A monthly sheet that feeds payroll.** Days present against working days, leave in half days,
  hours, overtime, rest-day hours, night hours, late arrivals, short time, and — only if you have
  entered a day's wage — what the month comes to. CSV for your spreadsheet.
- **Leave as a conversation, not a status field.** A request is one entry, the answer is another,
  and changing your mind is a third. Only an *approved* request keeps somebody off the absent list.
- **Messages written for you.** The day's roster, a chase for a missing check-out, a query about an
  unrecorded day, how to check in, a leave decision, a month's summary. Each comes with the text to
  copy and a `wa.me` address that opens WhatsApp with the message already in the box. **You** read
  it and press send.

### It prepares messages. It cannot send them.

There is no WhatsApp Business API client in this repository, no access token, no webhook and no
outbound request of any kind. That is deliberate, not unfinished. Sending from a program means a
Meta account, a message template approved in advance, a sender number that can be restricted, and
your staff roster passing through somebody else's servers. For a nine-person shop that is the wrong
trade, and it would break the one promise this tool makes: the register stays on your machine.

## Who it's for

Micro-firms with field or hybrid staff in **India** and the **Philippines** — aircon and appliance
repair, electricians and plumbers, small clinics and labs, catering crews, delivery and service
vans, security details, cleaning teams, small site crews, shops with two or three branches. The
places where the person who runs the rota is also the person who does the work, and where five to
thirty people is the whole company.

It handles several sites, people who work away from the premises, five- and six-day weeks, night
shifts that cross midnight, and days with more than one session in them.

## The named rules it implements

Every figure below is a **field you can change**, and the tool's arithmetic follows your figure
once you have set one. Where a rule could not be stated with confidence, the tool ships no number
at all rather than a guess.

| Rule | Source | How this tool uses it |
|---|---|---|
| Normal hours of work shall not exceed **eight hours a day** | Labor Code of the Philippines (Presidential Decree No. 442, as amended), **art. 83** | The default length of a working day; anything beyond it is overtime. India's daily ceiling is set by each State's Act, and eight is the common figure, not a national one. |
| **Night shift differential**: not less than **10%** of the regular wage for each hour worked between **10 p.m. and 6 a.m.** | Labor Code, **art. 86** | Default night premium and night window for a Philippine register. Minutes inside the window are counted exactly, including across midnight. The article says only "regular wage"; by usual practice the 10% is taken on the rate that hour is already paid at, so overtime at night is 125% x 110% = 137.5% ([one law firm's commentary](https://www.respicio.ph/commentaries/employee-rights-to-overtime-holiday-and-night-differential-pay-5), read 22 December 2026; the DOLE Handbook was not opened). A setting switches it to the plain rate. Not owed by retail and service establishments regularly employing **five workers or fewer** ([note](https://laborlaw.ph/night-shift-differential/)): the tool does not check this, so set the premium to nought if that is you. |
| **Overtime** on an ordinary day: the regular wage plus at least **25%** | Labor Code, **art. 87** ([text](https://lawphil.net/statutes/presdecs/pd1974/pd_442_1974.html)) | Default overtime premium for a Philippine register. |
| **Work on the scheduled rest day**: plus at least **30%** for the first eight hours; past eight hours, that rate plus at least **30%** again, **130% x 130% = 169%** of the hourly rate | Labor Code, **arts. 93 and 87** ([text](https://lawphil.net/statutes/presdecs/pd1974/pd_442_1974.html)); long-standing, no start date | Two settings for a Philippine register, applied day by day. Before 22 December 2026 this tool paid every rest-day hour at 130%. |
| A weekly rest period of **not less than 24 consecutive hours** after every six consecutive normal work days | Labor Code, **art. 91** | Each person carries a weekly off (and an optional second one). A rest day that was worked is priced at the rest-day premium and is not also counted as an ordinary present day. |
| **Service incentive leave**: five days with pay a year after one year of service — and **art. 95(b)** exempts an establishment regularly employing **fewer than ten** employees | Labor Code, **art. 95** | Offered as a leave type on a Philippine register, and the tool **tells you plainly when it does not apply to you**, which for most micro-teams it does not. |
| **Field personnel** are outside the hours-of-work provisions where their actual hours in the field cannot be determined with reasonable certainty | Labor Code, **art. 82** | A flag on the roster and a label on the sheet. The tool applies no rule from it and says why — see *Scope and accuracy*. |
| Overtime past **8 hours a day** for daily-paid staff, **48 hours a week** for others | OSH (Central) Rules, 2026 under the Occupational Safety, Health and Working Conditions Code, 2020 ([PRS](https://prsindia.org/billtrack/the-occupational-safety-health-and-working-conditions-central-rules-2026)), notified 8 May 2026. Before the Codes came into force on 21 November 2025 ([note](https://www.cyrilshroff.com/wp-content/uploads/2026/05/Client-Alert-Labour-Codes-Implementation-of-Rules.pdf)): Factories Act, 1948, s. 51 | The default working day and weekly ceiling. The sheet works from a day's wage, so it counts overtime day by day and only stores the weekly figure. The figures are the same before and after. |
| Overtime at **twice the ordinary rate of wages** | OSH Code, 2020, **s. 27**, and **rule 69** of its Central Rules, 2026 ([PRS](https://prsindia.org/billtrack/the-occupational-safety-health-and-working-conditions-central-rules-2026)), from 21 November 2025. For earlier work: Factories Act, 1948, s. 59; Minimum Wages (Central) Rules, 1950, r. 25 | The default overtime premium for an Indian register, as the nearest comparator. **Your establishment is governed by its own State's Shops and Establishments Act — check it.** |
| Keep wage and attendance registers **5 years after the last entry** (India) | Code on Wages (Central) Rules, 2026 ([guide](https://www.taxmann.com/post/blog/wages-central-rules-2026-code-on-wages-chapter-wise-guide/)), from 8 May 2026, binding the central sphere; State rules follow, e.g. [Maharashtra](https://elplaw.in/wp-content/uploads/2026/12/Maharashtra-Notifies-Labour-Code-Rules-2026-Key-Compliance-Updates-for-Employers.pdf) 5 November 2026, [Delhi](https://www.india-briefing.com/news/delhi-code-on-wages-rules-2026-employer-compliance-48139.html/) 20 November 2026 | The default retention reminder for an Indian register. |
| Daily and weekly hours, the weekly holiday, the overtime rate and the leave for a shop or commercial establishment | **The Shops and Establishments Act of your State** | Named, not encoded. It is State legislation and it differs State by State, so this tool ships **no State figure at all**. |

### Where this tool deliberately ships nothing

- **No Indian State figures.** Not for hours, not for leave entitlements, not for overtime. Every
  State has its own Act. The defaults are the OSH Code and Central Rules comparators, labelled
  as comparators, and you set your own.
- **No Indian night differential.** Several State Acts restrict night work rather than pricing it
  and we found no national figure, so the Indian defaults carry a night premium of nought.
- **No leave entitlements.** How many days of casual, sick, earned, vacation or service incentive
  leave somebody gets is a contract term or a State Act. The roster asks you; the tool asserts
  nothing.
- **No State's own retention period.** The field defaults to five years for India (the central rules
  above; your State's may differ) and to three for the Philippines, which is what is commonly cited
  under the Omnibus Rules Implementing the Labor Code. It is a reminder, and the tool deletes nothing.
- **No wage rates, no minimum wage, no statutory deductions.** You enter a day's wage; the tool
  does arithmetic with it. It is not a payroll system and does not pretend to be.

### If you used this tool before 22 December 2026

Your entries and settings open unchanged. The settings screen used to keep India's figures when
you picked the Philippines, and the other way round; a register saved like that is named too. Where a saved setting is out of date the tool says which
one, since when, and gives one button that takes the current figure; until you press it the sheet
works as before and says on its face, and in the CSV's first line, that it does. The settings
concerned are rest-day hours past eight and the night differential's base (Philippines) and a
three-year retention period (India). The sheet is worked out afresh each time, so after you take a
pay figure earlier months come out higher too: compare them with what you paid. The CSV has one new
column, at the end: `rest_day_minutes_past_normal_day`. Its first line also names the rates the
amounts were worked out at.

## Install and run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o whatsapp-attendance-leave-micro-teams .
./whatsapp-attendance-leave-micro-teams

# or run it straight from the source directory
go run .

# choose a different port or data file
./whatsapp-attendance-leave-micro-teams -addr 127.0.0.1:8137 -data ~/attendance.json

# run the tests
go test ./...
```

Then open <http://127.0.0.1:8080/>. It binds to the loopback address, so it is not reachable from
your network unless you deliberately change `-addr`.

Start on the **Roster** screen: add your people with their WhatsApp numbers, shift times, weekly
off and — if you want the money columns — a day's wage. Then record entries as the messages come
in, and work through the **WhatsApp messages** screen at closing time.

If you put the tool on a LAN address (`-addr 0.0.0.0:8080`) staff on the shop wifi can tick
themselves in and out. Think before you do: that address has no login on it, so anybody on that
network can record attendance as anybody. It is fine for a shop's own wifi and wrong for a café's.

## Who can read the data, and where it is

**One plain JSON file**, at the path given by `-data`, printed when the tool starts and shown in
the interface. It holds your staff's names, phone numbers, working hours, wages, leave and every
entry in the register — an employment record about identifiable people.

- It is written **atomically** (a temporary file in the same directory, flushed, then renamed over
  the target) so an interrupted write cannot corrupt what you already had.
- It is written with **owner-only permissions — mode 0600** on macOS and Linux. On Windows the file
  inherits the folder's permissions, which are usually wider; put it under your own user profile.
- **Who can read it:** the account that runs this tool, anybody with administrator or root rights
  on the machine, and anybody holding a copy of a folder it is synced or backed up into. If the
  file would land in a shared Dropbox, a team drive or a shared user account, point `-data`
  somewhere else.
- **Nothing is encrypted.** If the machine is shared or it travels, use the disk encryption your
  operating system already has.
- **No photo is ever stored.** A punch can carry a *reference* to where a selfie is kept on your
  own machine — a path or a note. The tool never reads it, copies it or sends it anywhere. There is
  no image vault here and there is not going to be one.
- **No location is ever requested.** The place on a punch is the text the staff member sent you.
  This tool asks no device for a position and looks nothing up.
- **Back it up by copying that one file.** Remember what it is when you decide where the backup
  goes.

Nothing else leaves your machine. The interface is embedded in the binary, the tool binds to
loopback by default, and it makes **no outbound network call of any kind** — no account, no
telemetry, no analytics, no update check, no third-party script or font.

## Scope and accuracy — what this does NOT do

- **It is not a payroll system.** It produces days, hours and — from a day's wage you type in — a
  gross figure. It knows nothing about minimum wages, SSS, PhilHealth, Pag-IBIG, EPF, ESI, PF,
  income tax, thirteenth-month pay, holiday pay or statutory deductions, and it does not file
  anything with anybody.
- **It is not legal advice**, and it is connected to no government system.
- **A present day is paid as a full day.** Short time is reported in its own column rather than
  docked, because docking it is a decision about somebody's contract.
- **Public holidays are not in it.** Neither market's holiday list is stable enough to ship, and
  Philippine holiday pay has rules of its own. A holiday worked shows as an ordinary day; a holiday
  not worked shows as an absence unless you record leave. Use a note.
- **A shift belongs to the day it started.** A shift that begins on a working day and runs past
  midnight into the weekly off is paid as that working day all the way through, and the other way
  round.
- **An absence only means nothing was recorded.** It is not a finding that somebody did not work.
- **Nobody's week or month is compared with a ceiling.** The sheet adds up hours; it does not warn
  about a sixty-hour week. The working-week setting is only a note of your figure.
- **Field personnel.** The flag on the roster is a label. Whether somebody is genuinely field
  personnel under article 82, and what follows if they are, is a contested legal question — and
  keeping a register like this one is itself one of the things that can make hours "determinable
  with reasonable certainty". Take advice; do not read this tool's output as the answer.
- **The hash chain is tamper *evidence*, not tamper *proofing*.** Somebody who rewrites the file
  with this tool's own code could rebuild it. It catches the realistic case — a time nudged in a
  text editor — and it lets an honest register prove it has not been altered since it was written.
- **Deleting somebody is deliberately impossible.** You give them a last working day. If you must
  honour an erasure request, that is a decision about the data file itself, and the chain will show
  the file was changed outside this tool. That is the honest outcome, not a bug.
- **It reads no WhatsApp messages.** Somebody types what the message said into the register. The
  *source* column records that it came from WhatsApp, which is weaker evidence than a punch the
  staff member entered themselves — and the tool keeps the two apart rather than blurring them.
- **It knows only what you put in it.** A day you did not record cannot appear, and a time typed
  wrongly stays wrong until somebody corrects it.

Confirm every rule, rate, entitlement and retention period with your State's labour department in
India, or with DOLE in the Philippines, before you act on anything here.

## How it is put together

```
main.go                      flags, embedded interface, loopback server
server.go                    stdlib net/http JSON API
store.go                     one JSON file, atomic owner-only write
internal/attendance/
  date.go      Date (a calendar day) and Minute (a clock time), no zones anywhere
  params.go    the working-time figures and their named sources
  staff.go     the roster, code and phone normalisation
  ledger.go    the append-only ledger: Append, the back-dating rule, the hash chain
  leave.go     leave types, spans, replaying requests into decisions, balances
  day.go       pairing punches into sessions, the daily roster
  month.go     the monthly sheet and the money, in whole minor units
  messages.go  preparing WhatsApp messages and wa.me addresses — never sending
  csv.go       the ledger, the sheet and the roster as CSV
  register.go  the aggregate
web/                         the interface, embedded in the binary
docs/                        the explainer site on GitHub Pages
```

Money is `int64` whole paise or centavos end to end; there is no float arithmetic anywhere in this
tool. Dates are three integers with no zone attached, and clock times are minutes since midnight,
so no daylight-saving change can move a punch to another day.

## Licence

MIT. See [LICENSE](LICENSE).
